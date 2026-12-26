package churn_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

func read(t *testing.T, path string, months int) churn.History {
	t.Helper()
	history, err := located(t, path).Read(months, present, everything)
	if err != nil {
		t.Fatalf("Read(%q, %d) failed: %v", path, months, err)
	}
	return history
}

func wantCommits(t *testing.T, history churn.History, want map[string]int) {
	t.Helper()
	if !maps.Equal(history.Commits, want) {
		t.Errorf("commits of each file = %v, want %v", history.Commits, want)
	}
}

func TestEachGoFileGetsTheNumberOfCommitsThatChangedIt(t *testing.T) {
	r := historyOf(t,
		on(daysAgo(9), "main.go", "internal/a/store.go", "internal/a/store_test.go", "README.md", "HEAD", "gopher.go.txt"),
		on(daysAgo(8), "internal/a/store.go", "internal/a/store_test.go"),
		on(daysAgo(7), "internal/a/store.go", "pkg/with space/é.go"))

	wantCommits(t, read(t, r.dir, 6), map[string]int{
		"main.go":             1,
		"internal/a/store.go": 3,
		"pkg/with space/é.go": 1,
	})
}

func TestARenameAndACopyCountForTheNewPathAndARemovalForNone(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "old.go", "source.go", "removed.go")
	r.git("mv", "old.go", "new.go")
	r.commit(daysAgo(8))
	content, err := os.ReadFile(filepath.Join(r.dir, "source.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.dir, "copy.go"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	r.commit(daysAgo(7))
	r.git("rm", "--quiet", "removed.go")
	r.commit(daysAgo(6))

	wantCommits(t, read(t, r.dir, 6), map[string]int{
		"old.go": 1, "new.go": 1, "source.go": 1, "copy.go": 1, "removed.go": 1,
	})
}

func TestAFileNeverTakesTheChangesOfAnotherWithTheSameEnding(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "internal/a/store.go", "pkg/x/internal/a/store.go"), on(daysAgo(8), "pkg/x/internal/a/store.go"))

	history := read(t, r.dir, 6)

	if got := history.Commits["internal/a/store.go"]; got != 1 {
		t.Errorf("internal/a/store.go has %d commits, want 1", got)
	}
	if got := history.Commits["pkg/x/internal/a/store.go"]; got != 2 {
		t.Errorf("pkg/x/internal/a/store.go has %d commits, want 2", got)
	}
	if got, found := history.Commits["a/store.go"]; found {
		t.Errorf("a/store.go, which does not exist, has %d commits", got)
	}
}

func TestAnyPathInsideARepositoryReadsTheWholeRepository(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go", "internal/a/store.go")

	for _, path := range []string{".", "internal", "internal/a/store.go"} {
		history := read(t, filepath.Join(r.dir, filepath.FromSlash(path)), 6)

		wantCommits(t, history, map[string]int{"main.go": 1, "internal/a/store.go": 1})
	}
}

func TestAFileOfTheProjectIsMatchedToItsHistoryByItsPathFromTheRoot(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "internal/a/store.go")

	history := read(t, filepath.Join(r.dir, "internal"), 6)

	file, err := filepath.EvalSymlinks(filepath.Join(r.dir, "internal", "a", "store.go"))
	if err != nil {
		t.Fatal(err)
	}
	fromRoot, err := filepath.Rel(history.Root, file)
	if err != nil {
		t.Fatal(err)
	}
	if got := history.Commits[filepath.ToSlash(fromRoot)]; got != 1 {
		t.Errorf("with the root %q, %q is %q and has %d commits, want 1", history.Root, file, fromRoot, got)
	}
}

func TestTheRepositoryIsTheOneOfThePathWhateverTheEnvironmentNames(t *testing.T) {
	other, r := newRepository(t), newRepository(t)
	other.commitChange(daysAgo(9), "other.go")
	r.commitChange(daysAgo(9), "main.go")
	root := read(t, r.dir, 6).Root
	for name, place := range map[string]string{
		"GIT_DIR":              ".git",
		"GIT_WORK_TREE":        ".",
		"GIT_COMMON_DIR":       ".git",
		"GIT_OBJECT_DIRECTORY": ".git/objects",
		"GIT_INDEX_FILE":       ".git/index",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, filepath.Join(other.dir, filepath.FromSlash(place)))

			history := read(t, r.dir, 6)

			wantCommits(t, history, map[string]int{"main.go": 1})
			if history.Root != root {
				t.Errorf("the root is %q, want %q", history.Root, root)
			}
		})
	}
}

