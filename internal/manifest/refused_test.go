package manifest

import "testing"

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
