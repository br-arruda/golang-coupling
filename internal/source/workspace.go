package source

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const goWorkFile = "go.work"

// workspace is a go.work at or below the analyzed directory. One above it says only which code of other
// repositories is used.
type workspace struct {
	// directory is the absolute path of the one that it is in.
	directory string
	// goWork is its text.
	goWork string
	// isOfAnother says that it is in a repository of its own, whose build alone it is for.
	isOfAnother bool
}

// workspacesOf are the workspaces of these directories. A go.work that cannot be read is passed over: it tells only what
// is replaced.
func workspacesOf(directories []directory) []workspace {
	var found []workspace
	for _, each := range directories {
		if content, err := os.ReadFile(filepath.Join(each.path, goWorkFile)); err == nil {
			found = append(found, workspace{directory: each.path, goWork: string(content), isOfAnother: each.isOfAnother})
		}
	}
	return found
}

// workspaceAbove is the nearest go.work above a directory in its repository, which joins the modules there for the go command.
func workspaceAbove(directory string) []workspace {
	for IsInRepository(directory) {
		if _, err := os.Lstat(filepath.Join(directory, repositoryMark)); err == nil {
			return nil // what is above the root is of another
		}
		directory = filepath.Dir(directory)
		if content, err := os.ReadFile(filepath.Join(directory, goWorkFile)); err == nil {
			return []workspace{{directory: directory, goWork: string(content)}}
		}
	}
	return nil
}

// isOutOfWorkspace says whether the go.work that the go command finds from the home of a module, or from the analyzed directory
// when the module starts above it, does not use the module. One above the repository is not looked at.
func (d *Discovery) isOutOfWorkspace(module Module, home string) bool {
	from := home
	if from == "" {
		from = d.Root
	}
	var nearest workspace
	for _, each := range d.workspaces {
		if isIn(each.directory, from) && len(each.directory) > len(nearest.directory) {
			nearest = each
		}
	}
	if nearest.directory == "" {
		above := workspaceAbove(d.Root)
		if len(above) == 0 {
			return false
		}
		nearest = above[0]
	}
	return !nearest.uses(module)
}

// uses says whether the workspace has the module.
func (w workspace) uses(module Module) bool {
	return slices.ContainsFunc(directives(w.goWork, "use"), func(words []string) bool { return len(words) > 0 && w.at(words[0]) == module.Dir })
}

// markReplaced marks what the workspace replaces for this module, when it uses it.
func (w workspace) markReplaced(module Module, required map[string]coupling.Requirement) {
	if w.uses(module) {
		markReplaced(required, w.goWork)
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