func TestTheGoFilesAreFoundWhateverTheEnvironmentSaysOfPatterns(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "main.go", "internal/a/store.go", "internal/a/OLD.GO"))
	for _, name := range []string{
		"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "1")

			wantCommits(t, read(t, r.dir, 6), map[string]int{"main.go": 1, "internal/a/store.go": 1})
		})
	}
}

func TestTheWindowStartsThatNumberOfCalendarMonthsBeforeThePresent(t *testing.T) {
	for _, test := range []struct {
		months int
		start  time.Time
	}{
		{months: 1, start: time.Date(2026, time.July, 31, 12, 0, 0, 0, time.UTC)},
		// There is no 31 of February: as git counts, the days that are missing go into March.
		{months: 6, start: time.Date(2026, time.March, 3, 12, 0, 0, 0, time.UTC)},
		{months: 0, start: time.Date(2026, time.March, 3, 12, 0, 0, 0, time.UTC)},
		{months: 12, start: time.Date(2025, time.August, 31, 12, 0, 0, 0, time.UTC)},
	} {
		r := historyOf(t, on(test.start.Add(-time.Second), "before.go"), on(test.start, "start.go"), on(present, "present.go"))

		wantCommits(t, read(t, r.dir, test.months), map[string]int{"start.go": 1, "present.go": 1})
	}
}

func TestAWindowWithNoCommitIsAHistoryWithNothingInIt(t *testing.T) {
	r := historyOf(t, on(present.AddDate(-1, 0, 0), "main.go"))

	history := read(t, r.dir, 6)

	if len(history.Commits) != 0 || len(history.DirectoryCommits) != 0 || len(history.Pairs) != 0 {
		t.Errorf("a window with no commit gave %+v, want nothing but the root", history)
	}
}

func TestACommitWithAnOldDateDoesNotHideTheOnesBeforeIt(t *testing.T) {
	r := historyOf(t, on(daysAgo(30), "main.go"), on(daysAgo(20), "main.go"), on(daysAgo(400), "main.go"), on(daysAgo(5), "main.go"))

	wantCommits(t, read(t, r.dir, 6), map[string]int{"main.go": 3})
}

func TestTheCommitsOfABranchThatEndedWhereItStartedCountToo(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go")
	r.git("checkout", "--quiet", "-b", "attempt")
	r.commitChange(daysAgo(8), "main.go")
	r.git("revert", "--no-edit", "HEAD")
	r.git("checkout", "--quiet", "main")
	r.commitChange(daysAgo(7), "README.md")
	r.git("merge", "--quiet", "--no-edit", "attempt")

	wantCommits(t, read(t, r.dir, 6), map[string]int{"main.go": 3})
}

func TestAMergeCommitCountsForNoFile(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go")
	r.git("checkout", "--quiet", "-b", "feature")
	r.commitChange(daysAgo(8), "feature.go")
	r.git("checkout", "--quiet", "main")
	r.commitChange(daysAgo(7), "main.go")
	r.git("merge", "--quiet", "--no-commit", "feature")
	r.commitChange(daysAgo(6), "main.go", "feature.go", "merge.go")

	if parents := r.git("log", "-1", "--format=%P"); len(strings.Fields(parents)) != 2 {
		t.Fatalf("the last commit is not a merge: its parents are %q", parents)
	}
	wantCommits(t, read(t, r.dir, 6), map[string]int{"main.go": 2, "feature.go": 1})
}

func TestEachDirectoryGetsTheNumberOfDistinctCommitsThatChangedItsGoFiles(t *testing.T) {
	var sweep []string
	for i := range 51 {
		sweep = append(sweep, fmt.Sprintf("internal/wide/file%d.go", i))
	}
	r := historyOf(t,
		on(daysAgo(9), "main.go", "internal/a/one.go", "internal/a/two.go", "internal/a/three.go"),
		on(daysAgo(8), "internal/a/one.go", "internal/a/sql/query.go"),
		on(daysAgo(7), "internal/a/two.go", "docs/guide.md"),
		on(daysAgo(6), "internal/a/one_test.go", "internal/onlytests/one_test.go"),
		on(daysAgo(5), sweep...))

	history := read(t, r.dir, 6)

	want := map[string]int{".": 1, "internal/a": 3, "internal/a/sql": 1, "internal/wide": 1}
	if !maps.Equal(history.DirectoryCommits, want) {
		t.Errorf("commits of each directory = %v, want %v", history.DirectoryCommits, want)
	}
}

