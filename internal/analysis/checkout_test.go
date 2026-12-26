package analysis_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/gittest"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// checkoutOf is a clone of the repository made with these options of git.
func checkoutOf(t *testing.T, repository string, options ...string) string {
	t.Helper()
	clone := filepath.Join(realDirectory(t), "clone")
	git(t, repository, append(append([]string{"clone", "--quiet", "--no-local"}, options...), repository, clone)...)
	return clone
}

// Go cannot build a package with such a file, so what is said of it is true on both sides.
func TestALinkIsUnchangedInACheckoutThatHasNoLinksAndNoChange(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": "package web\n", "gen/gen.go": "package gen\n\nvar X int\n",
		"shared/set.txt": writesTheGenerated, "to-set": "../shared/set.txt", "to-outside": "../../set.go",
	})
	for link, to := range map[string]string{"web/set.go": "to-set", "web/outside.go": "to-outside"} {
		git(t, repository, "update-index", "--add", "--cacheinfo", "120000,"+objectOf(t, repository, "HEAD:"+to)+","+link)
	}
	git(t, repository, "commit", "--quiet", "--message", "links")
	clone := checkoutOf(t, repository, "-c", "core.symlinks=false")

	now, then, _ := wantNoChange(t, clone, 0)
	unread := manifest.Note{Name: "files-unreadable", Text: "2 files (web/outside.go and web/set.go) could not be read or parsed, so the couplings in them are unknown; a gate does not pass on code that could not be read whole.",
		Quoted: `2 files ("web/outside.go" and "web/set.go") could not be read or parsed, so the couplings in them are unknown; a gate does not pass on code that could not be read whole.`, Lacks: "2 file(s) could not be read or parsed"}
	if !slices.Contains(now.Manifest.Notes, unread) || !slices.Equal(then.Manifest.Notes, now.Manifest.Notes) {
		t.Errorf("the notes are\n%+v\nand those of the revision\n%+v\nwant the same, with %+v", now.Manifest.Notes, then.Manifest.Notes, unread)
	}
}

// lookOnlyIn makes the checkout of a clone sparse, with the files of these directories and those directly in the ones above
// them. Before git 2.37 that has to be asked for.
func lookOnlyIn(t *testing.T, clone string, directories ...string) {
	t.Helper()
	git(t, clone, "config", "core.sparseCheckoutCone", "true")
	git(t, clone, append([]string{"sparse-checkout", "set"}, directories...)...)
}

// sparseShop is a sparse checkout, that has only these directories, of a project with a strong coupling between two packages.
func sparseShop(t *testing.T, repository string, directories ...string) string {
	t.Helper()
	clone := checkoutOf(t, repository, "--sparse")
	lookOnlyIn(t, clone, directories...)
	return clone
}

var shopWithACommand = map[string]string{
	"go.mod": "module example.com/shop\n", "cmd/shop/main.go": "package main\n\nfunc main() {}\n",
	"internal/web/web.go":     strings.ReplaceAll(writesTheGenerated, "shop/gen", "shop/internal/gen"),
	"internal/gen/gen.go":     "package gen\n\nvar X int\n",
	"internal/gen/x_test.go":  "package gen\n",
	"internal/out/out.go":     "package out\n",
	"internal/testdata/no.go": "package no\n",
	"docs/guide.md":           "",
	".coupling.toml":          "[analysis]\nexclude = ['internal/out/**']\n[subdomains]\ngeneric = ['**']\n[volatility]\nlow = ['internal/gen']\nhigh = ['gone']\n",
}

func TestTheFilesThatASparseCheckoutLeavesOutAreToldAndKeepTheGradeAtABAtBest(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, shopWithACommand)
	whole := run(t, analysis.Options{Path: repository})

	for _, withoutHistory := range []bool{false, true} {
		got := run(t, analysis.Options{Path: sparseShop(t, repository, "cmd"), WithoutHistory: withoutHistory})

		facts := manifest.Facts{
			NotCheckedOut: []string{"internal/gen/gen.go", "internal/web/web.go"}, Excluded: []string{"internal/out/out.go"},
			Unmatched: []string{"volatility.high: gone"},
		}
		if withoutHistory {
			facts.NoHistory = manifest.TurnedOff
		}
		wantFacts(t, got, facts)
		if cap := "0 internal couplings, and 2 Go file(s) are not in the sparse checkout: "; !strings.HasPrefix(got.Report.Cap(), cap) {
			t.Errorf("the grade %s has the cap %q, want one that starts with %q", got.Report.Grade, got.Report.Cap(), cap)
		}
	}
	for path, name := range map[string]string{
		sparseShop(t, repository, "cmd", "internal"):                             "the whole of the project",
		filepath.Join(sparseShop(t, repository, "internal/web"), "internal/web"): "the whole of the directory",
	} {
		for _, note := range run(t, analysis.Options{Path: path}).Manifest.Notes {
			if note.Name == "files-not-checked-out" {
				t.Errorf("a sparse checkout that has %s has the note %q, want none", name, note.Text)
			}
		}
	}
	if got := run(t, analysis.Options{Path: sparseShop(t, repository, "cmd", "internal")}); !reflect.DeepEqual(got.Report, whole.Report) || !reflect.DeepEqual(got.Manifest, whole.Manifest) {
		t.Errorf("a sparse checkout that has the whole of the project gives\n%+v\nwant\n%+v", got, whole)
	}
}

func TestASparseCheckoutWithNoPackageSaysHowManyFilesItLeavesOut(t *testing.T) {
	t.Parallel()
	_, err := analysis.Run(analysis.Options{Path: sparseShop(t, repositoryOf(t, shopWithACommand), "docs"), Typed: ".", Present: present})

	want := "no Go package was found in .: 4 Go files were passed over (left out by the configuration: 1, not in the checkout, which is sparse: 3)"
	if !errors.Is(err, analysis.ErrNoPackage) || err.Error() != want {
		t.Errorf("the error is %v, want %s", err, want)
	}
}

// The two sides are read through what the checkout has: a package that moved where nobody looks is neither gone nor new.
func TestWhatASparseCheckoutLeavesOutIsLeftOutOfTheRevisionToo(t *testing.T) {
	withEachGit(t, func(t *testing.T) {
		repository := repositoryOf(t, shopWithACommand)
		git(t, repository, "mv", "internal/web", "internal/site")
		write(t, filepath.Join(repository, "cmd", "shop", "main.go"), "package main\n\nfunc main() { println() }\n")
		git(t, repository, "add", "--all")
		git(t, repository, "commit", "--quiet", "--message", "a move")
		for name, clone := range map[string]string{
			"a clone":         sparseShop(t, repository, "cmd"),
			"a partial clone": sparsePartialShop(t, repository, "cmd"),
		} {
			t.Run(name, func(t *testing.T) {
				before := stateOf(t, clone)

				now, then, _ := wantNoChange(t, clone, 0)
				// Whether the patterns select something is about the files of now.
				if want := now.Manifest.Notes[:2]; !slices.Equal(then.Manifest.Notes, want) || want[0].Name != "files-not-checked-out" {
					t.Errorf("the notes of the revision are\n%+v\nwant\n%+v", then.Manifest.Notes, want)
				}
				if after := stateOf(t, clone); !maps.Equal(after, before) {
					t.Errorf("the files of the clone were\n%v\nand are\n%v", before, after)
				}
			})
		}

		_, then, changed, _ := comparedWith(t, sparseShop(t, repository, "cmd"), "HEAD~1")

		if then.Report.NotCheckedOut != 2 || len(changed.New)+len(changed.Resolved) != 0 {
			t.Errorf("the revision before the move leaves out %d files and the comparison is %+v, want 2 and nothing new nor resolved", then.Report.NotCheckedOut, changed)
		}
	})
}

// Each is told for one reason, which is that of a whole checkout for a file that no review compares.
func TestAChangedFileThatASparseCheckoutLeavesOutIsToldAsSuch(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, shopWithACommand)
	for _, file := range []string{
		"cmd/shop/main.go", "internal/gen/gen.go", "internal/gen/x_test.go", "internal/gen/_old.go", "internal/out/out.go", "internal/testdata/no.go", "internal/new/new.go",
	} {
		write(t, filepath.Join(repository, filepath.FromSlash(file)), "package main\n\nfunc main() {}\n\nfunc other() {}\n")
	}
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a change")

	got := reviewOf(t, sparseShop(t, repository, "cmd"), "HEAD~1")

	want := `test: internal/gen/x_test.go
excluded: internal/out/out.go
not-checked-out: internal/gen/_old.go, internal/gen/gen.go, internal/new/new.go
directory-left-out: internal/testdata/no.go
`
	if told := notComparedIn(got); told != want {
		t.Errorf("not compared are\n%s\nwant\n%s", told, want)
	}
	if told, want := packagesIn(got), "cmd/shop example.com/shop/cmd/shop main command cmd/shop/main.go; added other cmd/shop/main.go:5\n"; told != want {
		t.Errorf("the packages are\n%s\nwant\n%s", told, want)
	}
}

