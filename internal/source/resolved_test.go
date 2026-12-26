package source_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// resolvedIn is what the declaration of this name is to others in a file of the package shop with these declarations.
func resolvedIn(t *testing.T, name, declarations string) []string {
	t.Helper()
	seen, inside, err := new(source.Exporter).Exports("package shop\n\n" + declarations + "\n")
	if err != nil {
		t.Fatalf("%v, in\n%s", err, declarations)
	}
	resolved := source.Resolved(name, "", func(name string) []string {
		for _, texts := range []map[string]string{seen, inside} {
			if text, isThere := texts[name]; isThere {
				return []string{text}
			}
		}
		return nil
	})
	if len(resolved) != 1 {
		t.Fatalf("%s resolves to %q, in\n%s", name, resolved, declarations)
	}
	return resolved
}

func TestADeclarationIsAnotherToOthersWhenWhatItStandsForChanges(t *testing.T) {
	for name, versions := range map[string][2]string{
		"a constant that is another":                                          {"const A = a\nconst a = 1", "const A = a\nconst a = 2"},
		"a constant made of others":                                           {"const A = 2*b + 1\nconst b = c\nconst c = 1", "const A = 2*b + 1\nconst b = c\nconst c = 2"},
		"a constant of a type":                                                {"const A t = 1\ntype t int", "const A t = 1\ntype t int64"},
		"the kind of a constant":                                              {"const A = a\nconst a = 1", "const A = a\nconst a = 1.0"},
		"a constant by its place":                                             {"const A = b\nconst (\n\t_ = iota\n\tb\n)", "const A = b\nconst (\n\t_ = iota\n\t_\n\tb\n)"},
		"an alias":                                                            {"type A = t\ntype t struct{ F int }", "type A = t\ntype t struct{ F string }"},
		"the length of an array in a field of an alias":                       {"type A = t\ntype t struct{ F [n]int }\nconst n = 1", "type A = t\ntype t struct{ F [n]int }\nconst n = 2"},
		"what a type is defined as":                                           {"type A t\ntype t int", "type A t\ntype t string"},
		"what a struct embeds":                                                {"type A struct{ t }\ntype t struct{ F int }", "type A struct{ t }\ntype t struct{ F, G int }"},
		"what a struct embeds by a pointer":                                   {"type A struct{ *t }\ntype t struct{ F int }", "type A struct{ *t }\ntype t struct{ F, G int }"},
		"what an interface embeds":                                            {"type A interface{ t }\ntype t interface{ M() }", "type A interface{ t }\ntype t interface{ M(); N() }"},
		"the length of an array in a method of it":                            {"type A interface{ t }\ntype t interface{ M([n]int) }\nconst n = 1", "type A interface{ t }\ntype t interface{ M([n]int) }\nconst n = 2"},
		"the type of a field":                                                 {"type A struct{ F t }\ntype t int", "type A struct{ F t }\ntype t string"},
		"the type of an element of a field":                                   {"type A struct{ F map[string][]t }\ntype t int", "type A struct{ F map[string][]t }\ntype t string"},
		"the type of a result":                                                {"func A() T { return T{} }\ntype T = [2]int", "func A() T { return T{} }\ntype T = [3]int"},
		"an interface that a function takes":                                  {"func A(t T) {}\ntype T interface{ M() }", "func A(t T) {}\ntype T interface{ M(); N() }"},
		"a function that a function takes":                                    {"func A(f T) {}\ntype T func(int)", "func A(f T) {}\ntype T func(string)"},
		"an argument of a type":                                               {"var A L[t]\ntype L[T any] []T\ntype t int", "var A L[t]\ntype L[T any] []T\ntype t string"},
		"what a type parameter has to be":                                     {"func A[T t](T) {}\ntype t interface{ M() }", "func A[T t](T) {}\ntype t interface{ M(); N() }"},
		"the value of a variable":                                             {"var A = a\nconst a = 1", "var A = a\nconst a = 2"},
		"what a variable is set from gives":                                   {"var A = a()\nfunc a() int { return 0 }", "var A = a()\nfunc a() string { return \"\" }"},
		"a key and a value of a map":                                          {"var A = map[int]int{a: 1}\nconst a = 1", "var A = map[int]int{a: 1}\nconst a = 2"},
		"what a method that a variable is set from gives":                     {"var A = (&t{}).M()\ntype t struct{}\nfunc (t) M() int { return 0 }", "var A = (&t{}).M()\ntype t struct{}\nfunc (t) M() string { return \"\" }"},
		"the receiver of a method":                                            {"type t int\nfunc (t) A() {}", "type t int\nfunc (*t) A() {}"},
		"another type of the same kind that a function gives":                 {"func A() T { return 0 }\ntype T int\ntype U int", "func A() U { return 0 }\ntype T int\ntype U int"},
		"a constant that is now a variable":                                   {"const A = 5", "var A = 5"},
		"a type that is now an alias":                                         {"type A t\ntype t int", "type A = t\ntype t int"},
		"another package by the same name, in a signature":                    {"import \"text/template\"\nfunc A() *template.Template { return nil }", "import \"html/template\"\nfunc A() *template.Template { return nil }"},
		"another version of a package":                                        {"import \"m/v1/t\"\nvar A t.T", "import \"m/v2/t\"\nvar A t.T"},
		"another package in an interface":                                     {"import a \"m/one\"\nimport b \"m/two\"\ntype A interface{ a.T; b.T }", "import a \"m/one\"\nimport b \"m/six\"\ntype A interface{ a.T; b.T }"},
		"the types of two packages, each by the name of the other":            {"import a \"m/one\"\nimport b \"m/two\"\ntype A interface{ a.T; b.U }", "import b \"m/one\"\nimport a \"m/two\"\ntype A interface{ a.T; b.U }"},
		"another package in a union":                                          {"import a \"m/one\"\nimport b \"m/two\"\nfunc A[P a.T | b.T](P) {}", "import a \"m/one\"\nimport b \"m/six\"\nfunc A[P a.T | b.T](P) {}"},
		"another package by the same name, in a value":                        {"import t \"m/one\"\nvar A = t.New()", "import t \"m/two\"\nvar A = t.New()"},
		"another package by the same name, that a function behind it gives":   {"import t \"m/one\"\nvar A = a()\nfunc a() t.T { return nil }", "import t \"m/two\"\nvar A = a()\nfunc a() t.T { return nil }"},
		"another package that is imported with a dot":                         {"import . \"m/one\"\nvar A T", "import . \"m/two\"\nvar A T"},
		"another package whose name its path does not tell":                   {"import \"m/one\"\nimport \"m/kit\"\nvar A t.T\nvar _ kit.T", "import \"m/two\"\nimport \"m/kit\"\nvar A t.T\nvar _ kit.T"},
		"another package beside one with the name in its path":                {"import \"m/go-x\"\nimport \"m/kit-tools\"\nfunc A(kit.T) {}\nvar _ tools.T", "import \"m/v2/go-x\"\nimport \"m/kit-tools\"\nfunc A(kit.T) {}\nvar _ tools.T"},
		"the type of another package, where no path tells which is which":     {"import \"m/go-x\"\nimport \"m/go-y\"\nfunc A(x.T, y.U) {}", "import \"m/go-x\"\nimport \"m/go-y\"\nfunc A(y.T, x.U) {}"},
		"a dot that may give what is before one, in a length":                 {"import . \"m/one\"\ntype A [len(V.F)]int", "import . \"m/two\"\ntype A [len(V.F)]int"},
		"a type of the package with the name of one of Go, no longer":         {"var A []byte\ntype byte struct{ F int }", "var A []byte"},
		"a type of the package with the name of one of Go, by the other name": {"func A(byte) {}\ntype byte struct{ F int }", "func A(uint8) {}\ntype byte struct{ F int }"},
		"what a function that a variable is set to takes":                     {"var A = a\nfunc a(int) {}", "var A = a\nfunc a(string) {}"},
		"what a function takes that is in a list":                             {"var A = []any{a}\nfunc a(int) {}", "var A = []any{a}\nfunc a(string) {}"},
		"what a function takes that is given to another":                      {"var A = b(a)\nfunc a(int) {}\nfunc b(any) int { return 0 }", "var A = b(a)\nfunc a(string) {}\nfunc b(any) int { return 0 }"},
		"what a function takes that is an argument of itself":                 {"var A = a(a)\nfunc a(...any) int { return 0 }", "var A = a(a)\nfunc a(any) int { return 0 }"},
		"what a function takes, for some types":                               {"var A = a[int]\nfunc a[T any](T) {}", "var A = a[int]\nfunc a[T any](T, T) {}"},
		"what a method that a variable is set to takes":                       {"var A = t{}.M\ntype t struct{}\nfunc (t) M(int) {}", "var A = t{}.M\ntype t struct{}\nfunc (t) M(string) {}"},
		"what a method that a variable is set to by its type takes":           {"var A = t.M\ntype t struct{}\nfunc (t) M(int) {}", "var A = t.M\ntype t struct{}\nfunc (t) M(string) {}"},
		"the struct that a name of a result stands for":                       {"func A() (_ C) { return }\ntype C = v\ntype v struct{ V int }\ntype w struct{ V int }", "func A() (_ C) { return }\ntype C = w\ntype v struct{ V int }\ntype w struct{ V int }"},
		"the struct that a name for some types stands for":                    {"func A() (_ C[int]) { return }\ntype C[T any] = v[T]\ntype v[T any] struct{}\ntype w[T any] struct{}", "func A() (_ C[int]) { return }\ntype C[T any] = w[T]\ntype v[T any] struct{}\ntype w[T any] struct{}"},
		"the name of what is embedded, for the same struct":                   {"type A struct{ C }\ntype C = v\ntype D = v\ntype v struct{ V int }", "type A struct{ D }\ntype C = v\ntype D = v\ntype v struct{ V int }"},
		"what a type parameter of a name for some types has to be":            {"func A() (_ C[int]) { return }\ntype C[T n] = []T\ntype n interface{ ~int }", "func A() (_ C[int]) { return }\ntype C[T n] = []T\ntype n interface{ ~int | ~uint }"},
		"what a constraint embeds by a name that was written before":          {"func A[T interface{ M(C) }, U i]() {}\ntype i interface{ C }\ntype C = v\ntype v struct{ V int }", "func A[T interface{ M(C) }, U i]() {}\ntype i interface{ C }\ntype C = v\ntype v struct{ V string }"},
		"the length of an array, by constants that are met in another order":  {"func A([n]int, [3]int, [q]int, [q]int) {}\nconst n, m, q = 2, 3, 4", "func A([n]int, [m]int, [4]int, [m]int) {}\nconst n, m, q = 2, 3, 4"},
		"the length of an array, by a constant behind another":                {"func A([n]int, [3]int, [q]int, [q]int) {}\nconst n, m, q, b = b, 3, 4, 2", "func A([n]int, [m]int, [4]int, [m]int) {}\nconst n, m, q, b = b, 3, 4, 2"},
		"the length of an array, by a constant of a package not read":         {"import \"m/dep\"\nfunc A([n]int, [m]int, [n]int) {}\nconst n, m = dep.N, dep.M", "import \"m/dep\"\nfunc A([n]int, [m]int, [m]int) {}\nconst n, m = dep.N, dep.M"},
		"a value of a list, by variables that are met in another order":       {"var A = []any{n, 3, q, q}\nvar n, m, q = 2, 3, 4", "var A = []any{n, m, 4, m}\nvar n, m, q = 2, 3, 4"},
		"the fields of a struct, with the same words":                         {"import \"m/p\"\ntype A struct{ F func(); G H; I p.X }\ntype G struct{}\ntype H struct{}\ntype I struct{}", "import \"m/p\"\ntype A struct{ F func() G; H I; p.X }\ntype G struct{}\ntype H struct{}\ntype I struct{}"},
		"a new line in a text":                                                {"const A = `a\nb`", "const A = `a b`"},
		"a tab in a key that may be a field":                                  {"var A = l{`a\tb`: 1}\ntype l map[string]int", "var A = l{`a b`: 1}\ntype l map[string]int"},
		"a tab after a quote in a key":                                        {"var A = l{\"`\\\"\" + `a\tb`: 1}\ntype l map[string]int", "var A = l{\"`\\\"\" + `a b`: 1}\ntype l map[string]int"},
		"a new line in a text after a quote that is a rune":                   {"var A = l{'`': 1, `a\nb`: 2}\ntype l map[any]int", "var A = l{'`': 1, `a; b`: 2}\ntype l map[any]int"},
		"a channel of channels that only gives, for one that only takes":      {"var A chan (<-chan int)", "var A chan<- chan int"},
		"the same behind an alias":                                            {"var A chan c\ntype c = <-chan int", "var A chan<- c\ntype c = chan int"},
		"another order of fields":                                             {"type A struct{ F, G int }", "type A struct{ G, F int }"}, // a literal with no names of them
	} {
		of := "A"
		if name == "the receiver of a method" {
			of = "t.A"
		}
		if before, after := resolvedIn(t, of, versions[0]), resolvedIn(t, of, versions[1]); slices.Equal(before, after) {
			t.Errorf("%s: it is %q in both of\n%s\n\n%s", name, before, versions[0], versions[1])
		}
	}
}