// inDirectories gives one file of that name in each of so many directories.
func inDirectories(count int, name string) []string {
	files := make([]string, count)
	for i := range files {
		files[i] = fmt.Sprintf("internal/p%d/%s", i, name)
	}
	return files
}

// Each case has a directory of its own in one repository, and its own commits.
func TestACommitThatChangesMoreThanEightDirectoriesCountsForNothing(t *testing.T) {
	cases := map[string]struct {
		changed        []string
		commits, files int
	}{
		"8 directories":                           {inDirectories(8, "a.go"), 6, 8},
		"8 directories, with two files in each":   {append(inDirectories(8, "a.go"), inDirectories(8, "b.go")...), 6, 16},
		"8 directories, and more with only tests": {append(inDirectories(8, "a.go"), inDirectories(20, "a_test.go")...), 6, 8},
		"8 directories, and more with no Go file": {append(inDirectories(8, "a.go"), inDirectories(20, "README.md")...), 6, 8},
		"9 directories":                           {inDirectories(9, "a.go"), 3, 2},
		"9 directories, with the root":            {append(inDirectories(8, "a.go"), "../main.go"), 3, 2},
	}
	in := caseDirectories(cases)
	var commits []made
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		test := cases[name]
		for day := range 3 {
			commits = append(commits, on(daysAgo(20-day), in[name]("internal/p0/a.go", "internal/p1/a.go")...), on(daysAgo(10-day), in[name](test.changed...)...))
		}
	}

	history := read(t, historyOf(t, commits...).dir, 6)

	for name, test := range cases {
		one, other, directory := in[name]("internal/p0/a.go")[0], in[name]("internal/p1/a.go")[0], in[name]("internal/p0")[0]
		if got := filesBelow(history, in[name]("")[0]); got != test.files {
			t.Errorf("%s: the history has %d files, want %d", name, got, test.files)
		}
		if got := history.Commits[one]; got != test.commits {
			t.Errorf("%s: the file has %d commits, want %d", name, got, test.commits)
		}
		if got := history.DirectoryCommits[directory]; got != test.commits {
			t.Errorf("%s: the directory has %d commits, want %d", name, got, test.commits)
		}
		if want := (churn.Pair{First: one, Second: other, Commits: test.commits, Ratio: 1}); !slices.Contains(history.Pairs, want) {
			t.Errorf("%s: the pairs are %+v, want %+v among them", name, history.Pairs, want)
		}
	}
	if got := history.DirectoryCommits["."]; got != 0 {
		t.Errorf("the root has %d commits, want none: the only ones that changed it are wide", got)
	}
}

// caseDirectories gives for each case, by its name, what puts its files in a directory of its own of one repository. A commit of one
// case changes nothing of another, so the history tells of each what it would tell of the case alone.
func caseDirectories[T any](cases map[string]T) map[string]func(files ...string) []string {
	in := map[string]func(files ...string) []string{}
	for i, name := range slices.Sorted(maps.Keys(cases)) {
		in[name] = func(files ...string) []string {
			moved := make([]string, len(files))
			for each, file := range files {
				moved[each] = path.Join(fmt.Sprintf("case%d", i), file)
			}
			return moved
		}
	}
	return in
}

// filesBelow is the number of files of a directory that have a commit.
func filesBelow(history churn.History, directory string) int {
	files := 0
	for file := range history.Commits {
		if strings.HasPrefix(file, directory+"/") {
			files++
		}
	}
	return files
}

func TestACommitThatRemovesFilesIsAsWideAsOneThatChangesThem(t *testing.T) {
	for name, test := range map[string]struct{ changed, removed, counted, wide int }{
		"8 directories, 5 of them only with removals": {3, 5, 2, 0},
		"9 directories, 5 of them only with removals": {4, 5, 1, 1},
		"9 directories, all with only removals":       {0, 9, 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			files := inDirectories(test.changed+test.removed, "a.go")
			before := present.AddDate(-1, 0, 0) // outside the window, so that only the removal is in it
			r := historyOf(t, on(daysAgo(9), "main.go"), on(before, files...), on(daysAgo(8), files[:test.changed]...).without(files[test.changed:]...))

			wantNumbers(t, read(t, r.dir, 6), test.counted, test.wide)
		})
	}
}