// Go passes over a directory named testdata but where an import names one below it, and a sparse checkout changes nothing of that.
func TestAPackageBelowTestdataThatASparseCheckoutLeavesOutIsLeftOutByGoUnlessAnImportNamesIt(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ web, want string }{
		"with no import": {"package web\n", "directory-left-out: internal/testdata/deep/kit/kit.go, internal/testdata/other/o.go, web/.gen/g.go\n"},
		"with one": {"package web\n\nimport (\n\t\"example.com/shop/internal/testdata/deep/kit\"\n\t\"example.com/shop/web/.gen\"\n)\n\nvar W, V = kit.X, gen.X\n",
			"not-checked-out: internal/testdata/deep/kit/kit.go\ndirectory-left-out: internal/testdata/other/o.go, web/.gen/g.go\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repository := repositoryOf(t, map[string]string{
				"go.mod": goModOfShop, "web/web.go": test.web, "internal/testdata/deep/kit/kit.go": "package kit\n\nvar X int\n", "internal/testdata/other/o.go": "package other\n", "web/.gen/g.go": "package gen\n",
			})
			commitChange(t, repository, filepath.Join(repository, "internal", "testdata", "deep", "kit", "kit.go"), filepath.Join(repository, "internal", "testdata", "other", "o.go"),
				filepath.Join(repository, "web", ".gen", "g.go"))

			if told := notComparedIn(reviewOf(t, sparseShop(t, repository, "web"), "HEAD~1")); told != test.want {
				t.Errorf("not compared are\n%s\nwant\n%s", told, test.want)
			}
		})
	}
}

// The package still has a file, which the checkout does not have: that it is gone would be untrue.
func TestAFileRemovedWhereASparseCheckoutDoesNotLookTellsNothingOfItsPackage(t *testing.T) {
	withEachGit(t, func(t *testing.T) {
		repository := repositoryOf(t, shopWithACommand)
		write(t, filepath.Join(repository, "internal", "gen", "more.go"), "package gen\n")
		git(t, repository, "rm", "--quiet", "internal/gen/gen.go")
		git(t, repository, "add", "--all")
		git(t, repository, "commit", "--quiet", "--message", "another file")
		for name, clone := range map[string]string{
			"a clone":         sparseShop(t, repository, "cmd"),
			"a partial clone": sparsePartialShop(t, repository, "cmd"),
		} {
			t.Run(name, func(t *testing.T) {
				before := stateOf(t, clone)

				got := reviewOf(t, clone, "HEAD~1")

				if told, want := notComparedIn(got), "not-checked-out: internal/gen/gen.go, internal/gen/more.go\n"; told != want || len(got.Packages) != 0 {
					t.Errorf("not compared are\n%s\nwant\n%s\nand the packages are %q, want none", told, want, packagesIn(got))
				}
				if after := stateOf(t, clone); !maps.Equal(after, before) {
					t.Errorf("the files of the clone were\n%v\nand are\n%v", before, after)
				}
			})
		}
	})
}

// withEachGit runs a test with the git of the machine, and with one that does not know the command that tells which files the
// rules of a sparse checkout leave out, as none before 2.41 does.
func withEachGit(t *testing.T, test func(t *testing.T)) {
	t.Helper()
	t.Run("with the git of the machine", test)
	t.Run("with a git before 2.41", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the other git is a script of the shell")
		}
		path, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		other := filepath.Join(t.TempDir(), "git")
		write(t, other, "#!/bin/sh\ncase \"$*\" in *check-rules*) echo usage >&2; exit 129 ;; esac\nexec '"+path+"' \"$@\"\n")
		if err := os.Chmod(other, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", filepath.Dir(other)+string(filepath.ListSeparator)+os.Getenv("PATH"))
		test(t)
	})
}

// The rules may name single files. A package is gone or new only when no file of it is where the checkout does not look.
func TestAPackageWithAFileThatIsNotCheckedOutIsNeitherGoneNorNew(t *testing.T) {
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "main.go": "package main\n\nfunc main() {}\n",
		"p/one.go": "package p\n\nfunc One() {}\n", "p/two.go": "package p\n", "q/one.go": "package q\n\nfunc One() {}\n", "q/x_test.go": "package q\n",
	})
	for _, remove := range []string{"p/one.go", "q/one.go"} {
		git(t, repository, "rm", "--quiet", remove)
	}
	git(t, repository, "commit", "--quiet", "--message", "a removal")
	git(t, repository, "tag", "removed")
	git(t, repository, "revert", "--no-edit", "HEAD")
	withEachGit(t, func(t *testing.T) {
		clone := checkoutOf(t, repository, "--sparse")
		git(t, clone, "sparse-checkout", "init", "--no-cone") // git 2.34 takes this option of "set" for a pattern
		git(t, clone, "sparse-checkout", "set", "/*", "!/p/two.go", "!/q/x_test.go")

		if told, want := packagesIn(reviewOf(t, clone, "removed")),
			"p example.com/shop/p p p/one.go; added One p/one.go:3\nq example.com/shop/q q added q/one.go; added One q/one.go:3\n"; told != want {
			t.Errorf("since the files were not there, the packages are\n%s\nwant\n%s", told, want)
		}
		git(t, clone, "checkout", "--quiet", "removed")
		if told, want := packagesIn(reviewOf(t, clone, "HEAD~1")),
			"p example.com/shop/p p p/one.go; removed One p/one.go:3\nq example.com/shop/q q removed q/one.go; removed One q/one.go:3\n"; told != want {
			t.Errorf("since the files were there, the packages are\n%s\nwant\n%s", told, want)
		}
	})
}

// Each changed file has one reason: what the checkout has and only the filter would tell, or that the checkout does not have it.
func TestAReviewOfASparseCheckoutWithAFilterTellsEachFileForItsOwnReason(t *testing.T) {
	repository := repositoryOf(t, map[string]string{
		".gitattributes": "* filter=words\n", "go.mod": "module example.com/shop\n",
		"a/a.go": "package a\n\nfunc A() {}\n", "a/a_test.go": "package a\n", "a/notes": "one\n", "a/same.go": "package a\n",
		"b/b.go": "package b\n\nfunc B() {}\n", "b/gone.go": "package b\n", "b/notes": "one\n",
	})
	git(t, repository, "rm", "--quiet", "b/gone.go")
	write(t, filepath.Join(repository, "b", "b.go"), "package b\n")
	write(t, filepath.Join(repository, "b", "notes"), "two\n")
	git(t, repository, "commit", "--quiet", "--all", "--message", "a change where nobody looks")
	withEachGit(t, func(t *testing.T) {
		clone := sparseShop(t, repository, "a")
		git(t, clone, "config", "filter.words.clean", "exit 1")
		git(t, clone, "config", "filter.words.smudge", "exit 1")
		git(t, clone, "config", "filter.words.required", "true")
		for file, content := range map[string]string{"a.go": "package a\n\nfunc A(int) {}\n", "a_test.go": "package a\n\nfunc T() {}\n", "notes": "a word\n"} {
			write(t, filepath.Join(clone, "a", file), content)
		}
		before := stateOf(t, clone)

		got := reviewOf(t, clone, "HEAD~1")

		if told, want := packagesIn(got), "a example.com/shop/a a a/a.go; changed-for-others A a/a.go:3\n"; told != want {
			t.Errorf("the packages are\n%s\nwant\n%s", told, want)
		}
		if told, want := notComparedIn(got), "not-go: b/notes\nnot-checked-out: b/b.go, b/gone.go\nfiltered: a/a_test.go, a/notes\n"; told != want || len(got.Unknown.Unversioned) != 0 {
			t.Errorf("not compared are\n%s\nwant\n%s\nand with no earlier version %+v, want none", told, want, got.Unknown.Unversioned)
		}
		if after := stateOf(t, clone); !maps.Equal(after, before) {
			t.Errorf("the files of the clone were\n%v\nand are\n%v", before, after)
		}
	})
}

