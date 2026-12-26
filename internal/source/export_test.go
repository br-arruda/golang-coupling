package source_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// exportsOf gives what a file of the package shop with these declarations exports.
func exportsOf(t *testing.T, declarations string) map[string]string {
	t.Helper()
	exports, _, err := new(source.Exporter).Exports("package shop\n\n" + declarations + "\n")
	if err != nil {
		t.Fatalf("%v, in\n%s", err, declarations)
	}
	return exports
}

func TestAFileExportsItsTypesWithTheirExportedMethodsAndItsOtherExportedDeclarations(t *testing.T) {
	exports := exportsOf(t, `
import "io"

type Order struct{ ID int }
type line struct{}
type Alias = Order
type List[T any] []T
type Pair[K, V any] struct{ key K }

func New() *Order { return nil }
func parse() {}
func (o *Order) Total() int { return 0 }
func (o Order) lines() {}
func (l line) Total() int { return 0 }
func (l *List[T]) Add(item T) {}
func (Order) Close() error { return nil }
func (p *Pair[K, V]) Key() K { return p.key }
func (o (*Order)) Reopen() {}
func ([]int) Sum() int { return 0 }

const Limit, step = 3, 4
var Out, in io.Writer
var _ io.Closer = Order{}
`)

	want := []string{"Alias", "Limit", "List", "List.Add", "New", "Order", "Order.Close", "Order.Reopen", "Order.Total", "Out", "Pair", "Pair.Key", "line", "line.Total"}
	if got := slices.Sorted(maps.Keys(exports)); !slices.Equal(got, want) {
		t.Errorf("the file exports %q, want %q", got, want)
	}
}

func TestWhatADeclarationExportsIsTheSameWhenOnlyWhatOthersCannotSeeChanges(t *testing.T) {
	for name, versions := range map[string][2]string{
		"the body of a function": {"func F() int { return 1 }", "func F() int {\n\tx := 2\n\treturn x\n}"},
		"the names of parameters, of results and of the receiver": {
			"type T int\nfunc (t T) F(a, b int, c string) (n int, err error) { return }",
			"type T int\nfunc (T) F(x int, y int, _ string) (int, error) { return 0, nil }"},
		"the names of the parameters of a function that is a parameter": {
			"func F(visit func(path string) (ok bool)) {}", "func F(visit func(string) bool) {}"},
		"a comment": {"// F does.\nfunc F() {}", "// F does more.\nfunc F() {} // today"},
		"a comment inside a declaration": {
			"type T struct {\n\t// A is one.\n\tA int // first\n}\nfunc F(a int /* in cents */) {}\nvar V = []int{1 /* one */, 2}",
			"type T struct {\n\tA int\n}\nfunc F(a int) {}\nvar V = []int{1, 2}"},
		"the lines of a declaration": {
			"type T struct{ A int; B func(int, string) }\nfunc F(a int, b string) (int, error) { return 0, nil }\nvar V = []string{\"a\", \"b\"}",
			"type T struct {\n\n\tA int\n\n\tB func(\n\t\tint,\n\t\tstring,\n\t)\n}\nfunc F(\n\ta int,\n\tb string,\n) (\n\tint,\n\terror,\n) {\n\treturn 0, nil\n}\n" +
				"var V = []string{\n\t\"a\",\n\n\t\"b\",\n}"},
		"the place of a declaration": {"type T int\nfunc F() {}\nvar V = 1", "var V = 1\nfunc F() {}\ntype T int"},
		"how declarations are grouped": {
			"type T int\nconst A = 1\nconst B = 2\nvar C, D int", "type (\n\tT int\n)\nconst (\n\tA = 1\n\tB = 2\n)\nvar (\n\tC int\n\tD int\n)"},
		"how fields are grouped":       {"type T struct{ A, B int }", "type T struct {\n\tA int\n\tB int\n}"},
		"a field that is not exported": {"type T struct {\n\tA int\n\tb string\n}", "type T struct {\n\tA int\n\tc, d []byte\n}"},
		"a field that is not exported, of a type inside another": {
			"type T struct{ A []struct{ B, c int } }", "type T struct{ A []struct{ B int } }"},
		"the tag of a field": {"type T struct {\n\tA int `json:\"a\"`\n}", "type T struct {\n\tA int `json:\"a,omitempty\"`\n}"},
		"what is not exported": {
			"type T int\ntype t int\nfunc f() {}\nfunc (T) f() {}\nfunc (t) g() {}\nconst a = 1\nvar b = 1", "type T int\ntype t int\nfunc f(int) {}\nfunc (T) f(int) {}\nfunc (t) g(int) {}\nconst a = 2\nvar b = 2"},
		"the name of a type parameter": {
			"type L[E any] []E\nfunc (l *L[E]) Add(item E) L[E] { return nil }\nfunc F[K comparable, V []K](k K, v V) map[K]V { return nil }",
			"type L[T any] []T\nfunc (l *L[Item]) Add(item Item) L[Item] { return nil }\nfunc F[Key comparable, Value []Key](k Key, v Value) map[Key]Value { return nil }"},
		"the names of the type parameters of a generic method and of its type": {
			"type P[K any] int\nfunc (P[K]) F[V []K, W any](K, V, W) {}", "type P[K any] int\nfunc (P[A]) F[B []A, C any](A, B, C) {}"},
		"how type parameters are grouped": {"type P[K, V any] struct{ A K; B V }", "type P[K any, V any] struct{ A K; B V }"},
		"the name of a type parameter that a method leaves out": {
			"type P[K, V any] struct{}\nfunc (P[K, V]) F(V) {}", "type P[K, V any] struct{}\nfunc (P[_, V]) F(V) {}"},
		"the name of a type parameter to the one of its type": {"type T[E any] []E", "type T[T any] []T"},
		"the body of a function that is the value of a variable": {
			"var F = func(a int) int { return a }", "var F = func(b int) int { return b + 1 }"},
	} {
		before, after := exportsOf(t, versions[0]), exportsOf(t, versions[1])

		if !maps.Equal(before, after) {
			t.Errorf("after a change of %s, the file exports\n%q\nwant it as before\n%q", name, after, before)
		}
	}
}

