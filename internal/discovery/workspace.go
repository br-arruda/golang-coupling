package discovery

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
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

// workspacesOf are the workspaces of these directories. A go.work that cannot be read, or that does not parse, is passed over: it tells
// only what is replaced.
func workspacesOf(directories []directory) []workspace {
	var found []workspace
	for _, each := range directories {
		if text, why, isThere := goWorkIn(each.path); isThere && why == "" {
			found = append(found, workspace{directory: each.path, goWork: text, isOfAnother: each.isOfAnother})
		}
	}
	return found
}

// goWorkIn is the text of the go.work of a directory, and why Go refuses it, empty when it does not. One that cannot be read is there: Go
// takes it, and ends or waits.
func goWorkIn(directory string) (text, why string, isThere bool) {
	file := filepath.Join(directory, goWorkFile)
	if !isFile(file) {
		return "", "", false
	}
	content, err := regular.Read(file)
	if err != nil {
		return "", unreadable(file, err).Error(), true
	}
	return string(content), whyNotGoWork(string(content)), true
}

// workspaceAbove is the nearest go.work above a directory in its repository, which joins the modules there for the go command.
func workspaceAbove(directory string) []workspace {
	for IsInRepository(directory) {
		if _, err := os.Lstat(filepath.Join(directory, repositoryMark)); err == nil {
			return nil // what is above the root is of another
		}
		directory = filepath.Dir(directory)
		if text, why, isThere := goWorkIn(directory); isThere {
			if why != "" {
				return nil // nothing that it says is known
			}
			return []workspace{{directory: directory, goWork: text}}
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

// NamedOutside are the directories outside the analyzed one, in order, that a "use" or a "replace" names, in a go.work or a go.mod of the
// analyzed directory: the code there may use the project, whatever else is known of it, and is not read. What is there, if anything, is not
// asked, as a checkout of the analyzed directory alone does not have it, and would have another answer. One above the analyzed directory
// says nothing here: many are of one person alone. Each has its path from the analyzed directory, or the whole one where a file writes that,
// so that a copy of the project has the names of the project.
func (d *Discovery) NamedOutside() []string {
	var outside []string
	add := func(directory, path string) {
		if name, isOutside := d.nameOutside(directory, path); isOutside {
			outside = append(outside, name)
		}
	}
	replaced := func(file, directory string) {
		for _, words := range directives(file, "replace") {
			if to := slices.Index(words, "=>") + 1; to > 0 && to < len(words) && isDirectoryPath(words[to]) {
				add(directory, words[to])
			}
		}
	}
	for _, each := range d.workspaces {
		for _, words := range directives(each.goWork, "use") {
			if len(words) > 0 {
				add(each.directory, words[0])
			}
		}
		replaced(each.goWork, each.directory)
	}
	for _, each := range d.modules {
		if isIn(d.Root, each.Dir) {
			replaced(each.goMod, each.Dir)
		}
	}
	slices.Sort(outside)
	return slices.Compact(outside)
}

// nameOutside is the name of a directory that a file in this one writes so, false when it is not outside the analyzed one: also when the
// links on the way to it lead inside. The part of the module above that was not read is told as what it is.
func (d *Discovery) nameOutside(from, path string) (name string, isOutside bool) {
	root, directory := cmp.Or(d.StandsFor, d.Root), placeFrom(from, path)
	if isWholePath(withSlashes(path)) {
		return path, !isIn(root, directory) && !leadsTo(root, directory)
	}
	inside, err := filepath.Rel(d.Root, from)
	if err != nil {
		return path, true
	}
	name = filepath.Join(inside, filepath.FromSlash(withSlashes(path)))
	isInPart := d.Partial && directory == d.Enclosing.Dir
	return filepath.ToSlash(name), !filepath.IsLocal(name) && !isInPart && !leadsTo(root, filepath.Join(root, name)) && !leadsTo(root, directory)
}

// leadsTo says whether the links on the way to a directory lead to this root or below it.
func leadsTo(root, directory string) bool {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	place, err := filepath.EvalSymlinks(directory)
	return err == nil && isIn(root, place)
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
