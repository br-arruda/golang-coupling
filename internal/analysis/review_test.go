package analysis_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// reviewIn compares the working tree with the revision, with a copy of its files in this directory.
func reviewIn(options analysis.Options, revision, directory string) (*review.Review, error) {
	found, err := analysis.RevisionOf(options, revision)
	if err != nil {
		return nil, err
	}
	options.AllIssues = true
	now, err := analysis.Run(options)
	if err != nil {
		return nil, err
	}
	got, _, err := found.Review(directory, now)
	return got, err
}

func reviewOf(t *testing.T, path, revision string) *review.Review {
	t.Helper()
	got, err := reviewIn(analysis.Options{Path: path}, revision, realDirectory(t))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// packagesIn tells each package in a line, with its files and its declarations.
func packagesIn(of *review.Review) string {
	var text strings.Builder
	for _, each := range of.Packages {
		_, _ = fmt.Fprintf(&text, "%s %s %s", each.Directory, each.ImportPath, each.Name)
		for _, mark := range []string{string(each.Is), each.Was, map[bool]string{true: "command"}[each.Command]} {
			if mark != "" {
				text.WriteString(" " + mark)
			}
		}
		text.WriteString(" " + strings.Join(each.Files, ","))
		for _, declaration := range each.Declarations {
			_, _ = fmt.Fprintf(&text, "; %s %s %s:%d", declaration.Change, declaration.Name, declaration.File, declaration.Line)
		}
		text.WriteString("\n")
	}
	return text.String()
}

func notComparedIn(of *review.Review) string {
	var text strings.Builder
	for _, each := range of.Unknown.NotCompared {
		_, _ = fmt.Fprintf(&text, "%s: %s\n", each.Reason, strings.Join(each.Files, ", "))
	}
	return text.String()
}

// toldOfCase is what is told of the packages of a review and of what it did not compare that are in the directory of a case, as it is of
// the case alone.
func toldOfCase(of *review.Review, directory string, tell func(*review.Review) string) string {
	isElsewhere := func(path string) bool { return !strings.HasPrefix(path, directory+"/") }
	part := &review.Review{Packages: slices.Clone(of.Packages), Unknown: of.Unknown}
	part.Packages = slices.DeleteFunc(part.Packages, func(each review.Package) bool { return isElsewhere(each.Directory + "/") })
	part.Unknown.NotCompared = nil
	for _, each := range of.Unknown.NotCompared {
		if each.Files = slices.DeleteFunc(slices.Clone(each.Files), isElsewhere); len(each.Files) > 0 {
			part.Unknown.NotCompared = append(part.Unknown.NotCompared, each)
		}
	}
	return strings.ReplaceAll(tell(part), directory+"/", "")
}

func TestAReviewTellsWhatEachPackageDeclaresOtherwiseThanAtTheRevision(t *testing.T) {
	repository := repositoryOf(t, map[string]string{
		"shop/go.mod":         "module example.com/shop\n",
		"shop/main.go":        "package main\n\nfunc main() {}\n",
		"shop/store/store.go": "package store\n\nfunc Get(id int) {}\n\nfunc Moved() {}\n",
		"shop/store/other.go": "package store\n",
		"shop/old/old.go":     "package old\n\ntype Old struct{ A int }\n",
		"shop/lib/lib.go":     "package lib\n",
		"shop/same/same.go":   "package same\n\nfunc Same() {}\n",
	})
	in := func(file string) string { return filepath.Join(repository, "shop", filepath.FromSlash(file)) }
	git(t, repository, "tag", "v1")
	write(t, in("main.go"), "package main\n\nfunc main() { Run() }\n\nfunc Run() {}\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a commit")
	write(t, in("store/store.go"), "package store\n\nfunc Get(id string) {}\n")
	git(t, repository, "add", "--all")
	git(t, repository, "rm", "--quiet", "-r", "shop/old")
	write(t, in("store/other.go"), "package store\n\n// Moved is here now.\nfunc Moved() {}\n")
	write(t, in("lib/lib.go"), "package other\n")
	write(t, in("new/new.go"), "package fresh\n\nfunc New() {}\n")
	write(t, in("same/same.go"), "package same\n\n// Same does nothing.\nfunc Same() {\n}\n")
	before := stateOf(t, repository)

	got := reviewOf(t, filepath.Join(repository, "shop"), "v1")

	want := `. example.com/shop main command main.go; added Run main.go:5; changed-inside main main.go:3
lib example.com/shop/lib other lib lib/lib.go
new example.com/shop/new fresh added new/new.go; added New new/new.go:3
old example.com/shop/old old removed old/old.go; removed Old old/old.go:3
same example.com/shop/same same same/same.go
store example.com/shop/store store store/other.go,store/store.go; changed-for-others Get store/store.go:3
`
	if told := packagesIn(got); told != want {
		t.Errorf("the packages are\n%s\nwant\n%s", told, want)
	}
	if got.Name != "example.com/shop" || got.Revision != "v1" || got.Commit != objectOf(t, repository, "v1") || got.Parted != nil {
		t.Errorf("the review is of %s from %s (%s, %+v), want of example.com/shop from v1, its commit and an ancestor", got.Name, got.Revision, got.Commit, got.Parted)
	}
	if len(got.Unknown.NotCompared) != 0 || len(got.Unknown.Broken) != 0 || got.Unknown.Elsewhere != 0 {
		t.Errorf("not known is %+v, want nothing", got.Unknown)
	}
	if after := stateOf(t, repository); !maps.Equal(after, before) {
		t.Errorf("the files of the repository were\n%v\nand are\n%v", before, after)
	}
}

func TestAChangedFileThatIsNotComparedIsToldWithTheReason(t *testing.T) {
	const generated = "// Code generated by a tool. DO NOT EDIT.\npackage shop\n"
	names := []string{
		"a_test.go", "gen.go", "handmade.go", "README.md", "go.work", "a_windows.go", "tagged.go", "untagged.go", "pro.go", "left/a.go", "testdata/a.go", ".tools/a.go",
		"out/a.go", "mixed/a.go", "mixed/b.go",
	}
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/all\n", "z.go": "package all\n"})
	in := func(file string) string { return filepath.Join(repository, "shop", filepath.FromSlash(file)) }
	write(t, in("go.mod"), "module example.com/shop\n")
	write(t, in("a.go"), "package shop\n")
	write(t, in(".coupling.toml"), "[analysis]\nexclude = ['left/**']\n")
	write(t, in("out/go.mod"), "")
	for _, name := range names {
		write(t, in(name), "package shop\n")
	}
	write(t, in("gen.go"), generated)
	write(t, in("untagged.go"), "//go:build windows\n\npackage shop\n")
	write(t, in("mixed/b.go"), "package other\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a shop")
	for _, name := range names {
		write(t, in(name), "package shop\n\nfunc New() {}\n")
	}
	write(t, in("gen.go"), generated+"func New() {}\n")
	write(t, in("handmade.go"), generated)
	write(t, in("tagged.go"), "//go:build windows\n\npackage shop\n")
	write(t, in("pro.go"), "//go:build pro\n\npackage shop\n")
	write(t, in("mixed/b.go"), "package other\n\nfunc New() {}\n")
	write(t, filepath.Join(repository, "z.go"), "package all\n\nfunc New() {}\n")
	write(t, filepath.Join(repository, "notes.txt"), "New.\n")

	got := reviewOf(t, filepath.Join(repository, "shop"), "HEAD")

	want := `test: a_test.go
generated: gen.go, handmade.go
not-go: README.md, go.work
other-platform: a_windows.go, tagged.go, untagged.go
build-tag: pro.go
excluded: left/a.go
directory-left-out: .tools/a.go, testdata/a.go
no-module: out/a.go
many-packages: mixed/a.go, mixed/b.go
`
	if told := notComparedIn(got); told != want {
		t.Errorf("not compared are\n%s\nwant\n%s", told, want)
	}
	if len(got.Packages) != 0 || got.Unknown.Elsewhere != 2 {
		t.Errorf("the packages are %q and %d files changed elsewhere, want none and 2", packagesIn(got), got.Unknown.Elsewhere)
	}
}

// What a filter would give of a file is not known, because it is not started. A Go file is compared all the same, by its text.
// An import names a package that the search does not go through: the go command builds it, so its change is one of the project.
func TestAPackageOfADirectoryThatGoLeavesOutIsComparedWhenAnImportNamesIt(t *testing.T) {
	const gone = ""
	const use, noUse = "package web\n\nimport _ \"example.com/s/testdata/shared\"\n", "package web\n"
	const was, is = "package shared\n", "package shared\n\nfunc New() {}\n"
	const compared, left = "testdata/shared example.com/s/testdata/shared shared testdata/shared/s.go; added New testdata/shared/s.go:3\n", "directory-left-out: testdata/shared/s.go\n"
	tests := map[string]struct {
		before, now   map[string]string
		packages, not string
	}{
		"imported on both sides": {map[string]string{"web/web.go": use, "testdata/shared/s.go": was}, map[string]string{"testdata/shared/s.go": is}, compared, ""},
		"imported by none":       {map[string]string{"web/web.go": noUse, "testdata/shared/s.go": was}, map[string]string{"testdata/shared/s.go": is}, "", left},
		"imported only now": {map[string]string{"web/web.go": noUse, "testdata/shared/s.go": was}, map[string]string{"web/web.go": use, "testdata/shared/s.go": is},
			"web example.com/s/web web web/web.go\n", left},
		"imported only before": {map[string]string{"web/web.go": use, "testdata/shared/s.go": was}, map[string]string{"web/web.go": noUse, "testdata/shared/s.go": is},
			"web example.com/s/web web web/web.go\n", left},
		"of files for another platform alone": {map[string]string{"web/web.go": use, "testdata/shared/s_windows.go": was}, map[string]string{"testdata/shared/s_windows.go": is},
			"", "other-platform: testdata/shared/s_windows.go\n"},
		"removed with its import": {map[string]string{"web/web.go": use, "testdata/shared/s.go": is}, map[string]string{"web/web.go": noUse, "testdata/shared/s.go": gone},
			"testdata/shared example.com/s/testdata/shared shared removed testdata/shared/s.go; removed New testdata/shared/s.go:3\nweb example.com/s/web web web/web.go\n", ""},
		"of two packages": {map[string]string{"web/web.go": use, "testdata/shared/a.go": "package other\n", "testdata/shared/s.go": was}, map[string]string{"testdata/shared/s.go": is},
			"", "many-packages: testdata/shared/s.go\n"},
		"added with its import": {map[string]string{"web/web.go": noUse}, map[string]string{"web/web.go": use, "testdata/shared/s.go": is},
			strings.Replace(compared, "shared testdata", "shared added testdata", 1) + "web example.com/s/web web web/web.go\n", ""},
		"beside one that no import names": {map[string]string{"web/web.go": use, "testdata/shared/s.go": was, "testdata/other/o.go": "package other\n"},
			map[string]string{"testdata/other/o.go": "package other\n\nvar X int\n"}, "", "directory-left-out: testdata/other/o.go\n"},
		"a test and a file of another platform of it": {
			map[string]string{"web/web.go": use, "testdata/shared/s.go": was, "testdata/shared/s_test.go": was, "testdata/shared/s_windows.go": was},
			map[string]string{"testdata/shared/s_test.go": is, "testdata/shared/s_windows.go": is}, "",
			"test: testdata/shared/s_test.go\nother-platform: testdata/shared/s_windows.go\n"},
	}
	in := inDirectories(tests)
	before, now := map[string]string{}, map[string]string{}
	for name, each := range tests {
		maps.Copy(before, below(in[name], together(map[string]string{"go.mod": "module example.com/s\n"}, each.before)))
		maps.Copy(now, below(in[name], each.now))
	}

	got := reviewOf(t, repositoryAfter(t, before, now), "HEAD~1")

	for name, each := range tests {
		if packages, not := toldOfCase(got, in[name], packagesIn), toldOfCase(got, in[name], notComparedIn); packages != each.packages || not != each.not {
			t.Errorf("%s: the packages are\n%s\nand not compared are\n%s\nwant\n%s\nand\n%s", name, packages, not, each.packages, each.not)
		}
	}
}

func TestAFileBehindAFilterIsComparedWhenItIsGoAndElseItsChangeIsNotKnown(t *testing.T) {
	repository := repositoryOf(t, map[string]string{
		".gitattributes": "* filter=words\n", "shop/go.mod": "module example.com/shop\n", "shop/a.go": "package shop\n\nfunc A() {}\n", "shop/b.go": "package shop\n",
		"shop/same.go": "package shop\n", "shop/a_test.go": "package shop\n", "shop/notes": "one\n", "notes": "one\n", "same": "one\n",
	})
	git(t, repository, "config", "filter.words.clean", "exit 1")
	git(t, repository, "config", "filter.words.required", "true")
	for file, content := range map[string]string{
		"shop/a.go": "package shop\n\nfunc A()   {}\n", "shop/b.go": "package shop\n\nfunc B() {}\n", "shop/a_test.go": "package shop\n\nfunc T() {}\n",
		"shop/notes": "a word\n", "notes": "a word\n",
	} {
		write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
	}
	for _, file := range []string{"shop/same.go", "same"} {
		if err := os.Chtimes(filepath.Join(repository, filepath.FromSlash(file)), present, present); err != nil {
			t.Fatal(err)
		}
	}

	got := reviewOf(t, filepath.Join(repository, "shop"), "HEAD")

	if told, want := packagesIn(got), ". example.com/shop shop a.go,b.go; added B b.go:3\n"; told != want {
		t.Errorf("the packages are\n%s\nwant\n%s", told, want)
	}
	if told, want := notComparedIn(got), "filtered: ../notes, a_test.go, notes\n"; told != want || got.Unknown.Elsewhere != 0 {
		t.Errorf("not compared are\n%s\nand %d files elsewhere, want\n%s\nand none", told, got.Unknown.Elsewhere, want)
	}
}

func TestAFileThatDoesNotParseIsToldAndTheRestOfItsPackageIsCompared(t *testing.T) {
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "a.go": "package shop\n\nfunc A() {}\n", "b.go": "package shop\n\nfunc B() {}\n",
		"c.go": "package shop\n\nfunc C( {}\n", "d.go": "packag shop\n", "new/n.go": "package\n", "b/b.go": "package\n",
	})
	for file, content := range map[string]string{
		"a.go": "package shop\n\nfunc A() {}\n\nfunc New() {}\n", "b.go": "package shop\n\nfunc B() {\n", "c.go": "package shop\n\nfunc C() {}\n",
		"d.go": "package shop\n\nfunc D() {}\n", "new/n.go": "package fresh\n", "b/b.go": "package b\n", "new/m.go": "package fresh\n\nfunc M() {}\n",
	} {
		write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
	}

	got := reviewOf(t, repository, "HEAD")

	want := ". example.com/shop shop a.go; added New a.go:5\nnew example.com/shop/new fresh new/m.go; added M new/m.go:3\n"
	if told := packagesIn(got); told != want {
		t.Errorf("the packages are\n%s\nwant\n%s", told, want)
	}
	broken := []review.Broken{
		{File: "b.go", Line: 4, Error: "expected '}', found 'EOF'"},
		{File: "b/b.go", AtRevision: true, Line: 2, Error: "expected 'IDENT', found 'EOF'"},
		{File: "c.go", AtRevision: true, Line: 3, Error: "expected ')', found '{'"},
		{File: "d.go", AtRevision: true, Line: 1, Error: "expected 'package', found packag"},
		{File: "new/n.go", AtRevision: true, Line: 2, Error: "expected 'IDENT', found 'EOF'"},
	}
	if !slices.Equal(got.Unknown.Broken, broken) {
		t.Errorf("the files that do not parse are\n%+v\nwant\n%+v", got.Unknown.Broken, broken)
	}
}

