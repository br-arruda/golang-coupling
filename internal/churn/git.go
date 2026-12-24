package churn

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// The reasons why there is no history, for a report to say which.
var (
	ErrNoRepository = errors.New("not inside a git repository")
	ErrNoGit        = errors.New("git is not installed")
	ErrGitFailed    = errors.New("git failed")
)

// rootOf finds the repository that holds a file or a directory.
func rootOf(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		path = filepath.Dir(path)
	}
	root, err := git(path, "rev-parse", "--show-toplevel")
	return filepath.FromSlash(strings.TrimSuffix(root, "\n")), err
}

// git runs a command of git in a directory and gives what it wrote.
func git(directory string, arguments ...string) (string, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	// The language is fixed because the only sign that there is no repository is the message of git. No test demands it:
	// that takes a git installed with its translations and a locale to match, which a machine may not have.
	command.Env = append(slices.DeleteFunc(command.Environ(), changesTheReading), "LC_ALL=C")
	output, err := command.Output()
	if err != nil {
		return "", failure(directory, err)
	}
	return string(output), nil
}

func failure(directory string, err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return ErrNoGit
	}
	var message string
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		message = strings.TrimSpace(string(exit.Stderr))
	}
	// Without the parenthesis, it is a repository whose link to its data is broken.
	if strings.Contains(message, "not a git repository (or any") {
		return fmt.Errorf("%s is %w", directory, ErrNoRepository)
	}
	return fmt.Errorf("%w: %w: %s", ErrGitFailed, err, message)
}

// changesTheReading tells a variable that makes git read another repository than the one of its directory, or take a
// pattern of paths for something else. Git sets them for the programs that a hook runs.
func changesTheReading(variable string) bool {
	name, _, _ := strings.Cut(variable, "=")
	return slices.Contains([]string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY",
		"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS",
	}, name)
}
