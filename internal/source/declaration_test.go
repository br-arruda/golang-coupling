package source_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

func TestAReferenceSaysInWhichDeclarationItIsMade(t *testing.T) {
	for name, test := range map[string]struct{ code, want string }{
		"a function":                    {"func F() { func() { _ = store.Limit }() }", "F: Limit"},
		"its signature":                 {"func F(store.Item) {}", "F: Item"},
		"a method":                      {"type T struct{}\n\nfunc (t T) M() { _ = store.Limit }", "T.M: Limit"},
		"a method of a pointer":         {"type T[K any] struct{}\n\nfunc (*T[K]) M() { _ = store.Limit }", "T.M: Limit"},
		"a method of no known type":     {"func (outside.T) M() { _ = store.Limit }", "M: Limit, M: T"},
		"a type":                        {"type T struct{ a struct{ b store.Item } }", "T: Item"},
		"a method of an interface":      {"type T interface{ M(store.Item) }", "T: Item"},
		"each type of a group":          {"type (\n\tT store.Code\n\tU []store.Item\n)", "T: Code, U: Item"},
		"a type inside a function":      {"func F() {\n\ttype T struct{ a store.Item }\n\tvar x store.Code\n\t_ = x\n}", "F: Item, F: Code"},
		"a variable":                    {"var x = store.New()", "x: New"},
		"a constant":                    {"const (\n\ta = store.Limit\n\tb\n)", "a: Limit"},
		"each variable by its value":    {"var x, y = store.New(), store.Limit", "x: New, y: Limit"},
		"all of them by their type":     {"var x, y store.Item", "x, y: Item"},
		"all of them by the same value": {"var x, y = store.Index[\"\"]", "x, y: Index"},
		"by a type and by values":       {"var x, y store.Code = 1, store.Limit", "x, y: Code, y: Limit"},
		"with no name":                  {"var _ store.Reader", "_: Reader"},
		"a field by its position":       {"func F() { _ = store.Part{1} }", "F: Part, F: Part.Count"},
		"of a package not read":         {"func F() { outside.G() }\n\nvar x = outside.H", "F: G, x: H"},
		"a linkname, by what it ties":   {"//go:linkname own example.com/a/store.hidden\nfunc own()\n\nfunc F() {}", "own: hidden"},
	} {
		t.Run(name, func(t *testing.T) {
			files := maps.Clone(declared)
			files["use/use.go"] = "package use\n\nimport (\n\t\"example.com/a/store\"\n\t\"example.org/outside\"\n)\n\n" + test.code + "\n"

			var made []string
			for _, each := range source.Read(find(t, write(t, files))).Project.Couplings() {
				for _, reference := range each.References {
					if reference.File == "use/use.go" && reference.Kind != coupling.BareImport {
						made = append(made, reference.In+": "+reference.Name)
					}
				}
			}
			got, want := strings.Join(slices.Sorted(slices.Values(made)), ", "), strings.Join(slices.Sorted(slices.Values(splitAfterNames(test.want))), ", ")
			if got != want {
				t.Errorf("%s\nrefers in %s\nwant %s", test.code, got, want)
			}
		})
	}
}

// splitAfterNames splits "x, y: A, F: B" in "x, y: A" and "F: B".
func splitAfterNames(text string) []string {
	var all []string
	open := ""
	for _, part := range strings.Split(text, ", ") {
		open += part
		if strings.Contains(part, ": ") {
			all, open = append(all, open), ""
		} else {
			open += ", "
		}
	}
	return all
}

func TestAnImportWithNoNameUsedIsMadeInNoDeclaration(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod": "module example.com/a\n", "store/store.go": "package store\n",
		"use/use.go": "package use\n\nimport _ \"example.com/a/store\"\n\nfunc F() {}\n",
	})

	want := []coupling.Reference{{Kind: coupling.BareImport, File: "use/use.go", Line: 3, ForEffect: true}}
	if got := source.Read(find(t, root)).Project.Couplings()[0].References; !slices.Equal(got, want) {
		t.Errorf("the references are %+v, want %+v", got, want)
	}
}

