package discovery

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// directory is one of those that the walk went through.
type directory struct {
	path string
	// home is the nearest directory with a go.mod, from this one up to the analyzed one, or empty.
	home string
	// files are the names of its Go files, in their order.
	files []string
	// isOfAnother says that it is in a repository of its own, below the one of the analyzed directory.
	isOfAnother bool
	// repository is the nearest one below the analyzed directory that holds this one, by its directory, empty for none.
	repository string
}

// walk lists the analyzed directory and those below it that are part of a project, in the order of their names, and the paths
// of those that could not be read, or of their go.mod, which it passes over with all that is below them. When it is the
// analyzed one there is nothing to analyze. Those that it passes over for their go.mod are also given as directories.
func walk(root string) (directories []directory, closed []string, behindClosed []directory, err error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil, nil, &DirectoryError{root, fmt.Errorf("cannot be read: %w", regular.CauseOf(err))}
	}
	w := walker{isInRepository: IsInRepository(root)}
	w.enter(directory{path: root}, entries)
	return w.directories, w.closed, w.behindClosed, nil
}

// walker keeps what a walk finds.
type walker struct {
	directories  []directory
	closed       []string
	behindClosed []directory
	// isInRepository says that the analyzed directory is in one, from which another is told apart.
	isInRepository bool
}

// enter adds a directory with these entries, and goes on to those below it. It is given what it has of the one above it.
func (w *walker) enter(at directory, entries []os.DirEntry) {
	if hasGoMod(at.path) {
		at.home = at.path
	}
	at.files = goFilesOf(at.path, entries)
	w.directories = append(w.directories, at)
	for _, entry := range entries {
		// A symbolic link to a directory is no directory here.
		if !entry.IsDir() || IsNoPartOfAProject(entry.Name()) {
			continue
		}
		below := filepath.Join(at.path, entry.Name())
		inside, err := os.ReadDir(below)
		next := directory{path: below, home: at.home, isOfAnother: at.isOfAnother, repository: at.repository}
		if isRepository(inside) {
			next.isOfAnother, next.repository = at.isOfAnother || w.isInRepository, below
		}
		switch {
		case err != nil:
			w.closed = append(w.closed, below)
		case hasClosedGoMod(below):
			w.closed, w.behindClosed = append(w.closed, filepath.Join(below, goModFile)), append(w.behindClosed, next)
		default:
			w.enter(next, inside)
		}
	}
}

// goFilesOf are the names of the entries that are Go files, or symbolic links to one.
func goFilesOf(path string, entries []os.DirEntry) []string {
	var files []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".go") && !isDirectory(filepath.Join(path, entry.Name())) {
			files = append(files, entry.Name())
		}
	}
	return files
}

// repositoryMark is the name that the root of each repository has: a directory in a clone, and a file in a submodule and in
// another working tree of a clone. It says so with no program, and where git is not there.
const repositoryMark = ".git"

func isRepository(entries []os.DirEntry) bool {
	return slices.ContainsFunc(entries, func(each os.DirEntry) bool { return each.Name() == repositoryMark })
}

// IsInRepository says whether a directory, given as an absolute path, is in one, by the marks from it upward.
func IsInRepository(directory string) bool {
	for {
		if _, err := os.Lstat(filepath.Join(directory, repositoryMark)); err == nil {
			return true
		}
		above := filepath.Dir(directory)
		if above == directory {
			return false
		}
		directory = above
	}
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// IsNoPartOfAProject tells the name of a directory that the discovery leaves out with all that is in it, as the go command
// does.
func IsNoPartOfAProject(name string) bool {
	return slices.Contains([]string{"vendor", "testdata"}, name) || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// IsPassedOver says that the walk of a directory does not go through one below it, for the name of a part of its path from there,
// given with "/".
func IsPassedOver(inside string) bool {
	return slices.ContainsFunc(strings.Split(inside, "/"), func(name string) bool { return name != "." && IsNoPartOfAProject(name) })
}