func TestADeclarationIsTheSameToOthersWhenOnlyHowItIsWrittenChanges(t *testing.T) {
	for name, versions := range map[string][2]string{
		"a constant that gets a name of its own":                                 {"const A = 10", "const A = a\nconst a = 10"},
		"a name for a struct in a struct":                                        {"func A(struct{ F struct{ G int; H int }; I int }) {}", "func A(struct{ F R; I int }) {}\ntype R = struct{ G int; H int }"},
		"a name for an interface in a struct":                                    {"type A struct{ F interface{ M(); N() }; LongerName int }", "type A struct{ F i; LongerName int }\ntype i = interface{ M(); N() }"},
		"a name for a short struct that is the only field of another":            {"func A(struct{ F R }) {}\ntype R = struct{ G, H int }", "func A(struct{ F struct{ G, H int } }) {}"},
		"a name for the element of a list that is the only field":                {"func A(struct{ F []R }) {}\ntype R = struct{ G, H int }", "func A(struct{ F []struct{ G, H int } }) {}"},
		"a name for a short struct in a type that others use":                    {"type A struct{ F R }\ntype R = struct{ G, H int }", "type A struct{ F struct{ G, H int } }"},
		"a name for a short interface in a method of another":                    {"type A interface{ M(i) }\ntype i = interface{ N(); O(int) string }", "type A interface{ M(interface{ N(); O(int) string }) }"},
		"a struct on some lines":                                                 {"func A(struct{ F int }) {}", "func A(struct {\n\tF int\n}) {}"},
		"a list on some lines":                                                   {"var A = []any{1, a(2, 3)}\nfunc a(int, int) int { return 0 }", "var A = []any{\n\t1,\n\ta(\n\t\t2,\n\t\t3,\n\t),\n}\nfunc a(int, int) int { return 0 }"},
		"a constant in place of a number, in one of some lengths":                {"func A([n]int, [2]int, [m]int, [m]int, t, t) {}\nconst n, m = 2, 3\ntype t int", "func A([n]int, [n]int, [3]int, [m]int, t, t) {}\nconst n, m = 2, 3\ntype t int"},
		"a value that gets a name, before a type":                                {"var A = []any{1, []t{}, []t{}}\ntype t int", "var A = []any{b, []t{}, []t{}}\nvar b = 1\ntype t int"},
		"another name for one that others do not see":                            {"const A = a\nconst a = 10", "const A = b\nconst b = 10"},
		"another name for a type that others do not see":                         {"type A = t\ntype t struct{ F int }", "type A = u\ntype u struct{ F int }"},
		"another name for an interface that others do not see":                   {"func A(t) {}\ntype t interface{ M() }", "func A(u) {}\ntype u interface{ M() }"},
		"a number in another base":                                               {"const A = 10", "const A = 0xa"},
		"a number with its digits apart":                                         {"var A = []int{1000}", "var A = []int{1_000}"},
		"a text with other quotes":                                               {"const A = \"a\\n\"", "const A = `a\n`"},
		"any":                                                                    {"func A(any) {}", "func A(interface{}) {}"},
		"a byte and a rune":                                                      {"var A map[byte]rune", "var A map[uint8]int32"},
		"another name for the type of a result":                                  {"func A() []int { return nil }", "func A() l { return nil }\ntype l = []int"},
		"another name, twice, for a type of the package":                         {"func A([]t, []t) {}\ntype t int", "func A(l, l) {}\ntype l = []t\ntype t int"},
		"another name for one that others may write":                             {"func A() (_ C) { return }\ntype C = int", "func A() (_ D) { return }\ntype D = int"},
		"a name for a name":                                                      {"type A = C\ntype C = int", "type A = int"},
		"another name for a struct":                                              {"func A() (_ t) { return }\ntype t struct{ F int }", "func A() (_ C) { return }\ntype C = t\ntype t struct{ F int }"},
		"another name for the type of a value":                                   {"var A = []int{1}", "var A = l{1}\ntype l = []int"},
		"what a function takes that is called in a value":                        {"var A = []int{(a)(1), b[int](1)}\nfunc a(int) int { return 0 }\nfunc b[T any](T) int { return 0 }", "var A = []int{(a)(1), b[int](1)}\nfunc a(any) int { return 0 }\nfunc b[T any](any) int { return 0 }"},
		"parentheses around a type":                                              {"func A([]t, map[string]int) {}\ntype t int", "func A([](t), (map[(string)]int)) {}\ntype t (int)"},
		"parentheses around a type in a value":                                   {"var A = []int{}", "var A = [](int){}"},
		"parentheses around a struct, whose fields others use by name":           {"func A() T { return T{} }\ntype T (struct{ F int })", "func A() T { return T{} }\ntype T (struct{ F, G int })"},
		"the order of a union":                                                   {"func A[T ~int | ~string | t](T) {}\ntype t interface{ ~uint | ~bool }", "func A[T t | ~string | ~int](T) {}\ntype t interface{ ~bool | ~uint }"},
		"a constraint in an interface of its own":                                {"type A[T interface{ ~int | ~string }] []T", "type A[T ~int | ~string] []T"},
		"another order of an interface in a value":                               {"var A = make(map[string]interface{ M(); N(any) })", "var A = make(map[string]interface{ N(interface{}); M() })"},
		"any as an argument in a value":                                          {"var A = map[string]any{\"a\": any(nil)}", "var A = map[string]interface{}{\"a\": interface{}(nil)}"},
		"a field that others do not see":                                         {"type A = t\ntype t struct{ F int; f int }", "type A = t\ntype t struct{ F int; f string }"},
		"the type of a field that others do not see":                             {"type A struct{ f t }\ntype t int", "type A struct{ f t }\ntype t string"},
		"a struct that a function gives, whose fields others use by name":        {"func A() T { return T{} }\ntype T struct{ F int }", "func A() T { return T{} }\ntype T struct{ F, G int }"},
		"a struct behind what a function gives, whose fields others use by name": {"func A() T { return T{} }\ntype T t\ntype t struct{ F int }", "func A() T { return T{} }\ntype T t\ntype t struct{ F, G int }"},
		"another name for the same package":                                      {"import \"m/one\"\nfunc A(one.T) {}", "import t \"m/one\"\nfunc A(t.T) {}"},
		"a package that is no longer imported with a dot":                        {"import . \"m/one\"\nvar A T", "import \"m/one\"\nvar A one.T"},
		"another name for a package whose type an interface embeds":              {"import a \"m/one\"\nimport b \"m/two\"\ntype A interface{ a.T; b.T }", "import z \"m/one\"\nimport b \"m/two\"\ntype A interface{ z.T; b.T }"},
		"another name for a package in a union":                                  {"import a \"m/one\"\nimport b \"m/two\"\nfunc A[P ~[]a.T | ~[]b.T](P) {}", "import z \"m/one\"\nimport b \"m/two\"\nfunc A[P ~[]z.T | ~[]b.T](P) {}"},
		"another name for a package behind an alias":                             {"import a \"m/one\"\nimport b \"m/two\"\nfunc A(l) {}\ntype l = interface{ a.T; b.T }", "import z \"m/one\"\nimport b \"m/two\"\nfunc A(l) {}\ntype l = interface{ z.T; b.T }"},
		"another name for a package in an interface in a value":                  {"import a \"m/one\"\nimport b \"m/two\"\nvar A = []interface{ a.T; b.T }{}", "import z \"m/one\"\nimport b \"m/two\"\nvar A = []interface{ z.T; b.T }{}"},
		"a dot for a package whose type an interface embeds":                     {"import . \"m/one\"\nimport b \"m/two\"\ntype A interface{ T; b.T }", "import z \"m/one\"\nimport b \"m/two\"\ntype A interface{ z.T; b.T }"},
		"another name for a package in a length in a union":                      {"import a \"m/one\"\nimport b \"m/two\"\nfunc A[P [a.N]int | [b.N]int](P) {}", "import z \"m/one\"\nimport b \"m/two\"\nfunc A[P [z.N]int | [b.N]int](P) {}"},
		"a dot beside a type of the package that a struct embeds":                {"import . \"m/one\"\ntype A struct{ T }\ntype T struct{ F int }\nvar _ U", "type A struct{ T }\ntype T struct{ F int }"},
		"a dot beside a variable of the package in a length":                     {"import . \"m/one\"\ntype A [len(V)]int\nvar V [2]int\nvar _ U", "type A [len(V)]int\nvar V [2]int"},
		"a package beside a name of this one in a length":                        {"import \"m/two\"\ntype A [len(a.F)]int\nvar a struct{ F [2]int }", "import \"m/six\"\ntype A [len(a.F)]int\nvar a struct{ F [2]int }"},
		"a dot for a package in a literal in a length":                           {"import . \"m/one\"\nimport b \"m/two\"\nfunc A[P [l{N: N}.N]int | [l{N: b.N}.N]int](P) {}\ntype l struct{ N int }", "import z \"m/one\"\nimport b \"m/two\"\nfunc A[P [l{N: z.N}.N]int | [l{N: b.N}.N]int](P) {}\ntype l struct{ N int }"},
		"a dot for a package in a length in a union":                             {"import . \"m/one\"\nimport b \"m/two\"\nfunc A[P [N + len(l{N: 1}) + l{N: 1}.N]int | [b.N]int](P) {}\ntype l struct{ N int }", "import z \"m/one\"\nimport b \"m/two\"\nfunc A[P [z.N + len(l{N: 1}) + l{N: 1}.N]int | [b.N]int](P) {}\ntype l struct{ N int }"},
		"a dot for a package whose type a struct in a union embeds":              {"import . \"m/one\"\nimport b \"m/two\"\nfunc A[P struct{ T } | struct{ b.T }](P) {}", "import z \"m/one\"\nimport b \"m/two\"\nfunc A[P struct{ z.T } | struct{ b.T }](P) {}"},
		"another name for a package whose type is an argument in a union":        {"import a \"m/one\"\nimport b \"m/two\"\nfunc A[P b.L[a.T] | b.L[b.T]](P) {}", "import z \"m/one\"\nimport b \"m/two\"\nfunc A[P b.L[z.T] | b.L[b.T]](P) {}"},
		"another package that it does not name":                                  {"import (\n\t\"m/one\"\n\t\"m/two\"\n)\nvar A one.T\nvar _ two.T", "import (\n\t\"m/one\"\n\t\"m/six\"\n)\nvar A one.T\nvar _ six.T"},
		"another package beside a name of this one":                              {"import \"m/two\"\nvar A = a.F\nvar a struct{ F int }", "import \"m/six\"\nvar A = a.F\nvar a struct{ F int }"},
		"another order of what an interface has":                                 {"type A interface{ M(); N(); t; u }\ntype t interface{ O() }\ntype u interface{ P() }", "type A interface{ u; t; N(); M() }\ntype t interface{ O() }\ntype u interface{ P() }"},
		"another package beside one whose name its path does not tell":           {"import \"m/one\"\nimport \"m/kit\"\nvar A t.T\nvar _ kit.T", "import \"m/one\"\nimport \"m/six\"\nvar A t.T\nvar _ six.T"},
		"another package beside two whose names their paths do not tell":         {"import \"m/go-x\"\nimport \"m/kit-tools\"\nimport \"m/one\"\nfunc A(kit.T) {}\nvar _ tools.T\nvar _ one.T", "import \"m/go-x\"\nimport \"m/kit-tools\"\nimport \"m/six\"\nfunc A(kit.T) {}\nvar _ tools.T\nvar _ six.T"},
		"another order of the imports, where no path tells which is which":       {"import \"m/go-x\"\nimport \"m/kit-tools\"\nfunc A(kit.T) {}\nvar _ tools.T", "import \"m/kit-tools\"\nimport \"m/go-x\"\nfunc A(kit.T) {}\nvar _ tools.T"},
		"one more name of another file before a dot":                             {"import \"m/go-x\"\nfunc A(x.T) {}", "import \"m/go-x\"\nfunc A(x.T) {}\nfunc b() { beside.Do() }"},
		"a struct of a field, whose fields others use by name":                   {"type A struct{ F T }\ntype T struct{ F int }", "type A struct{ F T }\ntype T struct{ F, G int }"},
		"the body of a function that sets a variable":                            {"var A = a()\nfunc a() int { return 0 }", "var A = a()\nfunc a() int { return 1 }"},
		"what a function that sets a variable takes":                             {"var A = a(1)\nfunc a(int) int { return 0 }", "var A = a(1)\nfunc a(any) int { return 0 }"},
		"a constant with the name of a field":                                    {"var A = T{f: 1}\ntype T struct{ f int }\nconst f = 1", "var A = T{f: 1}\ntype T struct{ f int }\nconst f = 2"},
		"a name of another package that is one here":                             {"import \"dep\"\nvar A dep.T\ntype T int", "import \"dep\"\nvar A dep.T\ntype T string"},
	} {
		if before, after := resolvedIn(t, "A", versions[0]), resolvedIn(t, "A", versions[1]); !slices.Equal(before, after) {
			t.Errorf("%s: it is %q in\n%s\n\nand %q in\n%s", name, before, versions[0], after, versions[1])
		}
	}
}