func TestAReviewWithNoChangeHasNothingInIt(t *testing.T) {
	repository := shopThatChanged(t)

	got := reviewOf(t, filepath.Join(repository, "services", "tax"), "v1")

	if len(got.Packages) != 0 || len(got.Unknown.NotCompared) != 0 || got.Unknown.Elsewhere != 4 || len(got.Unknown.Manifest.BlindSpots) == 0 {
		t.Errorf("the review is %+v, want nothing but the files that changed elsewhere and the blind spots", got)
	}
}

func TestAReviewOfARevisionThatIsNoAncestorHasTheCommitWhereTheTwoParted(t *testing.T) {
	repository := shopThatChanged(t)
	parted := objectOf(t, repository, "HEAD")
	git(t, repository, "branch", "other")
	commitChange(t, repository, filepath.Join(repository, "services", "tax", "tax.go"))
	git(t, repository, "checkout", "--quiet", "other")
	commitChange(t, repository, filepath.Join(repository, "services", "tax", "new.go"))
	git(t, repository, "branch", "main-now", "HEAD@{1}")
	revision := objectOf(t, repository, "HEAD")
	git(t, repository, "checkout", "--quiet", "--detach", parted)

	got := reviewOf(t, filepath.Join(repository, "services", "tax"), "other")

	if want := (review.Parted{At: parted}); got.Commit != revision || got.Parted == nil || *got.Parted != want {
		t.Errorf("the review is from %s, parted %+v, want from %s and %+v", got.Commit, got.Parted, revision, want)
	}
}

