package churn

import (
	"fmt"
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
	// Before is the zero Version for a file that the commit added, and After for one that it removed.
	Before, After Version
}

// Version is what a file had in it at a commit.
type Version struct {
	// ID is the same for the same text, and empty when there was no file.
	ID   string
	Text string
}

// ChangesIn gives what the commits of the history did to the Go files of these directories, those of the directories below
// them left out, the last commit first. The directories are named as in DirectoryCommits, and the commits are those that
// count there. A text that the repository does not have, as in a partial clone, is an error: it is not asked of another one.
func (h History) ChangesIn(directories []string) ([]Change, error) {
	var changes []Change
	wanted := map[string]bool{}
	for _, each := range h.changes {
		var change Change
		for _, file := range each {
			if slices.Contains(directories, path.Dir(file.Path)) {
				change = append(change, file)
				wanted[file.Before.ID], wanted[file.After.ID] = true, true
			}
		}
		if len(change) > 0 {
			changes = append(changes, change)
		}
	}
	delete(wanted, "")
	texts, err := textsOf(h.Root, wanted)
	if err != nil {
		return nil, err
	}
	for _, change := range changes {
		for i := range change {
			change[i].Before.Text, change[i].After.Text = texts[change[i].Before.ID], texts[change[i].After.ID]
		}
	}
	return changes, nil
}

// textsOf reads the texts with these identities, all from one process of git.
func textsOf(root string, wanted map[string]bool) (map[string]string, error) {
	texts := map[string]string{}
	if len(wanted) == 0 {
		return texts, nil
	}
	var input strings.Builder
	for id := range wanted {
		input.WriteString(id + "\n")
	}
	output, err := gitWith(root, input.String(), []string{"GIT_NO_LAZY_FETCH=1"}, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	for output != "" {
		// Of each, git writes a line with its identity, its kind and its size, then the text and the end of a line.
		header, rest, _ := strings.Cut(output, "\n")
		id, about, _ := strings.Cut(header, " ")
		size, err := strconv.Atoi(about[strings.LastIndex(about, " ")+1:])
		if err != nil {
			return nil, fmt.Errorf("%w: the repository does not have the text %s: %s", ErrGitFailed, id, about)
		}
		texts[id], output = rest[:size], rest[size+1:]
	}
	return texts, nil
}
