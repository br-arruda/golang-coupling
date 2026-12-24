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
changed-inside function Body exported a.go:4
changed-inside type Shape exported b.go:3
changed-inside function body a.go:5
`
	if got != want {
		t.Errorf("the change is\n%s\nwant\n%s", got, want)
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
