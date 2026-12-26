package churn

import (
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/regular"
)

// patience is how long git has before this package looks for what it may wait for. Nearly every command ends in far less, and one that does
// not goes on while the pipes are looked for.
const patience = 2 * time.Second

// rulesOfGit are the names of the files that git reads by itself in any directory of a working tree. Of a link with one of these names it
// reads nothing.
var rulesOfGit = []string{".gitignore", ".gitattributes"}

// submodulesOfGit is the one that it reads at the root alone, and of which it follows a link.
const submodulesOfGit = ".gitmodules"

// waitedFor is why git was ended: the pipe that it waited for, by its path from the root of the repository.
type waitedFor string

func (w waitedFor) Error() string {
	return "it reads the rules of " + legible.Name(string(w)) + ", which is a pipe or leads to one, and would wait for ever"
}

// endWhenItWaits ends a git that was started and would wait for ever, as there is a pipe with the name of the rules that it reads. What it
// gives is called when git has ended, and says which pipe: empty when that is not why.
func (p gitProgram) endWhenItWaits() func() string {
	if p.reads == "" {
		return func() string { return "" }
	}
	found := make(chan string, 1)
	timer := time.AfterFunc(patience, func() {
		if pipe := pipeOfRules(p.reads); pipe != "" {
			found <- pipe
			_ = p.command.Process.Kill()
		}
	})
	return func() string {
		timer.Stop()
		select {
		case pipe := <-found:
			return pipe
		default:
			return ""
		}
	}
}

// pipeOfRules is the first pipe that git reads the rules of in a repository, and empty for none. Git does not go into another repository.
func pipeOfRules(root string) string {
	if regular.Check(filepath.Join(root, submodulesOfGit)) != nil {
		return submodulesOfGit
	}
	pipe := ""
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // git does not read there either
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || path != root && hasRepository(path) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeNamedPipe != 0 && slices.Contains(rulesOfGit, entry.Name()) {
			if inside, err := filepath.Rel(root, path); err == nil {
				pipe = filepath.ToSlash(inside)
				return filepath.SkipAll
			}
		}
		return nil
	})
	return pipe
}

// hasRepository says whether a directory is the root of a working tree. The mark alone does not make it one: git passes over a mark that
// is no repository, and goes on as if it were not there.
func hasRepository(directory string) bool {
	if !isMarked(directory) {
		return false
	}
	own, shared, err := gitDirectoriesOf(directory)
	return err == nil && isRepositoryIn(own, shared)
}

// rootOf is the nearest root of a working tree from this directory upward, or this one when there is none.
func rootOf(directory string) string {
	for at := directory; ; at = filepath.Dir(at) {
		if hasRepository(at) {
			return at
		}
		if at == filepath.Dir(at) {
			return directory
		}
	}
}
