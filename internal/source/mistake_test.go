package source_test

import (
	"reflect"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// mistakeCases checks, by its name, how many errors of types are told of package use, which imports store and outside. The
// project has a module of its own in other, and store has a type that takes its methods from outside.
func mistakeCases(t *testing.T, cases map[string]struct {
	code string
	want int
}) {
	t.Helper()
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod": "module example.com/a\n",
				"store/store.go": "package store\n\nimport \"example.org/outside\"\n\ntype Item struct{ ID int }\n\ntype Mixed struct{ outside.T }\n\n" +
					"type Closer interface{ Close() }\n\ntype Node[P any] struct { Next *Node[P]; Value P }\n\nfunc Any[P interface{ Same(P) }](p P) {}\n\nfunc New() Item { return Item{} }\n\nfunc hidden() {}\n",
				"other/go.mod":   "module example.com/other\n",
				"other/other.go": "package other\n\ntype T struct{}\n\nfunc F() int { return 0 }\n",
				"use/use.go":     "package use\n\nimport (\n\t\"example.com/a/store\"\n\t\"example.com/other\"\n\t\"example.org/outside\"\n)\n\n" + test.code,
			})

			got := source.Read(find(t, root)).TypeErrors

			var want []source.TypeErrors
			if test.want > 0 {
				want = []source.TypeErrors{{Package: "example.com/a/use", Count: test.want}}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s\nhas the errors %+v, want %+v", test.code, got, want)
			}
		})
	}
}

func TestTheErrorsOfTypesOfTheCodeItselfAreTold(t *testing.T) {
	mistakeCases(t, map[string]struct {
		code string
		want int
	}{
		"a wrong value":                                     {"var x int = \"\"", 1},
		"two in a function":                                 {"func f() int {\n\tvar unused int\n\treturn \"\"\n}", 2},
		"with types of the project":                         {"var x string = store.New()", 1},
		"a field that is missing":                           {"var x = store.Item{Name: 1}", 1},
		"a method that is missing":                          {"var x store.Closer = store.Item{}", 1},
		"with a generic type":                               {"var x store.Node[int] = 1", 1},
		"with a generic function":                           {"var x = store.Any[int]", 1},
		"a name that is missing":                            {"var x = missing", 1},
		"one of the project":                                {"var x = store.Missing", 1},
		"one that is not exported":                          {"func f() { store.hidden() }", 1},
		"in a statement that names nothing from outside":    {"func f() {\n\toutside.G(func() string {\n\t\tvar x int = \"\"\n\t\treturn x\n\t})\n}", 2},
		"with unsafe":                                       {"import \"unsafe\"\n\nvar x int = unsafe.Sizeof(1)", 1},
		"a member that is missing beside what is not known": {"func f(i *store.Item) { outside.F(i.Name, i.Do(), store.New().ID, store.New().Do()) }", 3},
		"a member of a type with a field from outside":      {"type own struct {\n\tstore.Item\n\tat outside.T\n}\n\nfunc f(o *own) { o.Do() }", 1},
		"beside a label":                                    {"func f() {\n\tvar unused int\nout:\n\tfor {\n\t\tbreak out\n\t}\n}", 1},
		"a name declared twice":                             {"var x int\n\nvar x int", 1},
		"one that is not exported beside what is not known": {"var x = outside.F(store.hidden)", 1},
		"a name that is missing beside what is not known":   {"var x = outside.F(missing, store.Missing)", 2},
	})
}

