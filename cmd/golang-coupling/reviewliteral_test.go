package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// reviewOfHub is the text of the review where the package hub was changed from one text to another, with one that uses it.
func reviewOfHub(t *testing.T, before, after, use string) string {
	t.Helper()
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n\ngo 1.27\n", "hub/hub.go": "package hub\n\n" + before + "\n",
		"use/use.go": "package use\n\nimport \"example.com/shop/hub\"\n\n" + use + "\n",
	})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a hub")
	write(t, filepath.Join(root, "hub", "hub.go"), "package hub\n\n"+after+"\n")
	return succeed(t, "--changed-since", "HEAD", root)
}

const (
	noneIsLeft    = "No use in the working tree was found to be left without it."
	dependsOnThem = "      A literal with no keys depends on the number, the order and the types of its fields, and one of these is not as it was.\n"
	isNotJudged   = "      A literal with no keys was found, and the type is no longer written as a struct with fields for it to give: " +
		"whether it still compiles, and still means the same, is not told.\n"
)

// toldForOthers has the entries under what other packages see, each a declaration with the lines about it.
func toldForOthers(printed string) string {
	_, after, _ := strings.Cut(printed, "\n  Changed in what other packages see:\n")
	entries, _, _ := strings.Cut(after, "\n  Packages that depend on it")
	entries, _, _ = strings.Cut(entries, "\n  Changed only inside:\n")
	return entries + "\n"
}

// Most of these literals do not compile after the change, and the others may give their values to something else.
func TestALiteralWithNoKeysIsToldWithItsStructWhateverChangedOfTheFields(t *testing.T) {
	const pair, literal = "type P struct { From string; To string }", `var V = hub.P{"x", "y"}`
	for name, test := range map[string]struct{ after, use, says, literalOf string }{
		"another field in the place":        {"type P struct { From string; N int }", literal, dependsOnThem, ", of P.N"},
		"another type":                      {"type P struct { From string; To int }", literal, dependsOnThem, ", of P.From"},
		"a hidden field in the place":       {"type P struct { From string; to string }", literal, dependsOnThem, ", of P.to"},
		"a function":                        {"type P func()", literal, isNotJudged, ""},
		"a function, in a list":             {"type P func()", `var V = []hub.P{{"x", "y"}}`, isNotJudged, ""},
		"a function, in a map of lists":     {"type P func()", `var V = map[string][]*hub.P{"a": {{"x", "y"}}}`, isNotJudged, ""},
		"a function, in what is pointed to": {"type P func()", `var V = []*[]hub.P{{{"x", "y"}}}`, isNotJudged, ""},
		"a number, as a key":                {"type P int", `var V = map[hub.P]int{{"x", "y"}: 1}`, isNotJudged, ""},
		"a list":                            {"type P []string", literal, isNotJudged, ""},
		"a type defined from another":       {"type P q\ntype q struct { From string; N int }", literal, isNotJudged, ""},
		"another name of another":           {"type P = q\ntype q struct { From string; N int }", literal, isNotJudged, ""},
		"a function, by a type of the use":  {"type P func()", "type Q hub.P\nvar V = Q{\"x\", \"y\"}", isNotJudged, ""},
		"no field, by a type of the use":    {"type P struct {}", "type Q hub.P\nvar V = Q{\"x\", \"y\"}", dependsOnThem, ""},
		"the order, by a type of the use":   {"type P struct { To, From string }", "type Q hub.P\nvar V = Q{\"x\", \"y\"}", dependsOnThem, ", of P.To"},
		"the order, by a type parameter":    {"type P struct { To, From string }", "func F[T hub.P]() T { return T{\"x\", \"y\"} }", dependsOnThem, ""},
	} {
		t.Run(name, func(t *testing.T) {
			printed := reviewOfHub(t, pair, test.after, test.use)

			told := toldForOthers(printed)
			_, of, _ := strings.Cut("\n"+told, "\n    - P (type) - hub/hub.go:3\n")
			if !strings.HasPrefix(of, test.says) || !strings.Contains(of, test.literalOf+", in a literal with no keys\n") {
				t.Errorf("the review is\n%s\nwant P for others with its literal%s and\n%s", printed, test.literalOf, test.says)
			}
			if strings.Contains(printed, noneIsLeft) || strings.Contains(printed, "None was found in what was read") {
				t.Errorf("the review is\n%s\nwant nothing that says that no literal is left or was found", printed)
			}
			for _, field := range []string{"P.From", "P.To"} {
				_, entry, isRemoved := strings.Cut(printed, "\n    - "+field+" (field) - hub/hub.go:3 at HEAD\n")
				entry, _, _ = strings.Cut(entry, "\n    - ")
				if isRemoved && !strings.Contains(entry, "The literals of P with no keys, which write none, are told under P.") {
					t.Errorf("of the removed field %s the review says\n%s\nwant where its literals are told", field, entry)
				}
			}
		})
	}
}

