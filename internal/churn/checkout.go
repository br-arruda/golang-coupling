package churn

import (
	"errors"
	"fmt"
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
	leavesOut(files []string) (map[string]bool, error)
}

// asCommitted writes what the revision has.
type asCommitted struct{}

func (asCommitted) isLink(string) bool { return true }

func (asCommitted) leavesOut([]string) (map[string]bool, error) { return nil, nil }

// checkout writes what git would in the working tree of a repository.
type checkout struct {
	root string
	// hasNoLinks says that git writes no symbolic link there, as it does on Windows unless it is told that it can.
	hasNoLinks bool
	// hasRules says that rules tell which files git has there. A person may also leave out files one by one.
	hasRules bool
	index    index
}

func checkoutOf(root string) (checkout, error) {
	index, err := indexOf(root, root)
	// Both settings are asked at once. That none is there is also an error of git, and the last value of one counts.
	settings, _ := git(root, "", "config", "--type=bool", "--get-regexp", `^core\.(symlinks|sparsecheckout)$`)
	is := map[string]string{}
	for setting := range strings.Lines(settings) {
		name, value, _ := strings.Cut(strings.TrimSpace(setting), " ")
		is[name] = value
	}
	return checkout{root: root, hasNoLinks: is["core.symlinks"] == "false", hasRules: is["core.sparsecheckout"] == "true", index: index}, err
}

// isLink is true also for a link that is there against the setting, which may be newer.
func (c checkout) isLink(file string) bool {
	if !c.hasNoLinks {
		return true
	}
	_, err := os.Readlink(filepath.Join(c.root, filepath.FromSlash(file)))
	return err == nil
}

// leavesOut has the answer in the index for a file that is there, and asks git about the others where the checkout has rules.
func (c checkout) leavesOut(files []string) (map[string]bool, error) {
	leftOut := map[string]bool{}
	for _, file := range c.index.skipped {
		leftOut[file] = true
	}
	if len(leftOut) == 0 || !c.hasRules {
		return leftOut, nil
	}
	var others []string
	for _, file := range files {
		if !c.index.files[file] && !isThere(c.root, file) {
			others = append(others, file)
		}
	}
	if len(others) == 0 {
		return leftOut, nil
	}
	kept, err := git(c.root, strings.Join(others, "\x00")+"\x00", "sparse-checkout", "check-rules", "-z")
	if err != nil { // a git before 2.41 does not know the command
		kept, err = c.keptInAnotherIndex(others)
	}
	if err != nil {
		return nil, fmt.Errorf("which files of the revision this checkout, which is sparse, would leave out is not known: %w", err)
	}
	for _, file := range others {
		leftOut[file] = true
	}
	for file := range strings.SplitSeq(kept, "\x00") {
		delete(leftOut, file)
	}
	return leftOut, nil
}

// keptInAnotherIndex gives those of these files that the rules of the checkout keep, each with a zero byte after it. Git puts
// the rules on an index with only these files, which is aside with an empty working tree. The index of the repository, its
// working tree and its objects are neither read nor written.
func (c checkout) keptInAnotherIndex(files []string) (kept string, err error) {
	aside, remove, err := Temporary("rules")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, remove()) }()
	run := func(input string, arguments ...string) (string, error) {
		program := gitCommand(c.root, input, append([]string{
			"--work-tree=" + aside,
			"-c", "core.hooksPath=" + aside, // where there is none
			// Git puts no part of the index in the repository, nor lists of the directories: rules for whole directories say the same
			// when they are read as patterns.
			"-c", "core.splitIndex=false", "-c", "core.sparseCheckoutCone=false",
		}, arguments...)...)
		program.command.Env = append(program.command.Env, "GIT_INDEX_FILE="+filepath.Join(aside, "index"))
		output, err := program.output()
		if err != nil {
			return "", failure(err)
		}
		return string(output), nil
	}
	var entries strings.Builder
	for _, file := range files {
		entries.WriteString("100644 " + c.index.object + "\t" + file + "\x00") // the content has no part in the rules
	}
	if _, err := run(entries.String(), "update-index", "-z", "--index-info"); err != nil {
		return "", err
	}
	if _, err := run("", "sparse-checkout", "reapply"); err != nil {
		return "", err
	}
	marked, err := run("", "ls-files", "-t", "-z")
	if err != nil {
		return "", err
	}
	for record := range strings.SplitSeq(marked, "\x00") {
		if mark, file, _ := strings.Cut(record, " "); mark == "H" {
			kept += file + "\x00"
		}
	}
	return kept, nil
}

// Absent is what a repository has and its checkout does not, by the paths from the root of the repository, with "/".
type Absent struct {
	// Files are those that a sparse checkout leaves out.
	Files []string
	// Submodules are those that are not checked out, also the ones of a submodule that is.
	Submodules []string
}

