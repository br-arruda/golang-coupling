package analysis_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// partOfTheShop is code of a project whose core is in the parent: the package b writes a variable of it.
var partOfTheShop = map[string]string{
	"g.go": "package gen\n", "a/a.go": "package a\n\nfunc F() {}\n",
	"b/b.go": "package b\n\nimport \"example.com/shop/core\"\n\nfunc Set() { core.X = 1 }\n", "b/b_test.go": "package b\n",
}

// shopOfParts is a project with nothing to tell but what the part writes, which is not in it.
func shopOfParts(more map[string]string) map[string]string {
	files := map[string]string{
		"go.mod": "module example.com/shop\n", ".gitignore": "third/\n", "core/core.go": "package core\n\nvar X int\n",
		".coupling.toml": "[subdomains]\ncore = ['core']\nsupporting = ['**']\n", "web/web.go": "package web\n\nimport \"example.com/shop/gen/a\"\n\nfunc F() { a.F() }\n",
	}
	for i := range 10 {
		files["p"+string(rune('0'+i))+"/p.go"] = "package p\n\nimport \"example.com/shop/base\"\n\nfunc F() { base.F() }\n"
	}
	files["base/base.go"] = "package base\n\nfunc F() {}\n"
	for file, content := range more {
		files[file] = content
	}
	return files
}

// A repository below that of the project may be sparse with a parent that is not: git tells it only in that one.
func TestWhatTheSparseCheckoutOfARepositoryBelowLeavesOutIsToldOnBothSides(t *testing.T) {
	updated := func(t *testing.T, repository string) string {
		write(t, filepath.Join(repository, "web", "more.go"), "package web\n") // a commit of a series, with the submodule
		git(t, repository, "add", "--all")
		git(t, repository, "commit", "--quiet", "--message", "more")
		clone := checkoutOf(t, repository)
		git(t, clone, "-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init", "--recursive")
		return clone
	}
	for name, test := range map[string]struct {
		// prepare gives the project, and the place of the repository to make sparse.
		prepare func(t *testing.T) (project, place string)
		files   int
		note    string
	}{
		"a submodule": {func(t *testing.T) (string, string) {
			repository := repositoryOf(t, shopOfParts(nil))
			withSubmodule(t, repository, "gen", partOfTheShop)
			clone := updated(t, repository)
			return clone, "gen"
		}, 1, "1 Go file in 1 directory (gen/b) is not in this checkout, which is sparse, so the couplings of the code there are unknown; have the whole of it with `git sparse-checkout disable` in gen, which is a repository of its own."},
		"a submodule of a submodule": {func(t *testing.T) (string, string) {
			repository, middle := repositoryOf(t, shopOfParts(nil)), repositoryOf(t, map[string]string{"g.go": "package gen\n", "a/a.go": partOfTheShop["a/a.go"]})
			withSubmodule(t, middle, "deep", partOfTheShop)
			git(t, repository, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", middle, "gen")
			git(t, repository, "commit", "--quiet", "--message", "a submodule")
			clone := updated(t, repository)
			return clone, "gen/deep"
		}, 1, "1 Go file in 1 directory (gen/deep/b) is not in this checkout, which is sparse, so the couplings of the code there are unknown; have the whole of it with `git sparse-checkout disable` in gen/deep, which is a repository of its own."},
		"a clone that git ignores": {func(t *testing.T) (string, string) {
			repository := repositoryOf(t, shopOfParts(map[string]string{"web/web.go": "package web\n"}))
			git(t, repository, "clone", "--quiet", repositoryOf(t, partOfTheShop), "third")
			return repository, "third"
		}, 1, "1 Go file in 1 directory (third/b) is not in this checkout, which is sparse, so the couplings of the code there are unknown; have the whole of it with `git sparse-checkout disable` in third, which is a repository of its own."},
		"a clone in a submodule": {func(t *testing.T) (string, string) {
			repository := repositoryOf(t, shopOfParts(nil))
			withSubmodule(t, repository, "gen", map[string]string{".gitignore": "third/\n", "g.go": "package gen\n", "a/a.go": partOfTheShop["a/a.go"]})
			clone := updated(t, repository)
			git(t, clone, "clone", "--quiet", repositoryOf(t, partOfTheShop), "gen/third")
			return clone, "gen/third"
		}, 1, "1 Go file in 1 directory (gen/third/b) is not in this checkout, which is sparse, so the couplings of the code there are unknown; have the whole of it with `git sparse-checkout disable` in gen/third, which is a repository of its own."},
		"a submodule with which the project is not built": {func(t *testing.T) (string, string) {
			repository := repositoryOf(t, shopOfParts(map[string]string{"web/web.go": "package web\n"}))
			files := map[string]string{"go.mod": "module example.com/tool\n"}
			for file, content := range partOfTheShop {
				files[file] = content
			}
			withSubmodule(t, repository, "gen", files)
			clone := updated(t, repository)
			return clone, "gen"
		}, 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			project, place := test.prepare(t)
			whole := run(t, analysis.Options{Path: project, Present: present})
			lookOnlyIn(t, filepath.Join(project, filepath.FromSlash(place)), "a")
			if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(place), "b")); err == nil {
				t.Fatal("the checkout of the repository below is not sparse")
			}

			wantNoChange(t, project, 0)

			now, then, _, _ := comparedWith(t, project, "HEAD")
			moment, err := seriesOf(t, analysis.Options{Path: project, Present: present}, 1).Moments[0].Run(realDirectory(t))
			if err != nil {
				t.Fatal(err)
			}
			want := map[int]balance.Grade{0: balance.GradeA, 1: balance.GradeB}[test.files]
			for side, got := range map[string]*analysis.Analysis{"now": now, "the revision": then, "the moment": moment} {
				note := noteNamed(got.Manifest, "files-not-checked-out")
				if got.Report.NotCheckedOut != test.files || got.Report.Grade != want || !strings.HasPrefix(note, test.note) || (note == "") != (test.note == "") {
					t.Errorf("of %s %d files are not checked out, the grade is %s and the note %q; want %d, %s and %q",
						side, got.Report.NotCheckedOut, got.Report.Grade, note, test.files, want, test.note)
				}
			}
			if test.files == 0 != reflect.DeepEqual(whole.Report.Grade, now.Report.Grade) {
				t.Errorf("the grade of the whole is %s and that of the sparse checkout %s", whole.Report.Grade, now.Report.Grade)
			}
			if got := reviewOf(t, project, "HEAD"); len(got.Packages) != 0 || noteNamed(got.Unknown.Manifest, "files-not-checked-out") == "" && test.files > 0 {
				t.Errorf("the review with no change has the packages\n%s\nand the notes %+v", packagesIn(got), got.Unknown.Manifest.Notes)
			}
		})
	}
}