func TestAReviewThatCannotBeMadeIsToldAsAComparisonIs(t *testing.T) {
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n", "docs/a_test.go": "package docs\n"})
	write(t, filepath.Join(repository, "new", "new.go"), "package fresh\n")
	t.Chdir(repository)
	for _, test := range []struct {
		path, revision string
		is             error
		says           string
	}{
		{".", "mian", churn.ErrNoRevision, "the revision mian does not exist in the repository"},
		{"./new", "HEAD", churn.ErrNoDirectory, "at the revision HEAD, the directory ./new did not exist"},
		{"docs", "HEAD", analysis.ErrNoPackage, "no Go package was found in docs: 1 Go file was passed over (tests: 1)"},
	} {
		got, err := reviewIn(analysis.Options{Path: test.path}, test.revision, realDirectory(t))

		if got != nil || !errors.Is(err, test.is) || err.Error() != test.says {
			t.Errorf("the review of %s from %s gives %+v and the error %v, want only %q", test.path, test.revision, got, err, test.says)
		}
	}
}

func TestAChangedFileThatCannotBeOpenedIsToldWithTheCause(t *testing.T) {
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n", "b.go": "package shop\n"})
	write(t, filepath.Join(repository, "a.go"), "package shop\n\nfunc A() {}\n")
	closeTo(t, filepath.Join(repository, "a.go"), 0)

	got := reviewOf(t, repository, "HEAD")

	if want := []review.Broken{{File: "a.go", Error: os.ErrPermission.Error()}}; !slices.Equal(got.Unknown.Broken, want) || len(got.Packages) != 0 {
		t.Errorf("the files that cannot be read are %+v and the packages %q, want %+v and none", got.Unknown.Broken, packagesIn(got), want)
	}
}