func TestEachDirectoryThatACommitTouchesIsChangedWhateverItDoesToTheFile(t *testing.T) {
	r := newRepository(t)
	r.commitChange(present.AddDate(-1, 0, 0), "removed/a.go", "removed/kept.go", "left/a.go", "entered/kept.go",
		"onlytests/a_test.go", "docs/guide.md", "replaced/a.go")
	r.git("rm", "--quiet", "removed/a.go")
	r.commit(daysAgo(9))
	r.git("mv", "left/a.go", "entered/a.go")
	r.commit(daysAgo(8))
	r.git("rm", "--quiet", "onlytests/a_test.go", "docs/guide.md")
	r.commit(daysAgo(7))
	r.git("update-index", "--cacheinfo", "120000,"+r.git("rev-parse", "HEAD:replaced/a.go")+",replaced/a.go") // a link in its place
	r.git("commit", "--quiet", "--message", "a change of type")

	history := read(t, r.dir, 6)

	want := map[string]int{"removed": 1, "left": 1, "entered": 1, "replaced": 1}
	if !maps.Equal(history.DirectoryCommits, want) {
		t.Errorf("commits of each directory = %v, want %v", history.DirectoryCommits, want)
	}
	wantNumbers(t, history, 3, 0)
	wantCommits(t, history, map[string]int{"entered/a.go": 1})
}

func TestTheRemovalOfTwoFilesIsNoChangeThatTheyHaveTogether(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "a.go", "b.go", "c.go", "d.go"), on(daysAgo(8), "a.go", "b.go", "c.go", "d.go"),
		on(daysAgo(7), "c.go", "d.go").without("a.go", "b.go"))

	wantPairs(t, read(t, r.dir, 6), churn.Pair{First: "c.go", Second: "d.go", Commits: 3, Ratio: 1})
}

func wantNumbers(t *testing.T, history churn.History, counted, wide int) {
	t.Helper()
	if history.Counted != counted || history.Wide != wide {
		t.Errorf("the history counted %d commits and left out %d wide ones, want %d and %d", history.Counted, history.Wide, counted, wide)
	}
}

func TestTheHistorySaysHowManyCommitsItCountedAndHowManyItLeftOutForBeingWide(t *testing.T) {
	r := historyOf(t,
		on(present.AddDate(-1, 0, 0), inDirectories(9, "a.go")...), // before the window
		on(daysAgo(9), inDirectories(9, "a.go")...),
		on(daysAgo(8), inDirectories(8, "a.go")...),
		on(daysAgo(7), inDirectories(12, "a.go")...),
		on(daysAgo(6), "main.go"),
		on(daysAgo(5), "main.go", "README.md"),
		on(daysAgo(4), inDirectories(9, "a_test.go")...), // no Go file that is not a test: neither of the two
		on(daysAgo(3), "README.md"))

	wantNumbers(t, read(t, r.dir, 6), 3, 2)
}

func TestTheFirstCommitOfARepositoryIsWideAsAnyOther(t *testing.T) {
	for directories, want := range map[int]struct{ counted, wide int }{8: {1, 0}, 9: {0, 1}} {
		r := historyOf(t, on(daysAgo(9), inDirectories(directories, "a.go")...))

		wantNumbers(t, read(t, r.dir, 6), want.counted, want.wide)
	}
}

func TestAMergeAndTheEdgeOfAShallowCloneAreNeitherCountedNorWide(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), inDirectories(9, "a.go")...)
	r.commitChange(daysAgo(8), inDirectories(9, "a.go")...)
	r.git("checkout", "--quiet", "-b", "feature")
	r.commitChange(daysAgo(7), inDirectories(9, "a.go")...)
	r.git("checkout", "--quiet", "main")
	r.commitChange(daysAgo(6), "main.go")
	r.git("merge", "--quiet", "--no-commit", "feature")
	r.commitChange(daysAgo(5), inDirectories(9, "merge.go")...)

	wantNumbers(t, read(t, r.dir, 6), 1, 3)

	clone := read(t, r.clone("--depth", "3").dir, 6) // its edge is the commit of eight days ago
	wantEdges(t, clone, 1)
	wantNumbers(t, clone, 1, 1)
}

// newRepositoryOfFiveCommits has two files that all of its commits changed, one commit a month, the last one a month ago.
func newRepositoryOfFiveCommits(t *testing.T) repository {
	t.Helper()
	var commits []made
	for months := 5; months > 0; months-- {
		commits = append(commits, on(present.AddDate(0, -months, 0), "internal/a/one.go", "internal/a/two.go"))
	}
	return historyOf(t, commits...)
}

