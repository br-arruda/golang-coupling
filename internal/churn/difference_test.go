package churn_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/gittest"
	"github.com/br-arruda/golang-coupling/internal/nametest"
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
		line := strings.TrimSpace(fmt.Sprintf("%s %s %s %s", each.Path, sides[each.Before], sides[each.After], each.Special))
		if each.MayBeSame {
			line += " or the same"
		}
		told = append(told, line)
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

// Git takes the kind of a path from the disk where a checkout has links. Where core.symlinks is false, as on Windows, a link
// is written as a file, so there git takes a file in the place of a link for that link, and would commit it as one.
func TestTheLinksAndTheSubmodulesThatDifferAreToldAsSuch(t *testing.T) {
	for hasLinks, want := range map[string]map[string][]string{
		"true":  {"v1": {"lib - is submodule"}, "v2": {"a.go is is link"}},
		"false": {"v1": {"a.go is is link", "lib - is submodule"}, "v2": {"a.go is is link"}},
	} {
		t.Run("with core.symlinks "+hasLinks, func(t *testing.T) {
			r := newRepository(t)
			r.git("config", "core.symlinks", hasLinks)
			names := gittest.Import(t, r.dir,
				gittest.Commit{At: daysAgo(9), Files: map[string]string{"a.go": oneMoreLine("a.go"), "to.go": oneMoreLine("to.go")}},
				gittest.Commit{At: daysAgo(8), Links: map[string]string{"a.go": oneMoreLine("to.go")}, Submodules: map[string]string{"lib": strings.Repeat("1", 40)}})
			r.git("tag", "v1", names[0])
			r.git("tag", "v2", names[1])
			r.git("read-tree", "v2")
			r.change("a.go", "to.go")                                            // a file, as it was at v1
			if err := os.Mkdir(filepath.Join(r.dir, "lib"), 0o750); err != nil { // as git leaves one that nobody asked for
				t.Fatal(err)
			}

			for revision, want := range want {
				if got := differences(t, r, revision); !slices.Equal(got, want) {
					t.Errorf("from %s the working tree differs in %q, want %q", revision, got, want)
				}
			}
		})
	}
}

func TestALinkThatTheCheckoutWroteAsAFileDiffersOnlyWhenItWasChangedAndIsStillALink(t *testing.T) {
	r := newRepository(t)
	r.write("a.go", "package a\n")
	r.write("target", "a.go")
	r.git("add", "a.go")
	r.git("update-index", "--add", "--cacheinfo", "120000,"+r.git("hash-object", "-w", "target")+",link.go")
	r.git("commit", "--quiet", "--message", "a link")
	checkout := r.clone("--config", "core.symlinks=false")
	if text := filesIn(t, checkout.dir)["link.go"]; text != "a.go" {
		t.Fatalf("the checkout has %q in the place of the link, want a file that says where it leads", text)
	}

	if got := differences(t, checkout, "HEAD"); len(got) != 0 {
		t.Errorf("a checkout with no change differs in %q", got)
	}
	checkout.write("link.go", "package a\n\nvar B int\n")
	if got, want := differences(t, checkout, "HEAD"), []string{"link.go is is link"}; !slices.Equal(got, want) {
		t.Errorf("the working tree differs in %q, want %q", got, want)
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
	same, changed := "a/\"same\" \\n\nof all.go", "a/\"changed\" \\n\nof all.go"
	nametest.Need(t, same, changed)
	r := newRepository(t)
	r.commitChange(daysAgo(9), same, changed)
	r.change(changed)
	if err := os.Chtimes(filepath.Join(r.dir, same), present, present); err != nil {
		t.Fatalf("%q", err)
	}

	if got, want := differences(t, r, "HEAD"), []string{changed + " is is"}; !slices.Equal(got, want) {
		t.Errorf("the working tree differs in %q, want %q", got, want)
	}
}

// A checkout may write a file otherwise than it was committed, as with the ends of lines of Windows.
func TestAFileThatOnlyTheCheckoutWritesOtherwiseIsTheSame(t *testing.T) {
	for attributes, convertsAll := range map[string]string{"*.go text eol=crlf\n": "false", "# none\n": "true"} {
		r := newRepository(t)
		r.write("a.go", "package a\n")
		r.write("b.go", "package b\n")
		r.write("notes", "a line\n")
		r.write(".gitattributes", attributes+"notes text\n")
		r.commit(daysAgo(9))
		r.git("config", "core.autocrlf", convertsAll)
		r.write("a.go", "package a\r\n")
		r.write("b.go", "package b\r\n\r\nvar B int\r\n")
		r.write("notes", "a line\r\n")

		if got, want := differences(t, r, "HEAD"), []string{"b.go is is"}; !slices.Equal(got, want) {
			t.Errorf("with core.autocrlf %s and the attributes %q, the working tree differs in %q, want %q", convertsAll, attributes, got, want)
		}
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