func TestALinkAndASubmoduleAreToldAsSuch(t *testing.T) {
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n"})
	if err := os.Symlink("a.go", filepath.Join(repository, "link.go")); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
	git(t, repository, "update-index", "--add", "--cacheinfo", "160000,"+objectOf(t, repository, "HEAD")+",lib")
	if err := os.Mkdir(filepath.Join(repository, "lib"), 0o750); err != nil {
		t.Fatal(err)
	}

	got := reviewOf(t, repository, "HEAD")

	if told, want := notComparedIn(got), "link: link.go\nsubmodule: lib\n"; told != want {
		t.Errorf("not compared are\n%s\nwant\n%s", told, want)
	}
}

func TestAChangedFileOfADirectoryThatIsClosedIsToldAsSuch(t *testing.T) {
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n", "in/go.mod": "module example.com/in\n", "in/a.go": "package in\n"})
	write(t, filepath.Join(repository, "in", "a.go"), "package in\n\nfunc A() {}\n")
	closeTo(t, filepath.Join(repository, "in", "go.mod"), 0)

	got := reviewOf(t, repository, "HEAD")

	// The go.mod that cannot be read is told by its name: what it has now is not known.
	if told, want := notComparedIn(got), "not-go: in/go.mod\ndirectory-unreadable: in/a.go\n"; told != want {
		t.Errorf("not compared are\n%s\nwant\n%s", told, want)
	}
}