func TestTheEdgeOfAShallowCloneIsNotAChangeOfItsFiles(t *testing.T) {
	whole := newRepositoryOfFiveCommits(t)
	for depth, want := range map[string]int{"1": 0, "3": 2, "4": 3} {
		history := read(t, whole.clone("--depth", depth).dir, 6)

		files, directories, pairs := map[string]int{}, map[string]int{}, []churn.Pair(nil)
		if want > 0 {
			files = map[string]int{"internal/a/one.go": want, "internal/a/two.go": want}
			directories = map[string]int{"internal/a": want}
		}
		if want >= 3 {
			pairs = []churn.Pair{{First: "internal/a/one.go", Second: "internal/a/two.go", Commits: want, Ratio: 1}}
		}
		wantEdges(t, history, 1)
		wantCommits(t, history, files)
		if !maps.Equal(history.DirectoryCommits, directories) {
			t.Errorf("with a depth of %s, the commits of each directory = %v, want %v", depth, history.DirectoryCommits, directories)
		}
		wantPairs(t, history, pairs...)
	}
}

func TestTheFirstCommitOfARepositoryStillCountsWhenItIsTheEdgeOfAClone(t *testing.T) {
	// Git records the last commit that a depth reaches as the edge, also when there is nothing before it.
	history := read(t, newRepositoryOfFiveCommits(t).clone("--depth", "5").dir, 6)

	wantCommits(t, history, map[string]int{"internal/a/one.go": 5, "internal/a/two.go": 5})
	wantEdges(t, history, 0)
}

func wantEdges(t *testing.T, history churn.History, want int) {
	t.Helper()
	if history.Edges != want || history.IsCut() != (want > 0) {
		t.Errorf("the history has %d edges and is cut: %v, want %d and %v", history.Edges, history.IsCut(), want, want > 0)
	}
}

func TestAHistoryIsCutWhenTheEdgeOfAShallowCloneIsInTheWindow(t *testing.T) {
	whole := newRepositoryOfFiveCommits(t)
	shallow := whole.clone("--depth", "3") // the edge is of three months ago
	worktree := filepath.Join(t.TempDir(), "worktree")
	shallow.git("worktree", "add", "--quiet", "--detach", worktree)
	for name, test := range map[string]struct {
		path          string
		months, edges int
	}{
		"a complete clone":                                  {whole.clone().dir, 6, 0},
		"a clone with its edge in the window":               {shallow.dir, 4, 1},
		"a clone with its edge at the start of it":          {shallow.dir, 3, 1},
		"a clone with its edge before the window":           {shallow.dir, 2, 0},
		"a worktree of a clone with its edge in the window": {worktree, 6, 1},
		"a clone of one commit, which is its own edge":      {whole.clone("--depth", "1").dir, 6, 1},
	} {
		t.Run(name, func(t *testing.T) { wantEdges(t, read(t, test.path, test.months), test.edges) })
	}
}

func TestEachBranchThatAShallowCloneCutsIsAnEdge(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go")
	r.git("checkout", "--quiet", "-b", "feature")
	r.commitChange(daysAgo(8), "feature.go")
	r.git("checkout", "--quiet", "main")
	r.commitChange(daysAgo(7), "main.go")
	r.git("merge", "--quiet", "--no-edit", "feature")

	history := read(t, r.clone("--depth", "2").dir, 6)

	wantEdges(t, history, 2)
	wantCommits(t, history, map[string]int{})
}

func TestTheSettingsOfGitDoNotChangeWhatIsRead(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go", "internal/a/store.go")
	r.git("mv", "main.go", "server.go")
	r.commit(daysAgo(8))
	for _, setting := range [][2]string{
		{"log.showRoot", "false"},
		{"diff.renames", "copies"},
		{"diff.relative", "true"},
		{"color.ui", "always"},
	} {
		r.git("config", setting[0], setting[1])
	}

	wantCommits(t, read(t, r.dir, 6), map[string]int{"main.go": 1, "server.go": 1, "internal/a/store.go": 1})
}

func wantPairs(t *testing.T, history churn.History, want ...churn.Pair) {
	t.Helper()
	if !slices.Equal(history.Pairs, want) {
		t.Errorf("pairs = %+v, want %+v", history.Pairs, want)
	}
}

func TestFilesThatChangedTogetherInThreeCommitsAreAPairWithItsRatio(t *testing.T) {
	r := historyOf(t,
		on(daysAgo(20), "a.go", "b.go", "rare.go", "a_test.go"),
		on(daysAgo(19), "a.go", "b.go", "rare.go", "a_test.go"),
		on(daysAgo(18), "a.go", "b.go", "a_test.go"),
		on(daysAgo(17), "b.go"), on(daysAgo(16), "a.go"), on(daysAgo(15), "a.go"))

	history := read(t, r.dir, 6)

	// a.go changed in 5 commits and b.go in 4: the ratio is to the smaller of the two.
	wantPairs(t, history, churn.Pair{First: "a.go", Second: "b.go", Commits: 3, Ratio: 0.75})
}

