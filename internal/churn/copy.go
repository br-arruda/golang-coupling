package churn

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// ErrNoDirectory is why there is nothing to copy of a revision.
var ErrNoDirectory = errors.New("the directory did not exist at the revision")

// ErrIgnoredDirectory is the same of a directory that git is told to ignore.
var ErrIgnoredDirectory = fmt.Errorf("%w: git is told to ignore it", ErrNoDirectory)

// entry is a file of a revision: the name of its content in the repository, and its path from the root, with "/".
type entry struct{ object, path string }

// PassedOver are what a copy of a directory does not have, by their paths from the root of the repository.
type PassedOver struct {
	// Links are the symbolic links in the place of a file that would be copied which lead to no file of the revision.
	Links []SymbolicLink
	// Submodules are all of those in the directory, whatever is in them.
	Submodules []string
	// NotCheckedOut are the files and the links that a sparse checkout would leave out.
	NotCheckedOut []string
}

// SymbolicLink is a symbolic link of a revision, and what it leads to as it is written in it, which starts at its directory.
type SymbolicLink struct{ Path, To string }

// Copy writes below a directory that exists, under their paths from the root of the repository, the files of the revision
// that an analysis of this directory of the repository, given with "/", reads: the Go files, go.mod and go.work at or below
// it, and the go.mod and go.work above it, which say of which module it is. They have the content that was committed, with
// no filter of a checkout. A link to a file of the revision is a copy of that file; any other one and a submodule are passed
// over, and told. Nothing is written in the repository.
func (r Revision) Copy(directory, to string) (PassedOver, error) {
	return r.copyInto(to, directory, asCommitted{})
}

// CopyAsCheckedOut is Copy with the files as git writes them in this checkout, to compare the two: where the checkout has no
// symbolic links, each one is a file with the path that it leads to, and what a sparse checkout leaves out is passed over, also
// where the revision has files that are not there now.
func (r Revision) CopyAsCheckedOut(directory, to string) (PassedOver, error) {
	as, err := checkoutOf(r.Root)
	if err != nil {
		return PassedOver{}, err
	}
	return r.copyInto(to, directory, as)
}

func (r Revision) copyInto(to, directory string, as writing) (PassedOver, error) {
	entries, passedOver, err := r.entriesFor(directory, as)
	if err != nil {
		return PassedOver{}, err
	}
	contents, err := r.contentsOf(entries, "files to read")
	if err != nil {
		return PassedOver{}, err
	}
	// The root keeps a path with "..", which only a repository made for it has, from leaving the directory.
	root, err := os.OpenRoot(to)
	if err != nil {
		return PassedOver{}, err
	}
	for i, each := range entries {
		if err = writeIn(root, filepath.FromSlash(each.path), contents[i]); err != nil {
			break
		}
	}
	return passedOver, errors.Join(err, root.Close())
}

func writeIn(root *os.Root, file, content string) error {
	if err := root.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return root.WriteFile(file, []byte(content), 0o600)
}

// listed is an entry of a revision, with what it is.
type listed struct {
	entry
	kind string
}

// What an entry is, by the start of its mode.
const (
	ofFile      = "10"
	ofLink      = "12"
	ofSubmodule = "16"
)

// listed gives every entry of the revision, by path.
func (r Revision) listed() ([]listed, error) {
	list, err := git(r.Root, "", "ls-tree", "-r", "-z", "--full-tree", r.Commit)
	if err != nil {
		return nil, ofLists(r.Root, err, r.Commit)
	}
	var all []listed
	for record := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		// A file is "100644 blob <object>", a tab and the path.
		description, file, _ := strings.Cut(record, "\t")
		object := description[strings.LastIndex(description, " ")+1:]
		all = append(all, listed{entry{object, file}, description[:min(2, len(description))]})
	}
	return all, nil
}

func pathsOf(all []listed) []string {
	paths := make([]string, len(all))
	for i, each := range all {
		paths[i] = each.path
	}
	return paths
}

// entriesFor lists the files to copy for a directory, and what is passed over.
func (r Revision) entriesFor(directory string, as writing) (entries []entry, passedOver PassedOver, err error) {
	all, err := r.listed()
	if err != nil {
		return nil, PassedOver{}, err
	}
	leftOut, err := as.leavesOut(pathsOf(all))
	if err != nil {
		return nil, PassedOver{}, err
	}
	exists := false
	files := map[string]string{} // the object of each file of the revision, by its path
	var links []entry
	for _, each := range all {
		file := each.path
		inside := directory == "." || strings.HasPrefix(file, directory+"/")
		exists = exists || inside
		if leftOut[file] {
			if each.kind != ofSubmodule && isRead(file, directory, inside) {
				passedOver.NotCheckedOut = append(passedOver.NotCheckedOut, file)
			}
			continue
		}
		if each.kind == ofFile {
			files[file] = each.object
		}
		switch {
		case each.kind == ofSubmodule && inside:
			passedOver.Submodules = append(passedOver.Submodules, file)
		case !isRead(file, directory, inside):
		case each.kind == ofLink && as.isLink(file):
			links = append(links, each.entry)
		case each.kind == ofFile || each.kind == ofLink:
			entries = append(entries, each.entry)
		}
	}
	if !exists {
		if ignored, err := Ignored(r.Root, []string{directory}); err == nil && len(ignored) > 0 {
			return nil, PassedOver{}, ErrIgnoredDirectory
		}
		return nil, PassedOver{}, ErrNoDirectory
	}
	followed, others, err := r.follow(links, files)
	passedOver.Links = others
	return append(entries, followed...), passedOver, err
}

// follow gives the links that lead to one of these files with the content of that file, and the others.
func (r Revision) follow(links []entry, files map[string]string) (followed []entry, others []SymbolicLink, err error) {
	written, err := r.contentsOf(links, "symbolic links to read")
	if err != nil {
		return nil, nil, err
	}
	for i, each := range links {
		if object, isThere := files[path.Join(path.Dir(each.path), written[i])]; isThere && !path.IsAbs(written[i]) {
			followed = append(followed, entry{object, each.path})
		} else {
			others = append(others, SymbolicLink{Path: each.path, To: written[i]})
		}
	}
	return followed, others, nil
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

// contentsOf gives the content of each entry. What they are is for the error of a partial clone, which counts them.
func (r Revision) contentsOf(entries []entry, what string) ([]string, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	var objects strings.Builder
	for _, each := range entries {
		objects.WriteString(each.object + "\n")
	}
	output, err := git(r.Root, objects.String(), "cat-file", "--batch")
	if err != nil {
		return nil, ofContents(r.Root, err, what, 0, 0)
	}
	contents, missing := make([]string, len(entries)), 0
	var lost error
	for i, each := range entries {
		// Git writes "<object> blob <size>", the content and a line break, or "<object> missing".
		head, rest, _ := strings.Cut(output, "\n")
		size, err := strconv.Atoi(head[strings.LastIndex(head, " ")+1:])
		if err != nil || size >= len(rest) {
			missing++
			lost, output = fmt.Errorf("%w: the content of %s is not in the repository: %s", ErrGitFailed, legible.Name(each.path), head), rest
			continue
		}
		contents[i], output = rest[:size], rest[size+1:]
	}
	if missing > 0 {
		return nil, ofContents(r.Root, lost, what, missing, len(entries))
	}
	return contents, nil
}