func TestTheGoFilesThatNoRevisionCanHaveAreToldAndNeverCountAsCompared(t *testing.T) {
	outside := directoryOf(t, map[string]string{"y.go": "package gen\n"})
	inner := repositoryOf(t, map[string]string{"lib.go": "package lib\n", "lib_test.go": "package lib\n"})
	repository := repositoryOf(t, map[string]string{
		"shop/go.mod": "module example.com/shop\n", "shop/gen/a.go": "package gen\n", ".gitignore": "ignored*\n/shop/hidden/\n",
		"shop/.coupling.toml": "[analysis]\nexclude = ['gen/ignored_left.go']\n",
	})
	shop := filepath.Join(repository, "shop")
	if err := os.Symlink(filepath.Join(outside, "y.go"), filepath.Join(shop, "gen", "behind.go")); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
	git(t, repository, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", inner, "shop/lib")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a submodule and a link")
	for _, file := range []string{
		"gen/ignored.go", "gen/ignored_test.go", "gen/ignored_left.go", "gen/ignored_windows.go", "hidden/z.go", "lib/new.go", "own/own.go", "new.go",
	} {
		write(t, filepath.Join(shop, filepath.FromSlash(file)), "package "+strings.TrimPrefix(filepath.Base(filepath.Dir(file)), ".")+"\n")
	}
	write(t, filepath.Join(shop, "new.go"), "package shop\n")
	write(t, filepath.Join(shop, "hidden", "gen.go"), "// Code generated by a tool. DO NOT EDIT.\npackage hidden\n")
	write(t, filepath.Join(repository, "ignored.go"), "package all\n")
	git(t, filepath.Join(shop, "own"), "init", "--quiet")
	git(t, filepath.Join(shop, "own"), "add", "--all")
	git(t, filepath.Join(shop, "own"), "commit", "--quiet", "--message", "the first")

	got := reviewOf(t, shop, "HEAD")

	want := []review.NotCompared{
		{Reason: review.Ignored, Files: []string{"gen/ignored.go", "hidden/gen.go", "hidden/z.go"}},
		{Reason: review.Links, Files: []string{"gen/behind.go"}},
		{Reason: review.Submodules, Files: []string{"lib/lib.go", "lib/new.go", "own/own.go"}},
	}
	if !reflect.DeepEqual(got.Unknown.Unversioned, want) {
		t.Errorf("of no revision are\n%+v\nwant\n%+v", got.Unknown.Unversioned, want)
	}
	if told := notComparedIn(got); told != "submodule: own\n" {
		t.Errorf("not compared are\n%s\nwant only the repository that is new", told)
	}
	if told := packagesIn(got); told != ". example.com/shop shop added new.go\n" {
		t.Errorf("the packages are %q, want only the one of the new file", told)
	}
}

func TestAnAliasInAFileThatGitIgnoresNamesAReceiverOnBothSides(t *testing.T) {
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "kit/kit.go": "package kit\n\ntype Kit int\n\nfunc (Generated) M(a int) {}\n", ".gitignore": "ignored.go\n",
	})
	write(t, filepath.Join(repository, "kit", "ignored.go"), "package kit\n\ntype Generated = Kit\n")
	write(t, filepath.Join(repository, "kit", "kit.go"), "package kit\n\ntype Kit int\n\nfunc (Generated) M(a string) {}\n")

	if got, want := packagesIn(reviewOf(t, repository, "HEAD")), "kit example.com/shop/kit kit kit/kit.go; changed-for-others Kit.M kit/kit.go:5\n"; got != want {
		t.Errorf("the packages are\n%s\nwant\n%s", got, want)
	}
}