func TestAPairIsStrongFromHalfOfTheCommitsOfItsLessChangedFile(t *testing.T) {
	for ratio, want := range map[float64]bool{0.49: false, 0.5: true, 1: true} {
		if got := (churn.Pair{Ratio: ratio}).IsStrong(); got != want {
			t.Errorf("a pair with the ratio %v is strong: %v, want %v", ratio, got, want)
		}
	}
}

// Each case has a directory of its own in one repository, and its own commits.
func TestACommitOfMoreThanFiftyGoFilesCountsForEachFileAndForNoPair(t *testing.T) {
	cases := map[string]struct{ files, testFiles, pairs int }{
		"50":                {files: 50, testFiles: 0, pairs: 50 * 49 / 2},
		"51":                {files: 51, testFiles: 0, pairs: 0},
		"50, some of tests": {files: 30, testFiles: 20, pairs: 30 * 29 / 2},
		"55, some of tests": {files: 30, testFiles: 25, pairs: 0},
	}
	in := caseDirectories(cases)
	var commits []made
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		test := cases[name]
		changed := []string{"README.md"} // not a Go file: it never counts for the limit
		for i := range test.files {
			changed = append(changed, fmt.Sprintf("file%d.go", i))
		}
		for i := range test.testFiles {
			changed = append(changed, fmt.Sprintf("file%d_test.go", i))
		}
		for day := range 3 {
			commits = append(commits, on(daysAgo(9-day), in[name](changed...)...))
		}
	}

	history := read(t, historyOf(t, commits...).dir, 6)

	for name, test := range cases {
		directory := in[name]("")[0]
		if filesBelow(history, directory) != test.files || history.Commits[directory+"/file0.go"] != 3 {
			t.Errorf("3 commits of %d files and %d test files gave the commits %v, want 3 for each file and no test file",
				test.files, test.testFiles, history.Commits)
		}
		got := 0
		for _, pair := range history.Pairs {
			if path.Dir(pair.First) == directory && path.Dir(pair.Second) == directory {
				got++
			}
		}
		if got != test.pairs {
			t.Errorf("3 commits of %d files and %d test files gave %d pairs, want %d", test.files, test.testFiles, got, test.pairs)
		}
	}
}