// A long type is told by what it is, and never by the names that lead to it nor by what is before it.
func TestALongTypeIsTheSameByEachNameAndAnotherWhenItIsAnother(t *testing.T) {
	for _, parameters := range []int{3, 20, 600} {
		long := "func(" + strings.Repeat("map[string]t, ", parameters) + "u) "
		types := "\ntype P = " + long + "int\ntype Q = " + long + "string\ntype t int\ntype u interface{ M(t) u }\n"
		of := func(declaration string) string { return declaration + types }
		written := strings.TrimSpace(long + "int")
		first := of("func A(H, O) (_ H) { return }\ntype H = P\ntype O = Q")
		for name, same := range map[string][2]string{
			"another name behind it":               {first, of("func A(H, O) (_ H) { return }\ntype H = middle\ntype middle = P\ntype O = Q")},
			"another name for the result":          {of("func A(H) (_ H) { return }\ntype H = P"), of("func A(H) (_ S) { return }\ntype H = P\ntype S = P")},
			"it is written out in the first use":   {of("func A(H) (_ H) { return }\ntype H = P"), of("func A(" + written + ") (_ H) { return }\ntype H = P")},
			"it is written out in the last use":    {of("func A(H) (_ H) { return }\ntype H = P"), of("func A(H) (_ " + written + ") { return }\ntype H = P")},
			"it is written out in a value":         {of("var A = []any{b, []P{}}\nvar b = map[string]P{}"), of("var A = []any{b, []" + written + "{}}\nvar b = map[string]" + written + "{}")},
			"the names are the ones of the others": {first, of("func A(O, H) (_ O) { return }\ntype O = P\ntype H = Q")},
		} {
			if before, after := resolvedIn(t, "A", same[0]), resolvedIn(t, "A", same[1]); !slices.Equal(before, after) {
				t.Errorf("%s, with %d parameters: it is %.300q and then %.300q", name, parameters, before, after)
			}
		}
		for name, other := range map[string][2]string{
			"a result that is the other type, with the first written out": {first, of("func A(" + written + ", O) (_ O) { return }\ntype O = Q")},
			"a result that is the other type":                             {first, of("func A(H, O) (_ O) { return }\ntype H = P\ntype O = Q")},
			"the two types in the place of each other":                    {first, of("func A(H, O) (_ H) { return }\ntype H = Q\ntype O = P")},
			"the name of a method with that signature":                    {of("type A interface{ M(" + long[len("func("):] + "int }"), of("type A interface{ N(" + long[len("func("):] + "int }")},
			"what a type that it names is":                                {first, strings.Replace(first, "type t int", "type t uint", 1)},
			"what a method takes":                                         {of("type A interface{ M(H); N() }\ntype H = P"), of("type A interface{ M(H); O() }\ntype H = P")},
		} {
			if before, after := resolvedIn(t, "A", other[0]), resolvedIn(t, "A", other[1]); slices.Equal(before, after) {
				t.Errorf("%s, with %d parameters: it is %.300q in both", name, parameters, before)
			}
		}
	}
}

