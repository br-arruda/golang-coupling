package config

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// CodeOwnersFiles are where GitHub looks for the file of the owners, from the root of a repository and in this order.
var CodeOwnersFiles = []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"}

// CodeOwners is what a repository says of who owns its files, by the forms that GitHub documents. It is of no analysis.
type CodeOwners struct {
	// File is the one of CodeOwnersFiles that was found, empty when none was.
	File string
	// NotRead are the lines in a form that is not read.
	NotRead []NotReadLine

	isRead bool
	lines  []ownerLine
}

// NotReadLine is a line of the file of the owners that was not read.
type NotReadLine struct {
	Line    int
	Pattern string
	Why     WhyNotRead
}

// WhyNotRead is the form for which a line was not read. Its text is short, in kebab-case, and never changes.
type WhyNotRead string

// The forms that are not read. GitHub says that the first three do not work in its file.
const (
	Negation       WhyNotRead = "negation"
	CharacterRange WhyNotRead = "character-range"
	EscapedHash    WhyNotRead = "escaped-hash"
	// EmptyElement is for a pattern with an element that is empty or that has only dots, or that ends in a backslash.
	EmptyElement WhyNotRead = "empty-element"
	NoOwnerName  WhyNotRead = "no-owner-name"
)

// ownerLine has the globs of all that a line stands for or, when it was not read, of all that it may stand for.
type ownerLine struct {
	globs  []string
	owners []string
	isRead bool
}

// maxCodeOwners is the size from which GitHub does not load the file.
const maxCodeOwners = 3 << 20

// LoadCodeOwners reads the file of the owners of the repository with this root. Its error goes on from the name of the file, and nobody
// is known then to own anything.
func LoadCodeOwners(root string) (*CodeOwners, error) {
	owners := &CodeOwners{}
	for _, name := range CodeOwnersFiles {
		if about, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err == nil && !about.IsDir() {
			owners.File = name
			break
		}
	}
	if owners.File == "" {
		return owners, nil
	}
	content, err := contentOf(filepath.Join(root, filepath.FromSlash(owners.File)), readOwners)
	if err != nil {
		return owners, err
	}
	owners.isRead = true
	for at, line := range strings.Split(string(content), "\n") {
		owners.read(at+1, line)
	}
	return owners, nil
}

// readOwners reads a file up to the size that GitHub loads.
func readOwners(name string) ([]byte, error) {
	file, err := regular.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxCodeOwners))
	if err == nil && len(content) == maxCodeOwners {
		return nil, errTooLarge
	}
	return content, err
}

var errTooLarge = errors.New("it has 3 MB or more, and GitHub does not load it either")

// Of are the owners of a file, given by its path from the root of the repository with "/". They are not known when no file of owners was
// read, and when a line that was not read may be the one that stands for the file.
func (c *CodeOwners) Of(file string) (owners []string, isKnown bool) {
	if !c.isRead {
		return nil, false
	}
	for _, each := range slices.Backward(c.lines) { // the last line that stands for a file wins
		if slices.ContainsFunc(each.globs, func(glob string) bool { return doublestar.MatchUnvalidated(glob, file) }) {
			return each.owners, each.isRead
		}
	}
	return nil, true
}

// ownerName is a user, a team or an email.
var ownerName = regexp.MustCompile(`^(@[A-Za-z0-9_-]+(/[A-Za-z0-9._-]+)?|[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]+@[A-Za-z0-9.-]+)$`)

func (c *CodeOwners) read(number int, line string) {
	pattern, owners := wordsOf(line)
	if pattern == "" {
		return
	}
	globs, why := standsFor(pattern)
	if why == "" && slices.ContainsFunc(owners, func(each string) bool { return !ownerName.MatchString(each) }) {
		why = NoOwnerName
	}
	if why != "" {
		c.NotRead, owners = append(c.NotRead, NotReadLine{number, pattern, why}), nil
	}
	c.lines = append(c.lines, ownerLine{globs, owners, why == ""})
}

// wordsOf are the pattern and the owners of a line, with no comment. A space after a backslash is of the pattern.
func wordsOf(line string) (pattern string, owners []string) {
	line = strings.TrimSpace(line)
	end := len(line)
	for at := 0; at < len(line); at++ {
		if line[at] == '\\' {
			at++
		} else if line[at] == ' ' || line[at] == '\t' {
			end = at
			break
		}
	}
	if strings.HasPrefix(line, "#") {
		return "", nil
	}
	for _, each := range strings.Fields(line[end:]) {
		if strings.HasPrefix(each, "#") {
			break
		}
		owners = append(owners, each)
	}
	return line[:end], owners
}

// everything is what a pattern may stand for when nothing is known of it.
var everything = []string{"**/*"}

// someOf is a range of characters in a pattern.
var someOf = regexp.MustCompile(`\[[^\]/]+\]`)

// standsFor gives the globs of a pattern. With the form for which it is not read, they are of all that it may stand for.
func standsFor(pattern string) ([]string, WhyNotRead) {
	switch {
	case strings.HasPrefix(pattern, "!"):
		globs, _ := standsFor(pattern[1:])
		return globs, Negation
	case strings.HasPrefix(pattern, `\#`):
		globs, _ := standsFor(pattern[1:])
		return globs, EscapedHash
	}
	if plain := asLetters(pattern, "["); plain != pattern {
		asRange, _ := globsOf(someOf.ReplaceAllString(pattern, "?"))
		asWritten, _ := globsOf(plain)
		return slices.Concat(asRange, asWritten), CharacterRange
	}
	globs, isRead := globsOf(pattern)
	if !isRead {
		return globs, EmptyElement
	}
	return globs, ""
}

// manyStars are more than one that are no element by themselves, where they are as one.
var manyStars = regexp.MustCompile(`\*{2,}`)

// globsOf writes a pattern as doublestar takes it, for the files alone. It is false for an element that a path never has.
func globsOf(pattern string) ([]string, bool) {
	isOfRoot, isDirectory := strings.HasPrefix(pattern, "/"), strings.HasSuffix(pattern, "/")
	elements := strings.Split(strings.TrimSuffix(strings.TrimPrefix(pattern, "/"), "/"), "/")
	for i, each := range elements {
		if each == "" || each == "." || each == ".." {
			return everything, false
		}
		if each != "**" {
			elements[i] = asLetters(manyStars.ReplaceAllString(each, "*"), "{}[")
		}
	}
	last := elements[len(elements)-1]
	if !isOfRoot && len(elements) == 1 {
		elements = append([]string{"**"}, elements...)
	}
	glob := strings.Join(elements, "/")
	if !doublestar.ValidatePattern(glob) {
		return everything, false
	}
	const below = "/**/*" // which is never the directory itself, as a file may have its name
	switch {
	case last == "**", isDirectory:
		return []string{strings.TrimSuffix(glob, "/**") + below}, true
	case last == "*":
		return []string{glob}, true
	default:
		return []string{glob, glob + below}, true
	}
}

// asLetters puts a backslash before each of these characters that has none, so that it stands for itself.
func asLetters(pattern, characters string) string {
	var plain strings.Builder
	for at := 0; at < len(pattern); at++ {
		switch {
		case pattern[at] == '\\' && at+1 < len(pattern):
			plain.WriteByte(pattern[at])
			at++
		case strings.IndexByte(characters, pattern[at]) >= 0:
			plain.WriteByte('\\')
		}
		plain.WriteByte(pattern[at])
	}
	return plain.String()
}
