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
	// The language is fixed because the only sign that there is no repository is the message of git.
	command.Env = append(slices.DeleteFunc(command.Environ(), namesARepository), "LC_ALL=C")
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

// namesARepository tells a variable that makes git leave the repository of its directory for another. Git sets them for
// the programs that a hook runs.
func namesARepository(variable string) bool {
	name, _, _ := strings.Cut(variable, "=")
	return slices.Contains([]string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
	}, name)
}