func TestWhatAnotherPackageReachesOfATypeThatIsNotExportedIsToldByTheWholePackageOfBothSides(t *testing.T) {
	t.Parallel()
	const file = "package kit\n\ntype hidden struct{ F, G int }\n\nfunc (hidden) M(a int) {}\n"
	tests := map[string]struct{ before, after, want string }{
		"nobody gives it":            {"package kit\n", "package kit\n", "changed-inside hidden changed-inside hidden.M"},
		"another file gives it":      {"package kit\n\nfunc New() hidden { return hidden{} }\n", "", "removed hidden.G! changed-for-others hidden.F! changed-for-others hidden.M!"},
		"the change gives it":        {"package kit\n", "package kit\n\nvar V = &hidden{}\n", "added V! removed hidden.G! changed-for-others hidden.F! changed-for-others hidden.M!"},
		"the change takes it away":   {"package kit\n\nvar V = &hidden{}\n", "package kit\n", "removed V! removed hidden.G! changed-for-others hidden.F! changed-for-others hidden.M!"},
		"another platform gives it":  {"//go:build windows\n\npackage kit\n\nvar V = &hidden{}\n", "", "removed hidden.G! changed-for-others hidden.F! changed-for-others hidden.M!"},
		"what is left out gives it":  {"package kit\n", "", "removed hidden.G! changed-for-others hidden.F! changed-for-others hidden.M!"},
		"a file that is broken may":  {"package kit\n\nfunc New( {}\n", "", "removed hidden.G! changed-for-others hidden.F! changed-for-others hidden.M!"},
		"what git ignores gives it":  {"package kit\n", "", "removed hidden.G! changed-for-others hidden.F! changed-for-others hidden.M!"},
		"only a program can have it": {"package main\n\nvar V = &hidden{}\n", "", "removed hidden.G changed-inside hidden.F changed-inside hidden.M"},
	}
	cases := map[string]became{}
	for name, test := range tests {
		clause := "package kit\n"
		if strings.Contains(test.before, "package main") {
			clause = "package main\n"
		}
		before := map[string]string{"go.mod": "module example.com/shop\n", "kit/kit.go": strings.Replace(file, "package kit\n", clause, 1), "kit/other.go": test.before}
		if strings.Contains(name, "left out") {
			before["kit/left.go"] = "package kit\n\nvar V = &hidden{}\n"
		}
		now := together(before, map[string]string{"kit/kit.go": clause + "\ntype hidden struct{ F string }\n\nfunc (hidden) M(a string) {}\n"})
		if strings.Contains(name, "ignores") {
			now["kit/ignored.go"] = "package kit\n\nvar V = &hidden{}\n"
		}
		if test.after != "" {
			now["kit/other.go"] = test.after
		}
		cases[name] = became{before, now}
	}
	in, repository := repositoryByCase(t, "ignored.go", map[string]string{".coupling.toml": "[analysis]\nexclude = ['**/left.go']\n"}, cases)

	told := map[string][]string{} // by the directory of the package
	for _, pkg := range reviewOf(t, repository, "HEAD").Packages {
		for _, each := range pkg.Declarations {
			told[pkg.Directory] = append(told[pkg.Directory], string(each.Change)+" "+each.Name+map[bool]string{true: "!"}[each.Visible])
		}
	}
	for name, test := range tests {
		if told := strings.Join(told[in[name]+"/kit"], " "); told != test.want {
			t.Errorf("when %s the review tells\n%s\nwant\n%s", name, told, test.want)
		}
	}
}

func TestAnotherNameForATypeParameterChangesNoDeclaration(t *testing.T) {
	const file = "package kit\n\ntype Box[T any] struct {\n\tValue T\n\tMany, few []T\n}\n\nfunc (b *Box[T]) Get() T { var one T; return one }\n\ntype List[T any] []T\n\n" +
		"func Map[T any](all []T, f func(T) T) []T { return nil }\n\ntype Reader[T any] interface{ Read() T }\n"
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "kit/kit.go": file})
	write(t, filepath.Join(repository, "kit", "kit.go"), regexp.MustCompile(`\bT\b`).ReplaceAllString(file, "V"))

	if told, want := packagesIn(reviewOf(t, repository, "HEAD")), "kit example.com/shop/kit kit kit/kit.go\n"; told != want {
		t.Errorf("the packages are\n%s\nwant\n%s", told, want)
	}
}

func TestAPackageOfWhichGitHasNoFileYetIsNewOnlyWhenItIgnoresNone(t *testing.T) {
	for file, want := range map[string]string{
		"kit/kept.go":  "kit example.com/shop/kit kit kit/kept.go; added Kept kit/kept.go:3\n",
		"kit2/kept.go": "kit2 example.com/shop/kit2 kit added kit2/kept.go; added Kept kit2/kept.go:3\n",
	} {
		repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n", ".gitignore": "gen.go\n"})
		write(t, filepath.Join(repository, "kit", "gen.go"), "package kit\n")
		write(t, filepath.Join(repository, filepath.FromSlash(file)), "package kit\n\nfunc Kept() {}\n")

		if told := packagesIn(reviewOf(t, repository, "HEAD")); told != want {
			t.Errorf("with %s the packages are\n%s\nwant\n%s", file, told, want)
		}
	}
}

