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

// walk lists this directory and those below it that are part of a project, in the order of their names.
func walk(path, home string) ([]directory, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	if hasGoMod(path) {
		home = path
	}
	directories := []directory{{path: path, home: home, files: goFilesOf(path, entries)}}
	for _, entry := range entries {
		// A symbolic link to a directory is no directory here.
		if !entry.IsDir() || isNoPartOfAProject(entry.Name()) {
			continue
		}
		below, err := walk(filepath.Join(path, entry.Name()), home)
		if err != nil {
			return nil, err
		}
		directories = append(directories, below...)
	}
	return directories, nil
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

// isNoPartOfAProject tells the directories that the go command leaves out too.
func isNoPartOfAProject(name string) bool {
	return slices.Contains([]string{"vendor", "testdata"}, name) || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}
