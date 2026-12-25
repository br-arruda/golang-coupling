package churn

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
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
	_, root, err := inOneForm(path)
	if errors.Is(err, ErrGitFailed) && !holdsRepository(path) {
		return "", fmt.Errorf("%s is %w", legible.Name(path), ErrNoRepository)
	}
	return root, err
}

// Resolve gives the one form of a path that the root of a repository is told in: absolute, with no symbolic link, and with
// the root above it where git finds one there.
func Resolve(directory string) (string, error) {
	resolved, err := withoutLinks(directory)
	if err != nil {
		return "", err
	}
	if here, _, err := inOneForm(resolved); err == nil {
		return here, nil
	}
	return resolved, nil
}

func withoutLinks(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

// inOneForm gives a directory and the root of its repository, so that the path of one is below that of the other. This system
// and git may write the same directory in two ways: on Windows, Go does not follow a junction nor a drive that stands for a
// directory. So where the directory is below the root is asked of git, and not taken from the two paths.
func inOneForm(directory string) (here, root string, err error) {
	root, inside, err := placeByGit(directory)
	if err != nil {
		return "", "", err
	}
	here, err = withoutLinks(directory)
	if err != nil {
		return directory, root, nil // git reads it, and what follows says why this cannot be read
	}
	told := filepath.Join(root, inside)
	if told == here {
		return here, root, nil
	}
	above := here
	if inside != "" {
		for range strings.Split(filepath.Clean(inside), string(filepath.Separator)) {
			above = filepath.Dir(above)
		}
	}
	if of, below, err := placeByGit(above); err == nil && of == root && below == "" {
		return here, above, nil
	}
	// Something led into the middle of the repository, whose root is not above it.
	if isSameDirectory(told, here) {
		return told, root, nil
	}
	return here, root, nil
}

// placeByGit gives the root of the repository of a directory as git writes it, and the path from there to the directory, empty
// for the root.
func placeByGit(directory string) (root, inside string, err error) {
	// Both are asked at once, as a program takes long to start on some systems, unless a name with a line break mixes them.
	both, err := git(directory, "", "rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil {
		return "", "", err
	}
	root, inside, _ = strings.Cut(strings.TrimSuffix(both, "\n"), "\n")
	if strings.Contains(inside, "\n") {
		if root, err = git(directory, "", "rev-parse", "--show-toplevel"); err == nil {
			inside, err = git(directory, "", "rev-parse", "--show-prefix")
		}
	}
	return filepath.FromSlash(strings.TrimSuffix(root, "\n")), filepath.FromSlash(strings.TrimSuffix(inside, "\n")), err
}

func isSameDirectory(one, other string) bool {
	first, err := os.Stat(one)
	if err != nil {
		return false
	}
	second, err := os.Stat(other)
	return err == nil && os.SameFile(first, second)
}