func sparsePartialShop(t *testing.T, repository string, directories ...string) string {
	t.Helper()
	git(t, repository, "config", "uploadpack.allowFilter", "true")
	clone := checkoutOf(t, repository, "--sparse", "--filter=blob:none")
	lookOnlyIn(t, clone, directories...)
	return clone
}

func TestAReviewOfACheckoutThatHasNoLinksTellsALinkAsItWas(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": "package web\n", "to": "../web/web.go",
		"rates/rates.go": "package rates\n\nfunc Of() {}\n\nfunc Old() {}\n",
		"use/use.go":     "package use\n\nimport \"example.com/shop/rates\"\n\nfunc Use() { rates.Of(); rates.Old() }\n",
	})
	git(t, repository, "update-index", "--add", "--cacheinfo", "120000,"+objectOf(t, repository, "HEAD:to")+",rates/link.go")
	git(t, repository, "commit", "--quiet", "--message", "a link")
	clone := checkoutOf(t, repository, "-c", "core.symlinks=false")

	got := reviewOf(t, clone, "HEAD")
	if len(got.Packages) != 0 || len(got.Unknown.NotCompared)+len(got.Unknown.Broken)+len(got.Unknown.Unversioned) != 0 {
		t.Errorf("the review with no change has the packages\n%s\nand does not know %+v, want nothing", packagesIn(got), got.Unknown)
	}

	write(t, filepath.Join(clone, "rates", "rates.go"), "package rates\n\nfunc Of() {}\n")
	got = reviewOf(t, clone, "HEAD")
	const want = "rates [use] [] anyone\n  Old; by use: Call Old use/use.go:5; left in use: Call Old use/use.go:5\n"
	if uses := usesIn(got); uses != want {
		t.Errorf("the uses are\n%s\nwant\n%s", uses, want)
	}
	if len(got.Unknown.Unversioned)+len(got.Unknown.AtRevision) != 0 {
		t.Errorf("no earlier version is told of %+v and the revision has the notes %+v, want none of either", got.Unknown.Unversioned, got.Unknown.AtRevision)
	}
}

// The package that moved where nobody looks is neither gone nor new, and what is only there uses nothing on either side.
func TestAReviewLeavesOutOfTheRevisionWhatASparseCheckoutLeavesOut(t *testing.T) {
	withEachGit(t, func(t *testing.T) {
		files := maps.Clone(shopWithACommand)
		files["cmd/kit/kit.go"] = "package kit\n\nfunc Of() {}\n\nfunc Old() {}\n"
		files["cmd/shop/main.go"] = "package main\n\nimport \"example.com/shop/cmd/kit\"\n\nfunc main() { kit.Old() }\n"
		files["internal/web/kit.go"] = "package web\n\nimport \"example.com/shop/cmd/kit\"\n\nfunc init() { kit.Old() }\n"
		repository := repositoryOf(t, files)
		git(t, repository, "mv", "internal/web", "internal/site")
		write(t, filepath.Join(repository, "cmd", "kit", "kit.go"), "package kit\n\nfunc Of() {}\n")
		git(t, repository, "add", "--all")
		git(t, repository, "commit", "--quiet", "--message", "a move")
		partial := sparsePartialShop(t, repository, "cmd") // it has no earlier version of what changed
		write(t, filepath.Join(partial, "cmd", "kit", "kit.go"), "package kit\n")
		for name, test := range map[string]struct{ clone, revision, want, leftOut string }{
			"a clone": {sparseShop(t, repository, "cmd"), "HEAD~1",
				"cmd/kit [cmd/shop] [] anyone\n  Old; by cmd/shop: Call Old cmd/shop/main.go:5; left in cmd/shop: Call Old cmd/shop/main.go:5\n", "(internal/gen and internal/web)"},
			"a partial clone": {partial, "HEAD", "cmd/kit [cmd/shop] [] anyone\n  Of\n", "(./cmd/kit)"},
		} {
			t.Run(name, func(t *testing.T) {
				clone := test.clone
				before := stateOf(t, clone)

				got := reviewOf(t, clone, test.revision)

				if uses := usesIn(got); uses != test.want {
					t.Errorf("the uses are\n%s\nwant\n%s", uses, test.want)
				}
				// The directories of now are internal/gen and internal/site, and kit is there as it is now, without what the others use of it.
				if notes := got.Unknown.AtRevision; len(notes) != strings.Count(test.leftOut, "(") || len(notes) == 1 && !strings.Contains(notes[0].Text, test.leftOut) {
					t.Errorf("the revision has the notes %+v, want only one, with %q", notes, test.leftOut)
				}
				if told := packagesIn(got); strings.Contains(told, "internal/") {
					t.Errorf("the packages are\n%s\nwant none that the checkout does not have", told)
				}
				if after := stateOf(t, clone); !maps.Equal(after, before) {
					t.Errorf("the files of the clone were\n%v\nand are\n%v", before, after)
				}
			})
		}

		got := reviewOf(t, sparseShop(t, repository, "cmd"), "HEAD")
		if len(got.Packages) != 0 || len(got.Unknown.NotCompared)+len(got.Unknown.Unversioned) != 0 {
			t.Errorf("the review with no change has the packages\n%s\nand does not know %+v, want nothing", packagesIn(got), got.Unknown)
		}
	})
}

// commitSubmodules adds these repositories to another one as its submodules, by their places, with these files and in one commit.
// The repository says where they are and does not have them: a clone of it has them once it updates them.
func commitSubmodules(t *testing.T, repository string, submodules, files map[string]string) {
	t.Helper()
	arguments := []string{"update-index", "--add"}
	var places strings.Builder
	for _, place := range slices.Sorted(maps.Keys(submodules)) {
		_, _ = fmt.Fprintf(&places, "[submodule %q]\n\tpath = %s\n\turl = %q\n", place, place, filepath.ToSlash(submodules[place]))
		commit, err := os.ReadFile(filepath.Join(submodules[place], ".git", "refs", "heads", "main"))
		if err != nil {
			t.Fatal(err)
		}
		arguments = append(arguments, "--cacheinfo", "160000,"+strings.TrimSpace(string(commit))+","+place)
	}
	all := map[string]string{".gitmodules": places.String()}
	maps.Copy(all, files)
	for _, name := range slices.Sorted(maps.Keys(all)) {
		write(t, filepath.Join(repository, filepath.FromSlash(name)), all[name])
		arguments = append(arguments, name)
	}
	git(t, repository, arguments...)
	git(t, repository, "commit", "--quiet", "--message", "submodules")
}

// withSubmodule adds to a repository a submodule with these files, and commits it.
func withSubmodule(t *testing.T, repository, place string, files map[string]string) {
	t.Helper()
	git(t, repository, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", repositoryOf(t, files), place)
	git(t, repository, "commit", "--quiet", "--message", "a submodule")
}

// submodulesNote is what the analysis says of the submodules that are not checked out, empty when it says nothing.
func submodulesNote(of manifest.Manifest) string {
	return noteNamed(of, "submodules-not-checked-out") + noteNamed(of, "submodules-unused")
}

func noteNamed(of manifest.Manifest, name string) string {
	for _, note := range of.Notes {
		if note.Name == name {
			return note.Text
		}
	}
	return ""
}

func TestTheSubmodulesThatAreNotCheckedOutAreToldBelowTheAnalyzedDirectoryAndWhereTheyWouldBeRead(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": "package web\n", ".coupling.toml": "[analysis]\nexclude = ['left/**']\n",
	})
	for _, place := range []string{"ui", "web/lib", "left/lib", "vendor/lib", ".tools"} {
		withSubmodule(t, repository, place, map[string]string{"a.go": "package a\n"})
	}
	clone := checkoutOf(t, repository)
	for path, want := range map[string]string{
		clone:                            "2 submodules (ui and web/lib) are not checked out, ",
		filepath.Join(clone, "web"):      "1 submodule (lib) is not checked out, ",
		repository:                       "",
		filepath.Join(repository, "web"): "",
		sparseShop(t, repository, "web"): "2 submodules (ui and web/lib) are not checked out, ",
	} {
		if got := submodulesNote(run(t, analysis.Options{Path: path, WithoutHistory: true}).Manifest); !strings.HasPrefix(got, want) || (got == "") != (want == "") {
			t.Errorf("of %s the note is %q, want it to start with %q", path, got, want)
		}
	}

	_, err := analysis.Run(analysis.Options{Path: filepath.Join(clone, "ui"), Typed: "ui"})

	if want := "no Go package was found in ui; 1 submodule is not checked out (.)"; !errors.Is(err, analysis.ErrNoPackage) || err.Error() != want {
		t.Errorf("the error of a submodule with nothing in it is %q, want %q", err, want)
	}
}

