package review_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// file is a file of the package shop with these declarations.
func file(t *testing.T, name, declarations string) review.File {
	t.Helper()
	declared, err := source.Around{}.DeclaredIn("package shop\n" + declarations)
	if err != nil {
		t.Fatal(err)
	}
	return review.File{Path: name, Declared: declared}
}

func told(declarations []review.Declaration) string {
	var lines strings.Builder
	for _, each := range declarations {
		exported := ""
		if each.Visible {
			exported = " exported"
		}
		if each.Unkeyed {
			exported += " unkeyed"
		}
		if each.NoStruct {
			exported += " no-struct"
		}
		_, _ = fmt.Fprintf(&lines, "%s %s %s%s %s:%d\n", each.Change, each.Kind, each.Name, exported, each.File, each.Line)
	}
	return lines.String()
}

func TestEachDeclarationIsAddedRemovedOrChangedForOthersOrOnlyInside(t *testing.T) {
	before := []review.File{
		file(t, "a.go", "func Gone() {}\nfunc Seen(a int) {}\nfunc Body() { a() }\nfunc same() {}\nfunc body(a int) {}\ntype Old struct{ A, B int }"),
		file(t, "b.go", "type T struct{ A, B int }\ntype Shape struct{ X, Y int }\nfunc Same() {}"),
	}
	after := []review.File{
		file(t, "a.go", "func New() {}\nfunc Seen(a uint) {}\nfunc Body() { b() }\nfunc body(a uint) {}\nfunc fresh() {}\ntype Fresh struct{ A, B int }\nfunc (Fresh) Get() {}"),
		file(t, "b.go", "type T struct{ A, C int }\ntype Shape struct{ Y, X int }\nfunc Same() {}\nfunc same() {}"),
	}

	got := told(review.Compare(before, after, true))

	want := `added type Fresh exported a.go:7
added method Fresh.Get exported a.go:8
added function New exported a.go:2
added field T.C exported b.go:2
added function fresh a.go:6
removed function Gone exported a.go:2
removed type Old exported a.go:7
removed field T.B exported b.go:2
changed-for-others function Seen exported a.go:3
changed-for-others type Shape exported unkeyed b.go:3
changed-inside function Body exported a.go:4
changed-inside function body a.go:5
`
	if got != want {
		t.Errorf("the change is\n%s\nwant\n%s", got, want)
	}
}

// There is a line for each kind of expression that go/ast has for a type.
func TestEachPartOfATypeIsSeenByOthers(t *testing.T) {
	for kind, types := range map[string][2]string{
		"a name": {"T", "U"}, "a name of another package": {"p.T", "p.U"}, "parentheses": {"(T)", "(U)"}, "a pointer": {"*T", "*U"},
		"a list": {"[]T", "[]U"}, "an array": {"[2]T", "[N]T"}, "a map": {"map[K]T", "map[L]T"},
		"a channel": {"chan T", "<-chan T"}, "a function": {"func(T) U", "func(T) (U, error)"}, "any number of values": {"func(...T)", "func([]T)"},
		"an interface": {"interface{ M(T) }", "interface{ M(U) }"}, "a struct": {"struct{ a T `x` }", "struct{ a T `y` }"},
		"a generic type": {"G[T]", "G[U]"}, "one of two types": {"G[T, T]", "G[T, U]"},
	} {
		before, after := file(t, "a.go", "var V "+types[0]), file(t, "a.go", "var V "+types[1])
		if got := review.Compare([]review.File{before}, []review.File{after}, true); len(got) != 1 || got[0].Change != review.Visible {
			t.Errorf("of a variable with %s, %v are told, want one that changed for others", kind, got)
		}
	}
	for kind, constraints := range map[string][2]string{"a union": {"~int | ~string", "~int | ~uint"}, "an underlying type": {"~int", "int"}} {
		before, after := file(t, "a.go", "func F[T "+constraints[0]+"](T) {}"), file(t, "a.go", "func F[T "+constraints[1]+"](T) {}")
		if got := review.Compare([]review.File{before}, []review.File{after}, true); len(got) != 1 || got[0].Change != review.Visible {
			t.Errorf("of a function with %s, %v are told, want one that changed for others", kind, got)
		}
	}
}

