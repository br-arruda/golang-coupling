package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// hubChange is what the package hub declares before and after a change, and what the package use has of it.
type hubChange struct{ before, after, use string }

// reviewsOfHubs is reviewsOf for a project of these two packages.
func reviewsOfHubs(t *testing.T, changes map[string]hubChange) map[string]string {
	t.Helper()
	all := map[string]changedFiles{}
	for name, each := range changes {
		all[name] = changedFiles{map[string]string{
			"go.mod": "module example.com/shop\n\ngo 1.27\n", "hub/hub.go": "package hub\n\n" + each.before + "\n",
			"use/use.go": "package use\n\nimport \"example.com/shop/hub\"\n\n" + each.use + "\n",
		}, map[string]string{"hub/hub.go": "package hub\n\n" + each.after + "\n"}}
	}
	return reviewsOf(t, all)
}

// changedFiles is a project, whose module has a path below example.com, and those of its files that are changed.
type changedFiles struct{ files, changed map[string]string }

// reviewsOf gives what a review with --all prints of each of these changes, by their names. They are in one repository, each in a
// directory of its own, so one review tells them all, and what is given of each is the text of a review of it alone.
func reviewsOf(t *testing.T, changes map[string]changedFiles) map[string]string {
	t.Helper()
	directories, files := map[string]string{}, map[string]string{}
	in := func(directory string, all map[string]string) map[string]string {
		moved := map[string]string{}
		for file, text := range all {
			moved[directory+"/"+file] = strings.ReplaceAll(text, "example.com/", "example.com/"+directory+"/")
		}
		return moved
	}
	for i, name := range slices.Sorted(maps.Keys(changes)) {
		directories[name] = fmt.Sprintf("case%02d", i+1)
		maps.Copy(files, in(directories[name], changes[name].files))
	}
	root := repositoryOf(t, files)
	for name, each := range changes {
		for file, text := range in(directories[name], each.changed) {
			write(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
	}
	printed := succeed(t, "--all", "--changed-since", "HEAD", root)

	reviews := map[string]string{}
	for name, directory := range directories {
		reviews[name] = reviewIn(printed, directory)
	}
	return reviews
}

// reviewIn has of a review of many projects what the review of the one in this directory has: the part of its package, and of each
// list the places in it. A list with none of them is not there, nor what is said before it.
func reviewIn(printed, directory string) string {
	var kept, list []string // list is what is said before places, until one of them is of this directory
	isElsewhere := false
	for line := range strings.Lines(printed) {
		of := caseIn.FindString(line)
		switch {
		case strings.HasPrefix(line, "./case"):
			isElsewhere = of != directory
		case line == "\n" && isElsewhere: // the end of the part of another package
			isElsewhere = false
			continue
		case line == "\n":
			list = nil
		}
		switch isPlace := strings.HasPrefix(line, "    - "); {
		case isElsewhere, isPlace && of != "" && of != directory:
		case !isPlace && strings.HasSuffix(line, ":\n") && strings.HasPrefix(line, "  "):
			list = append(list[:0], line)
		default:
			kept = append(append(kept, list...), line)
			list = nil
		}
	}
	return strings.ReplaceAll(strings.Join(kept, ""), directory+"/", "")
}

var caseIn = regexp.MustCompile(`case\d\d`)

// isWithNoLiteral says whether the review names a struct of hub among those of which no literal with no keys was found.
func isWithNoLiteral(printed, name string) bool {
	_, after, _ := strings.Cut(printed, "None was found in what was read, and whether there is one elsewhere is not known:\n")
	for line := range strings.Lines(after) {
		if !strings.HasPrefix(line, "    - ") {
			return false
		}
		if line == "    - "+name+" - ./hub\n" {
			return true
		}
	}
	return false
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
	t.Parallel()
	const pair, literal = "type P struct { From string; To string }", `var V = hub.P{"x", "y"}`
	tests := map[string]struct{ after, use, says, literalOf string }{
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
	}
	changes := map[string]hubChange{}
	for name, test := range tests {
		changes[name] = hubChange{pair, test.after, test.use}
	}
	reviews := reviewsOfHubs(t, changes)

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			printed := reviews[name]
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
	t.Parallel()
	const pair, swapped = "type p struct { From, To string }\n", "type p struct { To, From string }\n"
	tests := map[string]struct {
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
	}
	changes := map[string]hubChange{}
	for name, test := range tests {
		changes[name] = hubChange{pair + test.others, swapped + test.others, test.use}
	}
	reviews := reviewsOfHubs(t, changes)

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			printed := reviews[name]
			if isTold := strings.HasPrefix(toldForOthers(printed), "    - p (type) - hub/hub.go:3\n"+dependsOnThem+"      Used by 1 package, 2 times:\n"); isTold != test.isFound {
				t.Errorf("the review is\n%s\nwant p for others: %v", printed, test.isFound)
			}
			if isInside := strings.Contains(printed, "\n  Changed only inside:\n    - p (type)"); isInside == test.isFound {
				t.Errorf("the review is\n%s\nwant p as changed only inside: %v", printed, !test.isFound)
			}
			if isListed := isWithNoLiteral(printed, "p"); isListed != test.isListed {
				t.Errorf("the review is\n%s\nwant p under what is not known: %v", printed, test.isListed)
			}
		})
	}
}

