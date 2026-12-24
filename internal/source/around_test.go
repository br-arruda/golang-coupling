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
