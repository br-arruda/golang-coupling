package churn

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// Unasked is why git could not be asked of a repository, empty when it was asked.
type Unasked string

// The reasons why git was not asked.
const (
	NotInstalled Unasked = "not installed"
	IndexUnread  Unasked = "index unread"
	ListsMissing Unasked = "lists missing" // of the directories, in a partial clone
)

// Refusal is why git tells nothing of a repository that is there.
type Refusal struct {
	// IsOfAnotherOwner says that git takes it as one of another person, which is what its setting safe.directory is for.
	IsOfAnotherOwner bool
	// Unasked is why git was not asked, when it refused nothing.
	Unasked Unasked
	// Words are those of git in one line, or of the cause.
	Words string
	// Remedy is what a person can do where an index is the cause, empty elsewhere.
	Remedy string
	// IsSparse says that its files tell that the checkout is sparse.
	IsSparse bool
}

// RefusalAt is RefusalOf for the repository that holds a directory, the nearest one from it upward.
func RefusalAt(directory string, err error) (Refusal, bool) {
	if real, err := filepath.EvalSymlinks(directory); err == nil { // git goes up from there
		directory = real
	}
	for {
		if refusal, isRefused := RefusalOf(directory, err); isRefused {
			return refusal, true
		}
		above := filepath.Dir(directory)
		if above == directory {
			return Refusal{}, false
		}
		directory = above
	}
}

// RefusalOf tells the one of the repository with this root, when this error of NotCheckedOut is one, or ErrNoRepository where git answers
// for a repository above it, or when git passed over its directory for one that it cannot open. A directory with the mark of a repository and nothing of one is none, but for one whose files
// say that its checkout is sparse: it is one that lost a part, as its objects, and git tells nothing of what is not there.
func RefusalOf(root string, err error) (Refusal, bool) {
	mark := filepath.Join(root, ".git")
	info, markErr := os.Stat(mark)
	if markErr != nil {
		return Refusal{}, false
	}
	if info.IsDir() {
		_, err := os.Stat(filepath.Join(mark, "HEAD"))
		if errors.Is(err, fs.ErrPermission) {
			return Refusal{Words: "its .git cannot be opened"}, true
		}
		if err != nil {
			return brokenIfSparse(root)
		}
	}
	refusal := Refusal{IsSparse: isMarkedAsSparse(root)}
	index, isUnread := errors.AsType[UnreadIndex](err)
	partial, isPartial := errors.AsType[Partial](err)
	exit, isOfGit := errors.AsType[*exec.ExitError](err)
	switch {
	case errors.Is(err, ErrNoGit):
		refusal.Unasked, refusal.Words = NotInstalled, ErrNoGit.Error()
	case isUnread:
		refusal.Unasked, refusal.Words, refusal.Remedy = IndexUnread, index.Reason(), index.Remedy()
	case isPartial:
		refusal.Unasked, refusal.Words = ListsMissing, partial.Reason()
	case isOfGit:
		said := string(exit.Stderr)
		// The words change with the version and the language of git, and the setting that it names in them does not: it is all that
		// is read of them.
		refusal.IsOfAnotherOwner, refusal.Words = strings.Contains(said, "safe.directory"), cmp.Or(whyIn(said), exit.Error())
	case errors.Is(err, ErrGitFailed): // it did not even start
		refusal.Words = strings.TrimPrefix(err.Error(), ErrGitFailed.Error()+": ")
	case errors.Is(err, ErrNoRepository):
		return brokenIfSparse(root)
	default:
		return Refusal{}, false
	}
	return refusal, true
}

// brokenIfSparse is the refusal of what git takes for no repository.
func brokenIfSparse(root string) (Refusal, bool) {
	if !isMarkedAsSparse(root) {
		return Refusal{}, false
	}
	return Refusal{Words: "its .git lacks a part, as `HEAD` or `objects`, so git takes it for no repository", IsSparse: true}, true
}

