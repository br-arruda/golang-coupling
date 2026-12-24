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
