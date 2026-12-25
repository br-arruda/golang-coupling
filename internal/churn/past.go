package churn

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Together are the commits that count for a pair of files, the last one first, by their names.
func (h History) Together(pair Pair) []string {
	var names []string
	for _, each := range h.changes {
		if slices.Contains(each.paired, pair.First) && slices.Contains(each.paired, pair.Second) {
			names = append(names, each.commit)
		}
	}
	return names
}

// ErrNotThere is why something of the past cannot be read: the repository does not have it, as a partial clone.
var ErrNotThere = errors.New("the repository does not have it")

// Past reads the files that the repository had before and after its commits. It asks one process of git for each object by its
// identity, from the root of the files on, so that a file that there was not is told from one that the repository lacks.
// Close it after its last use.
type Past struct {
	root string
	git  *asked
	// known are the directories that were read, by their identities.
	known map[string]map[string]held
	// roots are the identities of those of the commits, empty for one that has none.
	roots map[State]string
	texts map[Version]string
}

// held is what a directory has under a name.
type held struct {
	mode, id string
}

// Past gives the one of the repository that was read.
func (h History) Past() *Past {
	return &Past{root: h.repository, known: map[string]map[string]held{}, roots: map[State]string{}, texts: map[Version]string{}}
}

// State is all the files of the repository at a moment of its history.
type State struct {
	commit   string
	isBefore bool
}

// Before is the state that a commit changed. There is no file before the first commit.
func Before(commit string) State { return State{commit, true} }

// After is the state that a commit made.
func After(commit string) State { return State{commit, false} }

// Last is the state of the files after the last commit of the history.
func (h History) Last() State { return After(h.last) }

// Files gives the files in a directory at a state, those of the directories below it left out, by their names. Neither a link nor
// a submodule is a file. The directory is named as in History.DirectoryCommits. There is none when the directory was not there.
func (p *Past) Files(state State, directory string) (map[string]Version, error) {
	id, err := p.rootAt(state)
	if err != nil {
		return nil, err
	}
	if directory != "." {
		for name := range strings.SplitSeq(directory, "/") {
			entries, err := p.directory(id)
			if err != nil {
				return nil, err
			}
			if entries[name].mode != modeOfDirectory {
				return nil, nil
			}
			id = entries[name].id
		}
	}
	entries, err := p.directory(id)
	if err != nil {
		return nil, err
	}
	files := map[string]Version{}
	for name, each := range entries {
		if version := versionOf(each.mode, each.id); version != "" {
			files[name] = version
		}
	}
	return files, nil
}

// Nearest gives the version of the file with this name in the directory or in the nearest one above it that has one, and where
// that is. The version is empty when none has.
func (p *Past) Nearest(state State, directory, name string) (version Version, in string, err error) {
	for at := directory; ; at = path.Dir(at) {
		files, err := p.Files(state, at)
		if err != nil || files[name] != "" || at == "." {
			return files[name], at, err
		}
	}
}

// Text is the one of a version.
func (p *Past) Text(version Version) (string, error) {
	if text, isKnown := p.texts[version]; isKnown {
		return text, nil
	}
	_, content, err := p.ask(string(version))
	if err == nil {
		p.texts[version] = string(content)
	}
	return string(content), err
}

// Close ends the process of git.
func (p *Past) Close() {
	if p.git != nil {
		p.git.end()
		p.git = nil
	}
}

// rootAt is the identity of the directory with all the files of a state, empty when there is none.
func (p *Past) rootAt(state State) (string, error) {
	if id, isKnown := p.roots[state]; isKnown {
		return id, nil
	}
	name := state.commit
	if state.isBefore {
		name += "^"
	}
	id, content, err := p.ask(name + "^{tree}")
	if errors.Is(err, errMissing) && state.isBefore {
		id, err = "", nil
	}
	if err != nil {
		return "", err
	}
	p.roots[state] = id
	if id != "" {
		p.known[id] = entriesOf(content, len(id)/2)
	}
	return id, nil
}

func (p *Past) directory(id string) (map[string]held, error) {
	if id == "" {
		return nil, nil
	}
	if entries, isKnown := p.known[id]; isKnown {
		return entries, nil
	}
	_, content, err := p.ask(id)
	if err != nil {
		return nil, err
	}
	p.known[id] = entriesOf(content, len(id)/2)
	return p.known[id], nil
}

// modeOfDirectory is how a tree has it, with no zero in front.
const modeOfDirectory = "40000"

// entriesOf takes apart a tree as git keeps it: the mode, a space, the name, a zero and the bytes of the identity, of each.
func entriesOf(tree []byte, sizeOfIdentity int) map[string]held {
	entries := map[string]held{}
	for rest := string(tree); rest != ""; {
		about, after, _ := strings.Cut(rest, "\x00")
		mode, name, _ := strings.Cut(about, " ")
		if len(after) < sizeOfIdentity {
			break
		}
		entries[name] = held{mode, hex.EncodeToString([]byte(after[:sizeOfIdentity]))}
		rest = after[sizeOfIdentity:]
	}
	return entries
}

// ask gives the identity and the content of an object. A git before 2.45 ends at the first object that a partial clone lacks,
// so another one is started for the next.
func (p *Past) ask(name string) (id string, content []byte, err error) {
	if p.git == nil {
		if p.git, err = startAsked(p.root); err != nil {
			return "", nil, err
		}
	}
	id, content, err = p.git.object(name)
	if err != nil && !errors.Is(err, errMissing) {
		p.Close()
	}
	if err != nil {
		return "", nil, fmt.Errorf("%w: %s: %w", ErrNotThere, name, err)
	}
	return id, content, nil
}

// asked is a git that answers for one object after another.
type asked struct {
	input  io.WriteCloser
	output *bufio.Reader
	wait   func() error
}

func startAsked(root string) (*asked, error) {
	command := gitCommand(root, "", "cat-file", "--batch")
	command.Stdin = nil
	input, err := command.StdinPipe()
	if err != nil {
		return nil, failure(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, failure(err)
	}
	if err := command.Start(); err != nil {
		return nil, failure(err)
	}
	return &asked{input, bufio.NewReader(output), command.Wait}, nil
}

// errMissing is the answer of git for what it does not have, after which it goes on.
var errMissing = errors.New("missing")

func (a *asked) object(name string) (id string, content []byte, err error) {
	if _, err := io.WriteString(a.input, name+"\n"); err != nil {
		return "", nil, err
	}
	header, err := a.output.ReadString('\n')
	if err != nil {
		return "", nil, err
	}
	fields := strings.Fields(header) // the identity, the kind and the size
	size, err := strconv.Atoi(fields[len(fields)-1])
	if err != nil {
		return "", nil, errMissing
	}
	content = make([]byte, size+1)
	if _, err := io.ReadFull(a.output, content); err != nil {
		return "", nil, err
	}
	return fields[0], content[:size], nil
}

// end lets git end by itself, as it does when there is nothing more to answer.
func (a *asked) end() {
	_ = a.input.Close()
	_ = a.wait() // what it gave is what was read, however it ends
}