// declarationsIn describes in a line each declaration of a package that the model keeps.
func declarationsIn(t *testing.T, project *coupling.Project, importPath string) []string {
	t.Helper()
	var lines []string
	for _, each := range project.Declarations(coupling.Package{ImportPath: importPath, ModulePath: "example.com/a"}) {
		line := fmt.Sprintf("%s %s %s:%d", each.Kind, each.Name, each.File, each.Line)
		if each.IsPart() {
			line += " in " + each.Whole()
		}
		if each.Generated {
			line += " (generated)"
		}
		lines = append(lines, line)
	}
	return lines
}

func expectDeclarations(t *testing.T, files map[string]string, importPath string, want ...string) {
	t.Helper()
	if got := declarationsIn(t, source.Read(find(t, write(t, files))).Project, importPath); !slices.Equal(got, want) {
		t.Errorf("the declarations of %s are\n\t%s\nwant\n\t%s", importPath, strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
	}
}

func TestWhatAPackageDeclaresAndAnotherCanNameIsKept(t *testing.T) {
	expectDeclarations(t, map[string]string{
		"go.mod":       "module example.com/a\n",
		"deep/deep.go": "package deep\n\ntype Item struct{ Level int }\n\nfunc (Item) Read() {}\n",
		"p/a.go": `package p

import "example.com/a/deep"

const Limit, hidden = 1, 2

var (
	Total int
	own   int
)

func New() *Client { return nil }

func help() {}

type Client struct {
	deep.Item
	ID, name int
	Meta struct{ Owner string }
}

func (c *Client) Do() {}

func (c Client) do() {}

type Reader interface {
	Closer
	Read(int)
	read()
}

type Closer interface{ Close() }

type config struct{ Timeout int }

func (config) Check() {}
`,
		"p/b.go": "package p\n\nimport \"example.com/a/deep\"\n\n//line other.go:90\ntype Keyed[K any] struct{ Key K }\n\nfunc (*Keyed[K]) Get() {}\n\n" +
			"type Other Client\n\ntype Same = Client\n\ntype Item = deep.Item\n\ntype Codes []int\n\nfunc (Codes) Len() int { return 0 }\n",
		"p/gen.go":    "// Code generated by a tool. DO NOT EDIT.\npackage p\n\nfunc Made() {}\n",
		"p/p_test.go": "package p\n\nfunc Tested() {}\n",
	}, "example.com/a/p",
		"type Client p/a.go:16",
		"method Client.Do p/a.go:22",
		"field Client.ID p/a.go:18 in Client",
		"field Client.Item p/a.go:17 in Client",
		"field Client.Meta p/a.go:19 in Client",
		"field Client.Meta.Owner p/a.go:19 in Client",
		"type Closer p/a.go:32",
		"method Closer.Close p/a.go:32 in Closer",
		"type Codes p/b.go:16",
		"method Codes.Len p/b.go:18",
		"type Item p/b.go:14",
		"type Keyed p/b.go:6",
		"method Keyed.Get p/b.go:8",
		"field Keyed.Key p/b.go:6 in Keyed",
		"constant Limit p/a.go:5",
		"function Made p/gen.go:4 (generated)",
		"function New p/a.go:12",
		"type Other p/b.go:10",
		"type Reader p/a.go:26",
		"method Reader.Read p/a.go:28 in Reader",
		"type Same p/b.go:12",
		"variable Total p/a.go:8",
		"method config.Check p/a.go:36",
		"field config.Timeout p/a.go:34 in config",
	)
}

func TestAPartOfATypeWithNoNameIsDeclaredInWhatIsAtTheTop(t *testing.T) {
	expectDeclarations(t, map[string]string{
		"go.mod": "module example.com/a\n",
		"p/p.go": `package p

type T struct {
	Deep []struct {
		Map  map[string]struct{ Key, own int }
		hide struct{ Not int }
	}
}

func (T) Get() (a struct{ Code int }, err error) { return }

func (T) get() (a struct{ Not int }) { return }

var Fixed, own struct{ Shared int }

var cases = []struct{ Not int }{}

type Box[V any] struct{ Inner struct{ Value V } }

var Made = Box[int]{}.Inner

func Run(call func() interface{ Stop() }) {
	type local struct{ Not int }
	_ = struct{ Not int }{}
}
`,
	}, "example.com/a/p",
		"type Box p/p.go:18",
		"field Box.Inner p/p.go:18 in Box",
		"field Box.Inner.Value p/p.go:18 in Box",
		"variable Fixed p/p.go:14",
		"field Fixed.Shared p/p.go:14 in Fixed",
		"variable Made p/p.go:20",
		"function Run p/p.go:22",
		"method Run.Stop p/p.go:22 in Run",
		"type T p/p.go:3",
		"field T.Deep p/p.go:4 in T",
		"field T.Deep.Map p/p.go:5 in T",
		"field T.Deep.Map.Key p/p.go:5 in T",
		"method T.Get p/p.go:10",
		"field T.Get.Code p/p.go:10 in T.Get",
	)
}

func TestAPartOfWhatAnotherPackageDeclaresStaysOfThatPackage(t *testing.T) {
	files := map[string]string{
		"go.mod":     "module example.com/a\n",
		"q/q.go":     "package q\n\ntype Box[T any] struct{ Inner struct{ Value T } }\n\nfunc Get() struct{ Code int } { panic(\"\") }\n",
		"p/p.go":     "package p\n\nimport \"example.com/a/q\"\n\nvar Got = q.Get()\n\nvar Far = q.Box[struct{ Height int }]{}.Inner\n",
		"use/use.go": "package use\n\nimport \"example.com/a/p\"\n\nvar x, y = p.Got.Code, p.Far.Value.Height\n",
	}

	expectDeclarations(t, files, "example.com/a/p", "variable Far p/p.go:7", "field Far.Height p/p.go:7 in Far", "variable Got p/p.go:5")
	got := references(t, write(t, files))
	for _, want := range []string{"FieldRead use/use.go:5 q.Get.Code", "FieldRead use/use.go:5 q.Box.Inner.Value", "FieldRead use/use.go:5 p.Far.Height"} {
		if !slices.Contains(got, want) {
			t.Errorf("the references are\n%s\nwant among them %s", strings.Join(got, "\n"), want)
		}
	}
}

func TestANameThatIsNotExportedIsKeptWhenALinknameOfAnotherPackageReachesIt(t *testing.T) {
	expectDeclarations(t, map[string]string{
		"go.mod": "module example.com/a\n",
		"p/p.go": "package p\n\nfunc clock() {}\n\ntype pool struct{}\n\nfunc (*pool) take() {}\n\nvar state int\n\n//go:linkname other example.com/a/p.other\nfunc other() {}\n",
		"use/use.go": "package use\n\nimport _ \"unsafe\"\n\n//go:linkname own example.com/a/p.clock\nfunc own()\n\n" +
			"//go:linkname take example.com/a/p.(*pool).take\nfunc take()\n\n//go:linkname gone example.com/a/p.gone\nfunc gone()\n",
	}, "example.com/a/p", "function clock p/p.go:3", "method pool.take p/p.go:7")
}

func TestThePackagesOfACycleKeepWhatTheyDeclare(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.com/a\n",
		"p/p.go": "package p\n\nimport \"example.com/a/q\"\n\ntype P struct{ Q q.Q }\n",
		"q/q.go": "package q\n\nimport \"example.com/a/p\"\n\ntype Q struct{ P *p.P }\n",
	}
	expectDeclarations(t, files, "example.com/a/p", "type P p/p.go:5", "field P.Q p/p.go:5 in P")
	expectDeclarations(t, files, "example.com/a/q", "type Q q/q.go:5", "field Q.P q/q.go:5 in Q")
}
