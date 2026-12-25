package source_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// declaredIn gives, by name, what a file of the package shop with this text after its clause declares.
func declaredIn(t *testing.T, text string) map[string]source.Declared {
	t.Helper()
	all, err := source.Around{}.DeclaredIn("package shop\n\n" + text + "\n")
	if err != nil {
		t.Fatalf("%v, in\n%s", err, text)
	}
	byName := map[string]source.Declared{}
	for _, each := range all {
		byName[each.Name] = each
	}
	return byName
}

func TestAFileDeclaresEachNameAsATraceNamesItWithItsKindAndItsLine(t *testing.T) {
	all, err := source.Around{}.DeclaredIn(`package shop

import "io"

type Order struct {
	ID, Count int
	note      string
	io.Reader
	*Base
	line
}
type Store interface {
	Get(id int) Order
	io.Closer
	reset()
}
type line struct{ Name string }
type Alias = Order
func (o *Order) Total() int { return 0 }
func (o Order) lines() {}
func (l line) Total() int { return 0 }
func New() *Order { return nil }
const Limit, step = 3, 4
var (
	Out io.Writer
	_ io.Closer = Order{}
)
func init() {}
`)
	if err != nil {
		t.Fatal(err)
	}

	want := `Order type exported 5
Order.ID field exported 6
Order.Count field exported 6
Order.Reader field exported 8
Order.Base field exported 9
Store type exported 12
Store.Get method exported 13
line type 17
Alias type exported 18
Order.Total method exported 19
Order.lines method 20
line.Total method 21
New function exported 22
Limit constant exported 23
step constant 23
Out variable exported 25
_ variable 26
init function 28
`
	var got strings.Builder
	for _, each := range all {
		exported := ""
		if each.Visible {
			exported = " exported"
		}
		_, _ = fmt.Fprintf(&got, "%s %s%s %d\n", each.Name, each.Kind, exported, each.Line)
	}
	if got.String() != want {
		t.Errorf("the file declares\n%s\nwant\n%s", got.String(), want)
	}
}

