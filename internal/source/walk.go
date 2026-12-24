package source

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// directory is one of those that the walk went through.
type directory struct {
	path string
	// home is the nearest directory with a go.mod, from this one up to the analyzed one, or empty.
	home string
	// files are the names of its Go files, in their order.
	files []string
}

// walk lists the analyzed directory and those below it that are part of a project, in the order of their names, and the paths
// of those that could not be read, or of their go.mod, which it passes over with all that is below them. When it is the
// analyzed one there is nothing to analyze.
func walk(root string) (directories []directory, closed []string, err error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil, unreadable(root, err)
	}
	w := walker{}
	w.enter(root, "", entries)
	return w.directories, w.closed, nil
}

// walker keeps what a walk finds.
type walker struct {
	directories []directory
	closed      []string
}

// enter adds a directory with these entries, and goes on to those below it.
func (w *walker) enter(path, home string, entries []os.DirEntry) {
	if hasGoMod(path) {
		home = path
	}
	w.directories = append(w.directories, directory{path: path, home: home, files: goFilesOf(path, entries)})
	for _, entry := range entries {
		// A symbolic link to a directory is no directory here.
		if !entry.IsDir() || IsNoPartOfAProject(entry.Name()) {
			continue
		}
		below := filepath.Join(path, entry.Name())
		inside, err := os.ReadDir(below)
		switch {
		case err != nil:
			w.closed = append(w.closed, below)
		case hasClosedGoMod(below):
			w.closed = append(w.closed, filepath.Join(below, goModFile))
		default:
			w.enter(below, home, inside)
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

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// IsNoPartOfAProject tells the name of a directory that the discovery leaves out with all that is in it, as the go command
// does.
func IsNoPartOfAProject(name string) bool {
	return slices.Contains([]string{"vendor", "testdata"}, name) || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}