// With no repository above it, a clone below is still one that git can be asked about.
func TestWhatTheSparseCheckoutOfACloneLeavesOutIsToldInADirectoryThatIsInNoRepository(t *testing.T) {
	root := directoryOf(t, shopOfParts(nil))
	git(t, root, "clone", "--quiet", repositoryOf(t, partOfTheShop), "gen")
	if got := run(t, analysis.Options{Path: root}); got.Report.NotCheckedOut != 0 || got.Report.Grade == balance.GradeA {
		t.Fatalf("the grade of the whole is %s with %d files that are not checked out, want an issue and 0", got.Report.Grade, got.Report.NotCheckedOut)
	}
	lookOnlyIn(t, filepath.Join(root, "gen"), "a")

	if got := run(t, analysis.Options{Path: root}); got.Report.NotCheckedOut != 1 || got.Report.Grade != balance.GradeB {
		t.Errorf("the grade is %s with %d files that are not checked out, want B and 1", got.Report.Grade, got.Report.NotCheckedOut)
	}
}

// The files of a submodule inside another one are of it, also where the outer one has none of its own.
func TestAFileOfASubmoduleThatIsThereIsNotToldAsOneOfNone(t *testing.T) {
	repository, middle := repositoryOf(t, shopOfParts(map[string]string{"web/web.go": "package web\n\nimport _ \"example.com/shop/gen/deep\"\n"})), repositoryOf(t, map[string]string{"m.go": "package gen\n"})
	withSubmodule(t, middle, "deep", map[string]string{"deep.go": "package deep\n"})
	git(t, repository, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", middle, "gen")
	git(t, repository, "commit", "--quiet", "--message", "a submodule")
	clone := checkoutOf(t, repository)
	git(t, clone, "-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init", "--recursive")
	for _, file := range []string{"m.go", ".gitmodules"} {
		if err := os.Remove(filepath.Join(clone, "gen", file)); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct{ file, want string }{
		{"", ""},
		{"stray.go", "1 Go file (gen/stray.go) is in the directory of a submodule that is not checked out: it is not of the submodule, and was read as one of the project."},
	} {
		if test.file != "" {
			write(t, filepath.Join(clone, "gen", test.file), "package gen\n")
		}

		now, then, changed, _ := comparedWith(t, clone, "HEAD")

		for side, got := range map[string]manifest.Manifest{"now": now.Manifest, "the revision": then.Manifest} {
			if note := noteNamed(got, "files-in-submodules"); note != test.want || !strings.HasPrefix(submodulesNote(got), "1 submodule (gen) ") {
				t.Errorf("of %s the notes are %+v, want that gen is not checked out and %q", side, got.Notes, test.want)
			}
		}
		if len(changed.New)+len(changed.Resolved)+len(changed.Worsened) != 0 {
			t.Errorf("the comparison with no change is %+v", changed)
		}
	}
}
