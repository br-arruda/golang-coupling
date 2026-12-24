package churn

import (
	"errors"
	"os/exec"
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