// shopBuiltWithSubmodules has a library in a submodule that is in another one, and a strong coupling to it.
func shopBuiltWithSubmodules(t *testing.T) string {
	t.Helper()
	middle := repositoryOf(t, map[string]string{"go.mod": "module example.com/middle\n", "m.go": "package middle\n"})
	withSubmodule(t, middle, "deep", map[string]string{"go.mod": "module example.com/deep\n", "d.go": "package deep\n\nvar X int\n"})
	repository := repositoryOf(t, map[string]string{
		"web/web.go": "package web\n", "go.mod": "module example.com/shop\n\nreplace (\n\texample.com/middle => ./lib\n\texample.com/deep => ./lib/deep\n)\n",
	})
	git(t, repository, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", middle, "lib")
	write(t, filepath.Join(repository, "web", "web.go"), "package web\n\nimport (\n\t\"example.com/deep\"\n\t_ \"example.com/middle\"\n)\n\nfunc Set() { deep.X = 1 }\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a library")
	git(t, repository, "tag", "with-library")
	return repository
}

// Both sides lack the same code, and neither has a finding, a note nor a grade for what the other does not know.
func TestASubmoduleThatIsNotCheckedOutChangesNothingInACheckoutWithNoChange(t *testing.T) {
	t.Parallel()
	repository := shopBuiltWithSubmodules(t)
	update := []string{"-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init"}
	for name, test := range map[string]struct {
		update   []string
		notRead  int
		wantNote string
	}{
		"none is":      {nil, 1, "1 submodule (lib) with which the project is built is not checked out, "},
		"the first is": {update, 1, "1 submodule (lib/deep) with which the project is built is not checked out, "},
		"both are":     {append(slices.Clone(update), "--recursive"), 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			clone := checkoutOf(t, repository)
			if test.update != nil {
				git(t, clone, test.update...)
			}

			now, then, _ := wantNoChange(t, clone, map[bool]int{true: 1}[test.notRead == 0])
			got, before := submodulesNote(now.Manifest), submodulesNote(then.Manifest)
			if got != before || !strings.HasPrefix(got, test.wantNote) || (got == "") != (test.wantNote == "") {
				t.Errorf("the notes are %q and, of the revision, %q; want the same, starting with %q", got, before, test.wantNote)
			}
			if now.Report.SubmodulesNotRead != test.notRead {
				t.Errorf("%d submodules with code of the project were not read, want %d", now.Report.SubmodulesNotRead, test.notRead)
			}
			if slices.ContainsFunc(then.Manifest.Notes, func(note manifest.Note) bool { return note.Name == "links-and-submodules" }) {
				t.Errorf("the notes of the revision are %+v, want nothing of its submodules besides that they are not checked out", then.Manifest.Notes)
			}
			moments := seriesOf(t, analysis.Options{Path: clone, Present: present}, 1).Moments
			moment, err := moments[0].Run(realDirectory(t))
			if err != nil || !reflect.DeepEqual(moment.Report.Grade, now.Report.Grade) || moment.Report.SubmodulesNotRead != test.notRead || submodulesNote(moment.Manifest) != got {
				t.Errorf("the newest moment is\n%+v (error %v)\nwant that of now\n%+v", moment, err, now)
			}
		})
	}
}

// What an editor or a person leaves in the directory of a submodule that is not checked out is not the submodule: the grade and
// the note are as without it, on both sides of a comparison and at each moment of a series. One project has a submodule for each
// thing that may be there, by its place.
func TestAFileInTheDirectoryOfASubmoduleThatIsNotCheckedOutDoesNotStandForIt(t *testing.T) {
	t.Parallel()
	generated := repositoryOf(t, map[string]string{"gen.go": "package gen\n\nvar X int\n"})
	const mine = "package gen\n"
	cases := map[string]struct {
		// put leaves something in the directory of the submodule in a clone, which is at a place of it.
		put func(clone, place string)
		// isStray says that the project has then a file x.go there, and isOfARepository that this one is in a repository.
		isStray, isOfARepository bool
	}{
		"nothing": {func(string, string) {}, false, false},
		"dotfile": {func(clone, place string) { write(t, filepath.Join(clone, place, ".DS_Store"), "") }, false, false},
		"gofile":  {func(clone, place string) { write(t, filepath.Join(clone, place, "x.go"), mine) }, true, false},
		"itsrepository": {func(clone, place string) { // with none of its files
			git(t, clone, "-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init", place)
			if err := os.Remove(filepath.Join(clone, place, "gen.go")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(clone, place, "x.go"), mine)
		}, true, true},
		"emptyrepository": {func(clone, place string) { gittest.Init(t, filepath.Join(clone, place)) }, false, false}, // with nothing in its index
		"emptyrepositorywithafile": {func(clone, place string) {
			gittest.Init(t, filepath.Join(clone, place))
			write(t, filepath.Join(clone, place, "x.go"), mine)
		}, true, true},
		"fileinitsplace": {func(clone, place string) {
			if err := os.Remove(filepath.Join(clone, place)); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(clone, place), "")
		}, false, false},
	}
	places := slices.Sorted(maps.Keys(cases))
	submodules, uses := map[string]string{}, map[string]string{}
	var stray, ofRepositories, ofNone []string
	for _, place := range places {
		submodules[place] = generated
		uses["web"+place+"/web.go"] = strings.ReplaceAll(writesTheGenerated, "shop/gen", "shop/"+place)
		if !cases[place].isStray {
			continue
		}
		stray = append(stray, place+"/x.go")
		if cases[place].isOfARepository {
			ofRepositories = append(ofRepositories, place+"/x.go")
		} else {
			ofNone = append(ofNone, place+"/x.go")
		}
	}
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n"})
	commitSubmodules(t, repository, submodules, uses)
	clone := checkoutOf(t, repository)
	for _, place := range places {
		cases[place].put(clone, place)
	}

	now, then, taken := wantNoChange(t, clone, 0)

	wantNote(t, taken, fmt.Sprintf("%d files that no revision has were taken as unchanged, with what the checkout has now, so what changed in such a file is not told: "+
		"%d that git ignores (%s), %d of submodules (%s).", len(stray), len(ofNone), strings.Join(ofNone, ", "), len(ofRepositories), strings.Join(ofRepositories, ", ")))
	moment, err := seriesOf(t, analysis.Options{Path: clone, Present: present}, 1).Moments[0].Run(realDirectory(t))
	if err != nil {
		t.Fatal(err)
	}
	notThere := fmt.Sprintf("%d submodules (%s and %d more) with which the project is built are not checked out, ", len(places), strings.Join(places[:5], ", "), len(places)-5)
	inPlace := fmt.Sprintf("%d Go files (%s and %s) are in the directories of submodules that are not checked out: they are not of the submodules, and were read as those of the project.",
		len(stray), strings.Join(stray[:len(stray)-1], ", "), stray[len(stray)-1])
	for side, got := range map[string]*analysis.Analysis{"now": now, "the revision": then, "the moment": moment} {
		if got.Report.SubmodulesNotRead != len(places) || !strings.HasPrefix(submodulesNote(got.Manifest), notThere) || noteNamed(got.Manifest, "files-in-submodules") != inPlace {
			t.Errorf("of %s, %d submodules were not read and the notes are %+v, want %d, %q and %q", side, got.Report.SubmodulesNotRead, got.Manifest.Notes, len(places), notThere, inPlace)
		}
	}
	if got := reviewOf(t, clone, "HEAD"); len(got.Packages) != 0 || !strings.HasPrefix(submodulesNote(got.Unknown.Manifest), notThere) {
		t.Errorf("the review with no change has the packages\n%s\nand the notes %+v, want none and %q", packagesIn(got), got.Unknown.Manifest.Notes, notThere)
	}
}

