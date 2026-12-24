package source

import (
	"os"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const goWorkFile = "go.work"

// workspace is a go.work at or below the analyzed directory. One above it is not looked for.
type workspace struct {
	// directory is the absolute path of the one that it is in.
	directory string
	// goWork is its text.
	goWork string
}

// workspacesOf are the workspaces of these directories. A go.work that cannot be read is passed over: it tells only what
// is replaced.
func workspacesOf(directories []directory) []workspace {
	var found []workspace
	for _, each := range directories {
		if content, err := os.ReadFile(filepath.Join(each.path, goWorkFile)); err == nil {
			found = append(found, workspace{directory: each.path, goWork: string(content)})
		}
	}
	return found
}

// markReplaced marks what the workspace replaces for this module, when it uses it.
func (w workspace) markReplaced(module Module, required map[string]coupling.Requirement) {
	for _, words := range directives(w.goWork, "use") {
		if len(words) > 0 && w.at(words[0]) == module.Dir {
			markReplaced(required, w.goWork)
		}
	}
}

// at is the absolute path of a directory as the go.work writes it, from its own or whole.
func (w workspace) at(path string) string {
	return placeFrom(w.directory, path)
}

// placeFrom is the absolute path of a directory as a go.mod or a go.work in this one writes it.
func placeFrom(directory, path string) string {
	path = filepath.FromSlash(path)
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(directory, path)
}
