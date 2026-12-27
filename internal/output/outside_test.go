package output

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// used is an outside module that the first packages of the shop, in the order of their names, use.
func used(path string, users, references int, versions ...string) balance.OutsideModule {
	module := balance.OutsideModule{Path: path, Users: shop().Packages()[:users], References: references, Strength: coupling.Model}
	for _, version := range versions {
		version, isReplaced := strings.CutSuffix(version, " replaced")
		module.Required = append(module.Required, coupling.Requirement{Path: path, Version: version, Replaced: isReplaced})
	}
	return module
}

func dependenciesOfShop() Dependencies {
	unseen := manifest.Manifest{BlindSpots: []manifest.BlindSpot{{Name: "timing", Description: "Nor is time."}}, Notes: []manifest.Note{{Name: "cut", Text: "It is cut."}}}
	return Dependencies{Summary: Summary{Name: "example.com/shop", Project: shop(), Manifest: unseen}, Outside: balance.Outside{
		Modules: []balance.OutsideModule{
			used("x.io/log", 8, 1200, "v1.2.0", "v1.4.0 replaced"), used("x.io/sql", 7, 31, "v0.1.0"), used("x.io/tax", 5, 9, "v2.0.0 replaced"),
			used("y.io/far/away", 1, 1),
		},
		StandardPackages: 14, StandardUsers: 7,
	}}
}

const firstFive = "./cmd/shop, ./internal/api, ./internal/billing, ./internal/order, ./internal/order/tax"

func TestTheModulesOutsideTheProjectAreListedWithThePackagesThatUseThem(t *testing.T) {
	const want = `External Dependency Coupling: example.com/shop
═══════════════════════════════════════════════════════════
External modules: 4  Direct references: 1241
Standard library: 14 of its packages, used by 7 packages (88%)

Modules by Breadth:
1. x.io/log (versions: v1.2.0, v1.4.0 replaced; 8 packages (100%), 1200 references, dominant: Model)
   packages: ` + firstFive + ` and 3 more — see --all
2. x.io/sql (version: v0.1.0; 7 packages (88%), 31 references, dominant: Model)
   packages: ` + firstFive + ` and 2 more — see --all
3. x.io/tax (version: v2.0.0 replaced; 5 packages (62%), 9 references, dominant: Model)
   packages: ` + firstFive + `
4. y.io/far/away (module: not known; 1 package (12%), 1 reference, dominant: Model)
   packages: ./cmd/shop

Nothing here is flagged: a module that many packages use is most often used so by design. The list is for a person who plans an upgrade or a replacement of a module, with the packages that it would reach.

Not Analyzed (blind spots):
Run-specific notes:
  - It is cut.
ℹ 1 structural blind spots not analyzed — see --blind-spots.
`
	if got := written(t, dependenciesOfShop()); got != want {
		t.Errorf("the dependencies are\n%s\nwant\n%s", got, want)
	}
}

func TestEveryPackageThatUsesAModuleIsListedWhenAllAreAskedFor(t *testing.T) {
	dependencies := dependenciesOfShop()
	dependencies.All = true

	got := written(t, dependencies)

	want := "   packages: " + firstFive + ", ./internal/store, ./internal/store/memory, ./internal/store/sql\n"
	if !strings.Contains(got, want) || strings.Contains(got, "see --all") {
		t.Errorf("the dependencies are\n%s\nwant in them, and nothing left out,\n%s", got, want)
	}
}

func TestEveryModuleIsListedHoweverManyTheyAre(t *testing.T) {
	dependencies := dependenciesOfShop()
	dependencies.Outside.Modules = nil
	for at := range 30 {
		dependencies.Outside.Modules = append(dependencies.Outside.Modules, used(fmt.Sprintf("x.io/m%02d", at), 1, 1, "v1.0.0"))
	}

	if got := written(t, dependencies); !strings.Contains(got, "\n30. x.io/m29 (version: v1.0.0; ") {
		t.Errorf("the dependencies are\n%s\nwant 30 modules in them", got)
	}
}

