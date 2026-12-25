package churn_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

func branchOf(t *testing.T, path string, months int) churn.Branch {
	t.Helper()
	return branchIn(t, located(t, path), months)
}

func branchIn(t *testing.T, place *churn.Place, months int) churn.Branch {
	t.Helper()
	branch, err := place.BranchOf(months, present)
	if err != nil {
		t.Fatal(err)
	}
	return branch
}

func TestTheCommitsOfABranchAreItsOwnFromTheOldestWithNoneOfThoseThatWereMerged(t *testing.T) {
	r := newRepository(t)
	named := func(at time.Time, files ...string) churn.Commit {
		r.commitChange(at, files...)
		return churn.Commit{Name: r.git("rev-parse", "HEAD"), Date: at}
	}
	named(present.AddDate(0, -7, 0), "main.go")
	first, second := named(present.AddDate(0, -6, 0), "main.go"), named(daysAgo(30), "README.md")
	r.git("checkout", "--quiet", "-b", "feature")
	r.commitChange(daysAgo(20), "feature.go")
	r.git("checkout", "--quiet", "main")
	third := named(daysAgo(400), "main.go") // of a clock that was wrong, in the middle of the others
	r.git("merge", "--quiet", "--no-commit", "--no-ff", "feature")
	merge := named(daysAgo(10), "main.go")

	place := located(t, r.dir)
	branch := branchIn(t, place, 6)

	want := []churn.Commit{first, second, merge}
	if !slices.EqualFunc(branch.Commits, want, func(a, b churn.Commit) bool { return a.Name == b.Name && a.Date.Equal(b.Date) }) {
		t.Errorf("the commits are %v, want %v, with neither %v nor the one of the merged branch", branch.Commits, want, third)
	}
	if branch.IsCut || branch.Root != read(t, r.dir, 6).Root {
		t.Errorf("the branch is cut: %t, and its root is %s; want a whole one, with the root of the history", branch.IsCut, branch.Root)
	}
	if one := branchIn(t, place, 1).Commits; len(one) != 2 {
		t.Errorf("in one month there are %v, want the last two", one)
	}
}

func TestTheFilesThatEachCommitOfABranchChangedAreThoseOfWhatItMerged(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(40), "main.go", "shop/go.mod", "shop/a.go", "shop/gone.go", "shop/README.md", "shopping/a.go")
	r.commitChange(daysAgo(30), "shop/README.md", "main.go", "shop/go.sum")
	r.git("checkout", "--quiet", "-b", "feature")
	r.commitChange(daysAgo(20), "shop/deep/with space é.go")
	r.commitChange(daysAgo(19), "shop/a_test.go")
	r.git("checkout", "--quiet", "main")
	r.git("merge", "--quiet", "--no-ff", "--no-commit", "feature")
	r.commit(daysAgo(15))
	r.git("rm", "--quiet", "shop/gone.go")
	r.commit(daysAgo(10))
	branch := branchOf(t, r.dir, 6)
	for directory, want := range map[string][][]string{
		"shop": {{"shop/a.go", "shop/go.mod", "shop/gone.go"}, nil, {"shop/a_test.go", "shop/deep/with space é.go"}, {"shop/gone.go"}},
		".": {
			{"main.go", "shop/a.go", "shop/go.mod", "shop/gone.go", "shopping/a.go"}, {"main.go"},
			{"shop/a_test.go", "shop/deep/with space é.go"}, {"shop/gone.go"},
		},
		"*": {nil, nil, nil, nil},
	} {
		got, err := branch.Changed(directory)

		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("in %s the commits changed %q (error %v), want %q", directory, got, err, want)
		}
	}
}

func TestABranchIsCutWhenTheEdgeOfAShallowCloneIsInTheWindow(t *testing.T) {
	whole := newRepositoryOfFiveCommits(t)
	shallow := whole.clone("--depth", "3") // the edge is of three months ago
	for _, test := range []struct {
		name            string
		from            repository
		months, commits int
		isCut           bool
	}{
		{"a complete clone", whole.clone(), 6, 5, false},
		{"a clone with its edge in the window", shallow, 6, 3, true},
		{"a clone with its edge before the window", shallow, 2, 2, false},
		{"a clone of all the commits", whole.clone("--depth", "5"), 6, 5, false},
	} {
		if branch := branchOf(t, test.from.dir, test.months); len(branch.Commits) != test.commits || branch.IsCut != test.isCut {
			t.Errorf("%s has %d commits and is cut: %t, want %d and %t", test.name, len(branch.Commits), branch.IsCut, test.commits, test.isCut)
		}
	}
}

func TestABranchWithNoCommitInTheWindowIsAnErrorThatSaysHowLongItIs(t *testing.T) {
	empty, old := newRepository(t), historyOf(t, on(present.AddDate(0, -7, 0), "main.go"))
	for _, test := range []struct {
		path   string
		months int
		is     error
		says   string
	}{
		{empty.dir, 6, churn.ErrNoCommit, "the repository has no commit"},
		{old.dir, 0, churn.ErrNoCommit, "the repository has no commit in the last 6 months; the last one is of 2026-01-31"},
		{old.dir, 1, churn.ErrNoCommit, "the repository has no commit in the last month; the last one is of 2026-01-31"},
		{t.TempDir(), 6, churn.ErrNoRepository, ""},
	} {
		branch, err := located(t, test.path).BranchOf(test.months, present)

		if !errors.Is(err, test.is) || test.says != "" && err.Error() != test.says || branch.Commits != nil {
			t.Errorf("the branch is %+v and the error %v, want only %q", branch, err, test.says)
		}
	}
}

func TestTheFilesThatWereNotCommittedAreTheChangedTheNewAndTheRemovedOnesOfTheDirectory(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "shop/a.go", "shop/gone.go", "shop/same.go", "shop/moved.go", "shop/README.md", "other/a.go", ".gitignore")
	r.write(".gitignore", "ignored.go\n")
	r.commit(daysAgo(8))
	if got, err := churn.Uncommitted(r.dir, "shop"); err != nil || len(got) != 0 {
		t.Errorf("of a clean tree the files are %q (error %v), want none", got, err)
	}
	r.change("shop/a.go", "shop/README.md", "other/a.go", "shop/new/with space é.go", "shop/new/go.mod", "shop/ignored.go")
	r.git("rm", "--quiet", "shop/gone.go")
	r.git("mv", "shop/moved.go", "shop/to.go")
	before := filesIn(t, r.dir)

	got, err := churn.Uncommitted(r.dir, "shop")

	want := []string{"shop/a.go", "shop/gone.go", "shop/moved.go", "shop/new/go.mod", "shop/new/with space é.go", "shop/to.go"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("the files are %q (error %v), want %q", got, err, want)
	}
	if all, err := churn.Uncommitted(r.dir, "."); err != nil || len(all) != len(want)+1 {
		t.Errorf("of the whole repository the files are %q (error %v), want also other/a.go", all, err)
	}
	if after := filesIn(t, r.dir); after[".git/index"] != before[".git/index"] {
		t.Error("git wrote its index")
	}
}
