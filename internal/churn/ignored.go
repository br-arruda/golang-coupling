package churn

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
)

// Ignored gives those of these files and directories, by their paths from the root of the repository with "/", that git is
// told to ignore and does not have, so that no revision gets them from the person. None of them may be below a submodule.
func Ignored(root string, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	list, err := git(root, strings.Join(paths, "\x00")+"\x00", "check-ignore", "--stdin", "-z")
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return nil, nil // it ignores none
	}
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(list, "\x00"), "\x00"), nil
}

// IgnoredIn lists the files at or below a directory of the repository, given with "/", that git is told to ignore and does
// not have, among those that an analysis of the directory reads, by their paths from the root. What is in another repository
// is not among them.
func IgnoredIn(root, directory string) ([]string, error) {
	list, err := git(filepath.Join(root, filepath.FromSlash(directory)), "",
		"ls-files", "--others", "--ignored", "--exclude-standard", "-z", "--full-name")
	if err != nil {
		return nil, err
	}
	var files []string
	for file := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		if isRead(file, directory, true) {
			files = append(files, file)
		}
	}
	return files, nil
}
