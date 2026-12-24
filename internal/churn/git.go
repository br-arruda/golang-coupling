package churn

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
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
	command.Env = slices.DeleteFunc(command.Environ(), namesARepository)
	output, err := command.Output()
	return string(output), err
}

// namesARepository tells a variable that makes git leave the repository of its directory for another. Git sets them for
// the programs that a hook runs.
func namesARepository(variable string) bool {
	name, _, _ := strings.Cut(variable, "=")
	return slices.Contains([]string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
	}, name)
}
