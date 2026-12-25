package churn

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Refusal is why git tells nothing of a repository that is there.
type Refusal struct {
	// IsOfAnotherOwner says that git takes it as one of another person, which is what its setting safe.directory is for.
	IsOfAnotherOwner bool
	// Words are those of git, in one line.
	Words string
	// IsSparse says that its files tell that the checkout is sparse.
	IsSparse bool
}

// RefusalOf tells the one of the repository with this root, when this error of NotCheckedOut is one, or when git passed over its
// directory for one that it cannot open. A directory with the mark of a repository and nothing of one is none.
func RefusalOf(root string, err error) (Refusal, bool) {
	mark := filepath.Join(root, ".git")
	if info, err := os.Stat(mark); err == nil && info.IsDir() {
		_, err := os.Stat(filepath.Join(mark, "HEAD"))
		if errors.Is(err, fs.ErrPermission) {
			return Refusal{Words: "its .git cannot be opened"}, true
		}
		if err != nil {
			return Refusal{}, false
		}
	}
	exit, isOfGit := errors.AsType[*exec.ExitError](err)
	if !isOfGit {
		return Refusal{}, false
	}
	said := string(exit.Stderr)
	// The words change with the version and the language of git, and the setting that it names in them does not.
	return Refusal{strings.Contains(said, "safe.directory"), whyIn(said), isMarkedAsSparse(root)}, true
}

// whyIn is the line that says why git ended, without its mark. What is before it warns, and what is after it advises.
func whyIn(said string) string {
	const mark = "fatal: "
	lines := strings.Split(strings.TrimSpace(said), "\n")
	at := max(0, slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, mark) }))
	return strings.TrimPrefix(strings.TrimSpace(lines[at]), mark)
}

// isMarkedAsSparse tells a sparse checkout by the files of git alone, for a repository that git refuses: its setting is on, and
// the list of what to have is there. The list alone is no sign, as it stays after the checkout is made whole again; and with the
// setting alone, as another working tree of the same clone may have, git leaves nothing out. Where there is a list and the
// setting cannot be read, it is taken as on. A setting of the person or of the system, which git writes in neither, is not seen.
func isMarkedAsSparse(root string) bool {
	own, shared, err := gitDirectoriesOf(root)
	if err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(own, "info", "sparse-checkout")); err != nil {
		return false
	}
	files := []string{filepath.Join(shared, "config")}
	if isOfEach, _ := isOn(files, "extensions", "worktreeconfig"); isOfEach {
		files = append(files, filepath.Join(own, "config.worktree"))
	}
	isSparse, err := isOn(files, "core", "sparsecheckout")
	return isSparse || err != nil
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
	content, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	path := filepath.FromSlash(strings.TrimRight(strings.TrimPrefix(string(content), "gitdir: "), "\r\n"))
	if !filepath.IsAbs(path) {
		path = filepath.Join(from, path)
	}
	return path, nil
}

// isOn reads a setting that is on or off, whose names are given in small letters, from files of the configuration of git: the
// last one that has it decides. It does not go into the files that these include.
func isOn(files []string, section, name string) (bool, error) {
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
			if strings.TrimSpace(in) == section && strings.TrimSpace(key) == name {
				isOn = !hasValue || slices.Contains([]string{"true", "yes", "on", "1"}, strings.Trim(value, " \t\""))
			}
		}
	}
	return isOn, nil
}
