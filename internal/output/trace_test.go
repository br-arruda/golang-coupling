package output

import (
	"fmt"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// traceOf is the text for a name of a small project whose packages declare what is given.
func traceOf(name string, declared map[coupling.Package][]coupling.Declaration, uses func(*coupling.Project)) Trace {
	project := analyzed(module)
	for pkg, declarations := range declared {
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg)})
		project.Declare(pkg, declarations)
	}
	if uses != nil {
		uses(project)
	}
	return Trace{Of: name, Found: project.Trace(name), Summary: Summary{Project: project, Manifest: manifest.Manifest{
		Notes: []manifest.Note{{Text: "One note."}}, BlindSpots: []manifest.BlindSpot{{Name: "spot", Description: "Not seen."}},
	}}}
}

func expectText(t *testing.T, output Trace, want string) {
	t.Helper()
	if got := written(t, output); got != want {
		t.Errorf("the text is\n%s\nwant\n%s", got, want)
	}
}

const notSeen = `
Not Analyzed (blind spots):
Run-specific notes:
  - One note.
ℹ 1 structural blind spots not analyzed — see --blind-spots.
`

func TestANameIsTracedInEachPackageThatDeclaresIt(t *testing.T) {
	store, memory, web := in("store"), in("store/memory"), in("web")
	declared := map[coupling.Package][]coupling.Declaration{
		store:  {{Name: "New", Kind: coupling.FunctionDeclaration, File: "store/s.go", Line: 9}},
		memory: {{Name: "New", Kind: coupling.FunctionDeclaration, File: "store/memory/m.go", Line: 5, Generated: true}},
		web:    nil,
	}

	expectText(t, traceOf("New", declared, func(project *coupling.Project) {
		http := coupling.Package{ImportPath: "net/http"}
		for _, each := range []struct {
			from, to  coupling.Package
			reference coupling.Reference
		}{
			{store, http, coupling.Reference{Kind: coupling.Call, File: "store/s.go", Line: 11, Name: "Get", In: "New"}},
			{store, web, coupling.Reference{Kind: coupling.VariableWrite, File: "store/s.go", Line: 12, Name: "Total", In: "New"}},
			{store, web, coupling.Reference{Kind: coupling.FieldRead, File: "store/s.go", Line: 10, Name: "Page.ID", In: "New"}},
			{web, store, coupling.Reference{Kind: coupling.Call, File: "web/w.go", Line: 30, Name: "New", In: "Serve"}},
			{web, store, coupling.Reference{Kind: coupling.Linkname, File: "web/w.go", Line: 3, Name: "New", In: "own"}},
			{memory, store, coupling.Reference{Kind: coupling.FunctionValue, File: "store/memory/m.go", Line: 7, Name: "New", In: "Memory.Open"}},
		} {
			project.AddReference(each.from, each.to, each.reference)
		}
	}), `Dependency Trace: New
══════════════════════════════════════════════════

📍 Defined in:
   ./store (function) - store/s.go:9

📤 Depends on (3 items):
   ./web
      🟡 Page.ID (FieldRead, Model) - store/s.go:10
      🟠 Total (VariableWrite, Functional) - store/s.go:12
   net/http
      🟢 Get (Call, Contract) - store/s.go:11

📥 Depended by (3 items):
   ./store/memory
      🟢 Memory.Open (FunctionValue, Contract) - store/memory/m.go:7
   ./web
      🔴 own (Linkname, Intrusive) - web/w.go:3
      🟢 Serve (Call, Contract) - web/w.go:30

📍 Defined in:
   ./store/memory (function) - store/memory/m.go:5

📤 Depends on: not read, since a tool wrote the file

📥 Depended by (0 items):
   (none)

The uses inside the package that declares the name are not listed, since only what crosses a package is read as a coupling.
`+notSeen)
}