func TestAnErrorOfTypesThatWhatIsOutsideMayCauseIsNotTold(t *testing.T) {
	mistakeCases(t, map[string]struct {
		code string
		want int
	}{
		"none at all":                          {"var x, y = store.New(), outside.F()", 0},
		"a name outside":                       {"var x = outside.F()", 0},
		"a method from outside":                {"var x store.Closer = store.Mixed{}", 0},
		"a wrong use beside what is not known": {"func f(i store.Item) { outside.F(i.ID(outside.X)) }", 0},
		"a member of what embeds it":           {"type deep struct{ *store.Mixed }\n\ntype face interface{ outside.I }\n\ntype same outside.T\n\nfunc f(d deep, i face, s same) { d.Do(); i.Do(); s.Do() }", 0},
		"a member of what is limited by it":    {"type limit interface{ outside.I }\n\nfunc f[P limit](p P) { p.Do() }", 0},
		"a field from outside":                 {"func f(m store.Mixed) { m.Do() }", 0},
		"a variable used only there":           {"func f() {\n\tused := 1\n\t_ = outside.M{used: 1}\n}", 0},
		"a value from outside in it":           {"func f() int {\n\tvar unused int\n\treturn outside.F()\n}", 0},
		"in the own type of a function":        {"type own struct{ outside.T }\n\nfunc f(o own) store.Closer { return o }", 0},
		"in the methods of an own type":        {"type own struct{}\n\nfunc (own) Close(outside.T) {}\n\nvar x store.Closer = own{}", 0},
		"in the limits of a type":              {"type limit interface{ outside.I }\n\nfunc g[P limit](p P) {}\n\nfunc f() { g(1); g(store.New()) }", 0},
		"in the limits of a function":          {"type limit interface{ outside.I; Close() }\n\nfunc g[P limit]() {}\n\nfunc f() { g[int]() }", 0},
		"in the limits of a type used":         {"type limit interface{ outside.I; Close() }\n\ntype own[P limit] struct{}\n\nvar x own[int]", 0},
		"in a union":                           {"type limit interface{ int | outside.T }\n\nfunc g[P limit](p P) {}\n\nfunc f() { g(\"\") }", 0},
		"in the key of a map":                  {"var a map[outside.T]int\n\nfunc f() { var unused int; _ = a }", 0},
		"in what a function returns":           {"func g() (int, outside.T)\n\nfunc f() { var unused int; g() }", 0},
		"in what a function has to return":     {"type own func(outside.T)\n\nfunc f() own { return func(int) {} }", 0},
		"in what a member is used as":          {"type own func(outside.T)\n\ntype has struct{ g func(int) }\n\nfunc f(h has) own { return h.g }", 0},
		"in what a function takes":             {"type own func(outside.T)\n\nvar x own = func(int) {}", 0},
		"in the method of an interface":        {"type a struct{ i interface{ M(outside.T) } }\n\ntype b struct{ i interface{ M(int) } }\n\nfunc f(x a) { _ = b(x) }", 0},
		"in what a generic type is given":      {"type list[P any] []P\n\nfunc f(l list[store.Mixed]) { l[0].Do() }", 0},
		"in a type of another module":          {"type own struct{ other.T }\n\nfunc f(o own) { o.M() }", 0},
		"in what a switch looks at":            {"type own interface{ outside.I; m() }\n\nfunc f(o own) {\n\tswitch o.(type) {\n\tcase store.Item:\n\t}\n}", 0},
		"of another module":                    {"var x string = other.F()", 0},
		"a name of another module":             {"var x = other.Missing", 0},
		"an import that is not used":           {"var x = 1", 0},
	})
}

func TestTheErrorsOfTypesThatAFileNotReadMayCauseAreNotTold(t *testing.T) {
	const wrong = "package a\n\nvar x = missing\n"
	for name, files := range map[string]map[string]string{
		"a file that does not parse":        {"a/a.go": wrong, "a/broken.go": "package a\n\nvar = 1\n"},
		"a file that the caller excludes":   {"a/a.go": wrong, "a/excluded.go": "package a\n\nvar missing = 1\n"},
		"a file with no readable package":   {"a/a.go": wrong, "a/template.go": "package {{.Name}}\n"},
		"the same in an imported package":   {"a/a.go": "package a\n\nimport \"example.com/a/b\"\n\nvar x = b.Missing\n", "b/b.go": "package b\n", "b/excluded.go": "package b\n\nvar Missing = 1\n"},
		"names of outside that stand alone": {"a/a.go": "package a\n\nimport . \"example.org/outside\"\n\nvar x = missing\n"},
		"a cycle of imports": {
			"a/a.go": "package a\n\nimport \"example.com/a/b\"\n\ntype E struct{}\n\nfunc (E) M() {}\n\nvar X = b.X\n\nfunc f(t b.T) string { t.M(); return b.F() }\n",
			"b/b.go": "package b\n\nimport \"example.com/a/a\"\n\ntype T struct{ a.E }\n\nvar X = a.X\n\nfunc F() string { return a.G() }\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			files["go.mod"] = "module example.com/a\n"
			root := write(t, files)
			found, err := source.Find(root, func(file string) bool {
				return from(t, root, file) == "a/excluded.go" || from(t, root, file) == "b/excluded.go"
			})
			if err != nil {
				t.Fatal(err)
			}

			if got := source.Read(found).TypeErrors; got != nil {
				t.Errorf("the errors are %+v, want none", got)
			}
		})
	}
}
