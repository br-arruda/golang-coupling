package analysis_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
)

// worktreeOf checks out a revision beside the repository, as a project does to prepare one.
func worktreeOf(t *testing.T, repository, revision string) string {
	t.Helper()
	base := filepath.Join(realDirectory(t), "base")
	git(t, repository, "worktree", "add", "--quiet", "--detach", base, revision)
	return base
}

// readFrom looks for a revision that was prepared in a directory.
func readFrom(t *testing.T, options analysis.Options, revision, prepared string) error {
	t.Helper()
	found, err := analysis.RevisionOf(options, revision)
	if err != nil {
		t.Fatal(err)
	}
	return found.ReadFrom(prepared)
}

func TestARevisionIsReadWithTheCodeThatTheProjectGeneratedForIt(t *testing.T) {
	t.Parallel()
	uses := func(body string) string {
		return "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Do(set func(any)) { " + body + " }\n"
	}
	const kept = "package gen\n\nvar B int\n\ntype C struct{}\n"
	// Each is a use of what the generated file of the revision had, and is gone.
	for name, use := range map[string]string{
		"the address of a value given away": "set(&gen.Desc)", "a method of the value of a variable": "gen.GroupVersion.Kind(\"x\")", "a method of a constant": "_ = gen.A.String()",
		"a field of a variable": "_ = gen.Desc.Name", "a method of a type by its name": "_ = (*gen.C).Get", "a write": "gen.Desc.Name = \"x\"",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const made = "package gen\n\ntype D struct{ Name string }\n\nfunc (D) Kind(string) {}\n\ntype E int\n\nfunc (E) String() string { return \"\" }\n\n" +
				"const A E = 1\n\nvar Desc, GroupVersion D\n\nfunc (*C) Get() {}\n"
			files := map[string]string{"go.mod": "module example.com/shop\n", ".coupling.toml": "[subdomains]\ncore = ['**']\n", "gen/kept.go": kept, "web/web.go": uses(use)}
			told := map[string]string{}
			for _, way := range everyWay {
				files[".gitignore"] = way.ignored("*.pb.go") + "\n"
				repository := repositoryOf(t, files)
				if way.name == "in git" {
					write(t, filepath.Join(repository, "gen", "x.pb.go"), made)
					git(t, repository, "add", "--all")
					git(t, repository, "commit", "--quiet", "--message", "the generated code")
				}
				base := ""
				if way.isPrepared {
					base = worktreeOf(t, repository, "HEAD")
					write(t, filepath.Join(base, "gen", "x.pb.go"), made)
				}
				if err := os.RemoveAll(filepath.Join(repository, "gen", "x.pb.go")); err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(repository, "web", "web.go"), uses("gen.B = 1"))

				now, then, changed, note := comparedFrom(t, repository, "HEAD", base)

				changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)
				told[way.name] = fmt.Sprintf("%+v", changed)
				if lacks := noteNamed(then.Manifest, "names-not-at-the-revision"); (lacks != "") != way.isIgnored {
					t.Errorf("%s, the note is %q", way.name, lacks)
				}
				if way.isPrepared {
					wantNote(t, note, "1 file that the revision does not have was read as part of it from "+base+", which the project prepared: gen/x.pb.go.")
				}
			}
			if told["ignored, and prepared"] != told["in git"] {
				t.Errorf("the comparison is\n%s\nand, with the generated code in git,\n%s", told["ignored, and prepared"], told["in git"])
			}
		})
	}
}

// A copy of a checkout with no change is the revision with all that git does not have, so that nothing changed.
func TestWhateverAnAnalysisOfNowReadsIsReadOfAPreparedRevision(t *testing.T) {
	t.Parallel()
	repository := everyInput(t, true)
	base := filepath.Join(filepath.Dir(repository), "base")
	if err := os.CopyFS(base, os.DirFS(repository)); err != nil {
		t.Fatal(err)
	}
	before := stateOf(t, base)

	_, _, note := wantNoChangeFrom(t, repository, base, 2)
	wantNoChangeFrom(t, filepath.Join(repository, "web"), base, 0)
	wantNoChangeFrom(t, filepath.Join(repository, "tool"), base, 0)

	const want = " files that the revision does not have were read as part of it from "
	if !strings.Contains(note, want+base) || !strings.HasSuffix(note, "1 outside the repository (../../go.mod).") {
		t.Errorf("the note is %q, want one with %q and with the module above the repository", note, want+base)
	}
	if after := stateOf(t, base); !maps.Equal(after, before) {
		t.Errorf("the files of the directory were\n%v\nand are\n%v", before, after)
	}
}