// A submodule that the checkout has no more cannot be had with a command: it is told as what was not read of the revision.
func TestASubmoduleThatOnlyTheRevisionHasIsToldAsNotReadAndHoldsItsGradeDown(t *testing.T) {
	t.Parallel()
	repository := shopBuiltWithSubmodules(t)
	git(t, repository, "rm", "--quiet", "-r", "--force", "lib")
	git(t, repository, "commit", "--quiet", "--message", "no library")

	now, then, changed, _ := comparedWith(t, checkoutOf(t, repository), "with-library")

	want := manifest.Note{Name: "links-and-submodules", Text: "Not read of the revision: 1 submodule (lib), so the couplings in the code there are unknown.",
		Quoted: `Not read of the revision: 1 submodule ("lib"), so the couplings in the code there are unknown.`}
	if !slices.Contains(then.Manifest.Notes, want) || submodulesNote(then.Manifest) != "" || then.Report.SubmodulesNotRead != 1 {
		t.Errorf("the notes of the revision are %+v with %d submodules not read, want %+v and 1", then.Manifest.Notes, then.Report.SubmodulesNotRead, want)
	}
	if submodulesNote(now.Manifest) != "" || now.Report.SubmodulesNotRead != 0 || len(changed.New)+len(changed.Resolved) != 0 {
		t.Errorf("the analysis of now is %+v and the comparison %+v, want nothing of the submodule", now, changed)
	}
}

// Whoever wrote these patterns has the submodule: to remove them would be wrong.
func TestAPatternForWhatIsInASubmoduleThatIsNotCheckedOutIsNoMistake(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "a.go": "package shop\n",
		".coupling.toml": "[analysis]\nexclude = ['lib/gen/**', 'ui/**']\n[subdomains]\ncore = ['lib', './lib/in/**', 'library']\n",
	})
	withSubmodule(t, repository, "lib", map[string]string{"in/a.go": "package in\n"})
	withSubmodule(t, repository, "ui", map[string]string{"a.js": ""})

	got := run(t, analysis.Options{Path: checkoutOf(t, repository), WithoutHistory: true}).Manifest

	want := "1 pattern of the configuration (subdomains.core: library) selected nothing, so what it declares is not in effect; correct it or remove it."
	if !slices.ContainsFunc(got.Notes, func(each manifest.Note) bool { return each.Name == "patterns-unmatched" && each.Text == want }) || !strings.HasPrefix(submodulesNote(got), "1 submodule (lib) ") {
		t.Errorf("the notes are %+v, want %q and the submodule lib", got.Notes, want)
	}
}

// writingTheGenerated is a project in which ten packages use another one, and the first writes a variable of code that is not in
// these files.
func writingTheGenerated() map[string]string {
	files := map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": writesTheGenerated, "base/base.go": "package base\n\nfunc F() {}\n",
		".coupling.toml": "[subdomains]\nsupporting = ['base', 'p*', 'web']\ncore = ['gen']\n",
	}
	for i := range 10 {
		files[fmt.Sprintf("p%d/p.go", i)] = "package p\n\nimport \"example.com/shop/base\"\n\nfunc G() { base.F() }\n"
	}
	return files
}

const (
	notGenerated = "1 package of the project (./gen) that the code imports was not read, because no Go file of it was found to read, so the couplings of the code there are unknown; " +
		"generate it, or analyze where it is generated or checked out."
	cappedByIt = "1 package(s) or module(s) with which the project is built were not read: too little data to certify balance; grade capped at B."
)

// A copy with no repository has no index that names the submodule: what is there says that something is missing.
func TestAPackageThatIsImportedAndIsNotThereKeepsTheGradeAtABAtBest(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	for name, root := range map[string]string{"a copy with no repository": directoryOf(t, files), "a repository": repositoryOf(t, files)} {
		got := run(t, analysis.Options{Path: root, AllIssues: true, Present: present})

		if note := noteNamed(got.Manifest, "packages-not-read"); note != notGenerated || got.Report.Cap() != cappedByIt || got.Report.Grade != balance.GradeB {
			t.Errorf("of %s the grade is %s, for %q, and the note is %q; want B, %q and %q", name, got.Report.Grade, got.Report.Cap(), note, cappedByIt, notGenerated)
		}
	}
	files["gen/gen.go"] = "package gen\n\nvar X int\n"
	if got := run(t, analysis.Options{Path: directoryOf(t, files), Present: present}); got.Report.PackagesNotRead != 0 || got.Report.Cap() != "" || noteNamed(got.Manifest, "packages-not-read") != "" {
		t.Errorf("with the code in its place the report is %+v and the notes are %+v, want nothing of a package that was not read", got.Report, got.Manifest.Notes)
	}
	delete(files, "gen/gen.go")
	files[".coupling.toml"] += "[analysis]\nexclude = ['gen/**']\n"
	if got := run(t, analysis.Options{Path: directoryOf(t, files), Present: present}); got.Report.Grade != balance.GradeA || noteNamed(got.Manifest, "packages-not-read") != "" {
		t.Errorf("with the package left out by the configuration the grade is %s and the notes are %+v, want A and nothing of it", got.Report.Grade, got.Manifest.Notes)
	}
}

const nothingToLeaveOut = "1 package, module or submodule (./gen) with which the project is built is left out by the configuration, and no Go file of it was found, " +
	"so there was nothing there to leave out, and the couplings of the code there are unknown."

