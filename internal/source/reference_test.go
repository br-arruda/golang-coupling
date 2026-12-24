package source_test

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// declared are the packages that the tests of a use refer to. Package deep is reached through the types of store.
var declared = map[string]string{
	"go.mod": "module example.com/a\n",
	"deep/deep.go": `package deep

type Base struct{ Level int }

func (Base) Describe() string { return "" }

type Sizer interface{ Size() int }
`,
	"store/store.go": `package store

import "example.com/a/deep"

type Item struct {
	deep.Base
	ID   int
	Tags []string
	Part Part
	Next *Item
	Meta struct{ Owner string }
}

func (Item) Label() string { return "" }

func (*Item) Lock() {}

type Part struct{ Count int }

type Reader interface{ Read() Item }

type Code int

type Keyed[K comparable] struct{ Key K }

func (Keyed[K]) Get() K { panic("") }

type Handler func(Item)

const Limit = 10

var (
	Default Item
	Shared  *Item
	Index   map[string]*Item
	List    []Item
	Total   int
	Source  Reader
	Closer  interface{ Close() }
)

func New() Item { return Item{} }

func Size() deep.Sizer { return nil }

func Convert[T any](v any) (t T) { return t }
`,
}

// uses lists what a file that imports store refers to, each as its kind, its package and its name.
func uses(t *testing.T, code string) []string {
	t.Helper()
	files := maps.Clone(declared)
	files["use/use.go"] = "package use\n\nimport (\n\t\"example.com/a/store\"\n\t\"example.org/outside\"\n\t\"unsafe\"\n)\n\n" + code
	var lines []string
	for _, each := range references(t, write(t, files)) {
		if kind, name, ok := strings.Cut(each, " use/use.go:"); ok {
			_, name, _ = strings.Cut(name, " ")
			lines = append(lines, kind+" "+name)
		}
	}
	return lines
}

// references describes each reference of a project in a line, in the order of the model.
func references(t *testing.T, root string) []string {
	t.Helper()
	var lines []string
	for _, each := range source.Read(find(t, root)).Couplings() {
		for _, reference := range each.References {
			lines = append(lines, describe(each.Target, reference))
		}
	}
	return lines
}

func describe(target coupling.Package, reference coupling.Reference) string {
	return fmt.Sprintf("%s %s:%d %s.%s", reference.Kind, reference.File, reference.Line, path.Base(target.ImportPath), reference.Name)
}

// useCases checks, by its name, what each code refers to in any order, separated by commas.
func useCases(t *testing.T, cases map[string][2]string) {
	t.Helper()
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			got, want := uses(t, test[0]), strings.Split(test[1], ", ")
			slices.Sort(got)
			slices.Sort(want)
			if test[1] == "" {
				want = nil
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s\nrefers to\n\t%s\nwant\n\t%s", test[0], strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
		})
	}
}

