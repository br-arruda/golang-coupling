package source

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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
	return slices.Contains(w.used(), module.Dir)
}

// used are the directories of the modules that the workspace has.
func (w workspace) used() []string {
	var directories []string
	for _, words := range directives(w.goWork, "use") {
		if len(words) > 0 {
			directories = append(directories, w.at(words[0]))
		}
	}
	return directories
}

// ModulesOutside are the directories outside the analyzed one, in order, of the modules that the project is built with and that may use it:
// those that a go.work of the project uses, and those that take the place of a module that it requires and that require it back. None of
// the code there is read (ADR-006). A go.work above the analyzed directory is not asked: many are of one person alone, and the answer
// would be another one for whoever has the directory without it.
func (d *Discovery) ModulesOutside() []string {
	var outside []string
	for _, each := range d.namedIn(d.workspaces) {
		isInPart := d.Partial && each.directory == d.Enclosing.Dir // it is told as what it is
		if isIn(d.Root, each.directory) || isInPart || slices.ContainsFunc(d.originalsOf(each.directory), d.leadsInside) {
			continue
		}
		if each.module == "" || each.isRequired && d.isRequiredIn(each.directory) {
			outside = append(outside, each.directory)
		}
	}
	slices.Sort(outside)
	return slices.Compact(outside)
}

// originalsOf are where a directory outside the analyzed one may be on the disk: a copy of the project is somewhere else, and what is
// written from there is where it is from the directory that the copy stands for, unless its whole path is written.
func (d *Discovery) originalsOf(directory string) []string {
	if inside, err := filepath.Rel(d.Root, directory); err == nil && d.StandsFor != "" {
		return []string{filepath.Join(d.StandsFor, inside), directory}
	}
	return []string{directory}
}

// leadsInside says whether the links on the way to a directory lead to one of the project.
func (d *Discovery) leadsInside(directory string) bool {
	root, err := filepath.EvalSymlinks(cmp.Or(d.StandsFor, d.Root))
	if err != nil {
		return false
	}
	place, err := filepath.EvalSymlinks(directory)
	return err == nil && isIn(root, place)
}

// isRequiredIn says whether the module of a directory outside the analyzed one requires a module of the project.
func (d *Discovery) isRequiredIn(directory string) bool {
	for _, each := range d.originalsOf(directory) {
		if module, err := readModule(each); err == nil {
			required := requirementsOf(module.goMod)
			return slices.ContainsFunc(d.Modules, func(own Module) bool { return required[own.Declared()].Path != "" })
		}
	}
	return false
}

// at is the absolute path of a directory as the go.work writes it, from its own or whole.
func (w workspace) at(path string) string {
	return placeFrom(w.directory, path)
}

// isDirectoryPath says whether what a replace gives is a directory: any other is the path of a module. The forms are those of
// Go, by IsDirectoryPath of golang.org/x/mod/modfile: "." and "..", alone or in front, a path from the root, and one with the
// letter of a drive, with "/" and with "\". Go takes all of them on every system, since a go.mod goes from one to another.
func isDirectoryPath(path string) bool {
	path = withSlashes(path)
	return path == "." || path == ".." || strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") || isWholePath(path)
}

// withSlashes writes a path of Windows as it is written elsewhere, so that it is read the same on every system.
func withSlashes(path string) string { return strings.ReplaceAll(path, `\`, "/") }

var drive = regexp.MustCompile(`^[A-Za-z]:`)

// isWholePath says whether a path, with "/", does not start at the directory of the file that writes it.
func isWholePath(path string) bool { return strings.HasPrefix(path, "/") || drive.MatchString(path) }

// placeFrom is the path of a directory as a go.mod or a go.work in this one writes it, absolute unless it is for another system.
func placeFrom(directory, path string) string {
	path = withSlashes(path)
	if isWholePath(path) {
		return filepath.Clean(filepath.FromSlash(path))
	}
	return filepath.Join(directory, filepath.FromSlash(path))
}
