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

type Handlers []Handler

const Limit = 10

var (
	Default Item
	Shared  *Item
	Index   map[string]*Item
	List    []Item
	Total   int
	Queue   chan *Item
	Source  Reader
	Closer  interface{ Close() }
)

func New() Item { return Item{} }

func Size() deep.Sizer { return nil }

func Convert[T any](v any) (t T) { return t }

type Pair[K, V any] struct{ First K }

func Both[A, B any](a A) (b B) { return b }

type Portion = Part

func (Portion) Sum() int { return 0 }
`,
}

// uses lists what a file that imports store refers to, each as its kind, its package and its name.
func uses(t *testing.T, code string) []string {
	t.Helper()
	files := maps.Clone(declared)
	files["use/use.go"] = "package use\n\nimport (\n\t\"example.com/a/store\"\n\t\"example.org/outside\"\n\t\"log\"\n\t\"os\"\n\t\"runtime\"\n\t\"unsafe\"\n)\n\n" + code
	var lines []string
	for _, each := range references(t, write(t, files)) {
		if kind, name, ok := strings.Cut(each, " use/use.go:"); ok {
			_, name, _ = strings.Cut(name, " ")
			lines = append(lines, kind+" "+name)
		}
	}
	return lines
}

// references describes in a line each reference that uses a name of another package of the project, in the order of the
// model.
func references(t *testing.T, root string) []string {
	t.Helper()
	return referencesOf(t, root, func(tied coupling.Coupling, reference coupling.Reference) bool {
		return tied.Internal() && reference.Kind != coupling.BareImport
	})
}

func referencesOf(t *testing.T, root string, kept func(coupling.Coupling, coupling.Reference) bool) []string {
	t.Helper()
	var lines []string
	project := source.Read(find(t, root)).Project
	for _, each := range project.Couplings() {
		for _, reference := range each.References {
			if kept(each, reference) {
				lines = append(lines, describe(each.Target, reference))
			}
		}
	}
	for _, each := range undeclared(project) {
		t.Errorf("no declaration of its package has the name of the reference %s", each)
	}
	return lines
}

// undeclared lists the references inside the project that name what no declaration has, so that no one can follow them. An
// import with no name used names nothing, and a linkname says what the code writes, whether or not something has that name.
func undeclared(project *coupling.Project) []string {
	var lines []string
	for _, each := range project.Couplings() {
		names := map[string]bool{}
		for _, declaration := range project.Declarations(each.Target) {
			names[declaration.Name] = true
		}
		for _, reference := range each.References {
			isTold := reference.Kind == coupling.BareImport || reference.Kind == coupling.Linkname
			if each.Internal() && !isTold && !names[reference.Name] {
				lines = append(lines, describe(each.Target, reference))
			}
		}
	}
	return lines
}

func describe(target coupling.Package, reference coupling.Reference) string {
	line := fmt.Sprintf("%s %s:%d %s.%s", reference.Kind, reference.File, reference.Line, path.Base(target.ImportPath), reference.Name)
	if reference.OfUnread {
		line += " of a type not read"
	}
	return line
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
		"TypeUse store/store.go:47 deep.Sizer",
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
		"instantiated with two":        {"var x = store.Both[int, string](1)", "Call store.Both"},
		"declared by an alias":         {"func f(p store.Part) { p.Sum() }", "TypeUse store.Part, Call store.Part.Sum"},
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
		"of an interface with no name": {"func f() { store.Closer.Close() }", "VariableRead store.Closer, Call store.Closer.Close"},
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
		"of an unknown value":   {"var x = outside.F().(store.Item)", "TypeUse store.Item"},
		"as an unknown key":     {"var x = outside.M{store.Limit: 1}", "ConstantUse store.Limit"},
		"of a hidden package":   {"func f(store struct{ Limit int }) { _ = outside.M{store.Limit: 1} }", ""},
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
		"assigned":                  {"func f() { store.Total = 1 }", "VariableWrite store.Total"},
		"among others":              {"func f() { a, (store.Total) = 1, 2; _ = a }", "VariableWrite store.Total"},
		"with an operation":         {"func f() { store.Total += 1 }", "VariableWrite store.Total"},
		"incremented":               {"func f() { store.Total++; store.Total-- }", "VariableWrite store.Total, VariableWrite store.Total"},
		"by a loop":                 {"func f() { for store.Total = range 3 {} }", "VariableWrite store.Total"},
		"as the value of a loop":    {"func f(x []int) { for _, store.Total = range x {} }", "VariableWrite store.Total"},
		"by a receive":              {"func f(c chan int) { select { case store.Total = <-c: } }", "VariableWrite store.Total"},
		"what it points to":         {"func f() { *store.Shared = store.Default }", "VariableWrite store.Shared, VariableRead store.Default"},
		"an element":                {"func f() { store.Index[\"a\"] = nil }", "VariableWrite store.Index"},
		"by delete":                 {"func f() { delete(store.Index, \"a\") }", "VariableWrite store.Index"},
		"by clear":                  {"func f() { clear((store.Index)) }", "VariableWrite store.Index"},
		"appended to":               {"func f() { store.List = append(store.List, store.Default) }", "VariableWrite store.List, VariableRead store.List, VariableRead store.Default"},
		"through a slice of it":     {"func f() { store.List[1:][0] = store.Default }", "VariableWrite store.List, VariableRead store.Default"},
		"through its address":       {"func f() { (&store.Default).ID = 1; *(&store.Total) = 1 }", "VariableWrite store.Default, FieldWrite store.Item.ID, VariableWrite store.Total"},
		"by copy":                   {"func f() { copy(store.List, store.List[1:]) }", "VariableWrite store.List, VariableRead store.List"},
		"by copy, in part":          {"func f() { copy(store.List[1:], nil) }", "VariableWrite store.List"},
		"not by its address given":  {"func f(g func(*int), x map[*int]int) { g(&store.Total); x[&store.Total] = 1 }", "VariableRead store.Total, VariableRead store.Total"},
		"not as a limit of a slice": {"func f(x []int) { x[store.Total:][0] = 1 }", "VariableRead store.Total"},
		"not by what it gives":      {"func f() { (<-store.Queue).ID = 1 }", "VariableRead store.Queue, FieldWrite store.Item.ID"},
		"not by another delete":     {"func f() { delete := func(any) {}; delete(store.Index) }", "VariableRead store.Index"},
		"not by another call":       {"func f() { func(any) {}(store.Index) }", "VariableRead store.Index"},
		"not as the deleted key":    {"func f(x map[int]int) { delete(x, store.Total) }", "VariableRead store.Total"},
		"not as the key it writes":  {"func f(x map[int]int) { x[store.Total]++ }", "VariableRead store.Total"},
	})
}

func TestAFieldIsReadWrittenOrGivenByItsAddress(t *testing.T) {
	const parameter = "TypeUse store.Item, "
	useCases(t, map[string][2]string{
		"read":                       {"func f(x store.Item) int { return x.ID }", parameter + "FieldRead store.Item.ID"},
		"read by a method of its":    {"func f(x store.Item) { (x.Next).Lock() }", parameter + "FieldRead store.Item.Next, Call store.Item.Lock"},
		"assigned":                   {"func f(x store.Item) { x.ID = 1 }", parameter + "FieldWrite store.Item.ID"},
		"with an operation":          {"func f(x *store.Item) { x.ID += 1; (x.ID)++ }", parameter + "FieldWrite store.Item.ID, FieldWrite store.Item.ID"},
		"by a loop":                  {"func f(x store.Item) { for x.ID = range 3 {} }", parameter + "FieldWrite store.Item.ID"},
		"the element of one":         {"func f(x store.Item) { x.Tags[0] = \"\" }", parameter + "FieldRead store.Item.Tags"},
		"the field of one":           {"func f(x store.Item) { x.Part.Count = 1 }", parameter + "FieldRead store.Item.Part, FieldWrite store.Part.Count"},
		"its address":                {"func f(x store.Item) any { return &(x.ID) }", parameter + "FieldAddress store.Item.ID"},
		"the address of a field":     {"func f(x store.Item) any { return &x.Part.Count }", parameter + "FieldRead store.Item.Part, FieldAddress store.Part.Count"},
		"through an embedded type":   {"func f(x store.Item) int { return x.Level }", parameter + "FieldRead deep.Base.Level"},
		"the embedded type itself":   {"func f(x store.Item) any { return x.Base }", parameter + "FieldRead store.Item.Base"},
		"of a generic type":          {"func f(x store.Keyed[int]) int { return x.Key }", "TypeUse store.Keyed, FieldRead store.Keyed.Key"},
		"of a struct with no name":   {"func f(x store.Item) string { return x.Meta.Owner }", parameter + "FieldRead store.Item.Meta, FieldRead store.Item.Meta.Owner"},
		"of a value never named":     {"func f() int { x := store.New(); return x.ID }", "Call store.New, FieldRead store.Item.ID"},
		"of a type defined from it":  {"type T store.Part\n\nfunc f(x T) int { return x.Count }", "StructDefinition store.Part, FieldRead store.Part.Count"},
		"of a variable, written":     {"func f() { store.Default.ID = 1 }", "VariableWrite store.Default, FieldWrite store.Item.ID"},
		"of what a variable returns": {"func f() { store.Source.Read().Tags[0] = \"\" }", "VariableRead store.Source, Call store.Reader.Read, FieldRead store.Item.Tags"},
		"of the package itself":      {"type T struct{ a int }\n\nfunc f(x T) int { return x.a }", ""},
	})
}

func TestAPartOfATypeWithNoNameIsToldByThePathToItFromWhatIsDeclared(t *testing.T) {
	const shapes = `package p

