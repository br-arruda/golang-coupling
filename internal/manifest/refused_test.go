package manifest

import (
	"strings"
	"testing"
)

func TestTheRepositoriesThatGitRefusesAreToldByWhyAndWithThoseThatAreSparse(t *testing.T) {
	const (
		one  = " is refused by git, which takes it as one of another owner, so which of its files and submodules are not checked out is not known, and what is there was read as code of the project; "
		two  = " are refused by git, which takes them as those of another owner, so which of their files and submodules are not checked out is not known, and what is there was read as code of the project; "
		ends = " if you trust their owner, run `git config --global --add safe.directory <path>` for each, with its whole path as the <path>."
	)
	a, b, c := RefusedRepository{Name: "a", IsOfAnotherOwner: true}, RefusedRepository{Name: "b", IsOfAnotherOwner: true}, RefusedRepository{Name: "c", Words: "bad\nconfig", IsSparse: true}
	expectNotes(t, Facts{Refused: []RefusedRepository{a}}, Note{"repositories-of-another-owner",
		"1 repository below the analyzed directory (a)" + one + "if you trust its owner, run `git config --global --add safe.directory <path>` with its whole path as the <path>."})
	b.IsSparse = true
	expectNotes(t, Facts{Refused: []RefusedRepository{c, b, a}},
		Note{"repositories-of-another-owner", "2 repositories below the analyzed directory (a and b)" + two +
			"the checkout of b is sparse, so if it leaves out Go files, the couplings in them are unknown;" + ends},
		Note{"repositories-refused", "1 repository below the analyzed directory (c) is refused by git, for a reason of its own: bad config, so which of its files and submodules " +
			"are not checked out is not known, and what is there was read as code of the project; its checkout is sparse, so if it leaves out Go files, " +
			"the couplings in them are unknown; correct what git says and run the command again."})
	d := RefusedRepository{Name: "d", Words: "worse"}
	c.IsSparse = false
	expectNotes(t, Facts{Refused: []RefusedRepository{d, c}},
		Note{"repositories-refused", "2 repositories below the analyzed directory (c and d) are refused by git, for a reason of its own, of the first: bad config, so which of their files " +
			"and submodules are not checked out is not known, and what is there was read as code of the project; correct what git says and run the command again."})
}

func TestASparseCheckoutThatGitCouldNotBeAskedAboutIsToldUnlessTheHistorySaysWhy(t *testing.T) {
	const could, follows = " could not be asked which files it leaves out, because ", ", so if it leaves out Go files, the couplings in them are unknown; "
	owner := RefusedRepository{Name: ".", IsOfAnotherOwner: true, IsSparse: true}
	for _, test := range []struct {
		of   RefusedRepository
		told NoHistory // the reason of the history that says the same
		want string    // empty for no note
	}{
		{owner, GitFailed, "1 sparse checkout (.)" + could + "git takes its repository as one of another owner" + follows +
			"if you trust its owner, run `git config --global --add safe.directory <path>` with its whole path as the <path>."},
		{RefusedRepository{Name: ".", Words: "bad\nconfig", IsSparse: true}, GitFailed, "1 sparse checkout (.)" + could + "git failed (bad config)" + follows + "correct what git says and run the command again."},
		{RefusedRepository{Name: "a", Words: "git is not installed", IsSparse: true, Unasked: NoGit}, NoGit, "1 sparse checkout (a)" + could + "git is not installed" + follows + "install git."},
		{RefusedRepository{Name: "a", Words: "the index is odd", IsSparse: true, Unasked: UnreadIndex}, UnreadIndex, "1 sparse checkout (a)" + could + "the index is odd" + follows +
			"see what `git status` says of it and, where it reads it, install a newer golang-coupling."},
		{RefusedRepository{Name: ".", Words: "the repository is a partial clone that lacks lists", IsSparse: true, Unasked: PartialClone}, PartialClone,
			"1 sparse checkout (.)" + could + "the repository is a partial clone that lacks lists" + follows + fetchMissing + "."},
		{RefusedRepository{Name: ".", IsOfAnotherOwner: true}, GitFailed, ""},
		{RefusedRepository{Name: "a", Unasked: NoGit}, NoGit, ""},
	} {
		for history, isTold := range map[NoHistory]bool{"": false, TurnedOff: false, test.told: true} {
			want := test.want
			if isTold {
				want = ""
			}
			got := ""
			for _, note := range New(Facts{Platform: platform, NoHistory: history, Refused: []RefusedRepository{test.of}}).Notes {
				if note.Name != "history-not-read" {
					got += note.Text
				}
			}
			if got != want {
				t.Errorf("with the history not read for %q the note of %+v is\n%q, want\n%q", history, test.of, got, want)
			}
		}
	}
	expectNotes(t, Facts{Refused: []RefusedRepository{{Name: "b", IsSparse: true, Unasked: UnreadIndex, Words: "the other"}, {Name: "a", IsSparse: true, Unasked: UnreadIndex, Words: "the index is odd"}}},
		Note{"sparse-checkout-not-asked", "2 sparse checkouts (a and b) could not be asked which files they leave out, because, of the first, the index is odd" + strings.Replace(follows, "it leaves", "they leave", 1) +
			"see what `git status` says of it and, where it reads it, install a newer golang-coupling."})
}
