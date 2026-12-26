package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Analyzed is what the panel shows.
type Analyzed struct {
	// Document is the analysis, as the pages read it.
	Document []byte
	// Report is the whole report, as its page reads it.
	Report []byte
	// Impact gives what a change of the package with this name may reach, as its page reads it: up to so many steps away, 0 for
	// no limit. Its error tells the person that the name is not of one package.
	Impact func(name string, maxDepth int, strongestFirst bool) ([]byte, error)
	// Root is the absolute path of the analyzed directory, with no link in it that Go follows.
	Root string
	// Since is a moment before the first file was read, so that a file that was written later is told as one that changed.
	Since time.Time
	// Took is how long the analysis took.
	Took time.Duration
	// Past is the project at commits before, nil where it cannot be asked for.
	Past Past
	// kept are the lines that WithLines read, nil for an analysis whose files are read when they are asked for.
	kept *keptLines
}

// The most that an answer reads and gives.
const (
	mostBytes   = 8 << 20 // of a file
	mostOfALine = 400     // letters
	linesAround = 7       // on each side
)

// codeAround is a line of a file with those around it.
type codeAround struct {
	File  string     `json:"file"`
	Line  int        `json:"line"`
	Lines []codeLine `json:"lines"`
	// Changed says that the file was written after the analysis began, so that the line may be another.
	Changed bool `json:"changed"`
}

type codeLine struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
	// Cut says that the line goes on.
	Cut bool `json:"cut,omitempty"`
}

type place struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

// code gives the lines of the project around the places that the evidence of its issues names, and of nothing else: what the
// analysis left out is not named, and no page asks for more. What is named is still looked at as if anybody had named it.
type code struct {
	Analyzed
	named map[place]bool
	// directory is the analyzed one as it was when the server began, nil when it could not be read. Its path may lead to
	// another later.
	directory os.FileInfo
	// resolved is the path of that directory by which Go finds the files below it.
	resolved string
}

func codeOf(analyzed Analyzed) code {
	var document struct {
		Issues []struct {
			Evidence []place `json:"evidence"`
		} `json:"issues"`
	}
	_ = json.Unmarshal(analyzed.Document, &document) // one that cannot be read names nothing
	named := map[place]bool{}
	for _, issue := range document.Issues {
		for _, each := range issue.Evidence {
			named[each] = true
		}
	}
	if analyzed.kept != nil {
		return code{Analyzed: analyzed, named: named}
	}
	resolved, err := filepath.EvalSymlinks(withoutJunctions(analyzed.Root))
	if err != nil {
		resolved = analyzed.Root // no file is found below it, and the answer says so
	}
	return code{analyzed, named, directoryAt(analyzed.Root), resolved}
}

func directoryAt(path string) os.FileInfo {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	info, _ := root.Stat(".")
	return info
}

// refusal is why something is not given, in words for the person, with the status of the answer.
type refusal struct {
	status int
	why    string
}

func (r refusal) Error() string { return r.why }

func notShown(file, why string) error {
	return refusal{http.StatusForbidden, fmt.Sprintf("%s is not shown: %s.", legible.Name(file), why)}
}

func (c code) answer(w http.ResponseWriter, query string) {
	around, err := c.around(query)
	if refused, ok := errors.AsType[refusal](err); ok {
		refuse(w, refused.status, refused.why)
		return
	}
	text, _ := json.Marshal(around) // it has only texts and numbers
	give(w, file{asJSON, text})
}

func (c code) around(query string) (codeAround, error) {
	asked, err := placeIn(query)
	if err != nil {
		return codeAround{}, err
	}
	if !c.named[asked] {
		return codeAround{}, refusal{http.StatusNotFound, "No evidence of this analysis is there, and only the lines around one are given."}
	}
	if c.kept != nil {
		return c.kept.around(asked)
	}
	lines, changed, err := c.linesOf(asked.File)
	if err != nil {
		return codeAround{}, err
	}
	if asked.Line > len(lines) {
		return codeAround{}, refusal{http.StatusNotFound, fmt.Sprintf("%s has no line %d now: it changed after the analysis.", legible.Name(trueName(asked.File)), asked.Line)}
	}
	told := codeAround{File: asked.File, Line: asked.Line, Changed: changed}
	for number := range numbersAround(asked.Line, len(lines)) {
		told.Lines = append(told.Lines, lineOfCode(lines, number))
	}
	return told, nil
}

func (c code) linesOf(file string) (lines []string, changed bool, err error) {
	text, changed, err := c.read(trueName(file))
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n"), changed, err
}

// numbersAround are those of a line and of those shown with it, in a file with so many.
func numbersAround(line, of int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for number := max(1, line-linesAround); number <= min(of, line+linesAround); number++ {
			if !yield(number) {
				return
			}
		}
	}
}

func lineOfCode(lines []string, number int) codeLine {
	text, isCut := shown(lines[number-1])
	return codeLine{number, text, isCut}
}

// keptLines has each line around a place of the evidence once, by its file and its number, or why a file gives none.
type keptLines struct {
	lines map[string]map[int]codeLine
	why   map[string]error
}

// WithLines reads now the lines around each place that the evidence names, for an analysis whose files will not be there when they
// are asked for.
func (a Analyzed) WithLines() Analyzed {
	from := codeOf(a)
	byFile := map[string][]int{}
	for each := range from.named {
		byFile[each.File] = append(byFile[each.File], each.Line)
	}
	kept := &keptLines{map[string]map[int]codeLine{}, map[string]error{}}
	for file, places := range byFile {
		lines, _, err := from.linesOf(file)
		if err != nil {
			kept.why[file] = err
			continue
		}
		kept.lines[file] = map[int]codeLine{}
		for _, line := range places {
			for number := range numbersAround(line, len(lines)) {
				kept.lines[file][number] = lineOfCode(lines, number)
			}
		}
	}
	a.kept = kept
	return a
}