func TestThePairsComeInTheSameOrderOnEveryRun(t *testing.T) {
	var commits []made
	for day := range 4 {
		commits = append(commits, on(daysAgo(30-day), "y.go", "x.go"))
	}
	// Of so many pairs that only their names tell apart, no two orders of a map are likely to be the same.
	const alike = 8
	var together []string
	for i := range alike {
		together = append(together, fmt.Sprintf("b%d.go", alike-i))
	}
	for day := range 3 {
		commits = append(commits, on(daysAgo(20-day), together...), on(daysAgo(10-day), "m.go", "a.go"))
	}
	r := historyOf(t, append(commits, on(daysAgo(5), "a.go"), on(daysAgo(4), "m.go"))...)
	order := filepath.Join(t.TempDir(), "order")
	if err := os.WriteFile(order, []byte("y.go\nm.go\nb8.go\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.git("config", "diff.orderFile", order)

	want := []churn.Pair{{First: "x.go", Second: "y.go", Commits: 4, Ratio: 1}}
	for i := range alike {
		for j := i + 1; j < alike; j++ {
			want = append(want, churn.Pair{First: fmt.Sprintf("b%d.go", i+1), Second: fmt.Sprintf("b%d.go", j+1), Commits: 3, Ratio: 1})
		}
	}
	want = append(want, churn.Pair{First: "a.go", Second: "m.go", Commits: 3, Ratio: 0.75})

	place := located(t, r.dir)
	for range 10 {
		history, err := place.Read(6, present, everything)
		if err != nil {
			t.Fatal(err)
		}
		wantPairs(t, history, want...)
	}
}

func wantFailure(t *testing.T, path string, want error, message string) {
	t.Helper()
	history, err := located(t, path).Read(6, present, everything)
	for _, kind := range []error{churn.ErrNoRepository, churn.ErrNoGit, churn.ErrGitFailed} {
		if got := errors.Is(err, kind); got != (kind == want) {
			t.Errorf("the error %q is %q: %v, want %v", err, kind, got, kind == want)
		}
	}
	if err == nil || !strings.Contains(err.Error(), message) {
		t.Errorf("the error is %q, want it to contain %q", err, message)
	}
	if !reflect.DeepEqual(history, churn.History{}) {
		t.Errorf("the failure %q came with the history %+v, want none", err, history)
	}
}

func TestAPathOutsideOfARepositoryIsSaidSo(t *testing.T) {
	isolateGit(t)
	directory := t.TempDir()

	wantFailure(t, directory, churn.ErrNoRepository, directory+" is not inside a git repository")

	turned := filepath.Join(directory, "turned\u202e")
	if err := os.Mkdir(turned, 0o750); err != nil {
		t.Fatalf("%q", err)
	}
	wantFailure(t, turned, churn.ErrNoRepository, strconv.Quote(turned)+" is not inside a git repository")

	t.Chdir(directory)
	wantFailure(t, ".", churn.ErrNoRepository, located(t, directory).Directory+" is not inside a git repository") // a dot tells nothing

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(directory, link); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
	wantFailure(t, link, churn.ErrNoRepository, link+" is not inside a git repository") // and not where it leads
}

func TestAGitThatIsNotInstalledIsSaidSo(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go")
	t.Setenv("PATH", t.TempDir())

	wantFailure(t, r.dir, churn.ErrNoGit, "git is not installed")
}

func TestAGitCommandThatFailsIsSaidSoWithTheReasonOfGit(t *testing.T) {
	r := newRepository(t) // with no commit, there is nothing to list
	command := exec.Command("git", "rev-list", "HEAD", "--")
	command.Dir = r.dir
	reason, err := command.CombinedOutput()
	if err == nil {
		t.Fatalf("git rev-list of a repository with no commit did not fail, and wrote %q", reason)
	}

	wantFailure(t, r.dir, churn.ErrGitFailed, strings.Join(strings.Fields(string(reason)), " "))
}

func TestARepositoryThatGitCannotReadIsNotTakenForADirectoryWithoutOne(t *testing.T) {
	for name, damage := range map[string]func(r repository){
		"a format of the future":       func(r repository) { r.git("config", "core.repositoryFormatVersion", "99") },
		"a repository said to be bare": func(r repository) { r.git("config", "core.bare", "true") },
		"a worktree with its data gone": func(r repository) {
			if err := os.RemoveAll(filepath.Join(r.dir, ".git")); err != nil {
				r.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(r.dir, ".git"), []byte("gitdir: gone\n"), 0o600); err != nil {
				r.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepository(t)
			r.commitChange(daysAgo(9), "internal/a/store.go")
			damage(r)

			wantFailure(t, r.dir, churn.ErrGitFailed, "")
			wantFailure(t, filepath.Join(r.dir, "internal", "a"), churn.ErrGitFailed, "")
			t.Chdir(filepath.Join(r.dir, "internal", "a"))
			wantFailure(t, ".", churn.ErrGitFailed, "")
		})
	}
}

func TestALinkIntoARepositoryThatGitCannotReadIsNotTakenForADirectoryWithoutOne(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "internal/a/store.go")
	r.git("config", "core.repositoryFormatVersion", "99")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Join(r.dir, "internal"), link); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}

	wantFailure(t, link, churn.ErrGitFailed, "")
}

func TestABareRepositoryIsNotTakenForADirectoryWithoutOne(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go")
	bare := filepath.Join(t.TempDir(), "bare")
	r.git("clone", "--quiet", "--bare", r.dir, bare)

	wantFailure(t, bare, churn.ErrGitFailed, "")
}

func TestTheReasonOfAFailureDoesNotDependOnTheWordsOfGit(t *testing.T) {
	isolateGit(t)
	directory := t.TempDir()
	replaceGit(t, saysInOtherWords)

	wantFailure(t, directory, churn.ErrNoRepository, "is not inside a git repository")
}

func TestAHistoryThatBreaksInTheMiddleGivesNoPartOfIt(t *testing.T) {
	r := newRepository(t)
	for day := range 4 {
		r.commitChange(daysAgo(9-day), "main.go")
	}
	lost := r.git("rev-parse", "HEAD~2^{tree}")
	if err := os.Remove(filepath.Join(r.dir, ".git", "objects", lost[:2], lost[2:])); err != nil {
		t.Fatal(err)
	}

	wantFailure(t, r.dir, churn.ErrGitFailed, "")
}

