package churn

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// patience is how long git has before this package looks for what it may wait for. Nearly every command ends in far less, and one that does
// not goes on while the pipes are looked for.
const patience = 2 * time.Second

// rulesOfGit are the names of the files of a working tree that git reads by itself. Of a link with one of these names it reads nothing.
var rulesOfGit = []string{".gitignore", ".gitattributes", ".gitmodules"}

// waitedFor is why git was ended: the pipe that it waited for, by its path from the root of the repository.
type waitedFor string

func (w waitedFor) Error() string {
	return "it reads the rules of " + legible.Name(string(w)) + ", which is a pipe, and would wait for ever"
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

// pipeOfRules is the first pipe with the name of the rules of git in a repository, and empty for none. Git does not go into another one.
func pipeOfRules(root string) string {
	pipe := ""
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // git does not read there either
		}
		if entry.IsDir() {
			if _, err := os.Lstat(filepath.Join(path, ".git")); entry.Name() == ".git" || path != root && err == nil {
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

// rootOf is the nearest directory with the mark of a repository, from this one upward, or this one when there is none.
func rootOf(directory string) string {
	for at := directory; ; at = filepath.Dir(at) {
		if isMarked(at) {
			return at
		}
		if at == filepath.Dir(at) {
			return directory
		}
	}
}