func TestAChangeOfWhatOthersCanSeeChangesTheDeclarationsThatHaveIt(t *testing.T) {
	for name, test := range map[string]struct {
		before, after string
		changed       []string
	}{
		"a parameter":                         {"func F(a int) {}\nfunc G() {}", "func F(a string) {}\nfunc G() {}", []string{"F"}},
		"one more parameter":                  {"func F(a int) {}", "func F(a, b int) {}", []string{"F"}},
		"a result":                            {"func F() int { return 0 }", "func F() (int, error) { return 0, nil }", []string{"F"}},
		"a type parameter":                    {"func F[T any](a T) {}", "func F[T comparable](a T) {}", []string{"F"}},
		"the order of the type parameters":    {"func F[K, V any](K, V) {}", "func F[V, K any](K, V) {}", []string{"F"}},
		"which type parameter a method takes": {"type P[K, V any] int\nfunc (P[K, V]) F(K) {}", "type P[K, V any] int\nfunc (P[K, V]) F(V) {}", []string{"P.F"}},
		"whether a generic method takes its own type parameter or that of its type": {
			"type P[K any] int\nfunc (P[K]) F[V any](K) {}", "type P[K any] int\nfunc (P[K]) F[V any](V) {}", []string{"P.F"}},
		"a field with the name of a type parameter": {"type T[E any] struct{ E E }", "type T[K any] struct{ K K }", []string{"T"}},
		"a type of another package named as one":    {"func F[E any](E, a.E) {}", "func F[K any](K, a.K) {}", []string{"F"}},
		"a signature written in several lines": {
			"func F(\n\ta int,\n\tb int,\n) {\n}", "func F(\n\ta int,\n\tb string,\n) {\n}", []string{"F"}},
		"a method":                                      {"type T int\nfunc (T) F() {}", "type T int\nfunc (T) F(int) {}", []string{"T.F"}},
		"a receiver that is a pointer":                  {"type T int\nfunc (T) F() {}", "type T int\nfunc (*T) F() {}", []string{"T.F"}},
		"the type of a field":                           {"type T struct{ A, B int }", "type T struct{ A int; B string }", []string{"T"}},
		"the name of a field":                           {"type T struct{ A int }", "type T struct{ B int }", []string{"T"}},
		"one more field":                                {"type T struct{ A int }", "type T struct{ A int; B int }", []string{"T"}},
		"a field deeper than one level":                 {"type T struct{ A struct{ B struct{ C int } } }", "type T struct{ A struct{ B struct{ C string } } }", []string{"T"}},
		"an embedded type":                              {"type T struct{ A }", "type T struct{ B }", []string{"T"}},
		"an embedded type that is not exported":         {"type T struct{ a }", "type T struct{ b }", []string{"T"}},
		"a method of an interface":                      {"type T interface{ F() }", "type T interface{ F() error }", []string{"T"}},
		"a method of an interface that is not exported": {"type T interface{ F() }", "type T interface{ F(); g() }", []string{"T"}},
		"the underlying type":                           {"type T int", "type T string", []string{"T"}},
		"a type that becomes an alias":                  {"type T U", "type T = U", []string{"T"}},
		"the parameters of a type":                      {"type T[K comparable] map[K]int", "type T[K ~string] map[K]int", []string{"T"}},
		"the value of a constant":                       {"const A = 1", "const A = 2", []string{"A"}},
		"the type of a constant":                        {"const A int = 1", "const A int64 = 1", []string{"A"}},
		"a constant put before others":                  {"const (\n\tA T = iota\n\tB\n)", "const (\n\tA T = iota\n\tC\n\tB\n)", []string{"B", "C"}},
		"the value that others repeat":                  {"const (\n\tA = 1 << iota\n\tB\n)", "const (\n\tA = 2 << iota\n\tB\n)", []string{"A", "B"}},
		"the type of a variable":                        {"var A int", "var A string", []string{"A"}},
		"the value of a variable":                       {"var A, B = 1, 2", "var A, B = 1, 3", []string{"B"}},
		"the call that gives two variables":             {"var A, B = f()", "var A, B = g()", []string{"A", "B"}},
		"the signature of a function that is a value":   {"var F = func(int) {}", "var F = func(string) {}", []string{"F"}},
		"a removal":                                     {"func F() {}\nfunc G() {}", "func G() {}", []string{"F"}},
		"an addition":                                   {"func G() {}", "const A = 1\nfunc G() {}", []string{"A"}},
		"a new name":                                    {"type T int\nfunc (T) F() {}", "type U int\nfunc (U) F() {}", []string{"T", "T.F", "U", "U.F"}},
	} {
		before, after := exportsOf(t, test.before), exportsOf(t, test.after)

		var changed []string
		for each := range maps.Keys(both(before, after)) {
			if text, exported := after[each]; before[each] != text || !exported {
				changed = append(changed, each)
			}
		}
		if slices.Sort(changed); !slices.Equal(changed, test.changed) {
			t.Errorf("with %s, the declarations that differ are %q, want %q: from\n%q to\n%q", name, changed, test.changed, before, after)
		}
	}
}

