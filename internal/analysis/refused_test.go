package analysis_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// everySide gives the analysis of the project, that of its last commit and that of the last point of its history.
func everySide(t *testing.T, project string) map[string]*analysis.Analysis {
	t.Helper()
	now, then, _, _ := comparedWith(t, project, "HEAD")
	return withMoment(t, project, now, then)
}

// withMoment gives the two sides of a comparison of the project with its last commit, and that of the last point of its history.
func withMoment(t *testing.T, project string, now, then *analysis.Analysis) map[string]*analysis.Analysis {
	t.Helper()
	moments := seriesOf(t, analysis.Options{Path: project, Present: present}, 1).Moments
	moment, err := moments[len(moments)-1].Run(realDirectory(t))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]*analysis.Analysis{"now": now, "the revision": then, "the moment": moment}
}

const ofAnotherOwner = "1 repository below the analyzed directory (gen) is refused by git, which takes it as one of another owner, so " +
	"which of its files and submodules are not checked out is not known, and what is there was read as code of the project"

// Git answers nothing of a repository of another person, so nobody would know that files of the project are not there.
func TestARepositoryBelowThatGitRefusesIsToldAndHoldsTheGradeWhenItIsSparse(t *testing.T) {
	const remedy = "; if you trust its owner, run `git config --global --add safe.directory <path>` with its whole path as the <path>."
	const sparse = "; its checkout is sparse, so if it leaves out Go files, the couplings in them are unknown"
	asSubmodule := func(t *testing.T) string {
		repository := repositoryOf(t, shopOfParts(nil))
		withSubmodule(t, repository, "gen", partOfTheShop)
		write(t, filepath.Join(repository, "web", "more.go"), "package web\n") // a commit of a series, with the submodule
		git(t, repository, "add", "--all")
		git(t, repository, "commit", "--quiet", "--message", "more")
		clone := checkoutOf(t, repository)
		git(t, clone, "-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init")
		return clone
	}
	asClone := func(t *testing.T) string {
		repository := repositoryOf(t, shopOfParts(map[string]string{".gitignore": "gen/\n"}))
		git(t, repository, "clone", "--quiet", repositoryOf(t, partOfTheShop), "gen")
		return repository
	}
	asWorkingTree := func(t *testing.T) string {
		repository, other := repositoryOf(t, shopOfParts(map[string]string{".gitignore": "gen/\n"})), repositoryOf(t, partOfTheShop)
		git(t, other, "worktree", "add", "--quiet", "-b", "other", filepath.Join(repository, "gen"))
		return repository
	}
	for name, prepare := range map[string]func(t *testing.T) string{
		"a submodule": asSubmodule, "a clone": asClone, "a linked working tree": asWorkingTree,
	} {
		t.Run(name, func(t *testing.T) {
			project := prepare(t)
			place := filepath.Join(project, "gen")
			expect := func(when, note string, repositories int, grade balance.Grade) {
				t.Helper()
				now, then, _ := wantNoChange(t, project, 0)
				for side, got := range withMoment(t, project, now, then) {
					told := noteNamed(got.Manifest, "repositories-of-another-owner")
					if told != note || got.Report.SparseNotAskedBelow != repositories || got.Report.Grade != grade {
						t.Errorf("%s, of %s the note is\n%q, the grade %s and %d repositories hold it; want\n%q, %s and %d",
							when, side, told, got.Report.Grade, got.Report.SparseNotAskedBelow, note, grade, repositories)
					}
				}
			}
			// The whole of it writes a variable of the core, which is what a sparse checkout hides.
			if whole := run(t, analysis.Options{Path: project, Present: present}); whole.Report.Grade == balance.GradeA || strings.Contains(noteNamed(whole.Manifest, "repositories-of-another-owner"), "gen") {
				t.Fatalf("where git reads it the grade is %s with the notes %+v, want one with an issue and no refusal", whole.Report.Grade, whole.Manifest.Notes)
			}
			lookOnlyIn(t, place, "a")
			t.Run("sparse", func(t *testing.T) {
				gittest.RefuseRepositories(t, project)
				expect("sparse", ofAnotherOwner+sparse+remedy, 1, balance.GradeB)
			})
			git(t, place, "sparse-checkout", "disable")
			if err := os.RemoveAll(filepath.Join(place, "b")); err != nil { // so that only the sign tells the two apart
				t.Fatal(err)
			}
			t.Run("whole", func(t *testing.T) {
				gittest.RefuseRepositories(t, project)
				expect("no more sparse", ofAnotherOwner+remedy, 0, balance.GradeA)
			})
		})
	}
}

