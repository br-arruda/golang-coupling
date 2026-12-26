package source_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// namesIn are those that the first of these files of a package declares, with the others around it. The ones that another
// package may see come first.
func namesIn(t *testing.T, file string, others ...string) (visible, hidden []string) {
	t.Helper()
	texts := []string{"package shop\n" + file + "\n"}
	for _, each := range others {
		texts = append(texts, "package shop\n"+each+"\n")
	}
	all, err := source.AroundOf(texts, nil).DeclaredIn(texts[0])
	if err != nil {
		t.Fatalf("%v, in\n%s", err, texts[0])
	}
	for _, each := range all {
		if each.Visible {
			visible = append(visible, each.Name)
		} else {
			hidden = append(hidden, each.Name)
		}
	}
	return visible, hidden
}

func TestAMethodIsNamedByTheTypeThatTheAliasOfItsReceiverStandsFor(t *testing.T) {
	const method = "func (a Alias) M() {}"
	for others, want := range map[string]string{
		"type Alias = T\ntype T int":                       "T.M",
		"type Alias = *T\ntype T int":                      "T.M",
		"type Alias = (T)\ntype T int":                     "T.M",
		"type Alias = Other\ntype Other = T\ntype T int":   "T.M",
		"type Alias int":                                   "Alias.M",
		"type Alias = Other\ntype Other = Alias":           "Alias.M",
		"type Alias = io.Reader":                           "Alias.M",
		"func f() { type Alias = T }\ntype Alias struct{}": "Alias.M",
		"": "Alias.M",
	} {
		if visible, _ := namesIn(t, method, strings.Split(others, "\n")...); !slices.Equal(visible, []string{want}) {
			t.Errorf("beside %q the method is %q, want %s", others, visible, want)
		}
	}
	if visible, _ := namesIn(t, "func (a *Alias[T]) M() {}", "type Alias[P any] = List[P]", "type List[P any] []P"); !slices.Equal(visible, []string{"List.M"}) {
		t.Errorf("the method of a generic alias is %q, want List.M", visible)
	}
}

func TestAnAliasInAFileThatIsNotReadNamesAReceiverOnlyWhenNoOtherDoes(t *testing.T) {
	const method, other = "package shop\nfunc (a Alias) M() {}\n", "package shop\ntype Alias = Windows\n"
	for _, test := range []struct {
		read, unread []string
		want         string
	}{
		{[]string{method}, []string{other}, "Windows.M"},
		{[]string{method, "package shop\ntype Alias = Linux\n"}, []string{other}, "Linux.M"},
		{[]string{method}, []string{"package main\ntype Alias = Windows\n"}, "Alias.M"},
	} {
		all, err := source.AroundOf(test.read, test.unread).DeclaredIn(method)

		if err != nil || len(all) != 1 || all[0].Name != test.want {
			t.Errorf("beside %q and, not read, %q it declares %+v (error %v), want %s", test.read, test.unread, all, err, test.want)
		}
	}
}

