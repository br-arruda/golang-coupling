package churn_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// temporaryIn makes this the temporary directory of the system.
func temporaryIn(t *testing.T, directory string) {
	t.Helper()
	for _, variable := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(variable, directory)
	}
}

func wantLeft(t *testing.T, directory string, want int) {
	t.Helper()
	if left, err := os.ReadDir(directory); err != nil || len(left) != want {
		t.Errorf("%v is among the temporary files (error %v), want %d entries", left, err, want)
	}
}

func TestAllThatIsWrittenOutsideTheRepositoryIsInOneDirectoryThatIsThereWhileItHasSomething(t *testing.T) {
	system := t.TempDir()
	temporaryIn(t, system)
	for range 2 {
		first, removeFirst, err := churn.Temporary("one")
		if err != nil {
			t.Fatal(err)
		}
		second, removeSecond, err := churn.Temporary("other")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(first, "file"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if first == second || filepath.Dir(first) != filepath.Dir(second) {
			t.Errorf("the two are %s and %s, want two in the same directory", first, second)
		}
		wantLeft(t, system, 1)
		if err := removeFirst(); err != nil {
			t.Error(err)
		}
		wantLeft(t, filepath.Dir(second), 1)
		if err := removeSecond(); err != nil {
			t.Error(err)
		}
		wantLeft(t, system, 0)
	}

	if _, _, err := churn.Temporary("left behind"); err != nil {
		t.Fatal(err)
	}
	if err := churn.RemoveTemporary(); err != nil {
		t.Error(err)
	}
	wantLeft(t, system, 0)
	temporaryIn(t, filepath.Join(system, "none"))
	if _, _, err := churn.Temporary("one"); err == nil {
		t.Error("where the system has no temporary directory there is no error")
	}
}

// Git runs in the directory of the repository, from which a relative path leads elsewhere.
func TestTheTemporaryDirectoryOfTheSystemMayBeGivenByARelativePath(t *testing.T) {
	r := sparseIndex(manyFiles(t), "a")
	_, want, err := churn.NotCheckedOut(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	here := t.TempDir()
	t.Chdir(here)
	temporaryIn(t, ".")

	_, got, err := churn.NotCheckedOut(r.dir)

	if err != nil || !slices.Equal(got.Files, want.Files) || len(want.Files) == 0 {
		t.Errorf("not in the checkout are %q (error %v), want %q", got.Files, err, want.Files)
	}
	wantLeft(t, here, 0)
}

func TestATemporaryDirectoryOfTheSystemThatIsNotThereIsNamedAsThat(t *testing.T) {
	system := filepath.Join(t.TempDir(), "gone")
	temporaryIn(t, system)

	_, _, err := churn.Temporary("copy")

	if want := "nothing can be written in the temporary directory " + system + ": "; err == nil || !strings.HasPrefix(err.Error(), want) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the error is %v, want one that starts with %q", err, want)
	}
}