// Each pair is a declaration before and after a change, with the names that differ in what others see, or only inside.
func TestTheTextsOfADeclarationTellWhatOthersSeeFromTheInside(t *testing.T) {
	for name, test := range map[string]struct{ before, after, seen, inside string }{
		"the layout and the comments": {
			"// F does.\nfunc F(a int) { G(a,\n1) }\ntype T struct {\n\tA int // the first\n}\nconst C = 1",
			"func F(a int) {\n\n\tG(a, 1) // now\n}\n\n/* T */ type T struct { A int }\n\nconst (\n\tC = 1\n)", "", ""},
		"a body":                               {"func F() int { return 1 }", "func F() int { return 2 }", "", "F"},
		"the body of a method":                 {"type T int\nfunc (t T) F() { a() }", "type T int\nfunc (t T) F() { b() }", "", "T.F"},
		"the name of a parameter":              {"func F(a int) {}", "func F(b int) {}", "", "F"},
		"the type of a parameter":              {"func F(a int) {}", "func F(a uint) {}", "F", ""},
		"a result":                             {"func F() {}", "func F() error { return nil }", "F", ""},
		"a type parameter":                     {"func F[T any](t T) {}", "func F[T comparable](t T) {}", "F", ""},
		"a receiver that is a pointer":         {"type T int\nfunc (t T) F() {}", "type T int\nfunc (t *T) F() {}", "T.F", ""},
		"a receiver that is one no more":       {"type T int\nfunc (t *T) F() {}", "type T int\nfunc (t T) F() {}", "", "T.F"},
		"a field that is not exported":         {"type T struct{ A int; b int }", "type T struct{ A int; b string }", "", "T"},
		"the type of a field":                  {"type T struct{ A int; b int }", "type T struct{ A string; b int }", "T.A", ""},
		"the type with none hidden":            {"type T struct{ A, B int }", "type T struct{ A string; B int }", "T T.A", ""},
		"the type after a name shared":         {"type T struct{ A, B int }", "type T struct{ A int; B int }", "", ""},
		"an embedded type that gets a name":    {"type T struct{ Base }", "type T struct{ Base Base }", "T.Base", ""},
		"an embedded one of a package":         {"type T struct{ io.Reader }", "type T struct{ Reader io.Reader }", "T.Reader", ""},
		"an embedded generic one":              {"type T struct{ B[int] }", "type T struct{ B B[int] }", "T.B", ""},
		"an embedded one that is not exported": {"type T struct{ base }", "type T struct{ base base }", "T", ""},
		"a named one that gets embedded":       {"type T struct{ Base *Base }", "type T struct{ *Base }", "T.Base", ""},
		"the tag of a field":                   {"type T struct{ A int }", "type T struct{ A int `json:\"a\"` }", "", "T.A"},
		"the order of the fields":              {"type T struct{ A, B int }", "type T struct{ B, A int }", "T", ""},
		"the order beside a hidden one":        {"type T struct{ A, B, c int }", "type T struct{ B, A, c int }", "", "T"},
		"the order of a hidden type":           {"type t struct{ A, B int }", "type t struct{ B, A int }", "", "t"},
		"a field more":                         {"type T struct{ A, C int }", "type T struct{ A, B, C int }", "T +T.B", ""},
		"one more at the end":                  {"type T struct{ A int }", "type T struct{ A, B int }", "T +T.B", ""},
		"one more that is hidden":              {"type T struct{ A int }", "type T struct{ A, b int }", "T", ""},
		"one more that is blank":               {"type T struct{ A int }", "type T struct{ A, _ int }", "T", ""},
		"one more beside a hidden one":         {"type T struct{ A, b int }", "type T struct{ A, b, C int }", "+T.C", ""},
		"the first field":                      {"type T struct{}", "type T struct{ A int }", "+T.A", ""},
		"a field less":                         {"type T struct{ A, B int }", "type T struct{ A int }", "T -T.B", ""},
		"all its fields":                       {"type T struct{ A int }", "type T struct{}", "T -T.A", ""},
		"another field in its place":           {"type T struct{ A, B int }", "type T struct{ C, B int }", "+T.C -T.A", ""},
		"another name of another type":         {"type T struct{ A, B int }", "type T struct{ C string; B int }", "T +T.C -T.A", ""},
		"another that is hidden":               {"type T struct{ A, B int }", "type T struct{ A, b int }", "T -T.B", ""},
		"another field in another":             {"type T struct{ A, B int }", "type T struct{ B, C int }", "T +T.C -T.A", ""},
		"a struct that is none":                {"type T struct{ A int }", "type T int", "T -T.A", ""},
		"an embedded type":                     {"type T struct{ io.Reader }", "type T struct{ *io.Reader }", "T T.Reader", ""},
		"one that is not exported":             {"type T struct{ base }", "type T struct{ other }", "T", ""},
		"a method of an interface":             {"type T interface{ F(a int) }", "type T interface{ F(b string) }", "T.F", ""},
		"the name of its parameter":            {"type T interface{ F(a int) }", "type T interface{ F(b int) }", "", "T.F"},
		"the others of an interface":           {"type T interface{ F(); g() }", "type T interface{ F(); h() }", "T", ""},
		"an interface in an interface":         {"type T interface{ io.Reader }", "type T interface{ io.Writer }", "T", ""},
		"the order of its methods":             {"type T interface{ F(); G() }", "type T interface{ G(); F() }", "", ""},
		"what a type is":                       {"type T int", "type T string", "T", ""},
		"an alias":                             {"type T = io.Reader", "type T io.Reader", "T", ""},
		"a struct that is an interface":        {"type T struct{}", "type T interface{}", "T", ""},
		"a struct in a slice":                  {"type T []struct{ a int }", "type T []struct{ b int }", "T", ""},
		"a tag in a parameter":                 {"func F(o struct{ A int }) {}", "func F(o struct{ A int `json:\"a\"` }) {}", "F", ""},
		"a hidden field in a parameter":        {"func F(o struct{ A int }) {}", "func F(o struct{ A, b int }) {}", "F", ""},
		"a hidden field in a result":           {"func F() (o struct{ A, a int }) { return }", "func F() (o struct{ A, b int }) { return }", "F", ""},
		"its fields on one line":               {"func F(o struct{ A, B int }) {}", "func F(o struct {\n\tA int // the first\n\tB int\n}) {}", "", ""},
		"a tag in a method":                    {"type T int\nfunc (T) F() (o struct{ A int }) { return }", "type T int\nfunc (T) F() (o struct{ A int `a:\"\"` }) { return }", "T.F", ""},
		"a tag in one of an interface":         {"type T interface{ F(struct{ A int }) }", "type T interface{ F(struct{ A int `a:\"\"` }) }", "T.F", ""},
		"a tag in a constraint":                {"func F[P struct{ A int }](P) {}", "func F[P struct{ A int `a:\"\"` }](P) {}", "F", ""},
		"a tag in a field":                     {"type T struct{ A struct{ B int } }", "type T struct{ A struct{ B int `b:\"\"` } }", "T T.A", ""},
		"a tag in a hidden field":              {"type T struct{ A int; a struct{ B int } }", "type T struct{ A int; a struct{ B int `b:\"\"` } }", "", "T"},
		"a tag in a map":                       {"type T map[string]struct{ A int }", "type T map[string]struct{ A int `a:\"\"` }", "T", ""},
		"a tag in a variable":                  {"var V struct{ A int }", "var V struct{ A int `a:\"\"` }", "V", ""},
		"a tag in a value":                     {"var V = struct{ A int }{1}", "var V = struct{ A int `a:\"\"` }{1}", "V", ""},
		"a tag in a function in one":           {"var V = func(struct{ A int }) {}", "var V = func(struct{ A int `a:\"\"` }) {}", "V", ""},
		"a tag in another name of it":          {"type T = struct{ A int }", "type T = struct{ A int `a:\"\"` }", "T", "T.A"},
		"a hidden field in it":                 {"type T = struct{ A, a int }", "type T = struct{ A, b int }", "T", ""},
		"what a field is in it":                {"type T = struct{ A int; b int }", "type T = struct{ A string; b int }", "T T.A", ""},
		"a type that is not exported":          {"type t struct{ A int }", "type t struct{ B int }", "", "t"},
		"its method":                           {"type t int\nfunc (t) F(a int) {}", "type t int\nfunc (t) F(a string) {}", "", "t.F"},
		"a function that is not":               {"func f(a int) {}", "func f(a string) {}", "", "f"},
		"the value of a constant":              {"const C = 1", "const C = 2", "C", ""},
		"the type of a constant":               {"const C int = 1", "const C uint = 1", "C", ""},
		"a place in a list with iota":          {"const (\n\tA = iota\n\tC\n)", "const (\n\tA = iota\n\tB\n\tC\n)", "C +B", ""},
		"a value that is repeated":             {"const (\n\tA, B = 1, 2\n\tC, D\n)", "const (\n\tA, B = 1, 3\n\tC, D\n)", "B D", ""},
		"a variable with a type":               {"var V int = 1", "var V int = 2", "", "V"},
		"the type of a variable":               {"var V int = 1", "var V uint = 1", "V", ""},
		"a variable with a number":             {"var V = 1", "var V = 2", "", "V"},
		"a number that is a text":              {"var V = 1", "var V = \"1\"", "V", ""},
		"what a call gets":                     {"var V = errors.New(\"a\")", "var V = errors.New(\"b\")", "?V", ""},
		"another call":                         {"var V = errors.New(\"a\")", "var V = fmt.Errorf(\"a\")", "?V", ""},
		"what a chain of calls gets":           {"var V = a.New(1).With(2)", "var V = a.New(3).With(4)", "?V", ""},
		"what is made":                         {"var V = make([]int, 1)", "var V = make([]int, 2)", "", "V"},
		"the type of what is made":             {"var V = make([]int, 1)", "var V = make([]string, 1)", "V", ""},
		"what new makes":                       {"var V = new(int)", "var V = new(string)", "?V", ""},
		"what a map has":                       {"var V = map[string]int{\"a\": 1}", "var V = map[string]int{}", "", "V"},
		"what a pointer is to":                 {"var V = &T{A: 1}", "var V = &T{A: 2}", "", "V"},
		"the type of what it is to":            {"var V = &T{}", "var V = &U{}", "V", ""},
		"the length of an array":               {"var V = [...]int{1}", "var V = [...]int{1, 2}", "V", ""},
		"the body of a value":                  {"var V = func(a int) { a++ }", "var V = func(a int) { a-- }", "", "V"},
		"the parameter of a value":             {"var V = func(a int) {}", "var V = func(a uint) {}", "V", ""},
		"an expression":                        {"var V = a + b", "var V = a + c", "?V", ""},
		"one of two values":                    {"var V, W = 1, 2", "var V, W = 1, \"2\"", "W", ""},
		"a call that gives two":                {"var V, W = f(1)", "var V, W = f(2)", "?V ?W", ""},
		"the name of a type parameter": {"type T[P any] struct{ A P; B []P; b P }\nfunc (t T[P]) F(a P) P { return P(t.A) }\nfunc F[P any](a P) P { var x P; return x }",
			"type T[Q any] struct{ A Q; B []Q; b Q }\nfunc (t T[Q]) F(a Q) Q { return Q(t.A) }\nfunc F[Q any](a Q) Q { var x Q; return x }", "", ""},
		"the one of a method alone":       {"type T[P any] struct{ A P }\nfunc (t T[P]) F(a P) { P.f(a) }", "type T[P any] struct{ A P }\nfunc (t T[Q]) F(a Q) { Q.f(a) }", "", ""},
		"that of an interface":            {"type T[P any] interface{ F(P); g(P) }", "type T[Q any] interface{ F(Q); g(Q) }", "", ""},
		"which parameter a field has":     {"type T[P, Q any] struct{ A P }", "type T[P, Q any] struct{ A Q }", "T T.A", ""},
		"the parameters of a method":      {"type T[P any] int\nfunc (T[P]) F[Q any](P, Q) {}", "type T[P any] int\nfunc (T[P]) F[Q any](Q, P) {}", "T.F", ""},
		"a name that is a type elsewhere": {"type T[P any] struct{ A Q }", "type T[Q any] struct{ A Q }", "T T.A", ""},
		"a field that shared its line":    {"type T[P any] struct{ A, a P }", "type T[P any] struct{ A P }", "", "T"},
		"one of a struct with no name":    {"type T struct{ A, a, B struct{ b int } }", "type T struct{ A struct{ b int }; B struct{ b int } }", "", "T"},
		"the inside of two on a line":     {"type T struct{ A, B struct{ b int } }", "type T struct{ A, B struct{ c int } }", "T T.A T.B", ""},
		"what a variable has inside":      {"var V struct{ A, a int }", "var V struct{ A int }", "V", ""},
		"what it has for others":          {"var V struct{ A, a int }", "var V struct{ B, a int }", "V", ""},
		"the inside of two variables":     {"var V, W struct{ a int }", "var V, W struct{ b int }", "V W", ""},
		"that of two with a value":        {"var V, W = struct{ a int }{}, struct{ a int }{}", "var V, W = struct{ b int }{}, struct{ b int }{}", "V W", ""},
		"variables declared apart":        {"var V, W int", "var V int\nvar W int", "", ""},
		"the places of the two":           {"var V, W = f()", "var W, V = f()", "?V ?W", ""},
	} {
		before, after := declaredIn(t, test.before), declaredIn(t, test.after)
		var seen, inside []string
		for _, each := range strings.Fields("A B C D F G T T.A T.B T.Base T.C T.F T.G T.Reader V W f t t.F") {
			was, isBefore := before[each]
			is, isAfter := after[each]
			switch {
			case isBefore != isAfter && isAfter:
				seen = append(seen, "+"+each)
			case isBefore != isAfter:
				seen = append(seen, "-"+each)
			case was.IsUntold || is.IsUntold:
				if was.Whole != is.Whole {
					seen = append(seen, "?"+each)
				}
			case was.Seen != is.Seen || is.OnPointer && !was.OnPointer || !source.SameUnkeyed(was, is):
				seen = append(seen, each)
			case was.Whole != is.Whole || !source.SameOrder(was, is):
				inside = append(inside, each)
			}
		}

		if got, want := sortedWords(seen), sortedWords(strings.Fields(test.seen)); got != want {
			t.Errorf("of %s, others see the change of %q, want %q", name, got, want)
		}
		if got := strings.Join(inside, " "); got != test.inside {
			t.Errorf("of %s, only the inside of %q changed, want of %q", name, got, test.inside)
		}
	}
}