// What a variable is, when its text does not say it, is what the check of the two sides gave, and where one of them has none it
// is not known. Each value but for the last ones needs more than the text.
func TestAVariableWithNoTypeChangedForOthersWhenTheTypeOfItsValueDid(t *testing.T) {
	const rest = `
func Of[T any](v T) *T { return &v }

func Two() (int, string) { return 1, "" }

type Box[T any] struct{ V T }

func In[T any](v T) Box[T] { return Box[T]{v} }

type S struct{ A int; B string }

type Other = S

type hidden struct{ A int }

type Slice[T any] = []T

const Unknown string = outside.Word

var (
	S1, S2   = S{}, S{}
	List     = []int{1, 2}
	ByName   = map[string]string{}
	Any  any = 1
	Channel  = make(chan int)
	Words    = make(chan string)
	Pointer  = &S1
	Tagged   = struct{ A int ` + "`a:\"\"`" + ` }{}
	Untagged = struct{ A int }{}
	Array    [2]int
	Longer   [3]int
	Same     = errors.New("a")
	Many     = []outside.T{}
	Resized  = [len(Unknown)]int{}
	Grown    = [len(Unknown) + 1]int{}
	One1     = Box[[]outside.T]{}
	One2     = Box[[]outside.U]{}
	Name1    = Slice[[]outside.T]{}
	Name2    = Slice[[]outside.U]{}
)

const One, Word = 1, "a"
`
	const others, inside, unsure = string(review.Visible), string(review.Inside), string(review.Unsure)
	values := []struct{ was, is, want string }{
		{"Of(5)", `Of("five")`, others}, {"Of(5)", "Of(6)", inside}, {"Of(1).V", "Of(2).V", unsure}, {"In(1).V", `In("a").V`, others}, {"In(1).V", "In(2).V", inside},
		{"append([]int{}, 1)", `append([]string{}, "a")`, others}, {"append([]int{}, 1)", "append([]int{}, 2)", inside},
		{"min(1, 2)", "min(1, 2.5)", others}, {"min(1, 2)", "min(1, 3)", inside}, {"len(List)", "len(ByName)", inside}, {"new(int)", "new(string)", others},
		{"sync.OnceValue(func() int { return 1 })", `sync.OnceValue(func() string { return "" })`, unsure}, {`errors.New("a")`, `errors.New("b")`, unsure},
		{"1", "len(outside.X)", unsure}, {"1", "outside.X", unsure}, {"outside.X", "1", unsure}, {"Of(outside.X)", "Of(outside.Y)", unsure}, {"In(outside.X)", "In(1)", unsure},
		{"[]any{outside.X}", "[]any{outside.Y}", inside}, {"map[string]outside.T{}", `map[string]outside.T{"a": {}}`, inside}, {"map[string]outside.T{}", "map[string]outside.U{}", others},
		{"One", "One + 1", inside}, {"One", "Word", others}, {"One + 1", "One + 1.5", others}, {"One << 2", "One << 3", inside}, {"true", "false", inside}, {"true", "1", others},
		{"S1", "S2", inside}, {"S1", "&S1", others}, {"S1", "Pointer", others}, {"S1", "*Pointer", inside}, {"S1", "Other(S1)", inside}, {"S(S1)", "S(S2)", inside},
		{"S1.A", "S1.B", others}, {"S1.A", "S2.A", inside}, {"List[0]", "List[1]", inside}, {"List[0]", `ByName["a"]`, others}, {"List[1:]", "List[:1]", inside}, {"List[1:]", "Array[:]", inside},
		{"Any.(int)", "Any.(string)", others}, {"<-Channel", "<-Words", others}, {"Of[int](1)", "Of[string](Word)", others}, {"Of[int]", "Of[string]", others}, {"&List[0]", "&List[1]", inside},
		{"Tagged", "Untagged", others}, {"Array", "Longer", others}, {"[...]int{1}", "[...]int{2}", inside}, {"[...]int{1}", "[...]int{1, 2}", others}, {"Many", "Same", unsure}, {"Resized", "Grown", unsure}, {"One1", "One2", unsure}, {"Name1", "Name2", unsure}, {"[...]int{1: 1}", "[...]int{2: 1}", others},
		{"Of(hidden{})", "Of(hidden{1})", inside}, {"func() int { return 1 }", "func() int { return 2 }", inside}, {"func() int { return 1 }", "func() uint { return 2 }", others},
	}
	was, is := "", ""
	for i, each := range values {
		was += fmt.Sprintf("var X%d = %s\n", i, each.was)
		is += fmt.Sprintf("var X%d = %s\n", i, each.is)
	}
	const start = "package s\n\nimport (\n\t\"errors\"\n\t\"sync\"\n\n\t\"example.org/outside\"\n)\n\n"
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/s\n", "s.go": start + was + rest})
	write(t, filepath.Join(repository, "s.go"), start+is+rest)

	declarations := reviewOf(t, repository, "HEAD").Packages[0].Declarations

	for i, each := range values {
		at := slices.IndexFunc(declarations, func(of review.Declaration) bool { return of.Name == fmt.Sprintf("X%d", i) })
		if at < 0 || string(declarations[at].Change) != each.want {
			t.Errorf("from %s to %s, the declaration of %d of %d is %+v, want %s", each.was, each.is, at, len(declarations), declarations[max(at, 0)], each.want)
		}
	}
	if len(declarations) != len(values) {
		t.Errorf("%d declarations changed, want %d", len(declarations), len(values))
	}
}