// What git refuses for another reason has no remedy that is known here, and the words of git say it.
func TestARepositoryBelowThatGitCannotReadIsToldWithItsWords(t *testing.T) {
	t.Parallel()
	project := repositoryOf(t, shopOfParts(map[string]string{".gitignore": "gen/\n"}))
	git(t, project, "clone", "--quiet", repositoryOf(t, partOfTheShop), "gen")
	write(t, filepath.Join(project, "gen", ".git", "config"), "[core\n")

	for side, got := range everySide(t, project) {
		note := noteNamed(got.Manifest, "repositories-refused")
		if !strings.HasPrefix(note, "1 repository below the analyzed directory (gen) is refused by git, for a reason of its own: bad config line 1 ") || strings.Contains(note, "safe.directory") {
			t.Errorf("of %s the note is %q, want the words of git and no remedy for another owner", side, note)
		}
		if noteNamed(got.Manifest, "repositories-of-another-owner") != "" {
			t.Errorf("of %s the repository is told also as one of another owner", side)
		}
	}
}

// Of what is not of the project nothing is missing.
func TestARepositoryThatGitRefusesIsNotToldWhereNothingOfItIsOfTheProject(t *testing.T) {
	for name, more := range map[string]map[string]string{
		"left out by the configuration": {".coupling.toml": "[analysis]\nexclude = ['gen/**']\n"},
		"of a module that is not used":  {"gen/go.mod": "module example.com/tool\n", "web/web.go": "package web\n"},
	} {
		t.Run(name, func(t *testing.T) {
			files := shopOfParts(map[string]string{".gitignore": "gen/\n"})
			inside := map[string]string{}
			for file, content := range partOfTheShop {
				inside[file] = content
			}
			for file, content := range more {
				if of, isInside := strings.CutPrefix(file, "gen/"); isInside {
					inside[of] = content
				} else {
					files[file] = content
				}
			}
			project := repositoryOf(t, files)
			git(t, project, "clone", "--quiet", repositoryOf(t, inside), "gen")
			lookOnlyIn(t, filepath.Join(project, "gen"), "a")
			gittest.RefuseRepositories(t, project)

			for side, got := range everySide(t, project) {
				if note := noteNamed(got.Manifest, "repositories-of-another-owner"); note != "" || got.Report.SparseNotAskedBelow != 0 {
					t.Errorf("of %s the note is %q and %d repositories hold the grade, want neither", side, note, got.Report.SparseNotAskedBelow)
				}
			}
		})
	}
}

// A repository that no commit names and that git does not ignore is new, as any file that was not there.
func TestARepositoryThatGitRefusesIsNotToldOfARevisionThatDidNotHaveIt(t *testing.T) {
	project := repositoryOf(t, shopOfParts(nil))
	git(t, project, "clone", "--quiet", repositoryOf(t, partOfTheShop), "gen")
	lookOnlyIn(t, filepath.Join(project, "gen"), "a")
	gittest.RefuseRepositories(t, project)

	now, then, _, _ := comparedWith(t, project, "HEAD")

	if now.Report.SparseNotAskedBelow != 1 || then.Report.SparseNotAskedBelow != 0 || noteNamed(then.Manifest, "repositories-of-another-owner") != "" {
		t.Errorf("%d and %d sparse repositories are refused now and in the revision, with the notes %+v; want 1 and 0", now.Report.SparseNotAskedBelow, then.Report.SparseNotAskedBelow, then.Manifest.Notes)
	}
}

// A repository may have several modules, and the project may be built with one that is not at its root.
func TestARepositoryThatGitRefusesIsToldWhereTheProjectIsBuiltWithAModuleInIt(t *testing.T) {
	const alone, built = "module example.com/shop\n", "module example.com/shop\n\nrequire example.com/lib v0.0.0\n\nreplace example.com/lib => ./gen/lib\n"
	project := repositoryOf(t, shopOfParts(map[string]string{".gitignore": "gen/\n", "go.mod": alone, "web/web.go": "package web\n"}))
	git(t, project, "clone", "--quiet", repositoryOf(t, map[string]string{
		"go.mod": "module example.com/tool\n", "g.go": "package tool\n", "lib/go.mod": "module example.com/lib\n", "lib/a/a.go": "package a\n\nfunc F() {}\n", "b/b.go": "package b\n",
	}), "gen")
	lookOnlyIn(t, filepath.Join(project, "gen"), "lib")
	gittest.RefuseRepositories(t, project)
	write(t, filepath.Join(project, "go.mod"), built)
	write(t, filepath.Join(project, "web", "web.go"), "package web\n\nimport \"example.com/lib/a\"\n\nfunc F() { a.F() }\n")

	now, then, _, _ := comparedWith(t, project, "HEAD")

	for side, test := range map[string]struct {
		of   *analysis.Analysis
		want int
	}{"now, with the module": {now, 1}, "the revision, with none": {then, 0}} {
		if note := noteNamed(test.of.Manifest, "repositories-of-another-owner"); test.of.Report.SparseNotAskedBelow != test.want || (note != "") != (test.want > 0) {
			t.Errorf("of %s the note is %q and %d repositories hold the grade, want %d", side, note, test.of.Report.SparseNotAskedBelow, test.want)
		}
	}
}

