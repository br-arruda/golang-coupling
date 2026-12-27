package source_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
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

// Go refuses each of them, and then the type is of none that is known.
func TestATypeThatIsMadeOfItselfIsAnErrorOfTypes(t *testing.T) {
	mistakeCases(t, map[string]struct {
		code string
		want int
	}{
		"an interface that embeds itself":            {"type own interface{ own }", 1},
		"one that is used":                           {"type own interface{ own }\n\ntype has struct{ in own }\n\nfunc f(h has) { h.in.Do() }", 1},
		"one that is larger each time":               {"type own[P any] interface{ own[[]P] }\n\ntype has struct{ in own[int] }", 1},
		"an instance of itself":                      {"type own[P any] interface{ own[P] }", 1},
		"through another":                            {"type own interface{ more }\n\ntype more interface{ own }", 1},
		"two of them":                                {"type own interface{ own }\n\ntype more interface{ more }", 2},
		"a struct that embeds itself":                {"type own struct{ own }", 1},
		"a struct with a field of itself":            {"type own struct{ in [2]own }", 1},
		"a struct that is larger each time":          {"type own[P any] struct{ own[[]P] }", 1},
		"a field of a struct larger each time":       {"type own[P any] struct{ in own[[]P] }", 1},
		"a type that is itself":                      {"type own own", 1},
		"an alias of itself":                         {"type own = own", 1},
		"beside what is not known":                   {"type own interface{ own; outside.I }", 1},
		"in a union":                                 {"type own interface{ ~int | own }", 1},
		"none, for one that a pointer leads back to": {"type own struct{ in *own; all []own; by map[string]own; f func(own) own }", 0},
		"none, for one in the methods of it":         {"type own interface{ Do(own) own }", 0},
		"none, for one given to a type from outside": {"type own struct{ in outside.Box[own] }\n\ntype more outside.Box[more]\n\ntype sized [outside.N]*sized", 0},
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
		"names of outside that stand alone": {"a/a.go": "package a\n\nimport . \"example.org/outside\"\n\nvar x = Missing\n"},
		"a cycle of imports": {
			"a/a.go": "package a\n\nimport \"example.com/a/b\"\n\ntype E struct{}\n\nfunc (E) M() {}\n\nvar X = b.X\n\nfunc f(t b.T) string { t.M(); return b.F() }\n",
			"b/b.go": "package b\n\nimport \"example.com/a/a\"\n\ntype T struct{ a.E }\n\nvar X = a.X\n\nfunc F() string { return a.G() }\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			files["go.mod"] = "module example.com/a\n"
			root := write(t, files)
			found, err := discovery.Find(root, func(file string) bool {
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

func TestAnErrorOfTypesThatAValueFromOutsideMayCauseIsNotTold(t *testing.T) {
	const names = "package names\n\nimport \"net/http\"\n\nconst (\n\tGet string = http.MethodGet\n\tPost string = http.MethodPost\n)\n\n" +
		"const (\n\tOne int = http.StatusOK + iota\n\tTwo\n)\n\ntype Row [len(Get)]int\n\nconst A, B, Max int8 = 1, 1, 100\n"
	const again = "package again\n\nimport \"m/names\"\n\nconst (\n\tGet = names.Get + \"!\"\n\tPost = names.Post + \"!\"\n)\n"
	const none = 0
	for name, test := range map[string]struct {
		code string
		want int
	}{
		"keys of a map":                                   {"var x = map[string]string{names.Get: \"\", names.Post: \"\"}", none},
		"through another package":                         {"var x = map[string]string{again.Get: \"\", again.Post: \"\"}", none},
		"through its own constants":                       {"const (\n\tget = again.Get\n\tpost = again.Post\n)\n\nvar x = map[string]string{get: \"\", post: \"\"}", none},
		"through constants declared later":                {"var x = map[string]string{c: \"\", d: \"\"}\n\nconst c, d = e, f\n\nconst e, f = names.Get, names.Post", none},
		"through those of a function":                     {"func f() {\n\tconst get, post = names.Get, names.Post\n\t_ = map[string]string{get: \"\", post: \"\"}\n}", none},
		"with the value of the one before":                {"var x = map[int]string{names.One: \"\", names.Two: \"\"}", none},
		"a length of the one before":                      {"const (\n\tone = len(names.Get) + iota\n\ttwo\n)\n\nfunc f() { _ = \"\"[two] }", none},
		"a length through constants declared later":       {"func f() { _ = \"abc\"[last] }\n\nconst last = size - 1\n\nconst size = length\n\nconst length = len(names.Get)", none},
		"cases of a switch":                               {"func f(x string) {\n\tswitch x {\n\tcase names.Get:\n\tcase names.Post:\n\t}\n}", none},
		"an index":                                        {"var x = [3]int{}[len(names.Get)-1]", none},
		"the length of an array":                          {"var a [len(names.Get)]int\n\nfunc f() { _ = a[2] }", none},
		"the length of one of a package":                  {"func f(r names.Row) { _ = r[2] }", none},
		"the length that a constant takes":                {"var a [len(names.Get)]int\n\nconst last = len(a) - 1\n\nfunc f() { _ = \"abc\"[last] }", none},
		"the length that a key gives":                     {"var a = [...]int{len(names.Get): 1}\n\nfunc f() { _ = a[2] }", none},
		"an overflow":                                     {"func f() { _ = int8(len(names.Get) - 200) }", none},
		"a division":                                      {"func f() { _ = 1 / len(names.Get) }", none},
		"the size of a type from outside":                 {"type own struct{ outside.T }\n\nconst size = unsafe.Sizeof(own{})\n\nfunc f() { _ = [size]int{}[300] }", none},
		"a value that is missing":                         {"const a, b string = missing, other\n\nvar x = map[string]int{a: 1, b: 2}", 2},
		"but for two known keys":                          {"var x = map[string]string{\"a\": \"\", \"a\": \"\"}", 1},
		"but for two known constants":                     {"var x = map[int8]string{names.A: \"\", names.B: \"\"}", 1},
		"but for a known length":                          {"var a [2]int\n\nfunc f() { _ = a[2] }", 1},
		"but for a known overflow":                        {"const x int8 = names.Max * 2", 1},
		"but for a known length of keys":                  {"var a = [...]int{1: 1}\n\nfunc f() { _ = a[2] }", 1},
		"a wrong type, not told apart from a wrong value": {"var x int = names.Get", none},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod": "module m\n", "names/names.go": names, "again/again.go": again,
				"use/use.go": "package use\n\nimport (\n\t\"m/again\"\n\t\"m/names\"\n\t\"unsafe\"\n\n\t\"example.org/outside\"\n)\n\n" + test.code + "\n",
			})

			var want []source.TypeErrors
			if test.want > 0 {
				want = []source.TypeErrors{{Package: "m/use", Count: test.want}}
			}
			if got := source.Read(find(t, root)).TypeErrors; !reflect.DeepEqual(got, want) {
				t.Errorf("%s\nhas the errors %+v, want %+v", test.code, got, want)
			}
		})
	}
}

func TestANameBeforeADotThatNoImportMayGiveIsAnErrorOfTypes(t *testing.T) {
	const writes = "\n\nfunc F(x *int) { store.State.N = 1 }\n"
	for name, test := range map[string]struct {
		app  string
		more map[string]string
		want int
	}{
		"nothing imported":                      {app: "package app" + writes, want: 1},
		"another name for the import":           {app: "package app\n\nimport st \"m/store\"" + writes, want: 1},
		"an import for its effect":              {app: "package app\n\nimport _ \"m/store\"" + writes, want: 1},
		"another name for the package":          {app: "package app\n\nimport \"m/store\"" + writes, more: map[string]string{"store/s.go": "package depot\n\nvar State struct{ N int }\n"}, want: 1},
		"a program in the place of the package": {app: "package app\n\nimport \"m/store\"" + writes, more: map[string]string{"store/s.go": "package main\n\nvar State struct{ N int }\n\nfunc main() {}\n"}, want: 1},
		"unsafe, which is not imported":         {app: "package app\n\nfunc F(x *int) { _ = unsafe.Pointer(x) }\n", want: 1},
		"beside a package of Go":                {app: "package app\n\nimport \"fmt\"" + writes + "\nfunc G() { fmt.Println() }\n", want: 1},
		"beside one of Go with a version":       {app: "package app\n\nimport \"math/rand/v2\"" + writes + "\nvar X = rand.Int()\n", want: 1},
		"beside packages from outside, each with a name of its own": {
			app: "package app\n\nimport (\n\t\"example.org/go-yaml\"\n\t\"example.org/x\"\n)" + writes + "\nvar X, Y = yaml.X, x.Y\n", want: 1,
		},
		"two of them":    {app: "package app" + writes + "\nvar X, Y = store.X, other.Y\n", want: 2},
		"with a command": {app: "package main" + writes + "\nfunc main() {}\n", want: 1},

		"none, for a package from outside with another name": {app: "package app\n\nimport \"example.org/go-store\"" + writes},
		"none, for one that nothing else uses":               {app: "package app\n\nimport (\n\t\"example.org/depot\"\n\t\"example.org/yaml\"\n)" + writes},
		"none, for a path of Go that a go.mod asks for": {
			app: "package app\n\nimport \"depot/kit\"" + writes, more: map[string]string{"go.mod": "module m\n\nrequire depot v1.0.0\n"},
		},
		"none, for a package of another module with an unknown version": {
			app:  "package app\n\nimport \"n/store\"" + writes,
			more: map[string]string{"n/go.mod": "module n\n", "n/store/s.go": "package depot\n"},
		},
		"none, for a file that is behind a tag":      {app: "package app" + writes, more: map[string]string{"app/more.go": "//go:build more\n\npackage app\n\nvar store struct{}\n"}},
		"none, for a name from an import with a dot": {app: "package app\n\nimport . \"example.org/x\"\n\nvar X = Store.State\n"},
		"none, for C":                      {app: "package app\n\n// int f();\nimport \"C\"\n\nvar X = C.f()\n"},
		"none, for a name of the function": {app: "package app\n\nfunc F() { store := struct{ N int }{}; store.N = 1; func() { _ = store.N }() }\n"},
		"none, for a name of a function in a call of what is not known": {
			app: "package app\n\nimport \"example.org/x\"\n\nvar X = x.F(func() { var store struct{ N int }; store.N = 1 })\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"go.mod": "module m\n", "store/s.go": "package store\n\n// State is shared.\nvar State struct{ N int }\n", "app/a.go": test.app}
			maps.Copy(files, test.more)

			var want []source.TypeErrors
			if test.want > 0 {
				want = []source.TypeErrors{{Package: "m/app", Count: test.want}}
			}
			if got := source.Read(find(t, write(t, files))).TypeErrors; !reflect.DeepEqual(got, want) {
				t.Errorf("%s\nhas the errors %+v, want %+v", test.app, got, want)
			}
		})
	}
}

// Go works out a length also from a name that nothing in what was read declares, and it is then a wrong one for every package.
func TestAnErrorOfTypesThatALengthOfADotMayCauseIsNotTold(t *testing.T) {
	t.Parallel()
	root := write(t, map[string]string{
		"go.mod":         "module m\n",
		"names/names.go": "package names\n\nimport . \"math\"\n\nvar A = [...]int{MaxInt8: 1}\n",
		"use/use.go":     "package use\n\nimport \"m/names\"\n\nfunc f() { _ = names.A[2] }\n",
	})

	if got := source.Read(find(t, root)).TypeErrors; got != nil {
		t.Errorf("the errors are %+v, want none", got)
	}
}