// Another package writes a literal of a struct whose name it cannot write by a name that leads to it.
func TestALiteralWithNoKeysIsToldForAStructThatAnotherNameLeadsTo(t *testing.T) {
	const pair, swapped = "type p struct { From, To string }\n", "type p struct { To, From string }\n"
	for name, test := range map[string]struct {
		others, use       string
		isFound, isListed bool
	}{
		"an alias":                       {"type A = p", `var V = hub.A{"x", "y"}`, true, false},
		"an alias of an alias":           {"type a = p\ntype A = a", `var V = hub.A{"x", "y"}`, true, false},
		"an alias, with keys":            {"type A = p", `var V = hub.A{From: "x"}`, false, true},
		"a type defined from it":         {"type A p", `var V = hub.A{"x", "y"}`, true, false},
		"a list":                         {"type A []p", `var V = hub.A{{"x", "y"}}`, true, false},
		"a list of lists of pointers":    {"type A [][2]*p", `var V = hub.A{{{"x", "y"}}}`, true, false},
		"the key of a map":               {"type A map[p]int", `var V = hub.A{{"x", "y"}: 1}`, true, false},
		"what a type is made for":        {"type A = list[p]\ntype list[T any] []T", `var V = hub.A{{"x", "y"}}`, true, false},
		"only a function that gives one": {"func F() p { return p{} }", "var V = hub.F()", false, false},
		"only a field":                   {"type O struct { P p }", "var V = hub.O{}.P", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			printed := reviewOfHub(t, pair+test.others, swapped+test.others, test.use)

			if isTold := strings.HasPrefix(toldForOthers(printed), "    - p (type) - hub/hub.go:3\n"+dependsOnThem+"      Used by 1 package, 2 times:\n"); isTold != test.isFound {
				t.Errorf("the review is\n%s\nwant p for others: %v", printed, test.isFound)
			}
			if isInside := strings.Contains(printed, "\n  Changed only inside:\n    - p (type)"); isInside == test.isFound {
				t.Errorf("the review is\n%s\nwant p as changed only inside: %v", printed, !test.isFound)
			}
			if isListed := slices.Contains(strings.Split(printed, "\n"), "    - p - ./hub"); isListed != test.isListed {
				t.Errorf("the review is\n%s\nwant p under what is not known: %v", printed, test.isListed)
			}
		})
	}
}

// The literal is of a name that stands for another type now, which has other fields.
func TestATypeThatIsGoneDoesNotSayThatNoLiteralWithNoKeysOfItIsLeft(t *testing.T) {
	for use, isLiteral := range map[string]bool{`var V = hub.A{"x", "y"}`: true, `var V = hub.A{From: "x"}`: false} {
		printed := reviewOfHub(t, "type P struct { From, To string }\ntype A = P", "type Q struct { From string; N int }\ntype A = Q", use)

		_, entry, _ := strings.Cut(printed, "\n    - P (type) - hub/hub.go:3 at HEAD\n")
		entry, _, _ = strings.Cut(entry, "\n  Changed in what other packages see:\n")
		says := "      No use that writes this name was found to be left in the working tree. A literal with no keys may be left that has another name for the type.\n"
		if strings.Contains(entry+"\n", says) != isLiteral || strings.Contains(entry, noneIsLeft) == isLiteral {
			t.Errorf("with %s the review says of the type that is gone\n%s\nwant that a literal may be left: %v", use, entry, isLiteral)
		}
	}
}

func TestATypeWithNoLiteralWithNoKeysIsToldByItsOwnChange(t *testing.T) {
	const pair = "type P struct { From string; To string }"
	for name, test := range map[string]struct {
		after, use string
		isNotKnown bool
	}{
		"another name in the place": {"type P struct { From string; N string }", `var V = hub.P{"x", "y"}`, false},
		"another type, with keys":   {"type P struct { From string; To int }", `var V = hub.P{From: "x"}`, true},
		"a function":                {"type P func()", "var V hub.P", false},
	} {
		printed := reviewOfHub(t, pair, test.after, test.use)

		if strings.Contains(printed, dependsOnThem) || strings.Contains(printed, isNotJudged) {
			t.Errorf("of %s the review is\n%s\nwant no literal in it", name, printed)
		}
		if isNamed := slices.Contains(strings.Split(printed, "\n"), "    - P - ./hub"); isNamed != test.isNotKnown {
			t.Errorf("of %s the review is\n%s\nwant P under what is not known: %v", name, printed, test.isNotKnown)
		}
	}
}
