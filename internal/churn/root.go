package churn

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Place is a directory with the repository that holds it, for which git is asked once: what is read of the history through the
// same place starts no program to find it again.
type Place struct {
	// Directory is absolute, and has no link that Go follows. It is in the same form as the root of the repository, so that the
	// path of one is found in that of the other.
	Directory string
	// Given is the name of the directory for an error: the one that the person gave, or where it is when they gave none.
	Given string
	// root is the one of the repository, and why there is none is an error for whatever needs it.
	root string
	why  error
	// whyNotSupported is asked when it is needed.
	whyNotSupported func() error
}

// Locate finds the place of a directory. That it is in no repository is no error here, and the one of what needs it names the
// directory as it is given.
func Locate(directory string) (*Place, error) {
	resolved, err := WithoutLinks(directory)
	if err == nil && filepath.Clean(directory) == "." {
		return placeOf(resolved, resolved), nil // a dot, or nothing, tells no one which directory it is
	}
	if err == nil {
		return placeOf(resolved, directory), nil
	}
	// The absolute path is made shorter by its text, which may give another directory, or one where the system has none.
	absolute, failed := filepath.Abs(directory)
	if failed != nil || !isSameDirectory(absolute, cmp.Or(directory, ".")) {
		return nil, err
	}
	return placeOf(absolute, directory), nil // it is there, and Go does not go through what leads to it: git may have another name for it
}

// placeOf is the place of a directory, or of the one that has a file, which a person knows by the second name.
func placeOf(path, given string) *Place {
	info, err := os.Stat(path)
	if err != nil {
		return &Place{Directory: path, Given: given, why: err}
	}
	directory := path
	if !info.IsDir() {
		directory = filepath.Dir(path)
	}
	here, root, err := inOneForm(directory)
	if errors.Is(err, ErrGitFailed) && !holdsRepository(directory) {
		err = fmt.Errorf("%s is %w", legible.Name(given), ErrNoRepository)
	}
	if err != nil || !info.IsDir() {
		here = path // whoever wanted a directory says that it is none
	}
	if err != nil {
		return &Place{Directory: here, Given: given, why: err}
	}
	return &Place{Directory: here, Given: given, root: root, whyNotSupported: sync.OnceValue(func() error { return isSupported(root) })}
}

// Root is the one of the repository, empty when the directory is in none.
func (p *Place) Root() string { return p.root }

// repository gives the root for what needs a git that is supported.
func (p *Place) repository() (string, error) {
	if p.why != nil {
		return "", p.why
	}
	return p.root, p.whyNotSupported()
}

// WithoutLinks gives the absolute path of a directory or a file, with no link in it that Go follows. A ".." after a link is what is
// above the directory that the link leads to, as it is to the system and so to git, to the Go tool and to a shell: the text of the
// path would give another one. On Windows the system goes up by the text.
func WithoutLinks(path string) (string, error) {
	if runtime.GOOS != "windows" {
		if !filepath.IsAbs(path) {
			here, err := os.Getwd()
			if err != nil {
				return "", err
			}
			path = here + "/" + path
		}
		return filepath.EvalSymlinks(path)
	}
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
	told := filepath.Join(root, inside)
	here, unresolved := WithoutLinks(directory)
	// Go resolves nothing that is below a junction, so the name of git goes first, where Go keeps it as it is.
	if told == here || isResolved(told) && isSameDirectory(told, directory) {
		return told, root, nil
	}
	if unresolved != nil {
		return directory, root, nil // git reads it, and what follows says why this cannot be read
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
	return here, root, nil
}

// isResolved says whether Go finds no link on the way to a directory. Two names that differ as this system does not tell them
// apart, as by the case of a letter on Windows, are one.
func isResolved(path string) bool {
	resolved, err := WithoutLinks(path)
	if err != nil {
		return false
	}
	between, err := filepath.Rel(path, resolved)
	return err == nil && between == "."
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
