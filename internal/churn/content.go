package churn

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Change is what one commit did to Go files, tests left out, in the order of their paths.
type Change []FileChange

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
// them left out, the last commit first. The directories are named as in DirectoryCommits, and the commits are those that
// count there. Before that it gives the text of each version to read, once and in no order, and keeps none, because together
// they are large. A text that the repository does not have, as in a partial clone, is an error: it is not asked of another one.
func (h History) ChangesIn(directories []string, read func(version Version, text string)) ([]Change, error) {
	var changes []Change
	wanted := map[Version]bool{}
	for _, each := range h.changes {
		var change Change
		for _, file := range each {
			if slices.Contains(directories, path.Dir(file.Path)) {
				change = append(change, file)
				wanted[file.Before], wanted[file.After] = true, true
			}
		}
		if len(change) > 0 {
			changes = append(changes, change)
		}
	}
	delete(wanted, "")
	if len(wanted) == 0 {
		return changes, nil
	}
	if err := readTexts(h.repository, wanted, read); err != nil {
		return nil, err
	}
	return changes, nil
}

// readTexts gives the text of each version as one process of git writes it.
func readTexts(root string, wanted map[Version]bool, read func(version Version, text string)) error {
	var input strings.Builder
	for version := range wanted {
		input.WriteString(string(version) + "\n")
	}
	command := gitCommand(root, input.String(), "cat-file", "--batch")
	command.Env = append(command.Env, "GIT_NO_LAZY_FETCH=1")
	output, err := command.StdoutPipe()
	if err != nil {
		return failure(err)
	}
	if err := command.Start(); err != nil {
		return failure(err)
	}
	missing := splitTexts(bufio.NewReader(output), read)
	if err := command.Wait(); err != nil {
		return failure(err)
	}
	return missing
}

// splitTexts takes apart what git writes of each text: a line with its identity, its kind and its size, then the text and
// the end of a line. It goes on after a text that is missing, because git waits while nobody reads what it writes.
func splitTexts(output *bufio.Reader, read func(version Version, text string)) error {
	var missing error
	for {
		header, err := output.ReadString('\n')
		if errors.Is(err, io.EOF) {
			return missing
		}
		id, about, _ := strings.Cut(strings.TrimSpace(header), " ")
		size, err := strconv.Atoi(about[strings.LastIndex(about, " ")+1:])
		if err != nil {
			missing = fmt.Errorf("%w: the repository does not have the text %s: %s", ErrGitFailed, id, about)
			continue
		}
		text := make([]byte, size+1)
		if _, err := io.ReadFull(output, text); err != nil {
			return fmt.Errorf("%w: the text %s: %w", ErrGitFailed, id, err)
		}
		read(Version(id), string(text[:size]))
	}
}