func TestAReferenceSaysWhereItIsMade(t *testing.T) {
	files := maps.Clone(declared)
	files["use/below/b.go"] = "package below\n\nimport \"example.com/a/store\"\n\nvar x = store.\n\tNew()\n"
	files["use/below/a.go"] = "package below\n\nimport s \"example.com/a/store\"\n\n//line other.go:99\nconst y = s.Limit\n"
	files["use/dot.go"] = "package use\n\nimport . \"example.com/a/store\"\n\nvar x, y = New(), Limit\n"
	files["tool/go.mod"] = "module example.com/tool\n"
	files["tool/t.go"] = "package tool\n\nimport \"example.com/a/store\"\n\nvar x = store.New()\n"

	got := references(t, write(t, files))

	want := []string{
		"TypeUse store/store.go:44 deep.Sizer",
		"Call use/dot.go:5 store.New",
		"ConstantUse use/dot.go:5 store.Limit",
		"ConstantUse use/below/a.go:6 store.Limit",
		"Call use/below/b.go:6 store.New",
		"Call tool/t.go:5 store.New",
	}
	got = slices.DeleteFunc(got, func(each string) bool { return strings.HasSuffix(each, "deep.Base") })
	if !slices.Equal(got, want) {
		t.Errorf("the references are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAFunctionOrAMethodIsACallOnlyWhereItIsCalled(t *testing.T) {
	useCases(t, map[string][2]string{
		"a function":                   {"var x = store.New()", "Call store.New"},
		"in parentheses":               {"func f() { (store.New)() }", "Call store.New"},
		"deferred":                     {"func f() { defer store.New(); go store.New() }", "Call store.New, Call store.New"},
		"instantiated":                 {"var x = store.Convert[int](1)", "Call store.Convert"},
		"a function named":             {"var x = store.New", "FunctionValue store.New"},
		"a function given to a call":   {"var x = outside.Use(store.New)", "FunctionValue store.New"},
		"instantiated, named":          {"var x = store.Convert[int]", "FunctionValue store.Convert"},
		"a method":                     {"func f() { x := store.New(); x.Label() }", "Call store.New, Call store.Item.Label"},
		"a method of an interface":     {"func f(r store.Reader) { r.Read() }", "TypeUse store.Reader, Call store.Reader.Read"},
		"a method of a generic type":   {"func f(k store.Keyed[int]) { k.Get() }", "TypeUse store.Keyed, Call store.Keyed.Get"},
		"a method named":               {"func f() any { x := store.New(); return x.Label }", "Call store.New, FunctionValue store.Item.Label"},
		"a method of the type":         {"var x = store.Item.Label", "TypeUse store.Item, FunctionValue store.Item.Label"},
		"a method of the type, called": {"func f(i store.Item) { store.Item.Label(i) }", "TypeUse store.Item, TypeUse store.Item, Call store.Item.Label"},
		"through an embedded type":     {"func f() { x := store.New(); x.Describe() }", "Call store.New, Call deep.Base.Describe"},
		"of a type never named":        {"func f() { store.Size().Size() }", "Call store.Size, Call deep.Sizer.Size"},
		"of an interface with no name": {"func f() { store.Closer.Close() }", "VariableRead store.Closer, Call store.Close"},
		"of the package itself":        {"func g() {}\n\nfunc f() { g() }", ""},
	})
}

func TestAConstantAndATypeAreUsedByTheirNames(t *testing.T) {
	useCases(t, map[string][2]string{
		"a constant":            {"const x = store.Limit + 1", "ConstantUse store.Limit"},
		"in a signature":        {"func f(a store.Item, b ...*store.Item) (c []store.Part) { return nil }", "TypeUse store.Item, TypeUse store.Item, TypeUse store.Part"},
		"as a receiver's field": {"type T struct { a store.Item; b map[store.Code]store.Part }", "TypeUse store.Item, TypeUse store.Code, TypeUse store.Part"},
		"of a variable":         {"var x store.Item", "TypeUse store.Item"},
		"in a conversion":       {"var x = store.Code(1)", "TypeUse store.Code"},
		"in make and new":       {"var x, y = make([]store.Item, 1), new(store.Part)", "TypeUse store.Item, TypeUse store.Part"},
		"as a type argument":    {"var x store.Keyed[store.Code]", "TypeUse store.Keyed, TypeUse store.Code"},
		"in an assertion":       {"func f(a any) { _ = a.(store.Item) }", "TypeUse store.Item"},
		"in a type switch":      {"func f(a any) { switch a.(type) { case store.Item, *store.Part: } }", "TypeUse store.Item, TypeUse store.Part"},
		"in an empty literal":   {"var x = store.Item{}", "TypeUse store.Item"},
		"in a literal of other": {"var x = []store.Item{{}, {}}", "TypeUse store.Item"},
		"in an alias":           {"type T = store.Item", "TypeUse store.Item"},
		"in a constraint":       {"type T interface{ ~int | store.Code }", "TypeUse store.Code"},
		"in a satisfaction":     {"var _ store.Reader = (*T)(nil)\n\ntype T struct{}", "TypeUse store.Reader"},
	})
}

func TestAVariableOfAnotherPackageIsRead(t *testing.T) {
	useCases(t, map[string][2]string{
		"by its name":           {"var x = store.Total", "VariableRead store.Total"},
		"by its address":        {"var x = &store.Default", "VariableRead store.Default"},
		"by an element":         {"var x = store.Index[\"a\"]", "VariableRead store.Index"},
		"as an index":           {"func f(x []int) { x[store.Total] = 1 }", "VariableRead store.Total"},
		"as what is assigned":   {"func f() (x int) { x = store.Total; return }", "VariableRead store.Total"},
		"by a method":           {"func f() { store.Default.Lock() }", "VariableRead store.Default, Call store.Item.Lock"},
		"by an interface":       {"func f() { store.Source.Read() }", "VariableRead store.Source, Call store.Reader.Read"},
		"ranged over":           {"func f() { for range store.List {} }", "VariableRead store.List"},
		"a variable of its own": {"var Total int\n\nfunc f() { Total = 1 }", ""},
	})
}

func TestAVariableOfAnotherPackageIsWritten(t *testing.T) {
	useCases(t, map[string][2]string{
		"assigned":                 {"func f() { store.Total = 1 }", "VariableWrite store.Total"},
		"among others":             {"func f() { a, (store.Total) = 1, 2; _ = a }", "VariableWrite store.Total"},
		"with an operation":        {"func f() { store.Total += 1 }", "VariableWrite store.Total"},
		"incremented":              {"func f() { store.Total++; store.Total-- }", "VariableWrite store.Total, VariableWrite store.Total"},
		"by a loop":                {"func f() { for store.Total = range 3 {} }", "VariableWrite store.Total"},
		"as the value of a loop":   {"func f(x []int) { for _, store.Total = range x {} }", "VariableWrite store.Total"},
		"by a receive":             {"func f(c chan int) { select { case store.Total = <-c: } }", "VariableWrite store.Total"},
		"what it points to":        {"func f() { *store.Shared = store.Default }", "VariableWrite store.Shared, VariableRead store.Default"},
		"an element":               {"func f() { store.Index[\"a\"] = nil }", "VariableWrite store.Index"},
		"by delete":                {"func f() { delete(store.Index, \"a\") }", "VariableWrite store.Index"},
		"by clear":                 {"func f() { clear((store.Index)) }", "VariableWrite store.Index"},
		"appended to":              {"func f() { store.List = append(store.List, store.Default) }", "VariableWrite store.List, VariableRead store.List, VariableRead store.Default"},
		"not by another delete":    {"func f() { delete := func(any) {}; delete(store.Index) }", "VariableRead store.Index"},
		"not as the deleted key":   {"func f(x map[int]int) { delete(x, store.Total) }", "VariableRead store.Total"},
		"not as the key it writes": {"func f(x map[int]int) { x[store.Total]++ }", "VariableRead store.Total"},
	})
}