func TestATypeThatNamesItselfAndATextThatIsNoDeclarationAreResolved(t *testing.T) {
	for name, versions := range map[string][2]string{
		"a list of itself":         {"type A []A", "type A map[string]A"},
		"two that name each other": {"type A interface{ B() b }\ntype b interface{ A() A; C() }", "type A interface{ B() b }\ntype b interface{ A() A }"},
		"a text that ends as iota": {"const A = \"a with iota = 5\"", "const A = \"b with iota = 5\""},
		"a text with a dollar":     {"const A = \"$1\"", "const A = \"$2\""},
	} {
		if before, after := resolvedIn(t, "A", versions[0]), resolvedIn(t, "A", versions[1]); slices.Equal(before, after) {
			t.Errorf("%s: it is %q in both of\n%s\n\n%s", name, before, versions[0], versions[1])
		}
	}
	manyNames := "var A a40\ntype a0 = int"
	for i := range 40 {
		manyNames += fmt.Sprintf("\ntype a%d = map[a%d]a%d", i+1, i, i)
	}
	if got := resolvedIn(t, "A", manyNames); len(got[0]) > 100_000 {
		t.Errorf("names that each stand for the one before, twice, give %d bytes", len(got[0]))
	}
	textsOf := func(string) []string { return []string{"no text of Go"} }
	if got := source.Resolved("A", "", textsOf); !slices.Equal(got, textsOf("")) {
		t.Errorf("a text that cannot be parsed resolves to %q", got)
	}
}