// Whoever has a sparse checkout does not lack a file that is to be generated.
func TestAPackageThatIsMissingInASparseRepositoryThatGitRefusesMayBeInItsCommit(t *testing.T) {
	project := repositoryOf(t, shopOfParts(map[string]string{".gitignore": "gen/\n", "web/web.go": "package web\n\nimport \"example.com/shop/gen/b\"\n\nfunc F() { b.Set() }\n"}))
	git(t, project, "clone", "--quiet", repositoryOf(t, partOfTheShop), "gen")
	lookOnlyIn(t, filepath.Join(project, "gen"), "a")
	gittest.RefuseRepositories(t, project)

	for side, got := range everySide(t, project) {
		if note := noteNamed(got.Manifest, "packages-not-read"); !strings.Contains(note, "(./gen/b)") || !strings.Contains(note, "; which files a sparse checkout leaves out could not be told, as git could not be asked: if it has none of them, generate it") {
			t.Errorf("of %s the note is %q, want that the package may be one that the checkout leaves out", side, note)
		}
	}
}

// The checkout of the analyzed directory is held to what git would say of it, whoever keeps git from saying it.
func TestASparseCheckoutThatGitCannotBeAskedAboutHoldsTheGrade(t *testing.T) {
	const reason = "The checkout of this repository is sparse, and git could not be asked which files its list leaves out: too little data to certify balance; grade capped at B."
	noGit := func(t *testing.T, _ string) { t.Setenv("PATH", t.TempDir()) }
	refuse := func(t *testing.T, _ string) { gittest.RefuseRepositories(t) }
	damage := func(t *testing.T, project string) { write(t, filepath.Join(project, ".git", "index"), "no index") }
	for name, test := range map[string]struct {
		keep  func(t *testing.T, project string)
		noGit string // the start of the note where the history was turned off, whose own note does not say why
		// readsHistory says that the history is read all the same, so that no note of it says why.
		readsHistory bool
	}{
		"another owner": {refuse, "1 sparse checkout (.) could not be asked which files it leaves out, because git takes its repository as one of another owner, so if it leaves out Go files, " +
			"the couplings in them are unknown; if you trust its owner, run `git config --global --add safe.directory <path>` with its whole path as the <path>.", false},
		"no git": {noGit, "1 sparse checkout (.) could not be asked which files it leaves out, because git is not installed, so if it leaves out Go files, " +
			"the couplings in them are unknown; install git.", false},
		"a damaged index": {damage, "1 sparse checkout (.) could not be asked which files it leaves out, because git failed (", false},
		"no index": {func(t *testing.T, project string) { without(t, project, "index") }, "1 sparse checkout (.) could not be asked which files it leaves out, because the index of the repository is not there, " +
			"so if it leaves out Go files, the couplings in them are unknown; write it again with `git reset`, which changes no file of yours and leaves nothing staged.", true},
	} {
		t.Run(name, func(t *testing.T) {
			for list, isHeld := range map[string]bool{"/*\n!/*/\n/base/\n/p?/\n/web/\n": true, "/*\n": false} {
				for _, at := range []string{".", "inside"} {
					files := map[string]string{}
					for file, content := range shopOfParts(map[string]string{"web/web.go": "package web\n", "hidden/h.go": "package hidden\n\nimport \"example.com/shop/core\"\n\nfunc F() { core.X = 1 }\n"}) {
						files[filepath.ToSlash(filepath.Join(at, file))] = content
					}
					repository := repositoryOf(t, files)
					project := filepath.Join(repository, at)
					if whole := run(t, analysis.Options{Path: project, Present: present}); whole.Report.Grade == balance.GradeA {
						t.Fatal("the whole has no issue to hide")
					}
					git(t, repository, "config", "core.sparseCheckout", "true")
					write(t, filepath.Join(repository, ".git", "info", "sparse-checkout"), list)
					if isHeld { // what git would do with the list
						if err := os.RemoveAll(filepath.Join(project, "hidden")); err != nil {
							t.Fatal(err)
						}
					}
					t.Run(at, func(t *testing.T) {
						test.keep(t, repository)
						for _, isTurnedOff := range []bool{false, true} {
							got := run(t, analysis.Options{Path: project, WithoutHistory: isTurnedOff, Present: present})
							note := noteNamed(got.Manifest, "sparse-checkout-not-asked")
							if isNoted := isHeld && (isTurnedOff || test.readsHistory); (note != "") != isNoted || isNoted && !strings.HasPrefix(note, test.noGit) {
								t.Errorf("with the list %q and the history turned off: %t, the note is %q, want one that starts with %q: %t", list, isTurnedOff, note, test.noGit, isNoted)
							}
							if (got.Report.Cap() == reason) != isHeld || isHeld != (got.Report.Grade == balance.GradeB) {
								t.Errorf("with the list %q and the history turned off: %t, the grade is %s for %q, want it held: %t", list, isTurnedOff, got.Report.Grade, got.Report.Cap(), isHeld)
							}
							if note := noteNamed(got.Manifest, "repositories-of-another-owner") + noteNamed(got.Manifest, "repositories-refused"); note != "" {
								t.Errorf("the repository is told as one below the analyzed directory: %q", note)
							}
						}
					})
				}
			}
		})
	}
}