func TestNothingOfTheCheckoutIsAddedToAPreparedRevision(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "web/web.go": writesTheGenerated, ".gitignore": "/gen/\n"})
	write(t, filepath.Join(repository, "gen", "gen.go"), "package gen\n\nvar X int\n")
	base := worktreeOf(t, repository, "HEAD")

	now, then, _, note := comparedFrom(t, repository, "HEAD", base)

	if got := len(then.Project.Packages()); got != 1 || note != "" {
		t.Errorf("the revision has %d packages with the note %q, want only what was prepared", got, note)
	}
	// The project forgot its generator there: that is told, and nothing is new for it.
	changed := balance.Compare(then.Report, now.Report).SetAside(then.Unsure, then.Project, now.Project, now.Limits)
	lacks := noteNamed(then.Manifest, "names-not-at-the-revision")
	if len(changed.New) != 0 || len(changed.NotCompared) != 1 || !strings.Contains(lacks, "(./gen)") || strings.Contains(lacks, "--baseline-tree") {
		t.Errorf("the comparison is %+v with the note %q, want one issue that is not compared", changed, lacks)
	}
	write(t, filepath.Join(base, "gen", "gen.go"), "package gen\n\nvar X int\n")
	wantNoChangeFrom(t, repository, base, 1)
}

// A project may keep what it downloads or builds in a directory that no analysis goes through, and may import a package of one.
func TestOfTheDirectoriesThatTheSearchPassesOverOnlyWhatIsImportedIsReadOfAPreparedRevision(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", ".gitignore": "_gen/\n.cache/\nvendor/\n",
		"web/web.go": "package web\n\nimport \"example.com/shop/_gen/x\"\n\nfunc Set() { x.X = 1 }\n",
	})
	base := worktreeOf(t, repository, "HEAD")
	for _, root := range []string{repository, base} {
		write(t, filepath.Join(root, "_gen", "x", "x.go"), "package x\n\nvar X int\n")
		write(t, filepath.Join(root, ".cache", "mod", "y.go"), "package y\n")
		write(t, filepath.Join(root, "vendor", "example.org", "z", "z.go"), "package z\n")
	}

	_, _, note := wantNoChangeFrom(t, repository, base, 1)

	wantNote(t, note, "1 file that the revision does not have was read as part of it from "+base+", which the project prepared: _gen/x/x.go.")
}

func TestOnlyTheRevisionMayBePrepared(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "web/web.go": "package web\n", "a.go": "package shop\n", "README.md": "Shop.\n"})
	git(t, repository, "tag", "v1")
	write(t, filepath.Join(repository, "new.go"), "package shop\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a change")
	v1, head := objectOf(t, repository, "v1")[:12], objectOf(t, repository, "HEAD")[:12]
	in := realDirectory(t)
	file := filepath.Join(in, "file")
	write(t, file, "")
	differs, inside := worktreeOf(t, repository, "v1"), filepath.Join(repository, "base")
	write(t, filepath.Join(differs, "a.go"), "package other\n")
	write(t, filepath.Join(differs, "README.md"), "Other.\n")
	if err := os.RemoveAll(filepath.Join(differs, "web")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(inside, "x"), "")
	const hint = ". It may have other files, as the code that is generated, and none of the revision may differ"
	for directory, want := range map[string]string{
		filepath.Join(in, "none"):         "cannot be read: " + fs.ErrNotExist.Error(),
		file:                              "is a file, and not where the revision v1 was prepared",
		repository:                        "is the checkout that is compared with the revision v1: prepare that one in another directory",
		inside:                            "is in the analyzed one, where its packages are read as those of now: prepare the revision outside it",
		worktreeOf(t, repository, "HEAD"): "has the commit " + head + " checked out, and the revision v1 is " + v1,
		differs:                           "is not the revision v1: 1 file is missing (web/web.go) and 2 files are not as git has them (README.md, a.go) there" + hint,
		directoryOf(t, map[string]string{"a.go": "package shop\n", "go.mod": "module example.com/shop\n", "README.md": "Shop.\n"}): "is not the revision v1: 1 file is missing (web/web.go) there" + hint,
	} {
		if err := readFrom(t, analysis.Options{Path: repository}, "v1", directory); err == nil || err.Error() != "the directory "+directory+" "+want {
			if want != "cannot be read: "+fs.ErrNotExist.Error() || !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the error of %s is\n%v, want\n%s", directory, err, want)
			}
		}
	}
	if err := readFrom(t, analysis.Options{Path: repository}, "v1", worktreeOf(t, repository, "v1")); err != nil {
		t.Errorf("the revision checked out is refused: %v", err)
	}
}