// What a name is on each system is in no order that tells the system, so another name that is the same on some may not be on each.
func TestANameThatFilesForTwoSystemsDeclareIsTheSameByItsNameAlone(t *testing.T) {
	resolved := func(signature string) []string {
		texts := map[string][]string{
			"A": {signature}, "n": {"const n = 2", "const n = 4"}, "m": {"const m = 4", "const m = 2"}, "N": {"const N = n"},
			"P": {"type P = int", "type P = string"}, "Q": {"type Q = string", "type Q = int"}, "R": {"type R = P"}, "t": {"type t int", "type t string"}, "u": {"type u string", "type u int"},
			"f": {"func f() int", "func f() string"}, "g": {"func g() string", "func g() int"}, "v": {"var v = n", "var v = n"}, "one": {"const one = 1", "const one = 1"},
		}
		return source.Resolved("A", "", func(name string) []string { return texts[name] })
	}
	for name, versions := range map[string][2]string{
		"a constant": {"func A([n]int, [n]int)", "func A([n]int, [m]int)"},
		"an alias":   {"func A(P, []P)", "func A(P, []Q)"},
		"two constants in the place of each other":     {"func A([n]int, [m]int)", "func A([m]int, [n]int)"},
		"a constant that is the other one":             {"func A([n]int)", "func A([m]int)"},
		"a constant in a value":                        {"var A = n", "var A = m"},
		"a constant behind another":                    {"var A = N", "var A = m"},
		"two aliases in the place of each other":       {"func A(P, Q)", "func A(Q, P)"},
		"an alias that is the other one":               {"func A(P)", "func A(Q)"},
		"two types in the place of each other":         {"func A(t, u)", "func A(u, t)"},
		"a type that is the other one":                 {"var A []t", "var A []u"},
		"what a function gives that is called":         {"var A = f()", "var A = g()"},
		"what a function is that a variable is set to": {"var A = f", "var A = g"},
	} {
		if before, after := resolved(versions[0]), resolved(versions[1]); slices.Equal(before, after) {
			t.Errorf("%s: %q is that of both", name, before)
		}
	}
	for name, versions := range map[string][2]string{
		"another name for the constant":               {"func A([n]int, [n]int)", "func A([N]int, [n]int)"},
		"a variable set to the constant, by its name": {"var A = v", "var A = n"},
		"another name for the alias":                  {"func A(P, []P)", "func A(R, []P)"},
		"a constant that is the same everywhere":      {"func A([one]int, [one]int, [n]int, [n]int)", "func A([1]int, [1]int, [n]int, [n]int)"},
	} {
		if before, after := resolved(versions[0]), resolved(versions[1]); !slices.Equal(before, after) {
			t.Errorf("%s: it is %q and then %q", name, before, after)
		}
	}
}

