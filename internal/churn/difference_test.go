package churn_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// differences gives what the working tree has otherwise than the revision, each file in a line with the sides that have it.
func differences(t *testing.T, r repository, revision string) []string {
	t.Helper()
	found, err := revisionOf(t, r.dir, revision).Differences()
	if err != nil {
		t.Fatal(err)
	}
	var told []string
	for _, each := range found {
		sides := map[bool]string{true: "is", false: "-"}
		told = append(told, strings.TrimSpace(fmt.Sprintf("%s %s %s %s", each.Path, sides[each.Before], sides[each.After], each.Special)))
	}
	return told
}

func TestTheWorkingTreeDiffersInWhatIsStagedInWhatIsNotAndInTheNewFiles(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "same.go", "touched.go", "a/changed.go", "a/staged.go", "a/both.go", "a/gone.go", "a/removed.go",
		"a/moved.go", "a/kept.go", "a/file", "README.md", ".gitignore")
	r.write(".gitignore", "ignored.go\n")
	r.commit(daysAgo(8))
	r.git("tag", "v1")
	if got := differences(t, r, "v1"); len(got) != 0 {
		t.Errorf("a clean tree differs in %q, want nothing", got)
	}
	r.commitChange(daysAgo(7), "a/committed.go")
	r.change("a/changed.go", "a/staged.go", "a/both.go", "README.md", "new/with space é.go", "ignored.go")
	r.git("add", "a/staged.go", "a/both.go")
	r.change("a/both.go")
	r.git("rm", "--quiet", "a/gone.go")
	r.git("rm", "--quiet", "--cached", "a/kept.go")
	r.git("mv", "a/moved.go", "a/to.go")
	if err := errors.Join(os.Remove(filepath.Join(r.dir, "a", "removed.go")), os.Remove(filepath.Join(r.dir, "a", "file")), os.Chtimes(filepath.Join(r.dir, "touched.go"), present, present)); err != nil {
		t.Fatal(err)
	}
	r.change("a/file/in.go")
	before := filesIn(t, r.dir)

	got := differences(t, r, "v1")

	want := []string{
		"README.md is is", "a/both.go is is", "a/changed.go is is", "a/committed.go - is", "a/file is -", "a/file/in.go - is", "a/gone.go is -", "a/moved.go is -",
		"a/removed.go is -", "a/staged.go is is", "a/to.go - is", "new/with space é.go - is",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the working tree differs in\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if after := filesIn(t, r.dir); after[".git/index"] != before[".git/index"] {
		t.Error("git wrote its index")
	}
}

func TestTheLinksAndTheSubmodulesThatDifferAreToldAsSuch(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a.go", "to.go")
	r.git("tag", "v1")
	r.git("rm", "--quiet", "a.go")
	object, commit := r.git("rev-parse", "HEAD:to.go"), r.git("rev-parse", "HEAD")
	r.git("update-index", "--add", "--cacheinfo", "120000,"+object+",a.go")
	r.git("update-index", "--add", "--cacheinfo", "160000,"+commit+",lib")
	r.git("commit", "--quiet", "--message", "a link and a submodule")
	r.git("tag", "v2")
	if err := os.RemoveAll(filepath.Join(r.dir, "a.go")); err != nil {
		t.Fatal(err)
	}
	r.change("a.go")
	if err := os.Mkdir(filepath.Join(r.dir, "lib"), 0o750); err != nil { // as git leaves one that nobody asked for
		t.Fatal(err)
	}

	for revision, want := range map[string]string{"v1": "lib - is submodule", "v2": "a.go is is link"} {
		if got := differences(t, r, revision); !slices.Equal(got, []string{want}) {
			t.Errorf("from %s the working tree differs in %q, want only %q", revision, got, want)
		}
	}
}

func TestAFileOfAMergeThatIsNotSolvedIsToldOnce(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "both.go", "gone.go")
	r.git("branch", "topic")
	r.commitChange(daysAgo(8), "both.go", "gone.go")
	r.git("checkout", "--quiet", "topic")
	r.write("both.go", "package topic\n")
	r.git("rm", "--quiet", "gone.go")
	r.commit(daysAgo(7))
	if err := exec.Command("git", "-C", r.dir, "merge", "--quiet", "main").Run(); err == nil {
		t.Fatal("the merge has no conflict, so this test shows nothing")
	}
	if err := os.Remove(filepath.Join(r.dir, "gone.go")); err != nil {
		t.Fatal(err)
	}

	if got, want := differences(t, r, "main"), []string{"both.go is is", "gone.go is -"}; !slices.Equal(got, want) {
		t.Errorf("the working tree differs in %q, want %q", got, want)
	}
}

func TestAFileWithAnyCharacterInItsNameIsComparedByItsContent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow these names")
	}
	r := newRepository(t)
	same, changed := "a/\"same\" \\n\nof all.go", "a/\"changed\" \\n\nof all.go"
	r.commitChange(daysAgo(9), same, changed)
	r.change(changed)
	if err := os.Chtimes(filepath.Join(r.dir, same), present, present); err != nil {
		t.Fatal(err)
	}

	if got, want := differences(t, r, "HEAD"), []string{changed + " is is"}; !slices.Equal(got, want) {
		t.Errorf("the working tree differs in %q, want %q", got, want)
	}
}

// A checkout may write a file otherwise than it was committed, as with the ends of lines of Windows.
func TestAFileThatOnlyTheCheckoutWritesOtherwiseIsTheSame(t *testing.T) {
	r := newRepository(t)
	r.write("a.go", "package a\n")
	r.write("b.go", "package b\n")
	r.write(".gitattributes", "*.go text eol=crlf\n")
	r.commit(daysAgo(9))
	r.write("a.go", "package a\r\n")
	r.write("b.go", "package b\r\n\r\nvar B int\r\n")

	if got, want := differences(t, r, "HEAD"), []string{"b.go is is"}; !slices.Equal(got, want) {
		t.Errorf("the working tree differs in %q, want %q", got, want)
	}
}

func TestARevisionThatIsNoAncestorIsToldWithTheCommitWhereTheTwoParted(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a.go")
	parted := r.git("rev-parse", "HEAD")
	r.git("branch", "topic")
	r.commitChange(daysAgo(8), "a.go")
	r.git("checkout", "--quiet", "topic")
	r.commitChange(daysAgo(7), "b.go")
	r.git("checkout", "--quiet", "--orphan", "alone")
	r.commitChange(daysAgo(6), "c.go")
	r.git("checkout", "--quiet", "topic")
	for name, want := range map[string]churn.Ancestry{
		"HEAD": {IsAncestor: true, Base: r.git("rev-parse", "HEAD")}, "HEAD~1": {IsAncestor: true, Base: parted}, "main": {Base: parted}, "alone": {},
	} {
		got, err := revisionOf(t, r.dir, name).Ancestry()

		if err != nil || got != want {
			t.Errorf("of %s it is %+v (error %v), want %+v", name, got, err, want)
		}
	}
	shallow := r.clone("--depth=1", "--no-single-branch")
	if got, err := revisionOf(t, shallow.dir, "origin/main").Ancestry(); err != nil || got != (churn.Ancestry{IsCut: true}) {
		t.Errorf("in a shallow clone it is %+v (error %v), want that the history is cut", got, err)
	}
}
