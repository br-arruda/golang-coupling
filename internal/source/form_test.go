package source

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// checkedWithout gives what is left of a file for a check that ends with none of these texts, with BadExpr for what is hidden, the
// names of what had not all of it, and how many declarations the check had in all of its runs.
func checkedWithout(t *testing.T, code string, texts ...string) (left string, shortened []string, had int) {
	t.Helper()
	tree, err := parser.ParseFile(token.NewFileSet(), "a.go", "package a\n\n"+code+"\n", parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	textOf := func(trees []*ast.File) string {
		var text strings.Builder
		for _, each := range trees {
			if err := format.Node(&text, token.NewFileSet(), each); err != nil {
				t.Fatal(err)
			}
		}
		return strings.Join(strings.Fields(text.String()), " ")
	}
	was := textOf([]*ast.File{tree})
	for each := range checkShortened([]*ast.File{tree}, func(trees []*ast.File) bool {
		had += len(declarationsIn(trees))
		left = textOf(trees)
		return !slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(left, text) })
	}) {
		switch each := each.(type) {
		case *ast.FuncDecl:
			shortened = append(shortened, each.Name.Name)
		case *ast.TypeSpec:
			shortened = append(shortened, each.Name.Name)
		case *ast.ValueSpec:
			shortened = append(shortened, each.Names[0].Name)
		}
	}
	if is := textOf([]*ast.File{tree}); is != was {
		t.Errorf("the file has become\n%s\nwant it as it was\n%s", is, was)
	}
	slices.Sort(shortened)
	return strings.TrimPrefix(left, "package a "), shortened, had
}

func TestAsMuchOfADeclarationIsCheckedAsTheCheckEndsWith(t *testing.T) {
	for name, test := range map[string]struct {
		code      string
		bad       []string
		want      string
		shortened string
	}{
		"nothing is bad":              {"type T int", nil, "type T int", ""},
		"a type in a function":        {"func f(a int) { type T bad; a = 1 }", []string{"bad"}, "func f(a int) { type T BadExpr a = 1 }", "f"},
		"what a function does":        {"func f(a int) { type T int; bad() }", []string{"bad"}, "func f(a int)", "f"},
		"a function with no type":     {"func f(a int) { bad() }", []string{"bad"}, "func f(a int)", "f"},
		"what a function takes":       {"func (r R) f(a, b bad) (c C) { a() }", []string{"bad"}, "func (r R) f(a, b BadExpr) (c C) { a() }", "f"},
		"what a function gives":       {"func (r R) f(a A) (b bad, c C) { a() }", []string{"bad"}, "func (r R) f(a A) (b BadExpr, c BadExpr) { a() }", "f"},
		"what one takes and gives":    {"func f[K C](a bad) bad { a() }", []string{"bad"}, "func f[K interface { }](a BadExpr) BadExpr { a() }", "f"},
		"what one takes and does":     {"func f(a bad) (b B) { bad() }", []string{"bad"}, "func f()", "f"},
		"what one with no body takes": {"func f(a bad)", []string{"bad"}, "func f()", "f"},
		"the parameters of types":     {"func f[A, B bad]() {}\n\ntype T[K bad] struct{ N K }", []string{"bad"}, "func f[A, B interface { }]() { } type T[K interface { }] struct{ N BadExpr }", "T f"},
		"a name":                      {"func bad() {}\n\nvar V int", []string{"bad"}, "var V int", "bad"},
		"a type":                      {"type T []bad\n\ntype U int", []string{"bad"}, "type T BadExpr type U int", "T"},
		"a field":                     {"type T struct { A []b.C `t`; D, E [bad]int; F; *b.G; H [2]int }", []string{"bad"}, "type T struct { A []b.C `t` D, E BadExpr F *b.G H [2]int }", "T"},
		"a field with a type in it":   {"type T struct { A int; B struct{ C bad }; D interface{ bad() } }", []string{"bad"}, "type T struct { A int B BadExpr D BadExpr }", "T"},
		"a plain field":               {"type T (struct { A bad; b.C })", []string{"bad"}, "type T struct { A BadExpr BadExpr }", "T"},
		"a method":                    {"type T interface { A() b.C; D([bad]int) int; b.E }", []string{"bad"}, "type T interface { A() b.C D() b.E }", "T"},
		"a plain method":              {"type T interface { A() bad; b.E }", []string{"bad"}, "type T interface { A() BadExpr }", "T"},
		"a value":                     {"var A, B bad = 1, 2\n\nconst C = 1", []string{"bad"}, "var A, B = BadExpr, BadExpr const C = 1", "A"},
		"a value with a type in it":   {"var A, B int = 1, func() int { type T bad; return 1 }()", []string{"bad"}, "var A, B int = 1, func() int { type T BadExpr return 1 }()", "A"},
		"one of a group":              {"type (\n\tA int\n\tB bad\n\tC int\n)", []string{"bad"}, "type ( A int B BadExpr C int )", "B"},
		"two far from each other":     {"type A bad\n\ntype B int\n\ntype C int\n\ntype D bad", []string{"bad"}, "type A BadExpr type B int type C int type D BadExpr", "A D"},
		"four of them": {"func bad() {}\n\ntype A int\n\nfunc bad() {}\n\ntype B int\n\nfunc bad() {}\n\ntype C int\n\nfunc bad() {}\n\ntype D int",
			[]string{"bad"}, "type A int type B int type C int type D int", "bad bad bad bad"},
		"everything": {"import \"b\"\n\ntype A b.C", []string{"package"}, "", "A"},
	} {
		t.Run(name, func(t *testing.T) {
			left, shortened, _ := checkedWithout(t, test.code, test.bad...)
			if got := strings.Join(shortened, " "); left != test.want || got != test.shortened {
				t.Errorf("of\n%s\nthe check had\n%s\nwith only a part of %q, want\n%s\nwith a part of %q", test.code, left, got, test.want, test.shortened)
			}
		})
	}
}

// What fails with others or by itself takes nothing of the sound declarations around it, however many there are of it.
func TestASoundDeclarationIsCheckedWholeAmongManyThatTheCheckFailsOn(t *testing.T) {
	const alone, together, sound = "type T bad\n\n", "type P p\n\nfunc q() { q() }\n\n", "func f() { a() }\n\n"
	for name, test := range map[string]struct {
		code string
		want int
	}{
		"after five":                   {strings.Repeat(alone, 5) + sound, 5},
		"between a lot of them":        {strings.Repeat(alone+sound, 300), 300},
		"between those that go by two": {strings.Repeat(together+sound+sound, 20), 20},
	} {
		if left, shortened, _ := checkedWithout(t, test.code, "bad", "p func q() { q() }"); len(shortened) != test.want || slices.Contains(shortened, "f") {
			t.Errorf("%s: the check had only a part of %d declarations, want one of each %d that it fails on, and no f\n%.1500s", name, len(shortened), test.want, left)
		}
	}
}

func TestAFileWithManyDeclarationsThatTheCheckFailsOnTakesFewChecks(t *testing.T) {
	const many = 2000
	for name, test := range map[string]struct{ code, bad string }{
		"each by itself":              {"type T bad\n\n", "bad"},
		"each with the one before it": {"func f() { a() }\n\n", "} func f() { a() }"},
	} {
		if _, shortened, had := checkedWithout(t, strings.Repeat(test.code, many), test.bad); len(shortened) < many/2 || had > 200*many {
			t.Errorf("%s: %d declarations are shortened after checks of %d in all, want at least half of the %d and at most 200 checks of each", name, len(shortened), had, many)
		}
	}
}