func TestANegativeNumberOfMonthsIsAnError(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go")

	history, err := located(t, r.dir).Read(-1, present, everything)

	if err == nil || !strings.Contains(err.Error(), "-1 months") {
		t.Errorf("the error is %v, want one that names the -1 months", err)
	}
	if !reflect.DeepEqual(history, churn.History{}) {
		t.Errorf("a negative number of months gave the history %+v, want none", history)
	}
}

func TestAPathThatDoesNotExistIsNotAFailureOfGit(t *testing.T) {
	_, err := churn.Locate(filepath.Join(t.TempDir(), "nothing"))

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the error is %v, want one that says that the path does not exist", err)
	}
}

func TestWhatIsNoPartOfTheProjectIsAsIfNoCommitHadChangedIt(t *testing.T) {
	var others []string
	for i := range 51 { // more than the directories, and than the files or the tests, of a commit that ties files
		others = append(others, fmt.Sprintf("other/d%d/o.go", i), fmt.Sprintf("other/d%d/o_test.go", i))
	}
	and := func(files ...string) []string { return slices.Concat(others, files) }
	r := historyOf(t, on(daysAgo(12), and("a/a.go", "b/b.go")...), on(daysAgo(11), and("a/a.go", "b/b.go")...), on(daysAgo(10), and("a/a.go", "b/b.go")...),
		on(daysAgo(8), others...))
	asked := map[string]int{}
	place := located(t, r.dir)
	partOf := func(directory string) churn.Part {
		asked[directory]++
		if strings.HasPrefix(directory, filepath.Join(place.Directory, "other")+string(filepath.Separator)) {
			return churn.NoPart
		}
		return churn.OfProduct
	}

	history, err := place.Read(6, present, partOf)

	if err != nil {
		t.Fatal(err)
	}
	if history.Counted != 3 || len(history.Pairs) != 1 || history.Wide != 0 || len(history.WideDirectoryCommits) != 0 {
		t.Errorf("the history is %+v, want three commits that are counted, none that is wide and one pair", history)
	}
	if want := map[string]int{"a": 3, "b": 3}; !maps.Equal(history.DirectoryCommits, want) || len(history.Commits) != 2 {
		t.Errorf("the history is %+v, want the commits of a and b", history)
	}
	for directory, times := range asked {
		if times != 1 {
			t.Errorf("%s was asked for %d times, want once", directory, times)
		}
	}
}

func TestTheCommitsOfADirectoryAreCountedByWhatElseTheyChanged(t *testing.T) {
	r := historyOf(t,
		on(daysAgo(9), "a/one.go", "a/two.go", "b/one.go", "b/two.go"),
		on(daysAgo(8), "a/one.go", "b/one.go", "c/one.go"),
		on(daysAgo(7), "a/one.go", "a/sql/one.go", "d/one_test.go", "d/notes.md"),
		on(daysAgo(6), "b/one.go", "c/one.go"),
		on(daysAgo(5), append(inDirectories(8, "one.go"), "a/one.go", "b/one.go")...)) // a wide one
	history := read(t, r.dir, 6)

	for directory, want := range map[string]map[string]int{
		"a": {"b": 2, "c": 1, "a/sql": 1}, "c": {"a": 1, "b": 2}, "d": {}, "internal/p0": {},
	} {
		if got := history.ChangedWith(directory); !maps.Equal(got, want) {
			t.Errorf("the commits of %s changed others as in %v, want %v", directory, got, want)
		}
	}
}

// Go never builds a file whose name starts with "_" or ".", wherever it is.
func TestAFileThatGoIgnoresIsNoPartOfTheHistory(t *testing.T) {
	var ignored []string
	for i := range churn.MaxDirectories + 1 { // 54 files, which is more than a commit that ties any has
		for _, name := range []string{"_draft.go", "_more.go", ".#lock.go", ".x.go", "_old_test.go", ".y_test.go"} {
			ignored = append(ignored, fmt.Sprintf("d%d/%s", i, name))
		}
	}
	and := func(files ...string) []string { return slices.Concat(ignored, files) }

	history := read(t, historyOf(t, on(daysAgo(12), and("a/a.go", "b/b.go")...), on(daysAgo(11), and("a/a.go", "b/b.go")...),
		on(daysAgo(10), and("a/a.go", "b/b.go")...), on(daysAgo(8), ignored...)).dir, 6)

	if history.Counted != 3 || history.Wide != 0 || len(history.Pairs) != 1 || !maps.Equal(history.DirectoryCommits, map[string]int{"a": 3, "b": 3}) || len(history.Commits) != 2 {
		t.Errorf("the history is %+v, want three commits of a and b, which change together", history)
	}
}