// both has the names of two versions of a file.
func both(before, after map[string]string) map[string]string {
	all := maps.Clone(before)
	maps.Copy(all, after)
	return all
}

func TestAGeneratedFileExportsWhatItDeclaresLikeAnyOther(t *testing.T) {
	exports, _, err := new(source.Exporter).Exports("// Code generated by a tool. DO NOT EDIT.\n\npackage shop\n\nfunc F() {}\n")

	if len(exports) != 1 || exports["F"] == "" || err != nil {
		t.Errorf("the file exports %q and gives the error %v, want F and none", exports, err)
	}
}

func TestATextThatIsNoGoFileIsAnError(t *testing.T) {
	for _, text := range []string{"", "a text", "package shop\n\nfunc F( {}\n", "package shop\n\n<<<<<<< ours\nfunc F() {}\n"} {
		if exports, _, err := new(source.Exporter).Exports(text); err == nil {
			t.Errorf("%q exports %q, want an error", text, exports)
		}
	}
}

func TestTheTextOfAVariableTellsWhetherItsTypeIsInAnotherDeclaration(t *testing.T) {
	for declared, want := range map[string]bool{
		"X int": false, "X = 1": false, "X struct{ B int }": false, "X = struct{ B int }{B: 1}": false, "X []map[string]*int": false,
		"X int = limit": false, "X func(name string) error": false,
		"X S": true, "X []*S": true, "X other.S": true, "X struct{ B S }": true, "X = New()": true, "X = S{B: 1}": true, "X = map[string]int{\"a\": limit}": true,
	} {
		texts, _, err := new(source.Exporter).Exports("package shop\n\nvar " + declared + "\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := source.NamesAnother(texts["X"]); got != want {
			t.Errorf("of %q the type may be in another declaration: %t, want %t", declared, got, want)
		}
	}
}

func TestWhatIsNotExportedIsGivenApart(t *testing.T) {
	seen, inside, err := new(source.Exporter).Exports("package shop\n\ntype s struct{}\n\nfunc (s) Do() {}\n\nfunc (*s) do(n int) error { return nil }\n\n" +
		"func New() {}\n\nfunc build[T any](t T) *s { return nil }\n\nvar X, y = 1, 2\n\nconst limit = iota\n")
	if err != nil {
		t.Fatal(err)
	}

	if got, want := slices.Sorted(maps.Keys(seen)), []string{"New", "X", "s", "s.Do"}; !slices.Equal(got, want) {
		t.Errorf("others see %q, want %q", got, want)
	}
	want := map[string]string{
		"s.do": "func (*s) do(int) error", "build": "func build[$1 any]($1) *s", "y": "var y = 2", "limit": "const limit = iota with iota = 0",
	}
	if !maps.Equal(inside, want) {
		t.Errorf("inside there is %q, want %q", inside, want)
	}
}