// To Go, two types are the same whatever their parameters and their results are called, and so they are to who uses the variable.
func TestTheNamesInTheTypeOfAVariableAreNoChangeForOthers(t *testing.T) {
	const others, inside = string(review.Visible), string(review.Inside)
	types := []struct{ was, is, want string }{
		{"func(a int)", "func(b int)", inside}, {"func(int)", "func(a int)", inside}, {"func(a, b int)", "func(a int, c int)", inside},
		{"func() (n int)", "func() int", inside}, {"func() (n int, err error)", "func() (int, error)", inside}, {"func(a ...int)", "func(b ...int)", inside},
		{"*func(a int)", "*func(b int)", inside}, {"[]func(a int)", "[]func(b int)", inside}, {"[2]func(a int)", "[2]func(b int)", inside},
		{"map[string]func(a int)", "map[string]func(b int)", inside}, {"map[interface{ M(a int) }]int", "map[interface{ M(b int) }]int", inside},
		{"<-chan func(a int)", "<-chan func(b int)", inside}, {"func(func(a int)) func(c int)", "func(func(b int)) func(d int)", inside},
		{"struct{ F func(a int) (n int) `x` }", "struct{ F func(b int) (m int) `x` }", inside}, {"struct{ Box[func(a int)] }", "struct{ Box[func(b int)] }", inside},
		{"interface{ M(a int) (n int); N() }", "interface{ M(b int) (m int); N() }", inside}, {"interface{ I; interface{ M(a int) } }", "interface{ I; interface{ M(b int) } }", inside},
		{"Box[func(a int)]", "Box[func(b int)]", inside}, {"List[func(a int)]", "List[func(b int)]", inside}, {"func(a outside.T)", "func(b outside.T)", inside},
		{"func(a int)", "func(a uint)", others}, {"func(a int)", "func(a, b int)", others}, {"func(a int)", "func(a ...int)", others}, {"func(a []int)", "func(a ...int)", others},
		{"func() (n int)", "func() (n uint)", others}, {"func() (n int)", "func() (n int, err error)", others}, {"func(n int)", "func() (n int)", others},
		{"*func(a int)", "**func(a int)", others}, {"[2]func(a int)", "[3]func(a int)", others}, {"<-chan func(a int)", "chan<- func(a int)", others},
		{"map[string]func(a int)", "map[int]func(a int)", others}, {"map[string]func(a int)", "map[string]func(a uint)", others},
		{"struct{ F func(a int) }", "struct{ G func(a int) }", others}, {"struct{ F func(a int) `x` }", "struct{ F func(a int) `y` }", others},
		{"struct{ F func(a int) }", "struct{ F func(a uint) }", others}, {"struct{ Box[func(a int)] }", "struct{ Box Box[func(a int)] }", others},
		{"interface{ M(a int) }", "interface{ M(a uint) }", others}, {"interface{ M(a int) }", "interface{ N(a int) }", others},
		{"interface{ I; M(a int) }", "interface{ J; M(a int) }", others}, {"interface{ I; M(a int) }", "interface{ M(a int) }", others},
		{"Box[func(a int)]", "Box[func(a uint)]", others}, {"Box[func(a int)]", "Other[func(a int)]", others}, {"List[func(a int)]", "List[func(a uint)]", others},
		{"func(a outside.T)", "func(a outside.U)", others},
	}
	values := []struct{ was, is, want string }{
		{"func(a int) int { return a }", "func(b int) int { return b }", inside}, {"func() (n int) { return }", "func() (m int) { return }", inside},
		{"func(a int) int { return a }", "func(a, b int) int { return a }", others}, {"Of(func(a int) {})", "Of(func(b int) {})", inside},
		{"Of(func(a int) {})", "Of(func(a uint) {})", others}, {"first", "second", inside}, {"first", "third", others},
		{"T{}.F", "U{}.F", inside}, {"Given()", "Given(1)", inside},
	}
	const rest = `
func Of[V any](v V) V { return v }

type Box[V any] struct{ V V }

type Other[V any] struct{ V V }

type List[V any] = []V

type I interface{ Close(a int) }

type J interface{ Open(a int) }

type T struct{ F func(a int) }

type U struct{ F func(b int) }

var Rests Handler

var RestsToo = T{}.F

func first(a int) (n int) { return }

func second(b int) (m int) { return }

func third(b string) (m int) { return }
`
	declared := func(of func(was, is string) string) string {
		text := "package s\n\nimport \"example.org/outside\"\n\n"
		for i, each := range types {
			text += fmt.Sprintf("var X%d %s\n", i, of(each.was, each.is))
		}
		for i, each := range values {
			text += fmt.Sprintf("var X%d = %s\n", len(types)+i, of(each.was, each.is))
		}
		return text + rest + of("type Handler func(a int) (n int)\n\nfunc Given(is ...int) func(a int) { return nil }\n",
			"type Handler func(b int) (m int)\n\nfunc Given(is ...int) func(b int) { return nil }\n")
	}
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/s\n", "s.go": declared(func(was, _ string) string { return was })})
	write(t, filepath.Join(repository, "s.go"), declared(func(_, is string) string { return is }))

	got := map[string]string{}
	for _, each := range reviewOf(t, repository, "HEAD").Packages[0].Declarations {
		got[each.Name] = string(each.Change)
	}

	for i, each := range slices.Concat(types, values) {
		if told := got[fmt.Sprintf("X%d", i)]; told != each.want {
			t.Errorf("a variable from %s to %s is told as %q, want %s", each.was, each.is, told, each.want)
		}
	}
	for name, want := range map[string]string{"Handler": inside, "Given": inside, "Rests": "", "RestsToo": ""} {
		if got[name] != want {
			t.Errorf("%s, of which only names changed, is told as %q, want %q", name, got[name], want)
		}
	}
}