// The type hidden has the field F and the method M. A case says whether another package reaches them, beside these
// declarations of another file.
func TestTheMembersOfATypeThatIsNotExportedAreVisibleWhenAnotherPackageGetsAValueOfIt(t *testing.T) {
	const hidden = "type hidden struct { F, f int }\nfunc (hidden) M() {}\nfunc (*hidden) m() {}"
	for reached, cases := range map[bool]map[string]string{
		true: {
			"a function gives it":                         "func New() (*hidden, error) { return nil, nil }",
			"a function takes it":                         "func Use(func(hidden)) {}",
			"many of them":                                "func All() map[string][]hidden { return nil }",
			"a channel of them":                           "func All() <-chan hidden { return nil }",
			"a method of a type that is exported":         "type T int\nfunc (T) Get() hidden { return hidden{} }",
			"by an alias of that type":                    "type T int\ntype A = T\nfunc (*A) Get() hidden { return hidden{} }",
			"a method of an interface":                    "type I interface{ Get() hidden }",
			"an interface in an interface":                "type I interface{ in }\ntype in interface{ Get() hidden }",
			"a field":                                     "type T struct{ H hidden }",
			"a field of a struct with no name":            "type T struct{ A []struct{ H hidden } }",
			"an embedded type":                            "type T struct{ hidden }",
			"an embedded pointer":                         "type T struct{ *hidden }",
			"one embedded in what is embedded":            "type T struct{ in }\ntype in struct{ hidden }",
			"the type that another is":                    "type T hidden",
			"an alias":                                    "type T = hidden",
			"through an alias that is not exported":       "type h = hidden\nfunc New() h { return h{} }",
			"through a method of another":                 "func New() other { return 0 }\ntype other int\nfunc (other) Get() hidden { return hidden{} }",
			"through a function that is a type":           "type option func(*hidden)\nfunc With() option { return nil }",
			"a type parameter":                            "func F[T hidden]() {}",
			"the type parameter of a type":                "type T[P interface{ *hidden }] struct{}",
			"a type for which another is made":            "func F() List[hidden] { return nil }\ntype List[T any] []T",
			"one of another package":                      "func F() (a atomic.Pointer[hidden]) { return }",
			"a variable with a type":                      "var V hidden",
			"a constant with a type":                      "type kind int\nconst A kind = 1\nfunc (kind) Get() (h hidden) { return }",
			"a constant with the type of the one before":  "type kind int\nconst (\n\ta kind = iota\n\tB\n)\nfunc (kind) Get() (h hidden) { return }",
			"a variable with a value":                     "var V = hidden{F: 1}",
			"a pointer to a value":                        "var V = &hidden{}",
			"a list of values":                            "var V = []*hidden{{F: 1}}",
			"what a function gives":                       "var V = make1()\nfunc make1() *hidden { return nil }",
			"one of the two that a function gives":        "var V, _ = make1()\nfunc make1() (int, *hidden) { return 0, nil }",
			"what new makes":                              "var V = new(hidden)",
			"what make makes":                             "var V = make([]hidden, 1)",
			"a conversion":                                "var V = (*hidden)(nil)",
			"another variable":                            "var V = v\nvar v = w\nvar w hidden",
			"a function as a value":                       "var V = get\nfunc get() hidden { return hidden{} }",
			"a function that is written there":            "var V = func() hidden { return hidden{} }",
			"what it gives":                               "var V = func() hidden { return hidden{} }()",
			"a method of a variable":                      "var V = v.get()\nvar v other\ntype other int\nfunc (other) get() hidden { return hidden{} }",
			"a field of a variable":                       "var V = v.h\nvar v other\ntype other struct{ h hidden }",
			"what a list has":                             "var V = v[0]\nvar v []hidden",
			"a field of a type for which another is made": "var V = v.h\nvar v other[hidden]\ntype other[T any] struct{ h T }",
			"by an alias that is not exported":            "type other int\ntype o = other\nfunc New() other { return 0 }\nfunc (o) Get() (h hidden) { return }",
			"a type of which only a method was read":      "func (elsewhere) M() {}\nfunc New() (e elsewhere) { return }",
			"what a pointer is to":                        "var V = *v\nvar v *hidden",
			"what is asserted":                            "var V = v.(hidden)\nvar v any",
			"what another package makes of it":            "var V = sync.OnceValue(get)\nfunc get() hidden { return hidden{} }",
			"what a function makes for any type":          "var V = id(hidden{})\nfunc id[T any](t T) T { return t }",
			"what it makes for a type that is given":      "var V = zero[hidden]()\nfunc zero[T any]() (t T) { return }",
			"a function that no file that is read has":    "var V = elsewhere()",
			"one that a package gives without its name":   "import . \"fmt\"\nvar V = Append(nil, hidden{})",
			"a type that no file that is read has":        "func Get() elsewhere { panic(0) }",
			"a variable of a type that no file read has":  "var V elsewhere",
			"what a function that is generated gives":     "// Code generated by a tool. DO NOT EDIT.\nfunc New() hidden { return hidden{} }",
			"a file that does not parse":                  "func New( {}",
			"a file that could not be opened":             "\x00",
			"a type whose name a parameter has elsewhere": "func F[hidden any]() {}\nfunc New() hidden { return hidden{} }",
		},
		false: {
			"nothing":                                "",
			"a function that is not exported":        "func get() hidden { return hidden{} }",
			"a method of a type that is not reached": "type other int\nfunc (other) Get() hidden { return hidden{} }",
			"a method that is not exported":          "type T int\nfunc (T) get() hidden { return hidden{} }",
			"a field that is not exported":           "type T struct{ h hidden; a, b *hidden }",
			"one of a struct with no name":           "type T struct{ A struct{ h hidden } }",
			"a method of an interface that is not":   "type I interface{ get() hidden }",
			"the body of a function":                 "func F() int { return hidden{}.F }",
			"a value as an interface":                "func New() any { return hidden{} }",
			"an interface of the package":            "type I interface{ M() }\nvar V I = hidden{}",
			"a variable that is not exported":        "var v = hidden{}",
			"the function of a value":                "var V = func() int { return hidden{}.F }",
			"what a call gets":                       "var V = count(hidden{})\nfunc count(hidden) int { return 0 }",
			"what a list of another type has":        "var V = []any{hidden{}}",
			"types of others and of the language":    "func F(a int, b io.Reader, c [size]byte) (error, any) { return nil, nil }\nconst size = 1",
			"values of others and of the language":   "var V, W, X, Y = 1, errors.New(\"a\"), nil == nil, len(os.Args)",
			"a type parameter":                       "func F[T any](T) (t T) { return }\ntype L[P any] struct{ A P }\nfunc (l L[Q]) Get() (q Q) { return }",
			"what is asserted of it":                 "var V = any(hidden{}).(int)",
			"a conversion to a type that hides it":   "var V = []struct{ h hidden }(nil)",
			"two values that hold each other":        "var V = v\nvar v = w\nvar w = v",
		},
	} {
		for name, others := range cases {
			visible, not := namesIn(t, hidden, others)

			want, rest := []string{"hidden", "hidden.F", "hidden.M"}, []string{"hidden.m"}
			if !reached {
				want, rest = nil, []string{"hidden", "hidden.M", "hidden.m"}
			}
			if !slices.Equal(visible, want) || !slices.Equal(not, rest) {
				t.Errorf("with %s, visible are %q and the others %q, want %q and %q\n%s", name, visible, not, want, rest, others)
			}
		}
	}
}