// The literal is of a name that stands for another type now, which has other fields.
func TestATypeThatIsGoneDoesNotSayThatNoLiteralWithNoKeysOfItIsLeft(t *testing.T) {
	t.Parallel()
	uses := map[string]bool{`var V = hub.A{"x", "y"}`: true, `var V = hub.A{From: "x"}`: false}
	changes := map[string]hubChange{}
	for use := range uses {
		changes[use] = hubChange{"type P struct { From, To string }\ntype A = P", "type Q struct { From string; N int }\ntype A = Q", use}
	}
	reviews := reviewsOfHubs(t, changes)

	for use, isLiteral := range uses {
		printed := reviews[use]
		_, entry, _ := strings.Cut(printed, "\n    - P (type) - hub/hub.go:3 at HEAD\n")
		entry, _, _ = strings.Cut(entry, "\n  Changed in what other packages see:\n")
		says := "      No use that writes this name was found to be left in the working tree. A literal with no keys may be left that has another name for the type.\n"
		if strings.Contains(entry+"\n", says) != isLiteral || strings.Contains(entry, noneIsLeft) == isLiteral {
			t.Errorf("with %s the review says of the type that is gone\n%s\nwant that a literal may be left: %v", use, entry, isLiteral)
		}
	}
}

func TestATypeWithNoLiteralWithNoKeysIsToldByItsOwnChange(t *testing.T) {
	t.Parallel()
	const pair = "type P struct { From string; To string }"
	tests := map[string]struct {
		after, use string
		isNotKnown bool
	}{
		"another name in the place": {"type P struct { From string; N string }", `var V = hub.P{"x", "y"}`, false},
		"another type, with keys":   {"type P struct { From string; To int }", `var V = hub.P{From: "x"}`, true},
		"a function":                {"type P func()", "var V hub.P", false},
	}
	changes := map[string]hubChange{}
	for name, test := range tests {
		changes[name] = hubChange{pair, test.after, test.use}
	}
	reviews := reviewsOfHubs(t, changes)

	for name, test := range tests {
		printed := reviews[name]
		if strings.Contains(printed, dependsOnThem) || strings.Contains(printed, isNotJudged) {
			t.Errorf("of %s the review is\n%s\nwant no literal in it", name, printed)
		}
		if isNamed := isWithNoLiteral(printed, "P"); isNamed != test.isNotKnown {
			t.Errorf("of %s the review is\n%s\nwant P under what is not known: %v", name, printed, test.isNotKnown)
		}
	}
}

const (
	otherOrder = "\n  Structs with their fields in another order or with a field more. A struct with no name that another package writes out with " +
		"the fields as they were can no longer be assigned to them, and no use shows it:\n"
	otherTag = "\n  Fields with another tag. What reads the tags as the program runs, as encoding/json does, may read and write them under " +
		"another name or in another way, and a struct with no name that another package writes out without that tag can no longer be assigned to them. " +
		"No use shows it:\n"
	promoted = "\n  Types with a new field or method that another type embeds, or that embed one. Where a type gets the same name from two " +
		"places, a use of it may no longer compile or may mean another one, and no use shows it:\n"
)

