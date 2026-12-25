package analysis_test

import (
	"maps"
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

// A repository below that of the project may be sparse with a parent that is not: git tells it only in that one. One project has
// each kind of them, and what is told of it names each.
func TestWhatTheSparseCheckoutOfARepositoryBelowLeavesOutIsToldOnBothSides(t *testing.T) {
	t.Parallel()
	part := repositoryOf(t, partOfTheShop)
	middle := repositoryOf(t, map[string]string{".gitignore": "third/\n", "g.go": "package gen\n", "a/a.go": partOfTheShop["a/a.go"]})
	commitSubmodules(t, middle, map[string]string{"deep": part}, nil)
	tool := map[string]string{"go.mod": "module example.com/tool\n"}
	maps.Copy(tool, partOfTheShop)
	for name, test := range map[string]struct {
		// submodules are those of the project, and clones the places at which it has a clone that git ignores.
		submodules map[string]string
		clones     []string
		files      map[string]string
		// sparse are the places of the repositories whose checkout is then made sparse, told how many of their files are told as
		// left out, and note what is told of them.
		sparse []string
		told   int
		note   string
	}{
		// A submodule, one of a submodule, a clone that git ignores, and one in a submodule.
		"with which the project is built": {map[string]string{"gen": part, "mid": middle}, []string{"third", "mid/third"}, nil, []string{"gen", "mid/deep", "third", "mid/third"}, 4,
			"4 Go files in 4 directories (gen/b, mid/deep/b, mid/third/b and third/b) are not in this checkout, which is sparse, so the couplings of the code there are unknown; " +
				"have the whole of it with `git sparse-checkout disable` in each repository that is sparse (gen, mid/deep, mid/third and third)."},
		"with which it is not built": {map[string]string{"gen": repositoryOf(t, tool)}, nil, map[string]string{"web/web.go": "package web\n"}, []string{"gen"}, 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			repository := repositoryOf(t, shopOfParts(test.files))
			commitSubmodules(t, repository, test.submodules, map[string]string{"web/more.go": "package web\n"}) // a commit of a series, with the submodules
			project := checkoutOf(t, repository)
			git(t, project, "-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init", "--recursive")
			for _, place := range test.clones {
				git(t, project, "clone", "--quiet", part, place)
			}
			whole := run(t, analysis.Options{Path: project, Present: present})
			for _, place := range test.sparse {
				lookOnlyIn(t, filepath.Join(project, filepath.FromSlash(place)), "a")
				if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(place), "b")); err == nil {
					t.Fatalf("the checkout of the repository at %s is not sparse", place)
				}
			}

			now, then, _ := wantNoChange(t, project, 0)
			moment, err := seriesOf(t, analysis.Options{Path: project, Present: present}, 1).Moments[0].Run(realDirectory(t))
			if err != nil {
				t.Fatal(err)
			}
			want := balance.GradeA
			if test.told > 0 {
				want = balance.GradeB
			}
			for side, got := range map[string]*analysis.Analysis{"now": now, "the revision": then, "the moment": moment} {
				note := noteNamed(got.Manifest, "files-not-checked-out")
				if got.Report.NotCheckedOut != test.told || got.Report.Grade != want || note != test.note {
					t.Errorf("of %s %d files are not checked out, the grade is %s and the note %q; want %d, %s and %q",
						side, got.Report.NotCheckedOut, got.Report.Grade, note, test.told, want, test.note)
				}
			}
			if test.told == 0 != reflect.DeepEqual(whole.Report.Grade, now.Report.Grade) {
				t.Errorf("the grade of the whole is %s and that of the sparse checkout %s", whole.Report.Grade, now.Report.Grade)
			}
			got := reviewOf(t, project, "HEAD")
			ofReview := strings.Replace(test.note, "the couplings of the code there are", "what the code there uses and what changed in what it declares are", 1)
			note, atRevision := noteNamed(got.Unknown.Manifest, "files-not-checked-out"), noteNamed(manifest.Manifest{Notes: got.Unknown.AtRevision}, "files-not-checked-out")
			if len(got.Packages) != 0 || note != ofReview || atRevision != "" {
				t.Errorf("the review with no change has the packages\n%s\nwith the note %q, and %q of the revision; want none, %q and nothing",
					packagesIn(got), note, atRevision, ofReview)
			}
		})
	}
}

// With no repository above it, a clone below is still one that git can be asked about.
func TestWhatTheSparseCheckoutOfACloneLeavesOutIsToldInADirectoryThatIsInNoRepository(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