func TestATypeOfAFileThatIsNotReadIsReachedAsOneOfTheOthers(t *testing.T) {
	const text = "package shop\ntype hidden int\n"
	for _, test := range []struct {
		unread string
		want   bool
	}{
		{"package shop\nfunc New() hidden { return 0 }\n", true},
		{"package shop\nfunc new() hidden { return 0 }\n", false},
		{"package main\nfunc New() hidden { return 0 }\n", false},
		{"package shop\nfunc New( {}\n", true},
	} {
		all, err := source.AroundOf([]string{text}, []string{test.unread}).DeclaredIn(text)

		if err != nil || len(all) != 1 || all[0].Visible != test.want {
			t.Errorf("beside %q, not read, it declares %+v (error %v), want it visible: %t", test.unread, all, err, test.want)
		}
	}
}

func TestATypeThatWasReachedOnOneSideOfAChangeIsReachedOnBoth(t *testing.T) {
	const text = "package shop\ntype hidden struct{ F int }\n"
	alone, given := source.AroundOf([]string{text}, nil), source.AroundOf([]string{text, "package shop\nvar V hidden\n"}, nil)
	broken := source.AroundOf([]string{text, "package shop\nvar ("}, nil)
	for name, around := range map[string]source.Around{"before": alone.With(given), "after": given.With(alone), "broken": alone.With(broken), "it is": broken.With(alone),
		"before the others": source.AroundOf([]string{"package shop\nvar (", text}, nil)} {
		if all, err := around.DeclaredIn(text); err != nil || len(all) != 2 || !all[0].Visible || !all[1].Visible {
			t.Errorf("reached %s, it declares %+v (error %v), want the type and its field visible", name, all, err)
		}
	}
	if all, _ := alone.With(alone).DeclaredIn(text); len(all) != 1 || all[0].Visible {
		t.Errorf("never reached, it declares %+v, want only the type, which no other sees", all)
	}
}