func TestADeclarationThatOnlyMovesToAnotherFileOrPlaceIsNoChange(t *testing.T) {
	const one, other = "func F() { a() }\n", "type T struct{ A int }\nfunc init() { a() }\n"

	got := review.Compare([]review.File{file(t, "a.go", one+other), file(t, "b.go", "")}, []review.File{file(t, "b.go", other+one)}, true)

	if len(got) != 0 {
		t.Errorf("the change is\n%s\nwant none", told(got))
	}
}

func TestANameThatAPackageDeclaresManyTimesChangedWhenAnyOfThemDid(t *testing.T) {
	const inits = "func init() { a() }\nfunc init() { b() }\nvar _ A = 1\n"
	for _, test := range []struct{ after, want string }{
		{"func init() { b() }\nvar _ A = 1\nfunc init() { a() }\n", ""},
		{"func init() { a() }\nfunc init() { c() }\nvar _ A = 1\n", "changed-inside function init a.go:2\n"},
		{"func init() { a() }\nfunc init() { b() }\nvar _ A = 1\nvar _ B = 1\n", "changed-inside variable _ a.go:4\n"},
	} {
		if got := told(review.Compare([]review.File{file(t, "a.go", inits)}, []review.File{file(t, "a.go", test.after)}, true)); got != test.want {
			t.Errorf("after\n%s\nthe change is %q, want %q", test.after, got, test.want)
		}
	}
}

func TestNothingThatACommandDeclaresIsSeen(t *testing.T) {
	before, after := file(t, "a.go", "func Run(a int) {}\nfunc Old() {}"), file(t, "a.go", "func Run(a uint) {}")

	got := told(review.Compare([]review.File{before}, []review.File{after}, false))

	if want := "removed function Old a.go:3\nchanged-inside function Run a.go:2\n"; got != want {
		t.Errorf("the change is %q, want %q", got, want)
	}
}

func TestAStructChangesForOthersWhenALiteralOfItWithNoKeysDoes(t *testing.T) {
	const field, hidden = "added field P.Size exported a.go:2\n", "changed-for-others type P exported unkeyed a.go:2\n"
	for name, test := range map[string]struct {
		before, after string
		importable    bool
		want          string
	}{
		"a field more":                 {"type P struct{ From, To string }", "type P struct{ From, To string; Size int }", true, field + hidden},
		"one that is not exported":     {"type P struct{ From, To string }", "type P struct{ From, To string; size int }", true, hidden},
		"beside one that was not":      {"type P struct{ From string; to int }", "type P struct{ From string; Size int; to int }", true, field},
		"the order, beside one":        {"type P struct{ From, To, at int }", "type P struct{ To, From, at int }", true, "changed-inside type P exported a.go:2\n"},
		"the place of one that is not": {"type P struct{ From int; at int }", "type P struct{ at int; From int }", true, "changed-inside type P exported a.go:2\n"},
		"the place of an embedded one": {"type P struct{ From int; pair }", "type P struct{ pair; From int }", true, "changed-inside type P exported a.go:2\n"},
		"one that is not, added first": {"type P struct{ From int; at int }", "type P struct{ to int; From int; at int }", true, "changed-inside type P exported a.go:2\n"},
		"the order, in a command":      {"type P struct{ From, To int }", "type P struct{ To, From int }", false, "changed-inside type P a.go:2\n"},
		"another field in its place":   {"type P struct{ From, To string }", "type P struct{ From string; Size int }", true, field + "removed field P.To exported a.go:2\n" + hidden},
		"another name in its place":    {"type P struct{ From, To string }", "type P struct{ From, Size string }", true, field + "removed field P.To exported a.go:2\n"},
		"what is no struct":            {"type P struct{ From string }", "type P func()", true, "removed field P.From exported a.go:2\nchanged-for-others type P exported unkeyed no-struct a.go:2\n"},
		"what the type is, and not it": {"type P[T any] struct{ From T }", "type P[T comparable] struct{ From T }", true, "changed-for-others type P exported a.go:2\n"},
	} {
		got := told(review.Compare([]review.File{file(t, "a.go", test.before)}, []review.File{file(t, "a.go", test.after)}, test.importable))
		if got != test.want {
			t.Errorf("with %s, the change is\n%s\nwant\n%s", name, got, test.want)
		}
	}
}
