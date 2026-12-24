package churn

import (
	"os"
	"path/filepath"
	"strings"
)

// writing is how the files of a revision are written in a copy of it.
type writing interface {
	// isLink says whether a symbolic link of the revision, given by its path from the root with "/", is one in the copy, and
	// not a file with the path that it leads to.
	isLink(file string) bool
}

// asCommitted writes what the revision has.
type asCommitted struct{}

func (asCommitted) isLink(string) bool { return true }

// checkout writes what git would in the working tree of a repository.
type checkout struct {
	root string
	// hasNoLinks says that git writes no symbolic link there, as it does on Windows unless it is told that it can.
	hasNoLinks bool
}

func checkoutOf(root string) checkout {
	setting, err := git(root, "", "config", "--type=bool", "--get", "core.symlinks") // which fails where nothing is set
	return checkout{root: root, hasNoLinks: err == nil && strings.TrimSpace(setting) == "false"}
}

// isLink is true also for a link that is there against the setting, which may be newer.
func (c checkout) isLink(file string) bool {
	if !c.hasNoLinks {
		return true
	}
	_, err := os.Readlink(filepath.Join(c.root, filepath.FromSlash(file)))
	return err == nil
}

// NotCheckedOut lists the files at or below a directory that its repository has and that the checkout leaves out because it
// is a sparse one, by their paths from the root of the repository, which it gives too, with "/". It reads no content.
func NotCheckedOut(directory string) (root string, files []string, err error) {
	root, err = rootOf(directory)
	if err != nil {
		return "", nil, err
	}
	index, err := indexOf(root, directory)
	return root, index.skipped, err
}

// index is what a repository has for the next commit.
type index struct {
	// files are the paths of all, and skipped those that the working tree does not have because git was told to leave them out.
	files   map[string]bool
	skipped []string
}

// indexOf reads the index at or below a directory of the repository.
func indexOf(root, directory string) (index, error) {
	list, err := git(directory, "", "ls-files", "-t", "-z", "--full-name")
	if err != nil {
		return index{}, ofLists(root, err, "HEAD") // an index that is sparse too needs the lists of the directories
	}
	found := index{files: map[string]bool{}}
	for record := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		mark, file, _ := strings.Cut(record, " ")
		found.files[file] = true
		if mark == "S" && !isThere(root, file) {
			found.skipped = append(found.skipped, file)
		}
	}
	return found, nil
}

func isThere(root, file string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(file)))
	return err == nil
}