func TestManyVersionsOfAFileGiveEachWhatItGivesAlone(t *testing.T) {
	var shared source.Exporter
	for _, declarations := range []string{
		"const (\n\tA = 1 << iota\n\tB\n\tC, D = iota, 2\n)",
		"const (\n\tB = 1 << iota\n\tA\n\tC = iota\n\tD\n)", // the same values at other places
		"const (\n\tA int = 1 << iota\n\tB\n)",
		"const A = 1\n\nvar B = iota",
		"var A B",
		"var A = B",
		"type A B",
		"var A = func() int { return iota }\n\nvar B, C = f()\n\nvar D = f()",
		"var A = func(n int) int { return 1 }\n\nvar D, C = f()",
		"var A, B int = 1, 2\n\nvar C struct{ X, y int }\n\nvar D func(a, b int) = nil",
		"type A struct{ X, y int }\n\ntype B = A\n\ntype C[T any] struct{ T T }",
		"type A struct{ X int }\n\ntype B A\n\ntype C[U any] struct{ T U }",
		"func A(a, b int) error { return nil }\n\nfunc (A) B() {}\n\nfunc (a *A) C() {}\n\nfunc D[T any](t T) T { return t }",
		"func A(b, a int) error { return error(nil) }\n\nfunc (B) B() {}\n\nfunc (a *A) C() { return }\n\nfunc D[U any](t U) U { return t }",
		"func A(a, b int) (n int, err error)",
	} {
		text := "package shop\n\n" + declarations + "\n"
		seen, inside, err := new(source.Exporter).Exports(text)
		if err != nil {
			t.Fatalf("%v, in\n%s", err, declarations)
		}
		for _, again := range []string{"after others", "again"} {
			gotSeen, gotInside, err := shared.Exports(text)
			if !maps.Equal(gotSeen, seen) || !maps.Equal(gotInside, inside) || err != nil {
				t.Errorf("%s,\n%s\nexports %q and has %q inside, with the error %v, want %q, %q and none", again, declarations, gotSeen, gotInside, err, seen, inside)
			}
		}
	}
}

// A table of a program is one variable with all of its rows, and changes at many commits.
func TestTheTextOfAValueHasAllThatIsInItHoweverItIsLaidOut(t *testing.T) {
	texts := map[string]string{}
	for _, same := range [][]string{
		{`[]T{{A: 1, "b": x.Y}, {}}`, "[]T{\n\t{\n\t\tA: 1, // first\n\t\t\"b\": x.Y,\n\t},\n\t{},\n}"},
		{`[]T{{A: 1, "b": x.Y}, T{}}`}, {`[]T{{A: 1, "b": x.Z}, {}}`}, {`[]T{{A: 1, "b": z.Y}, {}}`}, {`[]T{{A: 1}, {"b": x.Y}}`}, {`[]T{{A: 1, "b": x.Y}}`}, {`[]T{{A: 2, "b": x.Y}, {}}`},
		{`[]T{{B: 1, "b": x.Y}, {}}`}, {`[]T{{A: 1, x.Y: "b"}, {}}`}, {`[]T{{A, 1, "b", x.Y}, {}}`}, {`[]*T{{A: 1, "b": x.Y}, {}}`},
		{`[]T{&T{A: 1}}`, "[]T{\n\t&T{A: 1}}"}, {`[]T{T{A: 1}}`}, {`&[]T{T{A: 1}}`},
		{`T{A: func(n int) int { return 1 }}`, "T{\n\tA: func(m int) int { return 2 }}"}, {`T{A: func(n int64) int { return 1 }}`},
		{`T{struct{ A, b int }{1, 2}}`, "T{struct {\n\tA int\n}{1, 2}}"}, {`T{struct{ B int }{1, 2}}`},
		{`T{A: a + b*c, B: (a)}`, "T{A: a+b*c,\n\tB: (a)}"}, {`T{A: (a + b) * c, B: (a)}`}, {`T{A: f(a, 1), B: a[1:2]}`}, {`T{A: f(a), B: a[1:2]}`},
	} {
		for _, value := range same {
			for _, declared := range []string{"X = " + value, "X other.T = " + value} {
				text := exportsOf(t, "var "+declared)["X"]
				if known, isKnown := texts[text]; isKnown && known != declared[:3]+same[0] || text == "" {
					t.Errorf("%q and %q have the text %q", declared, known, text)
				}
				texts[text] = declared[:3] + same[0]
				if !source.NamesAnother(text) {
					t.Errorf("the text %q is not read again as one with other names", text)
				}
			}
		}
	}
	if len(texts) != 2*22 {
		t.Errorf("there are %d texts, want one for each value with a type and one with none:\n%s", len(texts), strings.Join(slices.Sorted(maps.Keys(texts)), "\n"))
	}
}