// The grade is that of the same project with the code generated, as the configuration leaves it out there too. That it was not there
// is told, and the pattern is not said to be wrong.
func TestAPackageThatTheConfigurationLeavesOutAndThatIsNotThereIsTold(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	declared := strings.Replace(files[".coupling.toml"], "'gen'", "'gen/pb', '**/pb'", 1) // they select the package too, and are no mistake
	files["web/web.go"] = "package web\n\nimport \"example.com/shop/gen/pb\"\n\nfunc Set() { pb.X = 1 }\n"
	told := func(name string) string { return strings.Replace(nothingToLeaveOut, "./gen", name, 1) }
	for name, test := range map[string]struct {
		pattern, note string
		files         map[string]string
		grade         balance.Grade
		// unmatched is the pattern of the configuration that is told to have selected nothing.
		unmatched string
	}{
		"by its directory":                                    {"gen/**", told("./gen/pb"), nil, balance.GradeA, ""},
		"by any directory of its name":                        {"**/pb/**", told("./gen/pb"), nil, balance.GradeA, ""},
		"by a pattern beside a wrong one":                     {"gen/**', 'gne/**", told("./gen/pb"), nil, balance.GradeA, "analysis.exclude: gne/**"},
		"by some of its files, which leave others to be read": {"gen/pb/*.pb.go", "", nil, balance.GradeB, ""},
		"when it is there":                                    {"gen/**", "", map[string]string{"gen/pb/a.go": "package pb\n\nvar X int\n"}, balance.GradeA, ""},
		"as a module that a replace names": {"gen/**", nothingToLeaveOut, map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/shop/gen v1.0.0\n\nreplace example.com/shop/gen => ./gen\n"}, balance.GradeA, "subdomains.core: **/pb"}, // what is in the module is not known
	} {
		t.Run(name, func(t *testing.T) {
			all := maps.Clone(files)
			all[".coupling.toml"] = declared + "[analysis]\nexclude = ['" + test.pattern + "']\n"
			maps.Copy(all, test.files)

			got := run(t, analysis.Options{Path: directoryOf(t, all), Present: present})

			for output, told := range map[string]manifest.Manifest{"the report": got.Manifest, "an output with no finding": got.Manifest.OfReading()} {
				if note := noteNamed(told, "packages-excluded-not-found"); note != test.note {
					t.Errorf("the note of %s is\n%q, want\n%q", output, note, test.note)
				}
			}
			if got.Report.Grade != test.grade {
				t.Errorf("the grade is %s, want %s", got.Report.Grade, test.grade)
			}
			if note := noteNamed(got.Manifest, "patterns-unmatched"); (note == "") != (test.unmatched == "") || test.unmatched != "" && !strings.HasPrefix(note, "1 pattern of the configuration ("+test.unmatched+") ") {
				t.Errorf("the note of the patterns is %q, want one of %q", note, test.unmatched)
			}
		})
	}
}

// Nobody knows what is in a directory that is closed, which has a note of its own.
func TestADirectoryThatTheConfigurationLeavesOutAndThatIsClosedIsToldOnlyAsClosed(t *testing.T) {
	files := writingTheGenerated()
	files[".coupling.toml"] += "[analysis]\nexclude = ['gen/**']\n"
	files["gen/gen.go"] = "package gen\n\nvar X int\n"
	root := directoryOf(t, files)
	closeTo(t, filepath.Join(root, "gen"), 0)

	got := run(t, analysis.Options{Path: root, Present: present}).Manifest

	if noteNamed(got, "packages-excluded-not-found") != "" || noteNamed(got, "directories-unreadable") == "" {
		t.Errorf("the notes are %+v, want the directory as one that could not be read, and no more of it", got.Notes)
	}
}

func TestASubmoduleThatTheConfigurationLeavesOutAndThatIsNotCheckedOutIsToldWhereTheProjectUsesIt(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	files[".coupling.toml"] += "[analysis]\nexclude = ['gen/**', 'ui/**']\n"
	repository := repositoryOf(t, files)
	withSubmodule(t, repository, "gen", map[string]string{"gen.go": "package gen\n\nvar X int\n"})
	withSubmodule(t, repository, "ui", map[string]string{"a.js": ""})

	got := run(t, analysis.Options{Path: checkoutOf(t, repository), Present: present})

	if note := noteNamed(got.Manifest, "packages-excluded-not-found"); note != nothingToLeaveOut || got.Report.Grade != balance.GradeA || submodulesNote(got.Manifest) != "" {
		t.Errorf("the grade is %s, the note is %q and that of the submodules %q; want A, %q and none", got.Report.Grade, note, submodulesNote(got.Manifest), nothingToLeaveOut)
	}
}

// Whether the generator ran changes nothing of what a change made.
func TestAPackageThatTheConfigurationLeavesOutMakesNoIssueOfAChangeWhetherItIsThereOrNot(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	files[".coupling.toml"], files[".gitignore"] = files[".coupling.toml"]+"[analysis]\nexclude = ['gen/**']\n", "gen/\n"
	repository := repositoryOf(t, files)
	for _, isThere := range []bool{false, true} {
		if isThere {
			write(t, filepath.Join(repository, "gen", "gen.go"), "package gen\n\nvar X int\n")
		}
		now, then, changed, _ := comparedWith(t, repository, "HEAD")
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		if len(changed.New)+len(changed.Resolved)+len(changed.Worsened)+len(changed.NotCompared) != 0 || changed.Before != changed.After {
			t.Errorf("with the package there: %t, the comparison is %+v, want no change", isThere, changed)
		}
		want := nothingToLeaveOut
		if isThere {
			want = ""
		}
		if got := noteNamed(now.Manifest, "packages-excluded-not-found"); got != want || noteNamed(then.Manifest, "packages-excluded-not-found") != want ||
			noteNamed(then.Manifest, "packages-not-read") != "" {
			t.Errorf("with the package there: %t, the notes are\n%+v and\n%+v, want %q in both", isThere, now.Manifest.Notes, then.Manifest.Notes, want)
		}
		of := reviewOf(t, repository, "HEAD")
		inReview := ""
		if !isThere {
			inReview = strings.Replace(nothingToLeaveOut, "the couplings of the code there are", "what the code there uses and what changed in what it declares are", 1)
		}
		if got := noteNamed(of.Unknown.Manifest, "packages-excluded-not-found"); got != inReview || len(of.Packages) != 0 || len(of.Unknown.AtRevision) != 0 {
			t.Errorf("with the package there: %t, the review has %d packages, the note %q and of the revision %+v; want none, %q and nothing", isThere, len(of.Packages), got, of.Unknown.AtRevision, inReview)
		}
	}
}

// The package may be one that a sparse checkout leaves out, which only the index tells.
func TestAPackageThatIsNotThereIsNotSaidToBeGeneratedBeforeTheIndexIsRead(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writingTheGenerated())
	write(t, filepath.Join(repository, ".git", "index"), "DIRC\x00\x00\x00\x09\x00\x00\x00\x00")

	got := run(t, analysis.Options{Path: repository, Present: present})

	want := "1 package of the project (./gen) that the code imports was not read, because no Go file of it was found to read, so the couplings of the code there are unknown; " +
		"which files a sparse checkout leaves out could not be told, as an index of git could not be read: if it has none of them, " +
		"generate it, or analyze where it is generated or checked out."
	if note := noteNamed(got.Manifest, "packages-not-read"); note != want || got.Report.Grade != balance.GradeB {
		t.Errorf("the grade is %s and the note is\n%q, want B and\n%q", got.Report.Grade, note, want)
	}
	if note := noteNamed(run(t, analysis.Options{Path: directoryOf(t, writingTheGenerated()), Present: present}).Manifest, "packages-not-read"); note != notGenerated {
		t.Errorf("with no repository, and so with no index, the note is %q, want %q", note, notGenerated)
	}
}

// Whatever the project is built with is of the grade when it is of the project, and is told with what is true of it.
func TestTheGradeIsOfThePartOfTheProjectThatWasRead(t *testing.T) {
	t.Parallel()
	const generator = "//go:build ignore\n\npackage main\n"
	module := func(more string) string { return "module example.com/shop\n\nrequire example.com/x v1.0.0\n" + more }
	importing := func(path string) string {
		return "package web\n\nimport \"" + path + "\"\n\nfunc Set() { gen.X = 1 }\n"
	}
	for name, test := range map[string]struct {
		files map[string]string
		grade balance.Grade
		// note is the start of the one with this name, which is there when it is not empty.
		name, note string
	}{
		"a module that a replace puts nowhere": {map[string]string{"go.mod": module("\nreplace example.com/x => ./third/x\n"), "web/web.go": importing("example.com/x/gen")},
			balance.GradeB, "modules-not-found", "1 directory (./third/x) that a local `replace` or a `use` names for a module of the project has no go.mod, "},
		"a module that a go.work uses nowhere": {map[string]string{"go.mod": module(""), "go.work": "use (\n\t.\n\t./third/x\n)\n", "web/web.go": importing("example.com/x/gen")},
			balance.GradeB, "modules-not-found", "1 directory (./third/x) that a local `replace` or a `use` names for a module of the project has no go.mod, "},
		"a module below testdata": {map[string]string{"go.mod": module("\nreplace example.com/x => ./testdata/x\n"), "web/web.go": importing("example.com/x/gen"),
			"testdata/x/go.mod": "module example.com/x\n", "testdata/x/gen/gen.go": "package gen\n\nvar X int\n"},
			balance.GradeB, "directories-not-searched", "1 directory (./testdata/x) with code that the project is built with was not read, "},
		"a package with only its generator": {map[string]string{"gen/gen.go": generator, "web/web.go": importing("example.com/shop/gen")}, balance.GradeB, "packages-not-read", notGenerated},
		"a package below testdata that has nothing to tell": {map[string]string{"testdata/gen/gen.go": "package gen\n\nvar Y int\n\nfunc F() {}\n",
			"web/web.go": "package web\n\nimport \"example.com/shop/testdata/gen\"\n\nfunc F() { gen.F() }\n"}, balance.GradeA, "", ""},
		"a package below testdata whose variable is written": {map[string]string{"testdata/gen/gen.go": "package gen\n\nvar X int\n",
			"web/web.go": importing("example.com/shop/testdata/gen")}, balance.GradeD, "", ""},
		"one that only another one below testdata imports": {map[string]string{"testdata/gen/gen.go": "package gen\n\nvar X int\n",
			"testdata/one/one.go": importing("example.com/shop/testdata/gen"), "web/web.go": "package web\n\nimport _ \"example.com/shop/testdata/one\"\n"},
			balance.GradeA, "", ""},
		"a package that only the published version has, of a module that is here twice": {map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/shop/api v1.0.0\n", "web/web.go": "package web\n\nimport \"example.com/shop/api/gen\"\n\nvar X gen.T\n",
			"api/go.mod": "module example.com/shop/api\n", "api/api.go": "package api\n", "old/go.mod": "module example.com/shop/api\n", "old/api.go": "package api\n"},
			balance.GradeA, "packages-published", "1 package (example.com/shop/api/gen) is not in this checkout, which has another version of its module: "},
		"a package that only the published version has": {map[string]string{"go.mod": "module example.com/shop\n\nrequire example.com/shop/api v1.0.0\n",
			"api/go.mod": "module example.com/shop/api\n", "api/api.go": "package api\n", "web/web.go": importing("example.com/shop/api/gen")},
			balance.GradeA, "packages-published", "1 package (example.com/shop/api/gen) is not in this checkout, which has another version of its module: "},
	} {
		t.Run(name, func(t *testing.T) {
			files := writingTheGenerated()
			files[".coupling.toml"] = "[subdomains]\nsupporting = ['base', 'p*', 'web', 'api', '**/one']\ncore = ['**/gen', 'gen']\n"
			maps.Copy(files, test.files)
			repository := repositoryOf(t, files)

			now, then, changed, _ := comparedWith(t, repository, "HEAD")
			moment, err := seriesOf(t, analysis.Options{Path: repository}, 1).Moments[0].Run(realDirectory(t))
			if err != nil {
				t.Fatal(err)
			}

			for side, got := range map[string]*analysis.Analysis{"now": now, "the revision": then, "the moment": moment} {
				if got.Report.Grade != test.grade || (got.Report.Cap() == cappedByIt) != (test.grade == balance.GradeB) || !strings.HasPrefix(noteNamed(got.Manifest, test.name), test.note) {
					t.Errorf("of %s the grade is %s, for %q, and the notes are %+v; want %s and %q", side, got.Report.Grade, got.Report.Cap(), got.Manifest.Notes, test.grade, test.note)
				}
				for _, other := range []string{"packages-not-read", "directories-not-searched", "modules-not-found", "packages-published"} {
					if other != test.name && noteNamed(got.Manifest, other) != "" {
						t.Errorf("of %s the note %q is there too", side, noteNamed(got.Manifest, other))
					}
				}
			}
			if len(changed.New)+len(changed.Resolved)+len(changed.Worsened) != 0 {
				t.Errorf("the comparison with no change is %+v", changed)
			}
		})
	}
}