func TestWhatIsNotListedAsOutsideTheProjectIsTold(t *testing.T) {
	for _, test := range []struct {
		outside balance.Outside
		want    string
	}{
		{balance.Outside{},
			"External modules: 0  Direct references: 0\nStandard library: not used\n\nNo external module couplings detected.\n\nNothing here"},
		{balance.Outside{StandardPackages: 1, StandardUsers: 1, NotRead: 1}, "\nStandard library: 1 of its packages, used by 1 package (12%)\n" +
			"Not listed: 1 package of the project itself that was not read\n\nNo external"},
		{balance.Outside{StandardPackages: 2, StandardUsers: 8, NotRead: 3}, "\nStandard library: 2 of its packages, used by 8 packages (100%)\n" +
			"Not listed: 3 packages of the project itself that were not read\n\nNo external"},
	} {
		dependencies := dependenciesOfShop()
		dependencies.Outside = test.outside

		expect(t, dependencies, test.want)
	}
}

func TestTheDependenciesLeaveOutTheNotesThatAreOnlyAboutFindings(t *testing.T) {
	text := dependenciesOfShop()
	text.Manifest = manifest.New(manifest.Facts{
		NoHistory: manifest.TurnedOff, UnknownVolatility: []string{"./web"}, Unreadable: []string{"web/w.go"}, OutsideNotRead: true,
	})

	expect(t, text, `
Run-specific notes:
  - 1 file (web/w.go) could not be read or parsed, so the couplings in it are unknown; a gate does not pass on code that could not be read whole.
  - The packages outside the project were not read, so references that pass through their types may be missing.
ℹ `)
	document := written(t, DependenciesJSON{Dependencies: text})
	for area, want := range map[string]bool{
		"files-unreadable": true, "outside-packages-not-read": true, "history-not-read": false, "volatility-unknown": false,
	} {
		if strings.Contains(document, `"area": "`+area+`"`) != want {
			t.Errorf("that the document has the note %s is %t, want %t, as in the text:\n%s", area, !want, want, document)
		}
	}
}

func TestDependenciesThatCannotBeWrittenAreAnError(t *testing.T) {
	full := errors.New("no space left")

	for _, output := range []interface{ Write(io.Writer) error }{dependenciesOfShop(), DependenciesJSON{Dependencies: dependenciesOfShop()}} {
		if err := output.Write(brokenWriter{full}); !errors.Is(err, full) {
			t.Errorf("the error is %v, want %v", err, full)
		}
	}
}

func TestTheDocumentOfTheDependenciesHasWhatTheTextTellsAndIsTheOneOfTheWholeAnalysis(t *testing.T) {
	dependencies := dependenciesOfShop()
	dependencies.Outside.Modules = dependencies.Outside.Modules[2:]
	dependencies.Outside.NotRead = 2
	const packages = `"example.com/shop/cmd/shop","example.com/shop/internal/api","example.com/shop/internal/billing",
		"example.com/shop/internal/order","example.com/shop/internal/order/tax"`
	const want = `{"total_modules":2,"total_references":10,"standard_library":{"packages_used":14,"breadth":7},"own_packages_not_read":2,
		"dependencies":[
			{"module":"x.io/tax","versions":[{"version":"v2.0.0","is_replaced":true}],"breadth":5,"percentage":62.5,
				"total_references":9,"dominant_strength":"Model","source_packages":[` + packages + `]},
			{"module":"y.io/far/away","breadth":1,"percentage":12.5,
				"total_references":1,"dominant_strength":"Model","source_packages":["example.com/shop/cmd/shop"]}]}`

	got := onOneLine(t, written(t, DependenciesJSON{Dependencies: dependencies, Version: "1.2.3"}))

	whole := `{"schema_version":1,"analyzer_version":"1.2.3","external_dependencies":` + onOneLine(t, want) +
		`,"analysis_manifest":{"blind_spots":[{"area":"timing","description":"Nor is time."}],"notes":[{"area":"cut","description":"It is cut."}]}}`
	if got != whole {
		t.Errorf("the document is\n%s\nwant\n%s", got, whole)
	}
	wantField(t, JSON{Summary: dependencies.Summary, Outside: dependencies.Outside}, "external_dependencies", want)
	wantField(t, JSON{Summary: dependencies.Summary}, "external_dependencies",
		`{"total_modules":0,"total_references":0,"standard_library":{"packages_used":0,"breadth":0},"own_packages_not_read":0,"dependencies":[]}`)
}