// Others reach a struct by the names of its fields. A type that is one only on some systems is told by what it is on each.
func TestATypeThatIsAStructOnOneSystemAloneIsWhatItIsOnEach(t *testing.T) {
	resolved := func(behind bool, texts ...string) []string {
		of := map[string][]string{"A": {"func A(t)"}, "t": texts, "s": {"type s struct { F int }", "type s struct { G int }"}}
		if behind {
			of["A"], of["u"] = []string{"func A(u)"}, []string{"type u t"}
		}
		return source.Resolved("A", "", func(name string) []string { return of[name] })
	}
	const one, more = "type t struct { F int }", "type t struct { F, G int }"
	for _, behind := range []bool{false, true} {
		for _, versions := range [][2][]string{
			{{one, "type t int"}, {one, "type t string"}},
			{{"type t int", one}, {"type t string", one}},
			{{"type t s", "type t int"}, {"type t s", "type t string"}},
			{{one, one}, {one, "type t int"}},
			{{one, "var t int"}, {one, "var t string"}},
			{{"type t t"}, {one}},
		} {
			if before, after := resolved(behind, versions[0]...), resolved(behind, versions[1]...); slices.Equal(before, after) {
				t.Errorf("with %q and with %q it is %q", versions[0], versions[1], before)
			}
		}
		for _, same := range [][]string{{one, more}, {more, "type t s"}, {"type t s"}, {"type t s", "type t  s"}} {
			if got, want := resolved(behind, same...), resolved(behind, one); !slices.Equal(got, want) {
				t.Errorf("with %q it is %q, want %q as with any struct", same, got, want)
			}
		}
	}
}

