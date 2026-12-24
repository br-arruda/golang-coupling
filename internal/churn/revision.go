package churn

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNoRevision is why there is nothing to read of a revision.
var ErrNoRevision = errors.New("does not exist in the repository")

// Revision is a commit of a repository.
type Revision struct {
	// Root is the one of the repository, in the form of History.Root.
	Root string
	// Commit is its whole name.
	Commit string
}

// RevisionOf finds the commit that a person names, by its own name or by a branch, a tag or any other way that git knows,
// in the repository that holds the path. Its errors are those of Read and ErrNoRevision.
func RevisionOf(path, name string) (Revision, error) {
	root, err := rootOf(path)
	if err != nil {
		return Revision{}, err
	}
	missing := fmt.Errorf("the revision %s %w", name, ErrNoRevision)
	if name == "" || strings.HasPrefix(name, "-") {
		return Revision{}, missing // git takes the second for one of its flags, and never makes a name such as it
	}
	commit, err := git(root, "", "rev-parse", "--verify", "--quiet", name+"^{commit}")
	if errors.Is(err, ErrGitFailed) {
		return Revision{}, missing
	}
	return Revision{Root: root, Commit: strings.TrimSpace(commit)}, err
}

// Read reads the history of the repository as Read does, from this commit backward.
func (r Revision) Read(months int, present time.Time) (History, error) {
	return readFrom(r.Root, r.Commit, months, present)
}
