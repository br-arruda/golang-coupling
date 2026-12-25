package output

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/nametest"
)

// The names that a person does not read as they are, or that JSON cannot hold.
const (
	unseen  = "zero\u200bw"
	turned  = "in/r\u202el"
	noText  = "x\xff"
	noText2 = "x\xfe"
)

// oddly is a project with these names, in which two directories have two packages each, and what is given of it.
func oddly(t *testing.T) (*coupling.Project, JSON) {
	t.Helper()
	project := projectWith(nametest.Whole(t, "zerow", unseen, turned+"/a", turned+"/b", noText+"/a", noText+"/b", noText2+"/a", noText2+"/b", noText2, `x\xfe`, "x\ufffd")...)
	project.AddReference(in(unseen), in(noText+"/a"), coupling.Reference{Kind: coupling.VariableWrite, Name: "L\u3164", File: unseen + "/a.go", Line: 7})
	return project, documentWith(project, balance.StrongCouplings(project)...)
}

func toldOf(t *testing.T, panel Panel) (document panelDocument) {
	t.Helper()
	if err := json.Unmarshal([]byte(written(t, panel)), &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func TestAPackageOfThePanelHasTheNameOfTheTerminalAndAPathThatNoOtherHas(t *testing.T) {
	project, document := oddly(t)

	packages := toldOf(t, Panel{Summary: document.Summary}).Packages

	paths, names := map[string]bool{}, []string{}
	for _, each := range packages {
		paths[each.Path] = true
		names = append(names, each.Name)
	}
	var want []string
	for _, pkg := range project.Packages() {
		want = append(want, nameOf(project, pkg))
	}
	if len(paths) != len(packages) || !slices.Equal(names, want) {
		t.Errorf("%d packages have %d paths and the names\n%q\nwant as many, and the names that the terminal has\n%q", len(packages), len(paths), names, want)
	}
	if !paths[unseen] {
		t.Errorf("the paths are %#v, want the true name of a package where it is text", paths)
	}
}

func TestAPackageOfThePanelHasItsTrueDirectoryWhereItsPathIsAnotherText(t *testing.T) {
	directories := nametest.Whole(t, "plain", unseen, noText, turned+"/"+noText, `x\xff`)
	project := projectWith(directories...)

	got := map[string]string{}
	for _, each := range toldOf(t, Panel{Summary: Summary{Project: project}}).Packages {
		if each.Directory != "" {
			got[each.Path] = each.Directory
		}
	}

	want := map[string]string{`x\xff`: `"x\xff"`, turned + `/x\xff`: `"in/r\u202el/x\xff"`}
	if slices.Contains(directories, `x\xff`) {
		want[`x\\xff`] = `x\xff`
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the directories are %q, want %q", got, want)
	}
}

// A path is a text here, so that each system tries them all.
func TestTheAddressOfAPathIsOfThatPathAloneAndItsTrueTextIsToldWhereItIsAnother(t *testing.T) {
	for path, want := range map[string][2]string{
		"in/plain": {"in/plain", ""}, unseen: {unseen, ""}, "x\ufffd": {"x\ufffd", ""}, "a|b": {"a|b", ""}, ".": {".", ""},
		`x\xff`: {`x\\xff`, `x\xff`}, `x\\xff`: {`x\\\\xff`, `x\\xff`}, "x\xff": {`x\xff`, `"x\xff"`}, "x\xff\\": {`x\xff\\`, `"x\xff\\"`}, `in\a/b`: {`in\\a/b`, `in\a/b`},
	} {
		if address, directory := addressOf(path), directoryIfOther(path); address != want[0] || directory != want[1] {
			t.Errorf("%q has the address %q and the directory %q, want %q", path, address, directory, want)
		}
	}
}

func TestANoteOfThePanelTellsTheBackquotesOfANameFromThoseOfItsCode(t *testing.T) {
	_, document := oddly(t)
	note := manifest.NoteOf("wide-commits", func(in manifest.Naming) string { return "Of " + in.Name("a`b") + ": run `git`." })

	told := toldOf(t, Panel{Summary: Summary{Project: document.Project, Manifest: manifest.Manifest{Notes: []manifest.Note{note}}}})

	const want = "Of a\\`b: run `git`."
	if got := []string{told.Manifest.Notes[0].Description, told.Start.Together.Notes[0]}; got[0] != want || got[1] != want {
		t.Errorf("the note is told as %q, want %q in both places", got, want)
	}
}

func TestAnImportPathThatIsNotReadAsItIsHasTheOtherFormToo(t *testing.T) {
	_, document := oddly(t)

	for _, each := range toldOf(t, Panel{Summary: document.Summary}).Packages {
		switch each.Path {
		case "zerow":
			if each.ImportPath != module+"/zerow" || each.ImportName != "" {
				t.Errorf("a plain package has the import path %q and %q, want one form", each.ImportPath, each.ImportName)
			}
		case unseen:
			if each.ImportPath != module+"/"+unseen || each.ImportName != `"`+module+`/zero\u200bw"` {
				t.Errorf("the package has the import path %q and %q, want the true one and that of the terminal", each.ImportPath, each.ImportName)
			}
		}
	}
}

func TestADirectoryOfThePanelIsAboveItsPackagesWhateverTheirNames(t *testing.T) {
	_, document := oddly(t)

	told := toldOf(t, Panel{Summary: document.Summary})

	got := map[string]string{}
	for _, directory := range told.Directories[1:] {
		for _, entry := range directory.Entries {
			if path := told.Packages[*entry.Package].Path; path != directory.Path && !strings.HasPrefix(path, directory.Path+"/") {
				t.Errorf("the directory %q has the package %q, want its path to start as that of the directory", directory.Path, path)
			}
		}
		got[directory.Name] = directory.Path
	}
	want := map[string]string{`"./in/r\u202el/"`: turned, `"./x\xfe/"`: `x\xfe`, `"./x\xff/"`: `x\xff`}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the directories are %q, want %q", got, want)
	}
	if plain := toldOf(t, Panel{Summary: documentWith(shop()).Summary}).Directories[1]; plain.Name != "" {
		t.Errorf("the directory %q has another name, %q, want none", plain.Path, plain.Name)
	}
}

func TestAFileOfThePanelHasTheNameOfTheTerminalWhereItIsAnother(t *testing.T) {
	_, document := oddly(t)
	panel := Panel{Summary: document.Summary, CoChanges: []balance.CoChange{
		{First: in(unseen), Second: in(noText), FirstFile: unseen + "/a.go", SecondFile: noText + "/a.go", Commits: 4, Ratio: 1},
		{First: in("zerow"), Second: in(noText2), FirstFile: "zerow/a.go", SecondFile: noText2 + "/a.go", Commits: 3, Ratio: 1},
	}}

	told := toldOf(t, panel)

	want := []panelPair{
		{First: unseen + "/a.go", FirstName: `"zero\u200bw/a.go"`, Second: `"x\xff/a.go"`, Commits: "4", Ratio: "100%"},
		{First: "zerow/a.go", Second: `"x\xfe/a.go"`, Commits: "3", Ratio: "100%"},
	}
	if !reflect.DeepEqual(told.Start.Together.Pairs, want) {
		t.Errorf("the pairs are %#v, want %#v", told.Start.Together.Pairs, want)
	}
	issue := told.Issues[0]
	if want := []panelEvidence{{File: unseen + "/a.go", Name: `"zero\u200bw/a.go"`, Line: 7, What: `writes the variable "L\u3164"`}}; !reflect.DeepEqual(issue.Evidence, want) {
		t.Errorf("the evidence is %#v, want %#v", issue.Evidence, want)
	}
	if issue.Source != `"./zero\u200bw"` || issue.Target != `"./x\xff/a"` {
		t.Errorf("the issue is of %q and %q, want the names of the terminal", issue.Source, issue.Target)
	}
}

func TestEachTextOfThePanelIsAsTheTerminalPrintsIt(t *testing.T) {
	_, document := oddly(t)
	panel := Panel{Summary: document.Summary, Outside: balance.Outside{Modules: []balance.OutsideModule{{Path: "a.example/m\u200b"}, {Path: "a.example/m"}}}}
	panel.Name = "the\u200bshop"
	panel.Report.Issues[0].Description = "It is of f\u3164."
	panel.Manifest = manifest.Manifest{Notes: []manifest.Note{{Name: "wide-commits", Text: "Of f\u3164."}}, Names: map[string][]string{"wide-commits": {"./" + unseen, "./b"}}}

	told := toldOf(t, panel)

	const unknown = "module: not known"
	want := []any{`"the\u200bshop"`, `It is of f\u3164.`, `Of f\u3164.`, []string{`Of f\u3164.`}, []string{`"./zero\u200bw"`, "./b"}, []panelModule{{"a.example/m\u200b", `"a.example/m\u200b"`, unknown}, {"a.example/m", "", unknown}}}
	got := []any{told.Project, told.Issues[0].Description, told.Manifest.Notes[0].Description, told.Start.Together.Notes, told.Names["wide-commits"], told.Modules}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the texts are\n%q\nwant\n%q", got, want)
	}
}
