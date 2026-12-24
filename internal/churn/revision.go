package churn

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNoRevision is why there is nothing to read of a revision.
var ErrNoRevision = errors.New("does not exist in the repository")

// ErrShallow is why a revision that may be in the whole repository cannot be read from this one.
var ErrShallow = errors.New("the repository is a shallow clone that does not have the revision")

// Revision is a commit of a repository.
type Revision struct {
	// Root is the one of the repository, in the form of History.Root.
	Root string
	// Commit is its whole name.
	Commit string
}

// RevisionOf finds the commit that a person names, by its own name or by a branch, a tag or any other way that git knows,
// in the repository that holds the path. Its errors are those of Read, ErrNoRevision and
// ErrShallow, which say what to do when there is a sign of the revision.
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
		return Revision{}, howToHave(root, name, missing)
	}
	return Revision{Root: root, Commit: strings.TrimSpace(commit)}, err
}

// howToHave adds to the error of a name that git does not know what gives the person the revision, when there is a sign of it.
func howToHave(root, name string, missing error) error {
	if remote := remoteBranch(root, name); remote != "" {
		return fmt.Errorf("%w, but the branch %s of a remote does: give %s in its place", missing, remote, remote)
	}
	if isShallow(root) {
		return fmt.Errorf("%w %s; fetch the whole history with `git fetch --unshallow`, "+
			"or with `fetch-depth: 0` in the checkout of a GitHub workflow", ErrShallow, name)
	}
	return missing
}

// remoteBranch is the name, as "origin/main", under which the repository has the branch of a remote, and is empty when none
// has it. That is all there is of the main branch in the checkout of a pull request. The remote named origin goes first.
func remoteBranch(root, name string) string {
	list, err := git(root, "", "for-each-ref", "--format=%(refname:lstrip=2)", "refs/remotes")
	if err != nil {
		return ""
	}
	var found string
	for branch := range strings.Lines(list) {
		branch = strings.TrimSpace(branch)
		remote, ofRemote, _ := strings.Cut(branch, "/")
		if ofRemote == name && (found == "" || remote == "origin") {
			found = branch
		}
	}
	return found
}

// isShallow says whether the repository holds only the last commits of another.
func isShallow(root string) bool {
	answer, err := git(root, "", "rev-parse", "--is-shallow-repository")
	return err == nil && strings.TrimSpace(answer) == "true"
}

// Read reads the history of the repository as Read does, from this commit backward.
func (r Revision) Read(months int, present time.Time) (History, error) {
	return readFrom(r.Root, r.Commit, months, present)
}