// whyIn is the line that says why git ended, without its mark. What is before it warns, and what is after it advises.
func whyIn(said string) string {
	const mark = "fatal: "
	lines := strings.Split(strings.TrimSpace(said), "\n")
	at := max(0, slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, mark) }))
	return strings.TrimPrefix(strings.TrimSpace(lines[at]), mark)
}

// isMarkedAsSparse tells a sparse checkout by the files of git alone, for a repository of which git tells nothing: its setting is
// on, and the list of what to have is there and does not plainly take everything. The list alone is no sign, as it stays after
// the checkout is made whole again; and with the setting alone, as another working tree of the same clone may have, git leaves
// nothing out. What is there and cannot be read is taken as on. A setting of the person or of the system, which git writes in
// neither, is not seen.
func isMarkedAsSparse(root string) bool {
	own, shared, err := gitDirectoriesOf(root)
	if err != nil {
		return false
	}
	list, err := os.ReadFile(filepath.Join(own, "info", "sparse-checkout"))
	if err != nil && !errors.Is(err, fs.ErrPermission) || err == nil && takesEverything(string(list)) {
		return false
	}
	files := []string{filepath.Join(shared, "config")}
	if isOfEach, _ := isOn("extensions.worktreeconfig", files); isOfEach {
		files = append(files, filepath.Join(own, "config.worktree"))
	}
	isSparse, err := isOn("core.sparsecheckout", files)
	return isSparse || err != nil
}

// takesEverything says whether a list has a pattern for all that there is and none that leaves anything out. Any other list may
// take everything too, which only the index tells.
func takesEverything(list string) bool {
	hasAll := false
	for line := range strings.Lines(list) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "!") {
			return false
		}
		hasAll = hasAll || line == "/*" || line == "*"
	}
	return hasAll
}

// gitDirectoriesOf are the one of a working tree, where its list is, and the one that all those of a clone share. They are the
// same but in a linked working tree. The mark of this one, and that of a submodule, is a file that names the directory.
func gitDirectoriesOf(root string) (own, shared string, err error) {
	own = filepath.Join(root, ".git")
	info, err := os.Stat(own)
	if err != nil {
		return "", "", err
	}
	if !info.IsDir() {
		if own, err = pathIn(own, root); err != nil {
			return "", "", err
		}
	}
	shared, err = pathIn(filepath.Join(own, "commondir"), own)
	if errors.Is(err, fs.ErrNotExist) {
		return own, own, nil
	}
	return own, shared, err
}

// pathIn reads the path that a file of git has, which starts at this directory when it is a relative one.
func pathIn(file, from string) (string, error) {
	content, err := regular.Read(file)
	if err != nil {
		return "", err
	}
	path := filepath.FromSlash(strings.TrimRight(strings.TrimPrefix(string(content), "gitdir: "), "\r\n"))
	if !filepath.IsAbs(path) {
		path = filepath.Join(from, path)
	}
	return path, nil
}

// isOn reads a setting that is on or off, whose name is given in small letters, from files of the configuration of git: the
// last one that has it decides. It does not go into the files that these include.
func isOn(setting string, files []string) (bool, error) {
	isOn := false
	for _, file := range files {
		content, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		in := ""
		for line := range strings.Lines(string(content)) {
			line, _, _ = strings.Cut(line, "#")
			line, _, _ = strings.Cut(line, ";")
			line = strings.ToLower(strings.TrimSpace(line))
			if strings.HasPrefix(line, "[") { // a setting may follow in the same line
				in, line, _ = strings.Cut(line[1:], "]")
			}
			key, value, hasValue := strings.Cut(line, "=")
			if strings.TrimSpace(in)+"."+strings.TrimSpace(key) == setting {
				isOn = !hasValue || slices.Contains([]string{"true", "yes", "on", "1"}, strings.Trim(value, " \t\""))
			}
		}
	}
	return isOn, nil
}