// Each kind of expression that Go has is here, by whether the text of a value names its type.
func TestTheTextOfAValueNamesItsTypeOrDoesNot(t *testing.T) {
	const untold = ""
	for value, named := range map[string]string{
		"1": "int", "1.5": "float64", "1i": "complex128", "'a'": "rune", `"a"`: "string",
		"T{1}": "T", "p.T{A: 1}": "p.T", "[]T{{1}}": "[]T", "map[K]V{}": "map[K]V", "[2]int{1}": "[2]int", "[...]T{{1}, {2}}": "[2]T", "[...]int{4: 1}": untold,
		"struct{ A int }{1}": "struct {\n\tA int\n}", "F[int]{}": "F[int]",
		"func(a int) T { return a }": "func(int) T", "func() T { return 1 }()": "T", "func() (a, b T) { return }()": untold,
		"x.(T)": "T", "x.(p.T)": "p.T", "(1)": "int", "&T{}": "*T", "&x": untold, "-1": "int", "+x": untold, "!(a == b)": "bool", "^1": "int", "<-c": untold, "<-make(chan T)": untold, "*x": untold,
		"a == b": "bool", "a != b": "bool", "a < b": "bool", "a <= b": "bool", "a > b": "bool", "a >= b": "bool", "a + b": untold, "a << b": untold, "a && b": untold,
		"x": untold, "nil": untold, "true": untold, "p.X": untold, "x.A": untold, "x[0]": untold, "F[int]": untold, "F[int, T]": untold, "x[1:2]": untold,
		"f(1)": untold, "p.F()": untold, "f[int](1)": untold, "T(1)": untold, "(*T)(x)": untold, "new(T)": untold, "append(x, 1)": untold, "min(1, 2)": untold, "make(T, 1)": "T",
		"[]T(x)": "[]T", "map[K]V(x)": "map[K]V", "(chan T)(x)": "chan T", "(func())(x)": "func()", "interface{}(x)": "interface{}", "struct{ A int }(x)": "struct {\n\tA int\n}",
	} {
		declared := declaredIn(t, "var V = "+value)["V"]
		if named == untold {
			if !declared.IsUntold {
				t.Errorf("the text of %s names the type %q, want none", value, declared.Seen)
			}
			continue
		}
		if want := declaredIn(t, "var V "+named)["V"].Seen; declared.IsUntold || declared.Seen != want {
			t.Errorf("the text of %s names the type %q, want %q", value, declared.Seen, want)
		}
	}
}