func TestTheTraceOfATypeAndOfItsPartsSaysWhatIsToldElsewhere(t *testing.T) {
	declared := map[coupling.Package][]coupling.Declaration{in("store"): {
		{Name: "Item", Kind: coupling.TypeDeclaration, File: "store/s.go", Line: 3},
		{Name: "Item.ID", Kind: coupling.FieldDeclaration, File: "store/s.go", Line: 4, Depth: 1},
		{Name: "Item.Lock", Kind: coupling.MethodDeclaration, File: "store/s.go", Line: 8},
		{Name: "Item.Lock.Owner", Kind: coupling.FieldDeclaration, File: "store/s.go", Line: 8, Depth: 1},
		{Name: "Table", Kind: coupling.VariableDeclaration, File: "store/s.go", Line: 10},
		{Name: "Table.Row", Kind: coupling.FieldDeclaration, File: "store/s.go", Line: 10, Depth: 1},
		{Name: "own.Row", Kind: coupling.FieldDeclaration, File: "store/s.go", Line: 12, Depth: 1},
	}}
	const members = "The uses of its methods and fields are told with their own names, as in --trace Client.Do.\n"
	for name, want := range map[string]string{
		"Item":            "📤 Depends on (0 items):\n   (none)\n\n📥 Depended by (0 items):\n   (none)\n\n" + onlyWhatCrosses + members + notSeen,
		"Item.ID":         "📤 Depends on (0 items, those of the whole type Item):\n   (none)\n\n📥 Depended by (0 items):\n   (none)\n\n" + onlyWhatCrosses + notSeen,
		"Item.Lock.Owner": "📤 Depends on (0 items, those of the whole method Item.Lock):\n",
		"Table.Row":       "📤 Depends on (0 items, those of the whole variable Table):\n",
		"own.Row":         "📤 Depends on (0 items, those of the whole type own):\n",
		"Item.Lock":       "📤 Depends on (0 items):\n   (none)\n\n📥 Depended by (0 items):\n   (none)\n\n" + onlyWhatCrosses + notSeen,
	} {
		expect(t, traceOf(name, declared, nil), want)
	}
}

func TestANameThatNothingDeclaresGetsTheOnesThatContainIt(t *testing.T) {
	var many []coupling.Declaration
	for i := range 11 {
		many = append(many, coupling.Declaration{Name: fmt.Sprintf("Client.Do%02d", i), Kind: coupling.MethodDeclaration})
	}
	const start = "Item 'do' not found: no package of the project declares it as a name that another package can use, " +
		"exported or reached by a //go:linkname.\n\n"
	for name, test := range map[string]struct {
		declared []coupling.Declaration
		want     string
	}{
		"none": {nil, "No similar items found.\n"},
		"some": {[]coupling.Declaration{{Name: "Done", Kind: coupling.VariableDeclaration}, {Name: "Client.Do", Kind: coupling.MethodDeclaration}},
			"Similar items:\n  - Client.Do (method in ./http)\n  - Done (variable in ./http)\n"},
		"ten": {many[:10], `Similar items:
  - Client.Do00 (method in ./http)
  - Client.Do01 (method in ./http)
  - Client.Do02 (method in ./http)
  - Client.Do03 (method in ./http)
  - Client.Do04 (method in ./http)
  - Client.Do05 (method in ./http)
  - Client.Do06 (method in ./http)
  - Client.Do07 (method in ./http)
  - Client.Do08 (method in ./http)
  - Client.Do09 (method in ./http)
`},
	} {
		t.Run(name, func(t *testing.T) {
			expectText(t, traceOf("do", map[coupling.Package][]coupling.Declaration{in("http"): test.declared}, nil), start+test.want+notSeen)
		})
	}
	expect(t, traceOf("do", map[coupling.Package][]coupling.Declaration{in("http"): many}, nil), "Do09 (method in ./http)\n  ... and 1 more\n"+notSeen)
}

func TestATraceLeavesOutTheNotesThatAreOnlyAboutFindings(t *testing.T) {
	trace := traceOf("do", nil, nil)
	trace.Manifest = manifest.New(manifest.Facts{
		NoHistory: manifest.TurnedOff, UnknownVolatility: []string{"./web"}, Unreadable: []string{"web/w.go"}, OutsideNotRead: true,
	})

	expect(t, trace, `
Not Analyzed (blind spots):
Run-specific notes:
  - 1 file (web/w.go) could not be read or parsed, so the couplings in it are unknown; a gate does not pass on code that could not be read whole.
  - The packages outside the project were not read, so references that pass through their types may be missing.
ℹ `)
	trace.Manifest = manifest.New(manifest.Facts{NoHistory: manifest.TurnedOff})
	expect(t, trace, "\nNot Analyzed (blind spots):\nℹ ")
}

func TestATraceDescribesTheBlindSpotsWhenAsked(t *testing.T) {
	trace := traceOf("do", nil, nil)
	trace.BlindSpots = true

	expect(t, trace, "Structural blind spots:\n  - spot: Not seen.\n")
}