type Item struct {
	Meta   struct{ Owner struct{ Name string } }
	Tags   []struct{ Key string }
	Index  map[string]*struct{ Size int }
	Rows   map[struct{ Row int }]int
	Source interface{ Read() struct{ Line int } }
	Give   func() (<-chan struct{ Done bool }, error)
	Fixed  [1]struct{ Place int }
}

func (*Item) Head() struct{ Title string } { panic("") }

type Alpha List

type List []struct{ Name string }

type Same = struct{ Count int }

type Reader interface {
	interface{ Close() }
	Next() struct{ Page int }
}

type Shut = interface{ Shut() }

type Box[T any] struct{ Inner struct{ Value T } }

type Lid[T any] = struct{ Over T }

type Outer struct{ base }

type base struct{ Deep struct{ Level int } }

var (
	Config  struct{ Port int }
	Cases   = []struct{ Want string }{{"x"}}
	Table   = private
	private = [][]struct{ Cell int }{}
	Held    Box[struct{ Weight int }]
	Aliased Lid[struct{ Width int }]
	Inside  = Box[struct{ Height int }]{}.Inner
)

func Get() struct{ Code int } { panic("") }

func Take(struct{ Depth int }) {}

func Given[T any](func(T)) (t T) { return t }
`
	for name, test := range map[string][2]string{
		"in a field, at two depths":      {"var i p.Item; _ = i.Meta.Owner.Name", "TypeUse Item, FieldRead Item.Meta, FieldRead Item.Meta.Owner, FieldRead Item.Meta.Owner.Name"},
		"written":                        {"var i p.Item; i.Meta.Owner.Name = ``", "TypeUse Item, FieldRead Item.Meta, FieldRead Item.Meta.Owner, FieldWrite Item.Meta.Owner.Name"},
		"in the elements of a slice":     {"var i p.Item; _ = i.Tags[0].Key", "TypeUse Item, FieldRead Item.Tags, FieldRead Item.Tags.Key"},
		"in the elements of an array":    {"var i p.Item; _ = i.Fixed[0].Place", "TypeUse Item, FieldRead Item.Fixed, FieldRead Item.Fixed.Place"},
		"in a pointer of a map":          {"var i p.Item; _ = i.Index[``].Size", "TypeUse Item, FieldRead Item.Index, FieldRead Item.Index.Size"},
		"in the key of a map":            {"var i p.Item; for k := range i.Rows { _ = k.Row }", "TypeUse Item, FieldRead Item.Rows, FieldRead Item.Rows.Row"},
		"in an interface and its result": {"var i p.Item; _ = i.Source.Read().Line", "TypeUse Item, FieldRead Item.Source, Call Item.Source.Read, FieldRead Item.Source.Read.Line"},
		"in a channel that is given":     {"var i p.Item; c, _ := i.Give(); _ = (<-c).Done", "TypeUse Item, FieldRead Item.Give, FieldRead Item.Give.Done"},
		"in the result of a method":      {"var i p.Item; _ = i.Head().Title", "TypeUse Item, Call Item.Head, FieldRead Item.Head.Title"},
		"in a type that is a list":       {"var l p.List; _ = l[0].Name", "TypeUse List, FieldRead List.Name"},
		"of a type defined from another": {"var a p.Alpha; _ = a[0].Name", "TypeUse Alpha, FieldRead List.Name"},
		"in an alias":                    {"var s p.Same; _ = s.Count", "TypeUse Same, FieldRead Same.Count"},
		"in an alias of an interface":    {"var s p.Shut; s.Shut()", "TypeUse Shut, Call Shut.Shut"},
		"given by its position":          {"_ = p.Same{1}", "TypeUse Same, LiteralField Same.Count"},
		"in an interface with a name":    {"var r p.Reader; _ = r.Next().Page", "TypeUse Reader, Call Reader.Next, FieldRead Reader.Next.Page"},
		"an interface in another":        {"var r p.Reader; r.Close()", "TypeUse Reader, Call Reader.Close"},
		"of a generic type":              {"var b p.Box[int]; _ = b.Inner.Value", "TypeUse Box, FieldRead Box.Inner, FieldRead Box.Inner.Value"},
		"promoted from what is embedded": {"var o p.Outer; _ = o.Deep.Level", "TypeUse Outer, FieldRead base.Deep, FieldRead base.Deep.Level"},
		"in a variable":                  {"p.Config.Port = 1", "VariableWrite Config, FieldWrite Config.Port"},
		"in the value of a variable":     {"_ = p.Cases[0].Want", "VariableRead Cases, FieldRead Cases.Want"},
		"through what is not exported":   {"_ = p.Table[0][0].Cell", "VariableRead Table, FieldRead Table.Cell"},
		"in what a type is made for":     {"_ = p.Held.Inner.Value.Weight", "VariableRead Held, FieldRead Box.Inner, FieldRead Box.Inner.Value, FieldRead Held.Weight"},
		"in a part of such a type":       {"_ = p.Inside.Value.Height", "VariableRead Inside, FieldRead Box.Inner.Value, FieldRead Box.Inner.Value.Height"},
		"in what an alias is made for":   {"_ = p.Aliased.Over.Width", "VariableRead Aliased, FieldRead Lid.Over, FieldRead Lid.Over.Width"},
		"in the result of a function":    {"_ = p.Get().Code", "Call Get, FieldRead Get.Code"},
		"in a parameter":                 {"_ = p.Given(p.Take).Depth", "Call Given, FunctionValue Take, FieldRead Take.Depth"},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, each := range references(t, write(t, map[string]string{
				"go.mod": "module example.com/a\n", "p/p.go": shapes,
				"use/use.go": "package use\n\nimport \"example.com/a/p\"\n\nfunc f() { " + test[0] + " }\n",
			})) {
				kind, name, _ := strings.Cut(each, " use/use.go:5 p.")
				got = append(got, kind+" "+name)
			}
			want := strings.Split(test[1], ", ")
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s\nrefers to\n\t%s\nwant\n\t%s", test[0], strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
		})
	}
}

func TestAnEmbeddedTypeOfAnyFormNamesItsField(t *testing.T) {
	files := maps.Clone(declared)
	files["mix/mix.go"] = "package mix\n\nimport \"example.com/a/store\"\n\ntype own struct{}\n\n" +
		"type Mix struct {\n\town\n\t*store.Part\n\tstore.Keyed[int]\n\t*store.Pair[int, int]\n}\n"
	files["use/use.go"] = "package use\n\nimport \"example.com/a/mix\"\n\nvar m mix.Mix\n\nvar a, b, c = m.Part, m.Keyed, m.Pair\n"

	got := references(t, write(t, files))

	for _, name := range []string{"Part", "Keyed", "Pair"} {
		if want := "FieldRead use/use.go:7 mix.Mix." + name; !slices.Contains(got, want) {
			t.Errorf("the references are\n%s\nwant among them %s", strings.Join(got, "\n"), want)
		}
	}
}

func TestEachFieldGivenInALiteralIsAReference(t *testing.T) {
	useCases(t, map[string][2]string{
		"by its key":               {"var x = store.Part{Count: 1}", "TypeUse store.Part, LiteralField store.Part.Count"},
		"by its position":          {"var x = store.Part{1}", "TypeUse store.Part, LiteralField store.Part.Count"},
		"an embedded type":         {"var x = store.Item{Base: b, ID: 1}", "TypeUse store.Item, LiteralField store.Item.Base, LiteralField store.Item.ID"},
		"in a list":                {"var x = []store.Part{{Count: 1}, {2}}", "TypeUse store.Part, LiteralField store.Part.Count, LiteralField store.Part.Count"},
		"in a list of pointers":    {"var x = []*store.Part{{Count: 1}, {2}}", "TypeUse store.Part, LiteralField store.Part.Count, LiteralField store.Part.Count"},
		"through an own type":      {"type T struct{ P store.Part }\n\nvar x = T{P: store.Part{}}", "TypeUse store.Part, TypeUse store.Part"},
		"not the elements":         {"var x = store.Handlers{nil, 1: nil}", "TypeUse store.Handlers"},
		"nor what is not known":    {"var x = outside.T{store.Limit}", "ConstantUse store.Limit"},
		"nor what is in excess":    {"var x = store.Part{1, 2}", "TypeUse store.Part, LiteralField store.Part.Count"},
		"nor the key of a mapping": {"var x = map[int]int{store.Limit: 1}", "ConstantUse store.Limit"},
	})
}

func TestATypeThatGivesItsShapeToAnotherIsMoreThanATypeUsed(t *testing.T) {
	useCases(t, map[string][2]string{
		"a struct embedded":             {"type T struct{ store.Part }", "StructEmbedding store.Part"},
		"by a pointer":                  {"type T struct{ *store.Part }", "StructEmbedding store.Part"},
		"a generic one":                 {"type T struct{ store.Keyed[store.Code] }", "StructEmbedding store.Keyed, TypeUse store.Code"},
		"one with two arguments":        {"type T struct{ *store.Pair[int, int] }", "StructEmbedding store.Pair"},
		"in a struct with no name":      {"var x struct{ store.Part }", "StructEmbedding store.Part"},
		"an interface embedded":         {"type T struct{ store.Reader }", "InterfaceEmbedding store.Reader"},
		"an interface in another":       {"type T interface{ store.Reader; M() }", "InterfaceEmbedding store.Reader"},
		"a type that is neither":        {"type T struct{ store.Code }", "TypeUse store.Code"},
		"a struct that limits a type":   {"type T interface{ store.Part }", "TypeUse store.Part"},
		"a field with a name":           {"type T struct{ Part store.Part }", "TypeUse store.Part"},
		"a parameter with no name":      {"func f(store.Part) {}", "TypeUse store.Part"},
		"a method with no names":        {"type T interface{ M(store.Part) store.Reader }", "TypeUse store.Part, TypeUse store.Reader"},
		"a type defined from a struct":  {"type T store.Part", "StructDefinition store.Part"},
		"from a generic one":            {"type T store.Keyed[int]", "StructDefinition store.Keyed"},
		"from a list of them":           {"type T []store.Part", "TypeUse store.Part"},
		"from a pointer to one":         {"type T *store.Part", "TypeUse store.Part"},
		"from an interface":             {"type T store.Reader", "TypeUse store.Reader"},
		"an alias of a struct":          {"type T = store.Part", "TypeUse store.Part"},
		"a constraint with that struct": {"type T[P store.Part] struct{}", "TypeUse store.Part"},
		"a struct outside the project":  {"type T struct{ outside.Part; store.Part }", "StructEmbedding store.Part"},
		"a type of the package itself":  {"type t struct{}\n\ntype T struct{ t }", ""},
	})
}

func TestAConversionThroughUnsafeIsToldWhereItReadsAValueAsAnotherType(t *testing.T) {
	const (
		part      = "UnsafeConversion store.Part"
		noUnsafe  = "TypeUse store.Part"
		ofAnother = "type own struct{ n int }\n\n"
	)
	useCases(t, map[string][2]string{
		"the address of another":                                                             {ofAnother + "func f(x own) { _ = *(*store.Part)(unsafe.Pointer(&x)) }", part},
		"a pointer to another":                                                               {"func f(p *int) { _ = (*store.Part)(unsafe.Pointer(p)) }", part},
		"another of the same package":                                                        {"func f(x *store.Item) { _ = (*store.Part)(unsafe.Pointer(x)) }", "TypeUse store.Item, " + part},
		"a list of another":                                                                  {ofAnother + "func f(x []own) { _ = *(*[]store.Part)(unsafe.Pointer(&x)) }", part},
		"a pointer to a pointer to another":                                                  {ofAnother + "func f(x *own) { _ = *(**store.Part)(unsafe.Pointer(&x)) }", part},
		"an element of another":                                                              {"func f(x []byte) { _ = (*store.Part)(unsafe.Pointer(&x[0])) }", part},
		"the elements of a list":                                                             {"func f(x []byte) { _ = (*store.Part)(unsafe.Pointer(unsafe.SliceData(x))) }", part},
		"through a uintptr":                                                                  {"func f(x *int) { _ = (*store.Part)(unsafe.Pointer(uintptr(unsafe.Pointer(x)))) }", part},
		"through a variable":                                                                 {"func f(x int) { p := unsafe.Pointer(&x); _ = (*store.Part)(p) }", part},
		"through a variable declared so":                                                     {"func f(x int) { var p unsafe.Pointer = (unsafe.Pointer)(&x); func() { _ = (*store.Part)(p) }() }", part},
		"through a variable set later":                                                       {"func f(x int) { var p unsafe.Pointer; p = unsafe.Pointer(&x); _ = (*store.Part)(p) }", part},
		"through a variable set twice":                                                       {"func f(x int, y string) { p := unsafe.Pointer(&x); p = unsafe.Pointer(&y); _ = (*store.Part)(p) }", part},
		"through two variables":                                                              {"func f(x int) { p := unsafe.Pointer(&x); q, n := p, 1; _, _ = (*store.Part)(q), n }", part},
		"through a variable set to either":                                                   {"func f(x int, y store.Part) { p := unsafe.Pointer(&x); if x > 0 { p = unsafe.Pointer(&y) }; _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"through a variable set to its own at first":                                         {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); p = unsafe.Pointer(&x); _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"through a variable set to its own after it":                                         {"func f(x int) { p := unsafe.Pointer(&x); _ = (*store.Part)(p); p = unsafe.Pointer((*store.Part)(nil)) }", "TypeUse store.Part, " + part},
		"through a variable set in one case":                                                 {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); switch x { case 1: p = unsafe.Pointer(&x); case 2: p = unsafe.Pointer((*store.Part)(nil)) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part, " + part},
		"through a variable set in a case that goes on to the next":                          {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); switch x { case 1: p = unsafe.Pointer(&x); fallthrough; case 2: _ = (*store.Part)(p) } }", "TypeUse store.Part, " + part},
		"through a variable set in a case by a type":                                         {"func f(x int, y any) { p := unsafe.Pointer((*store.Part)(nil)); switch y.(type) { case int: p = unsafe.Pointer(&x); default: p = unsafe.Pointer((*store.Part)(nil)) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part, " + part},
		"through a variable set in a case of a select":                                       {"func f(x int, c chan int) { var p unsafe.Pointer; select { case <-c: p = unsafe.Pointer(&x); case c <- 1: p = unsafe.Pointer((*store.Part)(nil)) }; _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"through a variable that a later turn of a loop has set":                             {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); for x < 3 { _ = (*store.Part)(p); p = unsafe.Pointer(&x) } }", "TypeUse store.Part, " + part},
		"through a variable that a turn sets before the next":                                {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); for range x { _ = (*store.Part)(p); if x > 1 { p = unsafe.Pointer(&x); continue }; p = unsafe.Pointer((*store.Part)(nil)) } }", "TypeUse store.Part, TypeUse store.Part, " + part},
		"through a variable set in a loop that may not run":                                  {"func f(x int) { p := unsafe.Pointer(&x); for x < 3 { p = unsafe.Pointer((*store.Part)(nil)) }; _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"through a variable set before the end of a loop":                                    {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); for { if x > 1 { p = unsafe.Pointer(&x); break }; p = unsafe.Pointer((*store.Part)(nil)) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part, " + part},
		"through a variable set before the end of the loop around":                           {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); out: for { for { p = unsafe.Pointer(&x); break out } }; _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"through a variable set by a function that is called there":                          {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); func() { p = unsafe.Pointer(&x) }(); _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"through a variable set only by a function inside":                                   {"func f(x int) { var p unsafe.Pointer; set := func() { p = unsafe.Pointer(&x) }; set(); _ = (*store.Part)(p) }", part},
		"in a function that is kept":                                                         {"func f(x int) { p := unsafe.Pointer(&x); g := func() { _ = (*store.Part)(p) }; g() }", part},
		"in a function that is kept in a loop, by a variable of each turn":                   {"func f(x int, keep func(func())) { for range x { p := unsafe.Pointer((*store.Part)(nil)); _ = *(*int)(p); p = unsafe.Pointer(&x); keep(func() { _ = (*store.Part)(p) }) } }", "TypeUse store.Part, " + part},
		"through a variable that no case may have set":                                       {"func f(x int) { p := unsafe.Pointer(&x); switch x { case 1: p = unsafe.Pointer((*store.Part)(nil)) }; _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"through a variable set before a function that is called there returns":              {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); func() { if x > 1 { p = unsafe.Pointer(&x); return }; p = unsafe.Pointer((*store.Part)(nil)) }(); _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part, " + part},
		"in a function that is kept, with a value of its own":                                {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); g := func() { p = unsafe.Pointer(&x); _ = (*store.Part)(p) }; g(); p = unsafe.Pointer((*store.Part)(nil)) }", "TypeUse store.Part, TypeUse store.Part, " + part},
		"in a function that runs at the end":                                                 {"func f(x int) { p := unsafe.Pointer(&x); defer func() { _ = (*store.Part)(p) }() }", part},
		"before a function that sets it at the end":                                          {"func f(x int) { p := unsafe.Pointer(&x); defer func() { p = unsafe.Pointer((*store.Part)(nil)) }(); _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"through a variable set from one that had another then":                              {"func f(x int) { p := unsafe.Pointer(&x); q := p; p = unsafe.Pointer((*store.Part)(nil)); _, p = (*store.Part)(q), unsafe.Pointer((*store.Part)(nil)) }", "TypeUse store.Part, TypeUse store.Part, " + part},
		"through a variable set to one not read, and to one that is":                         {"func f(x outside.T, n int) { p := unsafe.Pointer(&x); if n > 0 { p = unsafe.Pointer(&n) }; _ = (*store.Part)(p) }", part + " of a type not read"},
		"through a variable set to one that is read, and to one not":                         {"func f(x outside.T, n int) { p := unsafe.Pointer(&n); if n > 0 { p = unsafe.Pointer(&x) }; _ = (*store.Part)(p) }", part + " of a type not read"},
		"of a variable set to its own after another":                                         {"func f(x int) { p := unsafe.Pointer(&x); p = unsafe.Pointer((*store.Part)(nil)); _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"of a variable set to another after it":                                              {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); _ = (*store.Part)(p); p = unsafe.Pointer(&x); _ = *(*int)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"in a case that sets it to its own":                                                  {"func f(x int) { var p unsafe.Pointer; switch x { case 1: p = unsafe.Pointer(&x); _ = *(*int)(p); default: p = unsafe.Pointer((*store.Part)(nil)); _ = (*store.Part)(p) } }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that returns":                                                        {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); if x > 1 { p = unsafe.Pointer(&x); _ = *(*int)(p); return }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that panics":                                                         {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); if x > 1 { p = unsafe.Pointer(&x); panic(p) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with os.Exit(1)":                                           {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { os.Exit(1) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with log.Fatal(p)":                                         {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { log.Fatal(p) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with log.Fatalf()":                                         {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { log.Fatalf(\"\") }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with log.Fatalln()":                                        {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { log.Fatalln() }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with log.Panic(p)":                                         {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { log.Panic(p) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with log.Panicf()":                                         {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { log.Panicf(\"\") }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with log.Panicln()":                                        {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { log.Panicln() }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with runtime.Goexit()":                                     {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { runtime.Goexit() }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that ends with select {}":                                            {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { select {} }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"after a branch that writes to the log":                                              {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { log.Print(p) }; _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"after a branch that calls a function of the package that is named as one that ends": {"type t struct{}\n\nfunc (t) Exit(int) {}\n\nfunc f(x int, os t) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { os.Exit(1) }; _ = (*store.Part)(p) }", "TypeUse store.Part, " + part},
		"under the same condition as what sets it":                                           {"func f(x int) { var p unsafe.Pointer; if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { p = unsafe.Pointer(&x) }; if x > 1 { _ = (*store.Part)(p) } }", "TypeUse store.Part, " + part},
		"after two branches that set it":                                                     {"func f(x int) { p := unsafe.Pointer(&x); if x > 1 { p = unsafe.Pointer((*store.Part)(nil)) } else { p = unsafe.Pointer((*store.Part)(nil)) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part, TypeUse store.Part"},
		"after cases that all set it":                                                        {"func f(x int) { p := unsafe.Pointer(&x); switch x { case 1: p = unsafe.Pointer((*store.Part)(nil)); default: p = unsafe.Pointer((*store.Part)(nil)) }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part, TypeUse store.Part"},
		"after a loop that goes to the next turn with it":                                    {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); for { if x > 1 { p = unsafe.Pointer(&x); continue }; p = unsafe.Pointer((*store.Part)(nil)); break }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part, TypeUse store.Part"},
		"in a loop whose turns set it first":                                                 {"func f(x int) { var p unsafe.Pointer; for x < 3 { p = unsafe.Pointer((*store.Part)(nil)); _ = (*store.Part)(p); p = unsafe.Pointer(&x) } }", "TypeUse store.Part, TypeUse store.Part"},
		"in a function that is kept, before another value":                                   {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); g := func() { _ = (*store.Part)(p) }; g(); p = unsafe.Pointer(&x); _ = *(*int)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"in a function that is kept in a loop, after another value":                          {"func f(x int) { var p unsafe.Pointer; for range x { p = unsafe.Pointer(&x); _ = *(*int)(p); p = unsafe.Pointer((*store.Part)(nil)); defer func() { _ = (*store.Part)(p) }() } }", "TypeUse store.Part, TypeUse store.Part"},
		"of a variable that a function inside may have set":                                  {"func f(x int) { p := unsafe.Pointer((*store.Part)(nil)); set := func() { p = unsafe.Pointer(&x) }; if x > 1 { set() }; _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"of a parameter that a function inside may have set":                                 {"func f(p unsafe.Pointer, x int) { set := func() { p = unsafe.Pointer(&x) }; if x > 1 { set() }; _ = (*store.Part)(p) }", "TypeUse store.Part"},
		"through one that a turn sets with the other":                                        {"func f(x int) { var p, q unsafe.Pointer; for { _ = (*store.Part)(q); p, q = unsafe.Pointer(&x), p } }", part},
		"of a variable set again, that a function inside may have set":                       {"func f(x int) { p := unsafe.Pointer(&x); set := func() { p = unsafe.Pointer((*store.Part)(nil)) }; p = unsafe.Pointer(&x); set(); _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"of a variable that is set out of order":                                             {"func f(x int) { p := unsafe.Pointer(&x); goto own; own: p = unsafe.Pointer((*store.Part)(nil)); goto back; back: _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"in a function that is kept in a loop, that a next turn may set":                     {"func f(x int, keep func(func())) { var p unsafe.Pointer; for range x { p = unsafe.Pointer((*store.Part)(nil)); _ = *(*int)(p); p = unsafe.Pointer(&x); keep(func() { _ = (*store.Part)(p) }) } }", "TypeUse store.Part, TypeUse store.Part"},
		"of a variable set to one not read, and then to its own":                             {"func f(x outside.T) { p := unsafe.Pointer(&x); p = unsafe.Pointer((*store.Part)(nil)); _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"through a parameter that may be set":                                                {"func f(p unsafe.Pointer, x int) { if p == nil { p = unsafe.Pointer(&x) }; _ = (*store.Part)(p) }", part},
		"through a result":                                                                   {"func f(x int) (p unsafe.Pointer) { p = unsafe.Pointer(&x); _ = (*store.Part)(p); return }", part},
		"through a variable that may be a parameter":                                         {"func f(p unsafe.Pointer, x int) { q := unsafe.Pointer(&x); if p != nil { q = p }; _ = (*store.Part)(q) }", part},
		"through a variable that may be a field":                                             {"type t struct{ p unsafe.Pointer }\n\nfunc f(v t, x int) { p := unsafe.Pointer(&x); if x > 0 { p = v.p }; _ = (*store.Part)(p) }", part},
		"through a variable that may be what a function gives":                               {"func g() unsafe.Pointer { return nil }\n\nfunc f(x int) { p := unsafe.Pointer(&x); if x > 0 { p = g() }; _ = (*store.Part)(p) }", part},
		"through a variable that may be the first of what one gives":                         {"func g() (unsafe.Pointer, int) { return nil, 0 }\n\nfunc f(x int) { p := unsafe.Pointer(&x); if x > 0 { p, _ = g() }; _ = (*store.Part)(p) }", part},
		"through a variable set to itself":                                                   {"func f(x int) { p := unsafe.Pointer(&x); p = p; _ = (*store.Part)(p) }", part},
		"through a variable, nil at first":                                                   {"func f(x int) { p := unsafe.Pointer(nil); p = nil; p = unsafe.Pointer(&x); _ = (*store.Part)(p) }", part},
		"a pointer to a type parameter":                                                      {"func f[T any](x *T) { _ = (*store.Part)(unsafe.Pointer(x)) }", part},
		"the address of a type of a module that is not read":                                 {"func f(x outside.T) { _ = (*store.Part)(unsafe.Pointer(&x)) }", part + " of a type not read"},
		"the address of a field that is not known":                                           {"func f(x outside.T) { _ = (*store.Part)(unsafe.Pointer(&x.Part)) }", part + " of a type not read"},
		"a pointer to a type of a module that is not read":                                   {"func f(x *outside.T) { _ = (*store.Part)(unsafe.Pointer(x)) }", part + " of a type not read"},
		"a list of a type that is not read":                                                  {"func f(x []outside.T) { _ = *(*[]store.Part)(unsafe.Pointer(&x)) }", part + " of a type not read"},
		"through a variable declared as such a pointer":                                      {"func f() { var x *outside.T; _ = (*store.Part)(unsafe.Pointer(x)) }", part + " of a type not read"},
		"a new value of a type that is not read":                                             {"func f() { x := new(outside.T); _ = (*store.Part)(unsafe.Pointer(x)) }", part + " of a type not read"},
		"through a variable set from such an address":                                        {"func f(x outside.T) { p := &x; q := unsafe.Pointer(p); _ = (*store.Part)(q) }", part + " of a type not read"},
		"in a list of elements that are added":                                               {"func f(p *int, n int) { _ = unsafe.Slice((*store.Part)(unsafe.Pointer(p)), n) }", part},

		"of a parameter":                         {"func f(p unsafe.Pointer) { _ = (*store.Part)(p) }", noUnsafe},
		"of a parameter, for a field":            {"func f(p unsafe.Pointer) int { return (*store.Item)(p).ID }", "TypeUse store.Item, FieldRead store.Item.ID"},
		"of a parameter of a function inside":    {"func f(x int) { _ = func(p unsafe.Pointer) { _ = (*store.Part)(p) } }", noUnsafe},
		"of a parameter, to a list":              {"func f(p unsafe.Pointer) { _ = *(*[]store.Part)(p) }", noUnsafe},
		"of a field":                             {"type t struct{ p unsafe.Pointer }\n\nfunc f(v t) { _ = (*store.Part)(v.p) }", noUnsafe},
		"of what a function gives":               {"func g() unsafe.Pointer { return nil }\n\nfunc f() { p := g(); _, _ = (*store.Part)(g()), (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"of the first of what a function gives":  {"func g() (unsafe.Pointer, int) { return nil, 0 }\n\nfunc f() { p, _ := g(); _ = (*store.Part)(p) }", noUnsafe},
		"of a variable of the package":           {"var x int\n\nvar p = unsafe.Pointer(&x)\n\nfunc f() { _ = (*store.Part)(p) }", noUnsafe},
		"of a variable that is never set":        {"func f() { var p unsafe.Pointer; _ = (*store.Part)(p) }", noUnsafe},
		"of a variable whose address is given":   {"func f(x int) { p := unsafe.Pointer(&x); g(&p); _ = (*store.Part)(p) }\n\nfunc g(*unsafe.Pointer) {}", noUnsafe},
		"of a variable of a loop":                {"func f(all []unsafe.Pointer) { for _, p := range all { _ = (*store.Part)(p) } }", noUnsafe},
		"of a variable that a loop sets":         {"func f(all []unsafe.Pointer, x int) { p := unsafe.Pointer(&x); for _, p = range all { _ = (*store.Part)(p) } }", noUnsafe},
		"of a field set in the function":         {"type t struct{ p unsafe.Pointer }\n\nfunc f(x int) { var v t; v.p = unsafe.Pointer(&x); _ = (*store.Part)(v.p) }", noUnsafe},
		"of an element of a list":                {"func f(x int) { all := []unsafe.Pointer{unsafe.Pointer(&x)}; _ = (*store.Part)(all[0]) }", noUnsafe},
		"of what an any has":                     {"func f(x int) { var v any = unsafe.Pointer(&x); _ = (*store.Part)(v.(unsafe.Pointer)) }", noUnsafe},
		"to another name of it":                  {"func f(x int) { type l = store.Part; _ = (*l)(unsafe.Pointer(&x)) }", noUnsafe},
		"by a function for any type":             {"func as[T any](p unsafe.Pointer) *T { return (*T)(p) }\n\nfunc f(x int) { _ = as[store.Part](unsafe.Pointer(&x)) }", noUnsafe},
		"of a uintptr":                           {"func f(p uintptr) { _ = (*store.Part)(unsafe.Pointer(p)) }", noUnsafe},
		"of a uintptr that moved":                {"func f(x *int) { _ = (*store.Part)(unsafe.Pointer(uintptr(unsafe.Pointer(x)) + 8)) }", noUnsafe},
		"of a uintptr that is moved by itself":   {"func f(x *int) { u := uintptr(unsafe.Pointer(x)); u += 8; _ = (*store.Part)(unsafe.Pointer(u)) }", noUnsafe},
		"of a uintptr that is counted up":        {"func f(x *int) { u := uintptr(unsafe.Pointer(x)); u++; _ = (*store.Part)(unsafe.Pointer(u)) }", noUnsafe},
		"of a pointer that moved":                {"func f(x *int) { _ = (*store.Part)(unsafe.Add(unsafe.Pointer(x), 8)) }", noUnsafe},
		"of a pointer that moved by a variable":  {"func f(x *int) { p := unsafe.Pointer(x); p = unsafe.Add(p, 8); _ = (*store.Part)(p) }", noUnsafe},
		"of a uintptr that moved by a variable":  {"func f(x *int) { u := uintptr(unsafe.Pointer(x)); u = u + 8; _ = (*store.Part)(unsafe.Pointer(u)) }", noUnsafe},
		"of a result that is only given":         {"func g() (unsafe.Pointer, error) { return nil, nil }\n\nfunc f() (p unsafe.Pointer) { p, _ = g(); _ = (*store.Part)(p); return }", noUnsafe},
		"of what is not known":                   {"var x = (*store.Part)(outside.Pointer())", noUnsafe},
		"of a pointer to an unsafe pointer":      {"func f(p unsafe.Pointer) { _ = *(**store.Part)(unsafe.Pointer(&p)) }", noUnsafe},
		"of the second that a declaration gives": {"func g() (int, unsafe.Pointer) { return 0, nil }\n\nfunc f() { var _, p = g(); _ = (*store.Part)(p) }", noUnsafe},
		"of a pointer that is not known":         {"func f() { p := outside.New(); _, _ = (*store.Part)(unsafe.Pointer(p)), (*store.Part)(unsafe.Pointer(outside.New())) }", "TypeUse store.Part, TypeUse store.Part"},
		"of nothing":                             {"var x = (*store.Part)(unsafe.Pointer(nil))", noUnsafe},

		"back to the same type":                {"func f(x store.Part) { _ = (*store.Part)(unsafe.Pointer(&x)) }", "TypeUse store.Part, TypeUse store.Part"},
		"back to the same type, by a variable": {"func f(x store.Part) { p := unsafe.Pointer(&x); _ = (*store.Part)(p) }", "TypeUse store.Part, TypeUse store.Part"},
		"from an element to a list of them":    {"func f(x []store.Part) { _ = (*[4]store.Part)(unsafe.Pointer(&x[0])) }", "TypeUse store.Part, TypeUse store.Part"},

		"from a type to a pointer":  {"func f(p *store.Part) { _ = unsafe.Pointer(p) }", "TypeUse store.Part"},
		"with no unsafe":            {"func f(p any) { _ = store.Handler(nil) }", "TypeUse store.Handler"},
		"a call with that argument": {"func f(p unsafe.Pointer) { _ = store.Convert[store.Part](p) }", "Call store.Convert, TypeUse store.Part"},
		"a call that has it inside": {"func f(p *int) { _ = g(store.Part{}, unsafe.Pointer(p)) }\n\nfunc g(a, b any) int { return 0 }", "TypeUse store.Part"},
		"inside what it converts":   {"func f(p *int) { _ = (*int)(unsafe.Pointer(&store.Total)) }", "VariableRead store.Total"},

		"the size":              {"var x = unsafe.Sizeof(store.Part{})", "TypeUse store.Part"},
		"the place of a field":  {"var x = unsafe.Offsetof(store.Item{}.ID)", "TypeUse store.Item, FieldRead store.Item.ID"},
		"a list from a pointer": {"func f(p *store.Part) { _ = unsafe.Slice(p, 2) }", "TypeUse store.Part"},
		"a text from a pointer": {"func f(p *byte) { _ = unsafe.String(p, store.Limit) }", "ConstantUse store.Limit"},
		"a pointer that moves":  {"func f(p *store.Part) { _ = unsafe.Add(unsafe.Pointer(p), 8) }", "TypeUse store.Part"},
	})
}

func TestAValueOfCThatIsConvertedThroughUnsafeIsReadAsAnotherType(t *testing.T) {
	files := maps.Clone(declared)
	files["use/c.go"] = "package use\n\n// struct part { int count; };\n// struct part *give(void);\nimport \"C\"\n\nimport (\n\t\"example.com/a/store\"\n\t\"unsafe\"\n)\n\n" +
		"func f(x C.struct_part, y *C.struct_part) {\n\t_ = (*store.Part)(unsafe.Pointer(&x))\n\t_ = (*store.Part)(unsafe.Pointer(y))\n\t_ = (*store.Part)(unsafe.Pointer(C.give()))\n}\n"

	got := slices.DeleteFunc(references(t, write(t, files)), func(each string) bool { return !strings.Contains(each, "use/c.go") })

	want := []string{
		"UnsafeConversion use/c.go:13 store.Part of a type not read",
		"UnsafeConversion use/c.go:14 store.Part of a type not read",
		"TypeUse use/c.go:15 store.Part",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the references are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestATypeParameterThatIsMadeOfItselfEndsTheReading(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":   "module example.com/a\n",
		"use/a.go": "package use\n\nfunc f[T interface{ *T }]() { _ = T{1} }\n\nfunc g[T interface{ *U }, U interface{ *T }]() { _ = T{1} }\n",
	})

	if found := source.Read(find(t, root)).Literals; len(found) > 0 {
		t.Errorf("the literals of other packages are %v, want none", found)
	}
}

func TestWhatOnlyTheGeneratedFilesOfAPackageImportIsKnownAndIsNoDependency(t *testing.T) {
	project := source.Read(find(t, write(t, map[string]string{
		"go.mod":      "module m\n",
		"kit/kit.go":  "package kit\n\nvar Rate int\n",
		"both/b.go":   "package both\n\nvar Rate int\n",
		"app/a.go":    "package app\n\nimport \"m/both\"\n\nvar _ = both.Rate\n",
		"app/wire.go": "// Code generated by a tool. DO NOT EDIT.\npackage app\n\nimport (\n\t\"fmt\"\n\t\"m/both\"\n\t\"m/kit\"\n)\n\nvar _, _, _ = both.Rate, kit.Rate, fmt.Sprint()\n",
	}))).Project
	in := func(directory string) coupling.Package {
		return coupling.Package{ImportPath: "m/" + directory, ModulePath: "m"}
	}
	app, kit, both := in("app"), in("kit"), in("both")

	for of, lists := range map[string][2][]coupling.Package{
		"the dependencies":                          {project.Dependencies(app), {both}},
		"what only a generated file imports":        {project.OnlyGeneratedDependencies(app), {kit}},
		"the dependents":                            {project.Dependents(kit), nil},
		"those of which only a generated file does": {project.OnlyGeneratedDependents(kit), {app}},
		"those of a package that others use too":    {project.OnlyGeneratedDependents(both), nil},
	} {
		if !slices.Equal(lists[0], lists[1]) {
			t.Errorf("%s are %v, want %v", of, lists[0], lists[1])
		}
	}
}

func TestACallThatNeverReturnsIsKnownByTheNameThatTheFileGivesItsPackage(t *testing.T) {
	const code = "\n\nfunc f(x int) {\n\tp := unsafe.Pointer(&x)\n\tif x > 1 {\n\t\tp = unsafe.Pointer((*store.Part)(nil))\n\t} else {\n\t\tos.Exit(1)\n\t}\n\t_ = (*store.Part)(p)\n}\n"
	for imports, want := range map[string]string{"os \"os\"": "TypeUse", "\"os\"": "TypeUse", "os \"os/exec\"": "UnsafeConversion", "\"example.org/os\"": "UnsafeConversion",
		"stdos \"os\"; \"example.org/os\"": "UnsafeConversion"} {
		files := maps.Clone(declared)
		files["use/use.go"] = "package use\n\nimport (\n\t\"unsafe\"\n\n\t\"example.com/a/store\"\n\t" + imports + "\n)" + code
		if got := references(t, write(t, files)); !slices.Contains(got, want+" use/use.go:17 store.Part") {
			t.Errorf("with %s the references are\n%s\nwant the last to be %s", imports, strings.Join(got, "\n"), want)
		}
	}
}