func without(t *testing.T, repository, part string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(repository, ".git", part)); err != nil {
		t.Fatal(err)
	}
}

// A clone that lost a part of its .git is sparse still by its other files, and git answers for the repository above it.
func TestASparseRepositoryBelowThatLostAPartOfItsGitHoldsTheGrade(t *testing.T) {
	t.Parallel()
	for part, want := range map[string][2]string{
		"index":   {"sparse-checkout-not-asked", "1 sparse checkout (gen) could not be asked which files it leaves out, because the index of the repository is not there,"},
		"HEAD":    {"repositories-refused", "1 repository below the analyzed directory (gen) is refused by git, for a reason of its own: its .git lacks a part, "},
		"objects": {"repositories-refused", "1 repository below the analyzed directory (gen) is refused by git, for a reason of its own: its .git lacks a part, "},
	} {
		project := repositoryOf(t, shopOfParts(map[string]string{".gitignore": "gen/\n"}))
		git(t, project, "clone", "--quiet", repositoryOf(t, partOfTheShop), "gen")
		lookOnlyIn(t, filepath.Join(project, "gen"), "a")
		without(t, filepath.Join(project, "gen"), part)

		got := run(t, analysis.Options{Path: project, Present: present})

		if note := noteNamed(got.Manifest, want[0]); got.Report.Grade != balance.GradeB || !strings.HasPrefix(note, want[1]) {
			t.Errorf("without its %s the grade is %s for %q and the note is %q, want B and %q", part, got.Report.Grade, got.Report.Cap(), note, want[1])
		}
	}
}

// Without git nobody asks the repositories below either.
func TestASparseRepositoryBelowHoldsTheGradeWithNoGit(t *testing.T) {
	project := repositoryOf(t, shopOfParts(map[string]string{".gitignore": "gen/\n"}))
	git(t, project, "clone", "--quiet", repositoryOf(t, partOfTheShop), "gen")
	lookOnlyIn(t, filepath.Join(project, "gen"), "a")
	t.Setenv("PATH", t.TempDir())

	got, off := run(t, analysis.Options{Path: project}), run(t, analysis.Options{Path: project, WithoutHistory: true})

	for _, each := range []*analysis.Analysis{got, off} {
		if each.Report.Grade != balance.GradeB || !strings.HasPrefix(each.Report.Cap(), "1 repository(ies) below the analyzed directory have a sparse checkout, and git could not be asked which files it leaves out:") {
			t.Errorf("the grade is %s for %q, want a B for the repository below", each.Report.Grade, each.Report.Cap())
		}
		if note := noteNamed(each.Manifest, "repositories-refused"); note != "" {
			t.Errorf("with no git the repository is told as refused by it: %q", note)
		}
	}
	if note := noteNamed(got.Manifest, "sparse-checkout-not-asked"); note != "" {
		t.Errorf("beside the note of the history there is %q, want none", note)
	}
	if note := noteNamed(off.Manifest, "sparse-checkout-not-asked"); !strings.HasPrefix(note, "1 sparse checkout (gen) could not be asked which files it leaves out, because git is not installed,") {
		t.Errorf("with the history turned off the note is %q, want why git was not asked", note)
	}
}
