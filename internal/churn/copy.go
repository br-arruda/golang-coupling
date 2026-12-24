package churn

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrNoDirectory is why there is nothing to copy of a revision.
var ErrNoDirectory = errors.New("the directory did not exist at the revision")

// entry is a file of a revision: the name of its content in the repository, and its path from the root, with "/".
type entry struct{ object, path string }

// Copy writes below a directory that exists, under their paths from the root of the repository, the files of the revision
// that an analysis of this directory of the repository, given with "/", reads: the Go files, go.mod and go.work at or below
// it, and the go.mod and go.work above it, which say of which module it is. They have the content that was committed, with
// no filter of a checkout. A link and a submodule are passed over. Nothing is written in the repository.
func (r Revision) Copy(directory, to string) error {
	entries, err := r.entriesFor(directory)
	if err != nil {
		return err
	}
	contents, err := r.contentsOf(entries)
	if err != nil {
		return err
	}
	// The root keeps a path with "..", which only a repository made for it has, from leaving the directory.
	root, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	for i, each := range entries {
		if err = writeIn(root, filepath.FromSlash(each.path), contents[i]); err != nil {
			break
		}
	}
	return errors.Join(err, root.Close())
}

func writeIn(root *os.Root, file, content string) error {
	if err := root.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return root.WriteFile(file, []byte(content), 0o600)
}

// entriesFor lists the files to copy for a directory.
func (r Revision) entriesFor(directory string) ([]entry, error) {
	list, err := git(r.Root, "", "ls-tree", "-r", "-z", "--full-tree", r.Commit)
	if err != nil {
		return nil, err
	}
	var entries []entry
	exists := false
	for record := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		description, file, _ := strings.Cut(record, "\t")
		inside := directory == "." || strings.HasPrefix(file, directory+"/")
		exists = exists || inside
		// A file is "100644 blob <object>"; the mode of a link starts with 12 and that of a submodule with 16.
		if strings.HasPrefix(description, "100") && isRead(file, directory, inside) {
			entries = append(entries, entry{object: description[strings.LastIndex(description, " ")+1:], path: file})
		}
	}
	if !exists {
		return nil, ErrNoDirectory
	}
	return entries, nil
}

// isRead says whether an analysis of the directory reads the file, which is inside it or not.
func isRead(file, directory string, inside bool) bool {
	switch path.Base(file) {
	case "go.mod", "go.work":
		return inside || path.Dir(file) == "." || strings.HasPrefix(directory, path.Dir(file)+"/")
	default:
		return inside && strings.HasSuffix(file, ".go")
	}
}

// contentsOf gives the content of each entry.
func (r Revision) contentsOf(entries []entry) ([]string, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	var objects strings.Builder
	for _, each := range entries {
		objects.WriteString(each.object + "\n")
	}
	output, err := git(r.Root, objects.String(), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	contents := make([]string, len(entries))
	for i, each := range entries {
		// Git writes "<object> blob <size>", the content and a line break, or "<object> missing".
		head, rest, _ := strings.Cut(output, "\n")
		size, err := strconv.Atoi(head[strings.LastIndex(head, " ")+1:])
		if err != nil || size >= len(rest) {
			return nil, fmt.Errorf("%w: the content of %s is not in the repository: %s", ErrGitFailed, each.path, head)
		}
		contents[i], output = rest[:size], rest[size+1:]
	}
	return contents, nil
}
