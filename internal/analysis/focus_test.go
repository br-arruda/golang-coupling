package analysis_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// focusOn is the package in this directory of a project with these files, with nothing committed: no history is needed.
func focusOn(t *testing.T, files map[string]string, directory string) *review.Focus {
	t.Helper()
	root := directoryOf(t, files)
	found := run(t, analysis.Options{Path: root, WithoutHistory: true})
	for _, pkg := range found.Project.Packages() {
		if found.Project.DisplayName(pkg) == coupling.DirectoryName(directory) {
			return found.Focus(pkg)
		}
	}
	t.Fatalf("there is no package in %s", directory)
	return nil
}

// toldOf tells a focus as the review of a change is told in these tests.
func toldOf(focus *review.Focus) (uses, tests string) {
	of := &review.Review{Packages: []review.Package{focus.Package}, Tests: focus.Tests}
	return usesIn(of), testsIn(of)
}

func TestAPackageInFocusHasItsNamesWithTheMostUsersFirstAndTheCandidatesOfTests(t *testing.T) {
	files := shopWithTests()
	files["cli/main.go"] = "package main\n\nimport \"example.com/shop/api\"\n\nfunc main() { _ = api.Opened }\n"

	focus := focusOn(t, files, "store")
	uses, tests := toldOf(focus)

	wantUses := "store [api,cmd,web] [cli] anyone\n" +
		"  Store; by cmd: TypeUse Store cmd/cmd.go:5; by web: TypeUse Store web/web.go:5; 2 of parts\n" +
		"  Store.Close; by cmd: Call Store.Close cmd/cmd.go:5; by web: Call Store.Close web/web.go:5\n" +
		"  Open; by api: Call Open api/api.go:5\n"
	if uses != wantUses {
		t.Errorf("the uses are\n%s\nwant\n%s", uses, wantUses)
	}
	wantTests := "store example.com/shop/store from .: changed\napi example.com/shop/api from .: uses Open of store\n" +
		"web example.com/shop/web from .: uses Store,Store.Close of store\n" +
		"e2e example.com/shop/e2e from .: imports store\nslow example.com/shop/slow from .: imports store not built\n" +
		"tools/x example.com/tools/x from tools: imports store\n"
	if tests != wantTests {
		t.Errorf("the tests are\n%s\nwant\n%s", tests, wantTests)
	}
	if focus.Name != "example.com/shop" || focus.Package.ImportPath != "example.com/shop/store" || focus.Package.Name != "store" || len(focus.Manifest.BlindSpots) == 0 {
		t.Errorf("the focus is %+v, want it named, with what was not analyzed", focus)
	}
	for _, each := range focus.Package.Declarations {
		if each.Change != "" || !each.Visible || each.File != "store/store.go" || each.Line == 0 || each.Kind == "" {
			t.Errorf("the declaration is %+v, want its place and no change", each)
		}
	}
}

func TestAPackageInFocusThatNobodyCanImportHasNoNameAndOneWithNoTestIsTold(t *testing.T) {
	files := maps.Clone(shopWithTests())
	files["cli/main.go"] = "package main\n\nimport \"example.com/shop/api\"\n\nvar Exported = 1\n\nfunc main() { _ = api.Opened }\n"

	focus := focusOn(t, files, "cli")
	uses, tests := toldOf(focus)

	if !focus.Package.Command || uses != "cli [] [] nobody\n" || tests != "without cli example.com/shop/cli\n" {
		t.Errorf("the focus is %+v, with the uses %q and the tests %q, want a command with no name", focus, uses, tests)
	}
}

func TestAPackageInFocusTellsWhatWasNotReadAndNothingAsChanged(t *testing.T) {
	files := shopWithTests()
	files["web/web_windows.go"] = "package web\n"
	files["web/slow.go"] = "//go:build slow\n\npackage web\n"

	focus := focusOn(t, files, "store")

	var names []string
	for _, each := range focus.Manifest.Notes {
		names = append(names, each.Name)
	}
	// The first and the last are of the issues that the package has.
	want := []string{"history-not-read", "files-not-built", "files-behind-tags", "volatility-unknown"}
	if !slices.Equal(names, want) || focus.OtherPlatform != 1 || focus.BehindTags != 1 {
		t.Fatalf("the notes are %q, %d files are for another platform and %d behind a tag, want %q and one of each file", names, focus.OtherPlatform, focus.BehindTags, want)
	}
	if note := focus.Manifest.Notes[2]; !strings.Contains(note.Quoted, `("web/slow.go")`) {
		t.Errorf("the note is %+v, want the file behind the tag", note)
	}
	if note := focus.Manifest.Notes[1]; note.Name != "files-not-built" || !strings.Contains(note.Quoted, `("web/web_windows.go")`) || strings.Contains(note.Text, "changed") {
		t.Errorf("the note is %+v, want the file and nothing told as changed", note)
	}
}

func TestTheNamesOfAPackageInFocusAreInTheOrderOfTheirUsersAndThenOfTheirUses(t *testing.T) {
	const imports = "\n\nimport \"example.com/shop/store\"\n\n"

	focus := focusOn(t, map[string]string{
		"go.mod":         goModOfShop,
		"store/store.go": "package store\n\nfunc Never() {}\n\nfunc Once() {}\n\nfunc Thrice() {}\n\nfunc Wide() {}\n",
		"a/a.go":         "package a" + imports + "func A() { store.Wide(); store.Once(); store.Thrice(); store.Thrice(); store.Thrice() }\n",
		"b/b.go":         "package b" + imports + "func B() { store.Wide() }\n",
	}, "store")

	var names []string
	for _, each := range focus.Package.Declarations {
		names = append(names, each.Name)
	}
	if want := []string{"Wide", "Thrice", "Once", "Never"}; !slices.Equal(names, want) {
		t.Errorf("the names are %q, want %q", names, want)
	}
}