func TestANameOfGoThatThePackageGivesToSomethingElseNamesNoType(t *testing.T) {
	const values = "package shop\n\nvar V = 1\nvar W = make(T)\nvar X = 1 == 2\nvar Y = T{}\n"
	for _, test := range []struct{ beside, untold string }{
		{"", ""}, {"type T other", ""}, {"type int string", "V"}, {"func make(a T) int { return 1 }", "W"}, {"const bool = 1", "X"}, {"func F() { make := 1 }", ""}, {"type (", "V W X"},
	} {
		all, err := source.AroundOf([]string{values, "package shop\n\n" + test.beside}, nil).DeclaredIn(values)
		if err != nil {
			t.Fatal(err)
		}
		var untold []string
		for _, each := range all {
			if each.IsUntold {
				untold = append(untold, each.Name)
			}
		}
		if got := strings.Join(untold, " "); got != test.untold {
			t.Errorf("beside %q, the text of %q names no type, want of %q", test.beside, got, test.untold)
		}
	}
}

func TestATextWithAnErrorDeclaresNothingAndTellsItsLine(t *testing.T) {
	const text = "package shop\n\nfunc F() {}\n//line other.go:80\nfunc G( {}\nfunc H( {}\n"
	all, err := source.Around{}.DeclaredIn(text)

	line, says := source.FirstError(text, err)
	if all != nil || line != 5 || says != "expected ')', found '{'" {
		t.Errorf("it declares %v with the error %q of the line %d (%v), want nothing and the first error of the line 5", all, says, line, err)
	}
}

func sortedWords(words []string) string {
	return strings.Join(slices.Sorted(slices.Values(words)), " ")
}
