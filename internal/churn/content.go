package churn

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Change is what one commit did to Go files, tests left out.
type Change struct {
	// Files are in the order of their paths.
	Files []FileChange
	// Arrived are, by the directory of the Arrivals that has them now, the files that it changed in another one, in the same order. The commit
	// that moved one is a change of it too: it is gone from there.
	Arrived map[string][]FileChange

	commit string
	// isWide says that it changed too many directories to be evidence of any.
	isWide bool
	// paired are the files that it changed together with others, none for a commit that says nothing of pairs.
	paired []string
}

// FileChange is a file before and after a commit.
type FileChange struct {
	// Path is the one from the root of the repository, with "/".
	Path string
	// Before is empty for a file that the commit added, and After for one that it removed.
	Before, After Version
}

// Version names the text that a file had at a commit: the same text has the same one, and no file has the zero one.
type Version string

// ChangesIn gives what the commits of the history did to the Go files of these directories, those of the directories below
// them left out, and to those that came to them later, the last commit first. The directories are named as in DirectoryCommits, and the
// commits are those that count there or in Arrivals and the wide ones. Before that it gives the text of each version that is not known to read, once and in no
// order, and keeps none, because together they are large. A text that the repository does not have is an error, which is a
// Partial in a partial clone.
func (h History) ChangesIn(directories []string, isKnown func(Version) bool, read func(version Version, text string)) ([]Change, error) {
	var changes []Change
	wanted := map[Version]bool{}
	for at, each := range h.changes {
		var change Change
		for _, file := range each.Files {
			if slices.Contains(directories, path.Dir(file.Path)) {
				change.Files = append(change.Files, file)
				wanted[file.Before], wanted[file.After] = true, true
			}
		}
		if len(h.arrivedAt) > 0 && len(h.arrivedAt[at]) > 0 {
			for _, file := range h.byCommit[each.commit].versions {
				if now := h.arrivedAt[at][file.Path]; now != "" && slices.Contains(directories, now) {
					if change.Arrived == nil {
						change.Arrived = map[string][]FileChange{}
					}
					change.Arrived[now] = append(change.Arrived[now], file)
					wanted[file.Before], wanted[file.After] = true, true
				}
			}
		}
		if len(change.Files)+len(change.Arrived) > 0 {
			changes = append(changes, change)
		}
	}
	delete(wanted, "")
	needed := len(wanted)
	maps.DeleteFunc(wanted, func(version Version, _ bool) bool { return isKnown(version) })
	if len(wanted) == 0 {
		return changes, nil
	}
	if err := readTexts(h.repository, wanted, needed, read); err != nil {
		return nil, err
	}
	return changes, nil
}

// readTexts gives the text of each version as one process of git writes it. They are what is not known of so many that are needed.
func readTexts(root string, wanted map[Version]bool, needed int, read func(version Version, text string)) error {
	var input strings.Builder
	for version := range wanted {
		input.WriteString(string(version) + "\n")
	}
	program := gitCommand(root, input.String(), "cat-file", "--batch")
	output, err := program.command.StdoutPipe()
	if err != nil {
		return failure(err)
	}
	if err := program.start(); err != nil {
		return failure(err)
	}
	const what = "versions of the files that the commits changed"
	missing, lost := splitTexts(bufio.NewReader(output), read)
	if err := program.wait(); err != nil {
		return ofContents(root, failure(err), what, 0, 0)
	}
	return ofContents(root, lost, what, missing, needed)
}

// splitTexts takes apart what git writes of each text: a line with its identity, its kind and its size, then the text and
// the end of a line. It goes on after a text that is missing, because git waits while nobody reads what it writes, and gives
// how many are and the error of the last.
func splitTexts(output *bufio.Reader, read func(version Version, text string)) (missing int, lost error) {
	for {
		header, err := output.ReadString('\n')
		if errors.Is(err, io.EOF) {
			return missing, lost
		}
		id, about, _ := strings.Cut(strings.TrimSpace(header), " ")
		size, err := strconv.Atoi(about[strings.LastIndex(about, " ")+1:])
		if err != nil {
			missing++
			lost = fmt.Errorf("%w: the repository does not have the text %s: %s", ErrGitFailed, id, about)
			continue
		}
		text := make([]byte, size+1)
		if _, err := io.ReadFull(output, text); err != nil {
			return missing, fmt.Errorf("%w: the text %s: %w", ErrGitFailed, id, err)
		}
		read(Version(id), string(text[:size]))
	}
}