func (k *keptLines) around(asked place) (codeAround, error) {
	if err := k.why[asked.File]; err != nil {
		return codeAround{}, err
	}
	of := k.lines[asked.File]
	if _, isThere := of[asked.Line]; !isThere {
		return codeAround{}, refusal{http.StatusNotFound, fmt.Sprintf("%s had no line %d.", legible.Name(trueName(asked.File)), asked.Line)}
	}
	told := codeAround{File: asked.File, Line: asked.Line}
	for number := range numbersAround(asked.Line, asked.Line+linesAround) {
		if line, isThere := of[number]; isThere {
			told.Lines = append(told.Lines, line)
		}
	}
	return told, nil
}

// trueName is the path of a file of the evidence. JSON holds no name with a byte that is of no character, so the document has such
// a one as Go quotes it. A Go file is never called so, as its name ends with ".go" and not with a quote.
func trueName(file string) string {
	if name, err := strconv.Unquote(file); err == nil {
		return name
	}
	return file
}

// placeIn is what a request asks for: one file and one line, each in the only form that it has.
func placeIn(query string) (place, error) {
	wrong := refusal{http.StatusBadRequest, "The request has to name one file and one line, as in /api/lines?file=store/store.go&line=7"}
	values, err := url.ParseQuery(query)
	if err != nil || len(values) != 2 || len(values["file"]) != 1 || len(values["line"]) != 1 {
		return place{}, wrong
	}
	text := values.Get("line")
	line, err := strconv.Atoi(text)
	if err != nil || line < 1 || strconv.Itoa(line) != text {
		return place{}, wrong
	}
	return place{values.Get("file"), line}, nil
}

// read gives the text of a Go file of the analyzed directory, and whether it was written after the analysis began.
func (c code) read(name string) (string, bool, error) {
	inside, err := c.resolve(name)
	if err != nil {
		return "", false, err
	}
	root, err := os.OpenRoot(c.Root) // it opens nothing outside, whatever a link becomes from here on
	if err != nil {
		return "", false, unreadable(name, err)
	}
	defer func() { _ = root.Close() }()
	if now, err := root.Stat("."); err != nil || !os.SameFile(now, c.directory) {
		return "", false, notShown(name, "another directory is now in the place of the analyzed one")
	}
	info, err := root.Stat(inside) // before it is opened, as to open a pipe waits
	switch {
	case err != nil:
		return "", false, unreadable(name, err)
	case !info.Mode().IsRegular():
		return "", false, notShown(name, "it is not a file")
	case info.Size() > mostBytes:
		return "", false, notShown(name, "it is too large")
	}
	opened, err := root.Open(inside)
	if err != nil {
		return "", false, unreadable(name, err)
	}
	defer func() { _ = opened.Close() }()
	text, err := io.ReadAll(io.LimitReader(opened, mostBytes))
	if err != nil {
		return "", false, unreadable(name, err)
	}
	return string(text), info.ModTime().After(c.Since), nil
}

// resolve gives the path from the analyzed directory of the file that this name leads to, through any link.
func (c code) resolve(name string) (string, error) {
	const outside = "it is outside the analyzed directory"
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", notShown(name, outside)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(c.resolved, filepath.FromSlash(name)))
	if err != nil {
		return "", unreadable(name, err)
	}
	inside, err := filepath.Rel(c.resolved, resolved)
	switch {
	case err != nil || !filepath.IsLocal(inside):
		return "", notShown(name, outside)
	case filepath.Ext(inside) != ".go":
		return "", notShown(name, "it is not a Go file")
	}
	return inside, nil
}

// withoutJunctions gives an absolute path without the junctions of Windows in it. For Go one is neither a link nor a directory,
// so filepath.EvalSymlinks leaves it and finds nothing below it, but os.Readlink tells where it leads.
func withoutJunctions(path string) string {
	const most = 40 // junctions, which may go round
	for range most {
		leads := ""
		for at := path; leads == "" && at != filepath.Dir(at); at = filepath.Dir(at) {
			to, err := os.Readlink(at)
			if err != nil {
				continue // it is a directory
			}
			if !filepath.IsAbs(to) {
				to = filepath.Join(filepath.Dir(at), to)
			}
			leads = filepath.Join(to, strings.TrimPrefix(path, at))
		}
		if leads == "" {
			break
		}
		path = leads
	}
	return path
}

// unreadable leaves out of an error the path on the machine.
func unreadable(name string, err error) error {
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		err = failed.Err
	} else {
		err = errors.New("it leads nowhere")
	}
	return refusal{http.StatusNotFound, fmt.Sprintf("%s cannot be read: %v.", legible.Name(name), err)}
}

// shown is the start of a line as a person sees it: a letter that is not seen, or that would change how the others are, is
// written as Go writes it.
func shown(line string) (string, bool) {
	line = strings.TrimSuffix(line, "\r")
	var text strings.Builder
	letters := 0
	for _, letter := range line {
		if letters == mostOfALine {
			return text.String(), true
		}
		letters++
		if letter == '\t' || letter == utf8.RuneError || strconv.IsPrint(letter) && legible.Is(string(letter)) {
			text.WriteRune(letter)
			continue
		}
		written := strconv.QuoteRuneToASCII(letter)
		text.WriteString(written[1 : len(written)-1])
	}
	return text.String(), false
}
