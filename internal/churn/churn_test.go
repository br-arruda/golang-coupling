package churn_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

func read(t *testing.T, path string, months int) churn.History {
	t.Helper()
	history, err := churn.Read(path, months)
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
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go", "internal/a/store.go", "internal/a/store_test.go", "README.md", "gopher.go.txt")
	r.commitChange(daysAgo(8), "internal/a/store.go", "internal/a/store_test.go")
	r.commitChange(daysAgo(7), "internal/a/store.go", "pkg/with space/é.go")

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
	r := newRepository(t)
	r.commitChange(daysAgo(9), "internal/a/store.go", "pkg/x/internal/a/store.go")
	r.commitChange(daysAgo(8), "pkg/x/internal/a/store.go")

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

func TestTheRepositoryIsTheOneOfThePathAlsoInsideAHookOfAnother(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go")
	other := newRepository(t)
	other.commitChange(daysAgo(9), "other.go")
	t.Setenv("GIT_DIR", filepath.Join(other.dir, ".git"))
	t.Setenv("GIT_WORK_TREE", other.dir)

	wantCommits(t, read(t, r.dir, 6), map[string]int{"main.go": 1})
}

func TestOnlyTheCommitsOfTheWindowCount(t *testing.T) {
	r := newRepository(t)
	now := time.Now()
	r.commitChange(now.AddDate(0, -7, 0), "main.go")
	r.commitChange(now.AddDate(0, -5, 0), "main.go")
	r.commitChange(now.AddDate(0, -1, 0), "main.go")

	for months, want := range map[int]int{8: 3, 6: 2, 2: 1, 0: 2} {
		if got := read(t, r.dir, months).Commits["main.go"]; got != want {
			t.Errorf("in a window of %d months, main.go has %d commits, want %d", months, got, want)
		}
	}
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

func TestTheSettingsOfGitDoNotChangeWhatIsRead(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "main.go", "internal/a/store.go")
	r.commitSigned(daysAgo(8), "main.go")
	for _, setting := range [][2]string{
		{"log.showRoot", "false"},
		{"log.showSignature", "true"},
		{"log.follow", "true"},
		{"diff.relative", "true"},
		{"color.ui", "always"},
	} {
		r.git("config", setting[0], setting[1])
	}

	wantCommits(t, read(t, r.dir, 6), map[string]int{"main.go": 2, "internal/a/store.go": 1})
}
