package churn

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// writing is how the files of a revision are written in a copy of it.
type writing interface {
	// isLink says whether a symbolic link of the revision, given by its path from the root with "/", is one in the copy, and
	// not a file with the path that it leads to.
	isLink(file string) bool
	// leavesOut gives those of these files of the revision that the copy does not have.
	leavesOut(files []string) map[string]bool
}

// asCommitted writes what the revision has.
type asCommitted struct{}

func (asCommitted) isLink(string) bool { return true }

func (asCommitted) leavesOut([]string) map[string]bool { return nil }

// checkout writes what git would in the working tree of a repository.
type checkout struct {
	root string
	// hasNoLinks says that git writes no symbolic link there, as it does on Windows unless it is told that it can.
	hasNoLinks bool
	index      index
}

func checkoutOf(root string) (checkout, error) {
	setting, err := git(root, "", "config", "--type=bool", "--get", "core.symlinks") // which fails where nothing is set
	hasNoLinks := err == nil && strings.TrimSpace(setting) == "false"
	index, err := indexOf(root, root)
	return checkout{root, hasNoLinks, index}, err
}

// isLink is true also for a link that is there against the setting, which may be newer.
func (c checkout) isLink(file string) bool {
	if !c.hasNoLinks {
		return true
	}
	_, err := os.Readlink(filepath.Join(c.root, filepath.FromSlash(file)))
	return err == nil
}

// leavesOut asks git, where the checkout is sparse, about the files that the index does not have. A git before 2.41 has no
// answer, and then they are taken as changed since.
func (c checkout) leavesOut(files []string) map[string]bool {
	if len(c.index.skipped) == 0 {
		return nil
	}
	leftOut := map[string]bool{}
	for _, file := range c.index.skipped {
		leftOut[file] = true
	}
	var others []string
	for _, file := range files {
		if !c.index.files[file] && !isThere(c.root, file) {
			others = append(others, file)
		}
	}
	if len(others) == 0 {
		return leftOut
	}
	kept, err := git(c.root, strings.Join(others, "\x00")+"\x00", "sparse-checkout", "check-rules", "-z")
	if err != nil {
		return leftOut
	}
	for _, file := range others {
		leftOut[file] = true
	}
	for file := range strings.SplitSeq(kept, "\x00") {
		delete(leftOut, file)
	}
	return leftOut
}

// Absent is what a repository has and its checkout does not, by the paths from the root of the repository, with "/".
type Absent struct {
	// Files are those that a sparse checkout leaves out.
	Files []string
	// Submodules are those with nothing in their directory, also the ones of a submodule that has something there.
	Submodules []string
}

// NotCheckedOut lists what the checkout does not have at or below a directory, and gives the root of its repository. It
// reads no content, and asks for none.
func NotCheckedOut(directory string) (root string, absent Absent, err error) {
	root, err = rootOf(directory)
	if err != nil {
		return "", Absent{}, err
	}
	index, err := indexOf(root, directory)
	return root, Absent{index.skipped, submodulesNotIn(root, index.submodules)}, err
}

// submodulesNotIn are those of these submodules of a repository that are not checked out, and those of the others.
func submodulesNotIn(root string, places []string) []string {
	var absent []string
	for _, place := range places {
		directory := filepath.Join(root, filepath.FromSlash(place))
		switch {
		case hasNothingToRead(directory):
			absent = append(absent, place)
		case isRepository(directory):
			// What cannot be listed there is not known to be missing.
			index, _ := indexOf(directory, directory)
			for _, each := range submodulesNotIn(directory, index.submodules) {
				absent = append(absent, place+"/"+each)
			}
		}
	}
	return absent
}

// hasNothingToRead is true also for a directory that is not there, and for one with only the mark of its repository.
func hasNothingToRead(directory string) bool {
	entries, err := os.ReadDir(directory)
	return errors.Is(err, os.ErrNotExist) ||
		err == nil && !slices.ContainsFunc(entries, func(each os.DirEntry) bool { return each.Name() != ".git" })
}

// isRepository says whether a directory is the root of one: for any other, git answers about the one above it.
func isRepository(directory string) bool {
	inside, err := git(directory, "", "rev-parse", "--show-prefix")
	return err == nil && strings.TrimSpace(inside) == ""
}

// index is what a repository has for the next commit.
type index struct {
	// files are the paths of all, and skipped those that the working tree does not have because git was told to leave them out.
	files   map[string]bool
	skipped []string
	// submodules are the paths of the submodules, which are among the files and never among the skipped ones.
	submodules []string
}

// indexOf reads the index at or below a directory of the repository.
func indexOf(root, directory string) (index, error) {
	list, err := git(directory, "", "ls-files", "-t", "--stage", "-z", "--full-name")
	if err != nil {
		return index{}, ofLists(root, err, "HEAD") // an index that is sparse too needs the lists of the directories
	}
	found := index{files: map[string]bool{}}
	for record := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		// It is "<mark> <mode> <object> <stage>", a tab and the path.
		description, file, _ := strings.Cut(record, "\t")
		mark, mode, _ := strings.Cut(description, " ")
		isAgain := found.files[file] // at another stage of a merge
		found.files[file] = true
		switch {
		case isAgain:
		case strings.HasPrefix(mode, "16"):
			found.submodules = append(found.submodules, file)
		case mark == "S" && !isThere(root, file):
			found.skipped = append(found.skipped, file)
		}
	}
	return found, nil
}

func isThere(root, file string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(file)))
	return err == nil
}
