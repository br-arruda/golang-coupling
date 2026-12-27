package churn

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// Difference is a file that the working tree does not have as a revision does.
type Difference struct {
	// Path is the one from the root of the repository, with "/".
	Path string
	// Before says that the revision has the file, and After that the working tree has it.
	Before, After bool
	// Special is empty for a file on each side that has it.
	Special Special
	// MayBeSame says that the file goes through a filter of git, so that only the filter, which is not started, would tell
	// whether it is as the revision has it. Its two texts are not the same.
	MayBeSame bool
}

// Special is something in the place of a file, on either side.
type Special string

// What may be in the place of a file.
const (
	// Link is also one that a checkout without links, as on Windows, wrote as a file: git holds it as a link, and would
	// commit it as one whatever a person writes in that file.
	Link      Special = "link"
	Submodule Special = "submodule"
)

// Differences lists by path the files that differ between the revision and the working tree: those of the commits made
// since, what is staged, what is not and the new files, without those that git ignores. A repository inside this one is one
// difference, whatever is in it. A file that only the checkout writes otherwise, as with other ends of lines, does not
// differ.
func (r Revision) Differences() ([]Difference, error) {
	found, err := r.candidates()
	if err != nil {
		return nil, err
	}
	return r.confirmed(found)
}

// candidates are the files that may differ between the revision and the working tree.
func (r Revision) candidates() (candidates, error) {
	// This command may name a file that is the same, when its date changed, because it does not write what it learned.
	list, err := gitOnFiles(r.Root, "", "diff-index", "-z", "--ignore-submodules=dirty", r.Commit, "--")
	if err != nil {
		return nil, ofLists(r.Root, err, r.Commit)
	}
	news, err := git(r.Root, "", "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	found := candidates{}
	records := strings.Split(strings.TrimSuffix(list, "\x00"), "\x00")
	for i := 0; i+1 < len(records); i += 2 {
		found.add(records[i], records[i+1])
	}
	for path := range strings.SplitSeq(strings.TrimSuffix(news, "\x00"), "\x00") {
		if place, isRepository := strings.CutSuffix(path, "/"); isRepository {
			found.at(place).nested = true // git adds a repository inside this one as a submodule
		} else if path != "" {
			found.at(path)
		}
	}
	return found, nil
}

// candidate is a file that may differ.
type candidate struct {
	Difference
	modes []string
	// object is the content that it has at the revision.
	object string
	// isKept says that the index has it, for a file that a person asked git not to write in the working tree.
	isKept bool
	// nested says that it is a new directory with a repository of its own.
	nested bool
}

// candidates are the files that may differ, by path.
type candidates map[string]*candidate

func (c candidates) at(path string) *candidate {
	if c[path] == nil {
		c[path] = &candidate{Difference: Difference{Path: path}}
	}
	return c[path]
}

// add takes a record of git, ":<mode> <mode> <object> <object> <status>", and its path. An entry of a merge that is not
// solved comes twice.
func (c candidates) add(record, path string) {
	of, file := strings.Fields(strings.TrimPrefix(record, ":")), c.at(path)
	file.modes = append(file.modes, of[:2]...)
	if strings.Trim(of[0], "0") != "" {
		file.Before, file.object = true, of[2]
	}
	file.isKept = strings.Trim(of[3], "0") != ""
}

// confirmed leaves out the files whose content is the same.
func (r Revision) confirmed(found candidates) ([]Difference, error) {
	var toHash []*candidate
	for _, each := range found {
		info, err := os.Lstat(r.fileOf(each))
		each.After = each.isKept || err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0)
		if each.Special = specialIn(each.modes, info); each.nested {
			each.After, each.Special = true, Submodule
		}
		if each.Special == "" && each.Before && each.After {
			toHash = append(toHash, each)
		}
	}
	if err := r.leaveOutSame(found, toHash); err != nil {
		return nil, err
	}
	all := make([]Difference, 0, len(found))
	for _, each := range found {
		all = append(all, each.Difference)
	}
	slices.SortFunc(all, func(a, b Difference) int { return cmp.Compare(a.Path, b.Path) })
	return all, nil
}

func specialIn(modes []string, info os.FileInfo) Special {
	for _, mode := range modes {
		switch mode[:2] {
		case "12":
			return Link
		case "16":
			return Submodule
		}
	}
	if info != nil && info.Mode()&os.ModeSymlink != 0 {
		return Link
	}
	return ""
}

func (r Revision) fileOf(each *candidate) string {
	return filepath.Join(r.Root, filepath.FromSlash(each.Path))
}

// leaveOutSame takes away the files whose content in the working tree is the one of the revision, as git would commit it with
// no filter. One that cannot be read stays.
func (r Revision) leaveOutSame(found candidates, files []*candidate) error {
	objects, err := r.objectsOf(files)
	if err != nil {
		return err
	}
	var others []*candidate
	for _, each := range files {
		object, isRead := objects[each.Path]
		switch {
		case !isRead:
		case each.object == object:
			delete(found, each.Path)
		default:
			others = append(others, each)
		}
	}
	return r.markFiltered(found, others)
}

// objectsOf are the contents of the files in the working tree by path, each as git would commit it with no filter. One that cannot be read
// is not there.
func (r Revision) objectsOf(files []*candidate) (map[string]string, error) {
	files = slices.DeleteFunc(slices.Clone(files), func(each *candidate) bool {
		opened, err := regular.Open(r.fileOf(each))
		return err != nil || opened.Close() != nil
	})
	if len(files) == 0 {
		return nil, nil
	}
	var paths strings.Builder
	for _, each := range files {
		paths.WriteString(quotedForGit(each.Path) + "\n")
	}
	list, err := gitOnFiles(r.Root, paths.String(), "hash-object", "--stdin-paths")
	if err != nil {
		return nil, err
	}
	objects := map[string]string{}
	for i, object := range strings.Fields(list) {
		objects[files[i].Path] = object
	}
	return objects, nil
}

// Ancestry is how a revision stands to what is checked out.
type Ancestry struct {
	// IsAncestor says that what is checked out was made on top of it.
	IsAncestor bool
	// Base is the last commit that both have, empty when none is known.
	Base string
	// IsCut says that this is a shallow clone, where a commit that both have may be missing. It is told only with no base.
	IsCut bool
}

// IsShallow says that the repository holds only the last commits of another.
func (r Revision) IsShallow() bool { return isShallow(r.Root) }

// Ancestry looks for the last commit that the revision and what is checked out have.
func (r Revision) Ancestry() (Ancestry, error) {
	base, err := git(r.Root, "", "merge-base", r.Commit, "HEAD")
	base = strings.TrimSpace(base)
	if status, ok := errors.AsType[*exec.ExitError](err); ok && status.ExitCode() == 1 {
		return Ancestry{IsCut: isShallow(r.Root)}, nil
	}
	return Ancestry{IsAncestor: base == r.Commit, Base: base}, err
}