// Each of these may break who uses the package, and the review has no use of it to show: it says so, and only then.
func TestAChangeThatNoUseShowsIsDeclaredOnlyWhenItIsOfThatKind(t *testing.T) {
	t.Parallel()
	const pair, none = "type P struct { From, To string }", "var V hub.P"
	tests := map[string]struct{ before, after, use, says string }{
		"another order":                   {pair, "type P struct { To, From string }", none, otherOrder + "    - P - ./hub\n"},
		"a field more":                    {pair, "type P struct { From, To, At string }", none, otherOrder + "    - P - ./hub\n"},
		"another order beside a hidden":   {"type P struct { From, To, at string }", "type P struct { To, From, at string }", none, ""},
		"another order, that none gets":   {"type P int\ntype p struct { From, To string }", "type P int\ntype p struct { To, From string }", none, ""},
		"a field less":                    {pair, "type P struct { From string }", none, ""},
		"another tag":                     {"type P struct { A int `json:\"a\"` }", "type P struct { A int `json:\"b\"` }", none, otherTag + "    - P.A - ./hub\n"},
		"a tag that is new":               {"type P struct { A int }", "type P struct { A int `json:\"b\"` }", none, otherTag + "    - P.A - ./hub\n"},
		"the tag of a hidden type":        {"type P int\ntype p struct { A int `json:\"a\"` }", "type P int\ntype p struct { A int }", none, otherTag + "    - p.A - ./hub\n"},
		"the tag of an inner field":       {"type P struct { In []struct { A int `json:\"a\"` } }", "type P struct { In []struct { A int } }", none, otherTag + "    - P.In.A - ./hub\n"},
		"the tag of a variable":           {"type P int\nvar v struct { A int `json:\"a\"` }", "type P int\nvar v struct { A int }", none, otherTag + "    - v.A - ./hub\n"},
		"a field less, with its tag":      {"type P struct { a int; B int `json:\"b\"` }", "type P struct { a int }", none, ""},
		"a field with a tag":              {"type P struct { a int }", "type P struct { a int; B int `json:\"b\"` }", none, ""},
		"a field that a user embeds":      {"type P struct { a int }", "type P struct { a, B int }", "type Q struct { *hub.P }", promoted + "    - P.B - ./hub\n"},
		"a method that a user embeds":     {"type P int", "type P int\nfunc (P) F() {}", "type Q struct { hub.P }", promoted + "    - P.F - ./hub\n"},
		"one embedded by an alias":        {"type P int\ntype A = P", "type P int\ntype A = P\nfunc (P) F() {}", "type Q struct { hub.A }", promoted + "    - P.F - ./hub\n"},
		"a method of an interface":        {"type P interface { F() }", "type P interface { F(); G() }", "type Q struct { hub.P }", promoted + "    - P.G - ./hub\n"},
		"a field embedded in the package": {"type P struct { b }\ntype b struct { a int }", "type P struct { b }\ntype b struct { a, B int }", none, promoted + "    - b.B - ./hub\n"},
		"a field over what is embedded":   {"type P struct { b }\ntype b struct { B int }", "type P struct { b; B int }\ntype b struct { B int }", none, promoted + "    - P.B - ./hub\n"},
		"the first that is embedded":      {"type P struct { a int }", "type P struct { a int; B }\ntype B struct { C int }", none, ""},
		"a method that none embeds":       {"type P int", "type P int\nfunc (P) F() {}", none, ""},
		"a new type with a method":        {"type P struct { a int }", "type P struct { a int; B }\ntype B int\nfunc (B) F() {}", none, ""},
		"a body":                          {"type P int\nfunc (P) F() {}", "type P int\nfunc (P) F() { println() }", "type Q struct { hub.P }", ""},
	}
	changes := map[string]hubChange{}
	for name, test := range tests {
		changes[name] = hubChange{test.before, test.after, test.use}
	}
	reviews := reviewsOfHubs(t, changes)

	for name, test := range tests {
		printed := reviews[name]
		for _, each := range []string{otherOrder, otherTag, promoted} {
			if isSaid := strings.HasPrefix(test.says, each); isSaid != strings.Contains(printed, each) {
				t.Errorf("of %s the review is\n%s\nwant in it, %v:%s", name, printed, isSaid, each)
			}
		}
		if !strings.Contains(printed, test.says) {
			t.Errorf("of %s the review is\n%s\nwant in it%s", name, printed, test.says)
		}
	}
}