// What the checkout does not have is on neither side, and what it has has to be on both.
func TestTheSubmodulesOfAPreparedRevisionAreThoseOfTheCheckout(t *testing.T) {
	t.Parallel()
	update := []string{"-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init", "--recursive"}
	repository := shopBuiltWithSubmodules(t)
	clone := checkoutOf(t, repository)
	base := worktreeOf(t, clone, "HEAD")

	wantNoChangeFrom(t, clone, base, 0)
	git(t, base, update...)
	_, then, note := wantNoChangeFrom(t, clone, base, 0)
	if got := submodulesNote(then.Manifest); !strings.HasPrefix(got, "1 submodule (lib) with which the project is built is not checked out, ") {
		t.Errorf("the note of the submodules is %q, want that of now", got)
	}
	wantNote(t, note, "")

	git(t, clone, update[:len(update)-1]...) // without the one that is in it
	wantNoChangeFrom(t, clone, base, 0)
	git(t, clone, update...)
	_, _, note = wantNoChangeFrom(t, clone, base, 1)
	wantNote(t, note, "")

	bare := worktreeOf(t, clone, "HEAD")
	options := analysis.Options{Path: clone, Present: present}
	found, err := analysis.RevisionOf(options, "HEAD")
	if err == nil {
		err = found.ReadFrom(bare)
	}
	if err != nil {
		t.Fatal(err)
	}
	_, err = found.Run(realDirectory(t), run(t, options))
	want := "the directory " + bare + " does not have what the checkout has of 1 submodule (lib): check out the same there, as with `git submodule update --init --recursive`"
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("the error is %v, want %s", err, want)
	}
}

func TestWhatASparseCheckoutLeavesOutIsNotReadOfAPreparedRevision(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, shopOfParts(together(partOfTheShop, map[string]string{"gone/gone.go": "package gone\n"})))
	clone := sparseShop(t, repository, "core", "p1")
	whole := filepath.Join(realDirectory(t), "base")
	git(t, clone, "clone", "--quiet", "--no-local", ".", whole)

	now, then, note := wantNoChangeFrom(t, clone, whole, 0)

	wantNote(t, note, "")
	if len(then.Manifest.Notes) == 0 || !reflect.DeepEqual(then.Manifest, now.Manifest) {
		t.Errorf("not analyzed is\n%+v\nwant what is not of now\n%+v", then.Manifest, now.Manifest)
	}

	// Nothing now says that a file which is gone would be left out.
	git(t, clone, "rm", "--quiet", "--sparse", "gone/gone.go")
	_, then, _, note = comparedFrom(t, clone, "HEAD", whole)
	if wantNote(t, note, ""); len(then.Project.Packages()) != 3 {
		t.Errorf("the packages of the revision are %v, want those of the checkout", then.Project.Packages())
	}
}

func TestAFileOfWhichOnlyAFilterTellsWhetherItIsTheOneOfTheRevisionIsTold(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n", "word.secret": "WORD\n", ".gitattributes": "*.secret filter=secret\n"})
	git(t, repository, "config", "filter.secret.clean", "tr a-z A-Z")
	base := directoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n", "word.secret": "word\n", ".gitattributes": "*.secret filter=secret\n"})

	_, then, _ := wantNoChangeFrom(t, repository, base, 0)

	want := "Whether 1 file of the revision (word.secret) in " + base + " is as git has it is not known, as only a filter of git, which is not started, would tell: what was committed was read."
	wantNote(t, noteNamed(then.Manifest, "prepared-not-known"), want)
}

func TestADirectoryThatGitCannotReadIsNoPreparedRevision(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n"})
	broken := directoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n", ".git": "gitdir: gone\n"})

	if err := readFrom(t, analysis.Options{Path: repository}, "HEAD", broken); !errors.Is(err, churn.ErrGitFailed) {
		t.Errorf("the error is %v, want that of git", err)
	}
}
