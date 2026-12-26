package churn

import (
	"errors"
	"fmt"
	"strings"
)

// Partial is why something of the repository was not read: it is a partial clone, which has only some of the objects of its
// remote, and what it lacks is never fetched into it.
type Partial struct {
	// Lacks is what was needed and is not there, with how much of it when git tells: "files to read (2 of 3)".
	Lacks string
}

// Remedy is what gives a partial clone all that is read here. A checkout of a workflow makes one when it is given either.
// The second command asks for all as if nothing were there. In a clone that is shallow too, it has to be given twice.
const Remedy = "fetch what is missing with `git fetch --refetch --no-filter`, " +
	"or with `git -c fetch.negotiationAlgorithm=noop fetch --no-filter --depth=2147483647` where git is older than 2.36, " +
	"or leave out `filter` and `sparse-checkout` in the checkout of a GitHub workflow"

func (p Partial) Error() string { return p.Reason() + "; " + Remedy }

// Reason is the error without its remedy.
func (p Partial) Reason() string { return "the repository is a partial clone that lacks " + p.Lacks }

// ofContents is the error of the contents that git could not give, so many of those needed, and none when it told no number:
// a git before 2.45 stops at the first. In a repository that is no partial clone, it is the error of git.
func ofContents(root string, err error, what string, missing, needed int) error {
	if !errors.Is(err, ErrGitFailed) || !isPartial(root) {
		return err
	}
	if missing > 0 {
		what += fmt.Sprintf(" (%d of %d)", missing, needed)
	}
	return Partial{what}
}

// ofLists is the error of a command that reads which files these commits have, "x^@" being the parents of x. It looks for
// the lists that are missing, so a failure of any other cause stays the error of git.
func ofLists(root string, err error, commits ...string) error {
	if !errors.Is(err, ErrGitFailed) || !isPartial(root) {
		return err
	}
	objects, failed := git(root, strings.Join(commits, "\n")+"\n", "rev-list", "--objects", "--no-walk", "--missing=print", "--filter=blob:none", "--stdin")
	if failed != nil {
		return err
	}
	missing := strings.Count("\n"+objects, "\n?") // the mark of what is not there, and what it would lead to is not known
	if missing == 0 {
		return err
	}
	return Partial{fmt.Sprintf("lists of the files in directories (at least %d)", missing)}
}

// isPartial says whether git would ask a remote for the objects that the repository lacks. Before 2.24 it kept that under
// the second name.
func isPartial(root string) bool {
	settings, err := git(root, "", "config", "--get-regexp", `^(remote\..*\.promisor|extensions\.partialclone)$`)
	if err != nil {
		return false
	}
	for setting := range strings.Lines(settings) {
		if !strings.HasSuffix(strings.TrimSpace(setting), " false") {
			return true
		}
	}
	return false
}