// NotCheckedOut lists what the checkout does not have at or below a directory, and gives the root of its repository. It
// reads no content, and asks for none. It asks also a git that is not supported, whose answer to this is the same: without it,
// the code that is left out would look like code that nobody has.
func NotCheckedOut(directory string) (root string, absent Absent, err error) {
	return placeOf(directory, directory).NotCheckedOut()
}

// NotCheckedOut is the function of this name for a place that was found.
func (p *Place) NotCheckedOut() (root string, absent Absent, err error) {
	if p.why != nil {
		return "", Absent{}, p.why
	}
	index, err := indexOf(p.root, p.Directory)
	return p.root, Absent{index.skipped, submodulesNotIn(p.root, index.submodules)}, err
}

// LeftOut is the first of these files, by their paths from the root, that a sparse checkout leaves out, and empty when none is. It starts git
// only for a checkout that is marked as sparse.
func (p *Place) LeftOut(files ...string) (string, error) {
	if p.why != nil || !isMarkedAsSparse(p.root) {
		return "", p.why
	}
	list, err := git(p.root, "", append([]string{"ls-files", "-t", "-z", "--"}, files...)...)
	if err != nil {
		return "", err
	}
	at := slices.IndexFunc(files, func(file string) bool {
		return strings.Contains("\x00"+list, "\x00S "+file+"\x00") && !isThere(p.root, file)
	})
	if at < 0 {
		return "", nil
	}
	return files[at], nil
}

// submodulesNotIn are those of these submodules of a repository that are not checked out, and those of the others.
func submodulesNotIn(root string, places []string) []string {
	var absent []string
	for _, place := range places {
		directory := filepath.Join(root, filepath.FromSlash(place))
		index, isCheckedOut := checkedOut(directory)
		if !isCheckedOut {
			absent = append(absent, place)
		}
		for _, each := range submodulesNotIn(directory, index.submodules) {
			absent = append(absent, place+"/"+each)
		}
	}
	return absent
}

// checkedOut says whether a submodule has its files in its directory, and gives its index when it has. The directory has to be
// the root of a repository, with a file of the index: what else is there, as an editor leaves, is not what the commit names, and
// a submodule inside it is told by itself.
func checkedOut(directory string) (index, bool) {
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() { // a link to one is not read either
		return index{}, errors.Is(err, os.ErrPermission)
	}
	inside, err := git(directory, "", "rev-parse", "--show-prefix")
	if err == nil && strings.TrimSpace(inside) != "" {
		return index{}, false // it is a directory of the repository above
	}
	var found index
	if err == nil {
		found, err = indexOf(directory, directory)
	}
	if err != nil { // git tells nothing of a repository of another person, nor of a directory that cannot be read, which is told as such
		entries, err := os.ReadDir(directory)
		return index{}, err != nil || len(entries) > 1 // more than the mark of the repository
	}
	for file := range found.files {
		if isThere(directory, file) && !slices.Contains(found.submodules, file) {
			return found, true
		}
	}
	return index{}, false
}

// index is what a repository has for the next commit.
type index struct {
	// files are the paths of all, and skipped those that the working tree does not have because git was told to leave them out.
	files   map[string]bool
	skipped []string
	// submodules are the paths of the submodules, which are among the files and never among the skipped ones.
	submodules []string
	// object is the name of the content of one of the files, whichever it is.
	object string
}

// indexOf reads the index at or below a directory of the repository.
func indexOf(root, directory string) (index, error) {
	if lacksIndex(root) {
		return index{}, errNoIndex
	}
	list, err := git(directory, "", "ls-files", "-t", "--stage", "-z", "--full-name")
	if err != nil {
		return index{}, ofLists(root, err, "HEAD") // an index that is sparse too needs the lists of the directories
	}
	found := index{files: map[string]bool{}}
	for record := range strings.SplitSeq(list, "\x00") {
		// It is "<mark> <mode> <object> <stage>", a tab and the path.
		description, file, isEntry := strings.Cut(record, "\t")
		if !isEntry { // what is after the last one, which is all when the index has nothing
			continue
		}
		mark, mode, _ := strings.Cut(description, " ")
		if parts := strings.Fields(mode); len(parts) > 1 {
			found.object = parts[1]
		}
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

// lacksIndex says whether the checkout of a repository is sparse and has no index.
func lacksIndex(root string) bool {
	own, _, err := gitDirectoriesOf(root)
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(own, "index"))
	return errors.Is(err, os.ErrNotExist) && isMarkedAsSparse(root)
}

func isThere(root, file string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(file)))
	return err == nil
}
