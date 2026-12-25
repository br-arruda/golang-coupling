package source_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

func TestAUseOfWhatAPackageDoesNotDeclareIsToldWithTheNameThatItWouldHave(t *testing.T) {
	for name, test := range map[string]struct {
		code string
		want []string
	}{
		"a function":                   {"func f() { store.Gone() }", []string{"Call store Gone in f, line 9"}},
		"a function in parentheses":    {"func f() { (store.Gone)() }", []string{"Call store Gone in f, line 9"}},
		"a type":                       {"var x store.Gone", []string{"TypeUse store Gone in x, line 9"}},
		"a variable that is written":   {"func f() { store.Gone = 1 }", []string{"VariableWrite store Gone in f, line 9"}},
		"a method":                     {"func f(i *store.Item) { i.Gone() }", []string{"Call store Item.Gone in f, line 9"}},
		"a field":                      {"func f() int { return store.New().Gone }", []string{"FieldRead store Item.Gone in f, line 9"}},
		"a field of a literal":         {"var x = store.Item{Gone: 1}", []string{"LiteralField store Item.Gone in x, line 9"}},
		"a field of an inner literal":  {"var x = []*store.Item{{Gone: 1}}", []string{"LiteralField store Item.Gone in x, line 9"}},
		"a method of what is embedded": {"type own struct{ store.Item }\n\nfunc f(o own) { o.Gone() }", []string{"Call store Item.Gone in f, line 11"}},
		"a method of an interface":     {"func f(c store.Closer) { c.Gone() }", []string{"Call store Closer.Gone in f, line 9"}},
		"a part of a variable":         {"var x = store.Shape.Gone", []string{"FieldRead store Shape.Gone in x, line 9"}},
		"a part of an element":         {"var x = store.Table[0].Gone", []string{"FieldRead store Table.Gone in x, line 9"}},
		"a part of what is given":      {"var x = store.Give().Gone", []string{"FieldRead store Give.Gone in x, line 9"}},
		"a part of a field":            {"func f(i store.Item) { i.Meta.Gone++ }", []string{"FieldWrite store Item.Meta.Gone in f, line 9"}},
		"a field that is written":      {"func f(i *store.Item) { i.Gone = 1 }", []string{"FieldWrite store Item.Gone in f, line 9"}},
		"the address of a field":       {"func f(i *store.Item) any { return &i.Gone }", []string{"FieldAddress store Item.Gone in f, line 9"}},
		"what a field has":             {"func f(i *store.Item) { i.Gone.B[0] = 1 }", []string{"FieldRead store Item.Gone in f, line 9"}},
		"with a dot": {"import . \"example.com/a/dotted\"\n\nvar x = Gone()\n\nvar y = Here()\n\nvar z = y.Gone\n\nvar m = map[int]int{Gone: 1}",
			[]string{"Call dotted Gone in x, line 11", "TypeUse dotted Gone in m, line 17"}},
		"where the check did not look":        {"func f() { outside.F(func(i outside.T) { store.Gone(); store.New() }) }", []string{"Call store Gone in f, line 9"}},
		"in an assertion that is not checked": {"func f() { _ = outside.F().(store.Gone); _ = outside.F().(store.Item) }", []string{"TypeUse store Gone in f, line 9"}},
		"of a type that embeds itself":        {"type own struct{ *own }\n\nfunc f(o own) { o.Gone() }", nil},

		"what is there":                         {"func f(i store.Item) { store.New(); i.Label(); i.Meta.Owner = \"\"; _ = store.Item{ID: 1} }", nil},
		"of a package that was not read":        {"func f() { outside.Gone() }", nil},
		"of this package":                       {"type own struct{}\n\nfunc f(o own) { o.Gone(); gone(); _ = own{Gone: 1} }", nil},
		"what may be of a package not read":     {"func f(m store.Mixed) { m.Gone(); store.Default.Gone() }", nil},
		"of a value that is not known":          {"func f() { x := outside.F(); x.Gone(); store.Gone2(x).Gone() }", []string{"Call store Gone2 in f, line 9"}},
		"a key that is no field":                {"var x = map[int]int{gone: 1}", nil},
		"a label and the name of what declares": {"func f() {\nout:\n\tfor {\n\t\tbreak out\n\t}\n}", nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod":           "module example.com/a\n",
				"dotted/dotted.go": "package dotted\n\nfunc Here() int { return 0 }\n",
				"store/store.go": "package store\n\nimport \"example.org/outside\"\n\ntype Item struct {\n\tID int\n\tMeta struct{ Owner string }\n}\n\nfunc (Item) Label() {}\n\n" +
					"type Mixed struct{ outside.T }\n\ntype Closer interface{ Close() }\n\nvar Default Mixed\n\nvar Shape struct{ Side int }\n\nvar Table []struct{ Side int }\n\nfunc Give() (s struct{ Side int }) { return }\n\nfunc New() *Item { return nil }\n",
				"use/use.go": "package use\n\nimport (\n\t\"example.com/a/store\"\n\n\t\"example.org/outside\"\n)\n\n" + test.code + "\n",
			})

			var got []string
			for _, each := range source.Read(find(t, root)).Lost {
				if each.Source.ImportPath != "example.com/a/use" || each.Target.ModulePath != "example.com/a" || each.Reference.File != "use/use.go" {
					t.Errorf("%+v is not from use to a package of the module", each)
				}
				got = append(got, fmt.Sprintf("%s %s %s in %s, line %d", each.Reference.Kind, each.Target.ImportPath[len("example.com/a/"):],
					each.Reference.Name, each.Reference.In, each.Reference.Line))
			}

			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("%s\nloses %q, want %q", test.code, got, test.want)
			}
		})
	}
}