func TestAStructBehindManyNamesIsLookedForOnce(t *testing.T) {
	const levels, forEach = 40, 20
	asked := 0
	got := source.Resolved("A", "", func(name string) []string {
		asked++
		var level int
		if name == "A" {
			return []string{"func A(a0)"}
		} else if _, err := fmt.Sscanf(name, "a%d", &level); err != nil {
			return nil
		} else if level == levels {
			return []string{"type " + name + " struct { F int }"}
		}
		return []string{fmt.Sprintf("type %s a%d", name, level+1), fmt.Sprintf("type %s (a%d)", name, level+1)}
	})
	if want := []string{"func ( a0 )"}; !slices.Equal(got, want) || asked > levels*forEach {
		t.Errorf("after %d questions for the texts of %d names it is %q, want %q and at most %d", asked, levels, got, want, levels*forEach)
	}
}

func TestWhatAChainOfNamesStandsForIsWorkedOutOnce(t *testing.T) {
	const levels, forEach = 100, 30
	asked := 0
	resolved := func(last string) []string {
		return source.Resolved("A", "", func(name string) []string {
			asked++
			var level int
			switch _, err := fmt.Sscanf(name, "a%d", &level); {
			case name == "A":
				return []string{"var A a0"}
			case err != nil:
				return nil
			case level == levels:
				return []string{"type " + name + " = " + last}
			default:
				return []string{fmt.Sprintf("type %s = map[a%d]a%d", name, level+1, level+1)}
			}
		})
	}
	if before, after := resolved("int"), resolved("string"); slices.Equal(before, after) {
		t.Errorf("another type at the end of %d names changes nothing", levels)
	}
	if asked > levels*forEach {
		t.Errorf("the texts of %d names were asked for %d times, want at most %d", levels, asked, levels*forEach)
	}
	if got := source.Resolved("a", "", func(string) []string { return []string{"type a = map[a]a"} }); len(got) != 1 {
		t.Errorf("a name that stands for itself resolves to %q", got)
	}
}

func TestTheNamesOfEachFileAreOfWhatThatFileImports(t *testing.T) {
	const own = "import t \"m/one\"\nfunc A(b, t.T) {}"
	resolved := func(other string) []string {
		texts := map[string][]string{}
		for _, declarations := range []string{own, other} {
			seen, inside, err := new(source.Exporter).Exports("package shop\n\n" + declarations + "\n")
			if err != nil {
				t.Fatal(err)
			}
			for _, declared := range []map[string]string{seen, inside} {
				for name, text := range declared {
					texts[name] = append(texts[name], text)
				}
			}
		}
		return source.Resolved("A", "m", func(name string) []string { return texts[name] })
	}
	want := []string{`func ( func ( "./two" . T ) , "./one" . T )`}
	if got := resolved("import t \"m/two\"\ntype b = func(t.T)"); !slices.Equal(got, want) {
		t.Errorf("it is %q, want %q", got, want)
	}
}
