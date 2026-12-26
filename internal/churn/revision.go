package churn

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// ErrNoRevision is why there is nothing to read of a revision.
var ErrNoRevision = errors.New("does not exist in the repository")

// ErrNoCommitName is why a name is refused that git takes for something else: a flag, a range, a file.
var ErrNoCommitName = errors.New("is not that of a commit: give the name of one, of a branch or of a tag")

// ErrOtherForm is why a commit named by its message as ":/text" is refused. Git takes all that is after ":/" for the message, so
// that what is added to a name to ask for its commit would be a part of it.
var ErrOtherForm = errors.New("has a form that is not taken")

// ErrAmbiguous is why the start of the name of a commit is not enough.
var ErrAmbiguous = errors.New("is ambiguous")

// ErrShallow is why a revision that may be in the whole repository cannot be read from this one.
var ErrShallow = errors.New("the repository is a shallow clone that does not have the revision")

// Revision is a commit of a repository.
type Revision struct {
	// Root is the one of the repository, in the form of History.Root.
	Root string
	// Commit is its whole name.
	Commit string
	// asNamed says that nothing that the repository was told to have in the place of an object is read, but the object with that name.
	asNamed bool
}

// objects is git for a command that reads the objects of the revision.
func (r Revision) objects(input string, arguments ...string) (string, error) {
	if r.asNamed {
		arguments = append([]string{"--no-replace-objects"}, arguments...)
	}
	return git(r.Root, input, arguments...)
}

// RevisionOf finds the commit that a person names, by its own name or by a branch, a tag or any other way that git knows,
// in the repository that holds the place. Its errors are those of Read and the ones above, which say what to do when there
// is a sign of the revision.
func (p *Place) RevisionOf(name string) (Revision, error) {
	root, err := p.repository()
	if err != nil {
		return Revision{}, err
	}
	if text, isMessage := strings.CutPrefix(name, ":/"); isMessage {
		return Revision{}, fmt.Errorf("the revision %s %w: give %s in its place", legible.Name(name), ErrOtherForm, legible.Name("HEAD^{/"+text+"}"))
	}
	if strings.HasPrefix(name, "-") || strings.HasPrefix(name, "^") || strings.HasPrefix(name, ":") { // the last is a file of the index
		return Revision{}, fmt.Errorf("the revision %s %w", legible.Name(name), ErrNoCommitName)
	}
	if name == "" {
		return Revision{}, fmt.Errorf("the revision %s %w", legible.Name(name), ErrNoRevision)
	}
	commit, err := git(root, "", "rev-parse", "--verify", "--quiet", name+"^{commit}")
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.Exited() { // one that a signal ended says nothing of the name
		return Revision{}, whyMissing(root, name)
	}
	return Revision{Root: root, Commit: strings.TrimSpace(commit)}, err
}

// whyMissing is the error of a name for which git gives no commit.
func whyMissing(root, name string) error {
	if _, err := git(root, "", "cat-file", "-e", name); err == nil || strings.Contains(name, "..") {
		return fmt.Errorf("the revision %s %w", legible.Name(name), ErrNoCommitName)
	}
	if commits := commitsThatStartWith(root, name); len(commits) > 1 {
		return fmt.Errorf("the revision %s %w: git has %d commits that start so (%s); give more of the name of one",
			legible.Name(name), ErrAmbiguous, len(commits), strings.Join(commits, ", "))
	}
	return howToHave(root, name, fmt.Errorf("the revision %s %w", legible.Name(name), ErrNoRevision))
}

// commitsThatStartWith gives the commits whose names start so, each with its day and the shortest name that is enough, the
// newest first.
func commitsThatStartWith(root, start string) []string {
	objects, err := git(root, "", "rev-parse", "--disambiguate="+start)
	if err != nil {
		return nil
	}
	kinds, err := git(root, objects, "cat-file", "--batch-check=%(objecttype) %(objectname)")
	if err != nil {
		return nil
	}
	var names []string
	for line := range strings.Lines(kinds) {
		if name, isCommit := strings.CutPrefix(strings.TrimSpace(line), "commit "); isCommit {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil // git would tell the last commit
	}
	// The settings of git may make its log start a program that checks the signatures, and do nothing to this command.
	told, err := git(root, strings.Join(names, "\n")+"\n", "rev-list", "--no-walk", "--stdin", "--format=%h of %cs")
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(strings.Split(strings.TrimSpace(told), "\n"), func(line string) bool {
		return strings.HasPrefix(line, "commit ") // before each one
	})
}

// howToHave adds to the error of a name that git does not know what gives the person the revision, when there is a sign of it.
func howToHave(root, name string, missing error) error {
	if remote := remoteBranch(root, name); remote != "" {
		return fmt.Errorf("%w, but the branch %s of a remote does: give %s in its place", missing, legible.Name(remote), legible.Name(remote))
	}
	if isShallow(root) {
		return fmt.Errorf("%w %s; fetch the whole history with `git fetch --unshallow`, "+
			"or with `fetch-depth: 0` in the checkout of a GitHub workflow", ErrShallow, legible.Name(name))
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

// Read reads the history of the repository as Place.Read does, from this commit backward. What another history of the repository has
// of the same commits is taken from it, whatever was part of the project there, and changes nothing of the answer: a zero one has none.
func (r Revision) Read(months int, present time.Time, known History, partOf func(directory string) Part) (History, error) {
	return readFrom(r.Root, r.Commit, months, present, known.byCommit, nil, partOf)
}