func TestAPackageBelowTestdataThatTheConfigurationLeavesOutIsNotRead(t *testing.T) {
	files := writingTheGenerated()
	files["web/web.go"] = "package web\n\nimport \"example.com/shop/testdata/gen\"\n\nfunc Set() { gen.X = 1 }\n"
	files["testdata/gen/gen.go"] = "package gen\n\nvar X int\n"
	files[".coupling.toml"] = "[subdomains]\nsupporting = ['**']\ncore = ['testdata/**']\n[analysis]\nexclude = ['testdata/**']\n"

	got := run(t, analysis.Options{Path: directoryOf(t, files), Present: present})

	if got.Report.Grade != balance.GradeA || got.Files != 12 || noteNamed(got.Manifest, "packages-not-read") != "" {
		t.Errorf("the grade is %s, of %d files, and the notes are %+v, want A of 12 files and nothing of a package that was not read", got.Report.Grade, got.Files, got.Manifest.Notes)
	}
}

func TestAReviewReadsThePackagesBelowTestdataThatAreImportedOnBothSides(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	files["web/web.go"] = "package web\n\nimport \"example.com/shop/testdata/gen\"\n\nfunc Set() { gen.X = 1 }\n"
	files["testdata/gen/gen.go"] = "package gen\n\nvar X int\n"
	repository := repositoryOf(t, files)
	write(t, filepath.Join(repository, "base", "base.go"), "package base\n\nfunc H() {}\n") // the revision is read when a name is gone

	got := reviewOf(t, repository, "HEAD")

	if len(got.Packages) != 1 || noteNamed(got.Unknown.Manifest, "packages-not-read") != "" {
		t.Errorf("the packages are\n%s\nand the notes %+v, want only base and nothing that was not read", packagesIn(got), got.Unknown.Manifest.Notes)
	}
	for _, each := range got.Unknown.AtRevision {
		if each.Name == "packages-not-read" {
			t.Errorf("of the revision it says %q, want nothing", each.Text)
		}
	}
}

// What the revision lacked is told once, whatever the reason: the notes of the others are about what is to be done now.
func TestAComparisonTellsAModuleThatTheRevisionLacked(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	files["go.mod"] = "module example.com/shop\n\nrequire example.com/x v1.0.0\n\nreplace example.com/x => ./third/x\n"
	files["web/web.go"] = "package web\n\nimport \"example.com/x/gen\"\n\nfunc Set() { gen.X = 1 }\n"
	repository := repositoryOf(t, files)
	write(t, filepath.Join(repository, "third", "x", "go.mod"), "module example.com/x\n")
	write(t, filepath.Join(repository, "third", "x", "gen", "gen.go"), "package gen\n\nvar X int\n")
	git(t, repository, "add", "--all")

	_, then, _, _ := comparedWith(t, repository, "HEAD")

	want := "1 package or module with which the project is built (./third/x) had nothing to read at the revision, so what couples it with others now is told as new."
	if got := noteNamed(then.Manifest, "packages-not-read"); got != want || noteNamed(then.Manifest, "modules-not-found") != "" {
		t.Errorf("the notes of the revision are %+v, want %q and nothing to do about it", then.Manifest.Notes, want)
	}
}

func TestAPackageBehindALinkToItsDirectoryIsThereAndIsNotSearched(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	files["_real/gen.go"] = "package gen\n\nvar X int\n"
	root := directoryOf(t, files)
	linkIn(t, root, "gen", "_real")
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a start")

	now, then, _, _ := comparedWith(t, root, "HEAD")

	for side, got := range map[string]*analysis.Analysis{"now": now, "the revision": then} {
		if note := noteNamed(got.Manifest, "directories-not-searched"); got.Report.Grade != balance.GradeB || !strings.HasPrefix(note, "1 directory (./gen) with code ") {
			t.Errorf("of %s the grade is %s and the notes are %+v, want B and that ./gen is not searched", side, got.Report.Grade, got.Manifest.Notes)
		}
	}
}

// The code is of the project, and nobody can say what it has: the report and the newest point of the series agree.
func TestCodeInADirectoryThatCannotBeReadKeepsTheGradeAtABAtBest(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writingTheGenerated())
	withSubmodule(t, repository, "gen", map[string]string{"gen.go": "package gen\n\nvar X int\n"})
	write(t, filepath.Join(repository, "web", "more.go"), "package web\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a commit of a series")
	closed := filepath.Join(repository, "gen")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(closed, 0o700) }()
	if _, err := os.ReadDir(closed); err == nil {
		t.Skip("this person may read every directory")
	}

	now, then, changed, _ := comparedWith(t, repository, "HEAD")
	moment, err := seriesOf(t, analysis.Options{Path: repository}, 1).Moments[0].Run(realDirectory(t))
	if err != nil {
		t.Fatal(err)
	}

	if now.Report.Cap() != cappedByIt || noteNamed(now.Manifest, "directories-unreadable") == "" || noteNamed(now.Manifest, "packages-not-read") != "" {
		t.Errorf("the grade is capped by %q and the notes are %+v, want %q and only the one of the directory", now.Report.Cap(), now.Manifest.Notes, cappedByIt)
	}
	if now.Report.Grade != balance.GradeB || then.Report.Grade != balance.GradeB || moment.Report.Grade != balance.GradeB || len(changed.New)+len(changed.Resolved) != 0 {
		t.Errorf("the grades are %s now, %s at the revision and %s at the moment, and the comparison is %+v; want B in each and no change",
			now.Report.Grade, then.Report.Grade, moment.Report.Grade, changed)
	}
}

// The review says that the package is gone, and nobody has to generate it.
func TestAReviewTellsAPackageThatTheChangeRemovedOnlyAsRemoved(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	files["gen/gen.go"] = "package gen\n\nvar X int\n"
	repository := repositoryOf(t, files)
	if err := os.Remove(filepath.Join(repository, "gen", "gen.go")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repository, "web", "more.go"), "package web\n\nimport _ \"example.com/shop/other\"\n")

	got := reviewOf(t, repository, "HEAD")

	note := noteNamed(got.Unknown.Manifest, "packages-not-read")
	if !strings.HasPrefix(note, "1 package of the project (./other) that the code imports was not read") || !strings.Contains(packagesIn(got), "gen") {
		t.Errorf("the note is %q and the packages are\n%s\nwant only ./other in the note, and gen among the packages", note, packagesIn(got))
	}
}

// Code that git did not have and that is of the repository now comes with its couplings, which the code of the revision had already.
func TestAComparisonTellsThePackagesThatTheRevisionLacked(t *testing.T) {
	t.Parallel()
	files := writingTheGenerated()
	repository := repositoryOf(t, files)
	now, then, _ := wantNoChange(t, repository, 0)
	if got := noteNamed(then.Manifest, "packages-not-read"); got != notGenerated || got != noteNamed(now.Manifest, "packages-not-read") {
		t.Errorf("with no change the note of the revision is %q, want that of now, %q", got, notGenerated)
	}

	write(t, filepath.Join(repository, "gen", "gen.go"), "package gen\n\nvar X int\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "the generated code")
	now, then, changed, _ := comparedWith(t, repository, "HEAD~1")

	changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)
	const want = " It may do more than read those of 1 package (./gen), "
	if got := noteNamed(then.Manifest, "names-not-at-the-revision"); !strings.Contains(got, want) || then.Report.Cap() != cappedByIt || len(changed.New) != 0 || len(changed.NotCompared) != 1 {
		t.Errorf("the note is %q, the cap %q and the comparison %+v, want %q, %q and one issue that is not compared", got, then.Report.Cap(), changed, want, cappedByIt)
	}
	if _, then, _, _ := comparedWith(t, repository, "HEAD"); noteNamed(then.Manifest, "packages-not-read") != "" {
		t.Errorf("the notes of a revision that has the package are %+v, want nothing of it", then.Manifest.Notes)
	}
}

// builtWithALibrary is a shop whose library is in a submodule: at the tag "built" its go.mod replaces the library with it, and
// after that it requires the published one.
func builtWithALibrary(t *testing.T) string {
	t.Helper()
	repository := repositoryOf(t, map[string]string{
		"go.mod":     "module example.com/shop\n\nrequire example.com/lib v1.2.0\n\nreplace example.com/lib => ./lib\n",
		"web/web.go": "package web\n\nimport \"example.com/lib/in\"\n\nfunc Set() { in.X = 1 }\n",
		"own/go.mod": "module example.com/shop/own\n", "own/own.go": "package own\n",
	})
	withSubmodule(t, repository, "lib", map[string]string{"go.mod": "module example.com/lib\n", "in/in.go": "package in\n\nvar X int\n", "in/in_test.go": "package in\n"})
	git(t, repository, "tag", "built")
	write(t, filepath.Join(repository, "go.mod"), "module example.com/shop\n\nrequire (\n\texample.com/lib v1.2.0\n\texample.com/shop/own v1.0.0\n)\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "the published one")
	return repository
}

// Whether a submodule that the build does not use is checked out changes nothing but the note.
func TestASubmoduleWithWhichTheProjectIsNotBuiltGivesTheSameWhetherItIsCheckedOut(t *testing.T) {
	t.Parallel()
	repository := builtWithALibrary(t)
	there, notThere := run(t, analysis.Options{Path: repository, AllIssues: true, Present: present}), run(t, analysis.Options{Path: checkoutOf(t, repository), AllIssues: true, Present: present})

	if !reflect.DeepEqual(there.Report, notThere.Report) || there.Files != notThere.Files || !reflect.DeepEqual(there.Outside, notThere.Outside) {
		t.Errorf("with the submodule the analysis is\n%+v\nand without it\n%+v\nwant the same", there, notThere)
	}
	if got := len(there.Project.Packages()); got != 2 {
		t.Errorf("the project has %d packages, want web and own, whose module is of this repository", got)
	}
	if modules := there.Outside.Modules; len(modules) != 1 || modules[0].Path != "example.com/lib" || len(modules[0].Required) != 1 || modules[0].Required[0].Version != "v1.2.0" {
		t.Errorf("the modules outside the project are %+v, want example.com/lib with its version", modules)
	}
	for _, test := range []struct {
		of         *analysis.Analysis
		name, want string
	}{
		{there, "modules-unused", "1 module (lib) of another repository, "}, {there, "submodules-unused", ""}, {there, "submodules-not-checked-out", ""},
		{notThere, "modules-unused", ""}, {notThere, "submodules-unused", "1 submodule (lib) is not checked out, and nothing"}, {notThere, "submodules-not-checked-out", ""},
	} {
		if got := noteNamed(test.of.Manifest, test.name); !strings.HasPrefix(got, test.want) || (got == "") != (test.want == "") {
			t.Errorf("the note %s is %q, want it to start with %q", test.name, got, test.want)
		}
	}
	if got := noteNamed(reviewOf(t, repository, "built").Unknown.Manifest, "modules-unused"); !strings.HasPrefix(got, "1 module (lib) ") {
		t.Errorf("the note of a review is %q, want it to tell the module lib", got)
	}
}

// Each side is read by its own go.mod, with the code that the submodule has now.
func TestTheRevisionIsReadWithTheSubmoduleWithWhichItWasBuilt(t *testing.T) {
	t.Parallel()
	repository := builtWithALibrary(t)

	now, then, changed, note := comparedWith(t, repository, "built")

	if now.Report.InternalCouplings != 0 || then.Report.InternalCouplings != 1 || len(changed.Resolved) != 1 || len(changed.New) != 0 {
		t.Errorf("there are %d couplings now and %d at the revision, and the comparison is %+v; want 0, 1 and one issue resolved", now.Report.InternalCouplings, then.Report.InternalCouplings, changed)
	}
	if traits, _ := then.Project.Traits(then.Project.Packages()[0]); then.Report.Grade != balance.GradeD || then.Report.UnknownVolatility != 1 || traits.Volatility.Volatility().Known() {
		t.Errorf("the revision is %+v, want a D with a volatility that is not known, that of the library", then.Report)
	}
	wantNote(t, note, "3 files that no revision has were taken as unchanged, with what the checkout has now, so what changed in such a file is not told: "+
		"3 of submodules (lib/go.mod, lib/in/in.go, lib/in/in_test.go).")
	if _, _, note := wantNoChange(t, repository, 0); note != "" {
		t.Errorf("the note of a revision that is not built with the submodule is %q, want none", note)
	}
	moments := seriesOf(t, analysis.Options{Path: repository, Present: present}, 2).Moments
	first, last := analyzedAt(t, moments[0]), analyzedAt(t, moments[1])
	if len(first.Project.Packages()) != 2 || len(last.Project.Packages()) != 2 || noteNamed(last.Manifest, "modules-unused") == "" {
		t.Errorf("the moments have %d and %d packages, with the notes %+v; want 2 at each and that the module lib is not used",
			len(first.Project.Packages()), len(last.Project.Packages()), last.Manifest.Notes)
	}
}

func TestADirectoryWithOnlyModulesOfOtherRepositoriesSaysWhatToAnalyze(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{"README.md": ""})
	withSubmodule(t, repository, "lib", map[string]string{"go.mod": "module example.com/lib\n", "lib.go": "package lib\n"})

	_, err := analysis.Run(analysis.Options{Path: repository, Typed: "."})

	want := "no Go package was found in .; 1 module of another repository is there (lib), with which nothing says that a project is built: " +
		"analyze it by its own path, or add a go.work that uses it"
	if !errors.Is(err, analysis.ErrNoPackage) || err.Error() != want {
		t.Errorf("the error is %q, want %q", err, want)
	}
	write(t, filepath.Join(repository, "go.work"), "go 1.27\n\nuse ./lib\n")
	if got := run(t, analysis.Options{Path: repository}); got.Files != 1 {
		t.Errorf("with a go.work that uses it the analysis reads %d files, want 1", got.Files)
	}
}

// Many people keep the go.work out of git, and it may be above what they analyze.
func TestAGoWorkThatGitIgnoresJoinsTheSubmoduleOnBothSides(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		".gitignore": "go.work\n", "shop/go.mod": "module example.com/shop\n\nrequire example.com/lib v1.2.0\n",
		"shop/web/web.go": "package web\n\nimport \"example.com/lib/in\"\n\nfunc Set() { in.X = 1 }\n",
	})
	withSubmodule(t, repository, "shop/lib", map[string]string{"go.mod": "module example.com/lib\n", "in/in.go": "package in\n\nvar X int\n"})
	write(t, filepath.Join(repository, "go.work"), "go 1.27\n\nuse (\n\t./shop\n\t./shop/lib\n)\n")
	clone := checkoutOf(t, repository)
	write(t, filepath.Join(clone, "go.work"), "go 1.27\n\nuse (\n\t./shop\n\t./shop/lib\n)\n")

	wantNoChange(t, repository, 1)
	wantNoChange(t, filepath.Join(repository, "shop"), 1)
	wantNoChange(t, clone, 0)
	wantNoChange(t, filepath.Join(clone, "shop"), 0)

	if got := run(t, analysis.Options{Path: filepath.Join(clone, "shop"), Present: present}).Report.SubmodulesNotRead; got != 1 {
		t.Errorf("%d submodules with code of the project were not read, want 1", got)
	}
}

// The history that is read is not the one of the library, so only the configuration tells its volatility.
func TestTheVolatilityOfAModuleOfAnotherRepositoryIsTheDeclaredOne(t *testing.T) {
	t.Parallel()
	repository := builtWithALibrary(t)
	git(t, repository, "checkout", "--quiet", "built")
	for declared, unknown := range map[string]int{"": 1, "[subdomains]\ngeneric = ['lib/**']\n": 0} {
		write(t, filepath.Join(repository, ".coupling.toml"), declared)

		got := run(t, analysis.Options{Path: repository, Present: present})

		if got.Report.InternalCouplings != 1 || got.Report.UnknownVolatility != unknown || (noteNamed(got.Manifest, "volatility-unknown") == "") != (unknown == 0) {
			t.Errorf("with %q the report is %+v and the notes %+v, want %d volatility that is not known", declared, got.Report, got.Manifest.Notes, unknown)
		}
	}
}
