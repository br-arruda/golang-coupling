package source_test

import (
	"fmt"
	"go/constant"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// failing is a type on which the checker of Go panics, wherever it is written: see TestAPackageOnWhichTheCheckerOfGoPanicsIsToldAndTheOthersAreAnalyzed.
const failing = "[len([]T0{{}})]int"

// shortenedShop has a package on which others lean by all the kinds of a use, with LINE in each place where a test writes something.
var shortenedShop = map[string]string{
	"go.mod":         "module example.com/a\n",
	"store/store.go": "package store\n\ntype Item struct{ ID int }\n\nvar Total int\n\nfunc New() Item { return Item{} }\n",
	"kit/kit.go": `package kit

import "example.com/a/store"

type Box struct {
	In store.Item
	N  int //FIELD
}

type Closer interface {
	Close(store.Item) error
	//METHOD
}

type List[T any] struct{ Of []T }

//TYPE

var State = store.New() //VALUE

const Limit, Other = 3, 4

func (Box) Do(store.Item) {}

func Run(b Box) int {
	store.Total = b.In.ID
	//BODY
	return b.N
}

func Sum(b Box) int { return b.N + b.In.ID + store.New().ID }
`,
	"use/use.go": `package use

import "example.com/a/kit"

type Own struct{ kit.Closer }

func Use(b kit.Box, c kit.Closer, l kit.List[int]) int {
	kit.State.ID = kit.Limit
	b.N = kit.Run(b)
	b.Do(b.In)
	_ = c.Close(b.In)
	_ = kit.Box{N: 1}
	return kit.Sum(b) + len(l.Of)
}
`,
}

func shopWith(t *testing.T, place, code string) *source.Reading {
	t.Helper()
	files := map[string]string{}
	for file, text := range shortenedShop {
		files[file] = strings.Replace(text, place, code, 1)
	}
	return source.Read(find(t, write(t, files)))
}

// Only the declaration on which the check fails is not read whole, and of a function only the types that it declares: what others use, and
// what its other values use, is told as in the sound code.
func TestWhereTheCheckerOfGoFailsEveryOtherReferenceIsRead(t *testing.T) {
	sound := usedIn(t, shopWith(t, "//none", "").Project)
	for name, test := range map[string]struct {
		place, code string
	}{
		"a type":                        {"//TYPE", "type T0 " + failing},
		"a type in a group":             {"//TYPE", "type (\n\tU struct{ V int }\n\tT0 " + failing + "\n)"},
		"many of them":                  {"//TYPE", strings.Repeat("type T0 "+failing+"\n\n", 40)},
		"a type in a function":          {"//BODY", "type T0 " + failing},
		"a function in the group":       {"//TYPE", "func f() { type T0 " + failing + " }"},
		"a type parameter of a method":  {"//TYPE", "func (b Box) f() { type T0 " + failing + "; _ = b.N }"},
		"a field with a function in it": {"//FIELD", "\n\tF [func() int { type T0 " + failing + "; return 1 }()]int"},
		"a field":                       {"//FIELD", "\n\tF [len([]Box{{}})]int"},
		"a method of an interface":      {"//METHOD", "F([len([]Closer{nil})]int)"},
		"a value with a function in it": {" //VALUE", "; var V = func() int { type T0 " + failing + "; return 1 }()"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := shopWith(t, test.place, test.code)
			used := usedIn(t, got.Project)
			if !slices.Equal(used, sound) {
				t.Errorf("the references are\n%s\nwant those of the sound code\n%s", strings.Join(used, "\n"), strings.Join(sound, "\n"))
			}
			if !slices.Equal(got.Unchecked, []string{"example.com/a/kit"}) || got.TypeErrors != nil {
				t.Errorf("the packages that were not checked are %q, and those with errors of types %+v, want only kit in the first", got.Unchecked, got.TypeErrors)
			}
		})
	}
}

// What the body of a function uses is told also when it is by its signature that the check fails, whatever the names in the body, and
// after any number of types on which it fails.
func TestWhereTheCheckerOfGoFailsWhatTheBodyOfAFunctionUsesIsRead(t *testing.T) {
	const body = " {\n\tstore.Total = 1\n\tif x != nil {\n\t\tstore := store.New()\n\t\tstore.ID = 1\n\t}\n\t_ = (*store.Item)(unsafe.Pointer(new(int)))\n\treturn nil\n}\n"
	read := func(types, function string) *source.Reading {
		return source.Read(find(t, write(t, map[string]string{
			"go.mod":         "module example.com/a\n",
			"store/store.go": shortenedShop["store/store.go"],
			"kit/kit.go":     "package kit\n\nimport (\n\t\"unsafe\"\n\n\t\"example.com/a/store\"\n)\n\ntype R struct{}\n\n" + types + "\n\n" + function + body,
		})))
	}
	type failing struct{ types, function string }
	all := []failing{
		{"type T [len(F(nil))]int", "func F(x *int) *T"},
		{"type T [len(F(&[1]int{}))]int", "func F(x *T) *[1]store.Item"},
		{"type T [len(F(&[1]int{}))]int", "func F(x *T) *T"},
		{"type T [len(R{}.F(nil))]int", "func (R) F(x *int) (n *T)"},
	}
	types := "type T int"
	for each := range 8 {
		types += fmt.Sprintf("\n\ntype T%d [len([]T%[1]d{{}})]int", each)
		all = append(all, failing{types, "func F(x *int) *T"})
	}
	for _, each := range all {
		got := read(each.types, each.function)

		used, sound := usedIn(t, got.Project), usedIn(t, read("type T int", each.function).Project)
		if !slices.Equal(used, sound) || len(got.Unchecked) != 1 {
			t.Errorf("with\n%s\n%s\nthe references are\n%s\nwant those of the sound code\n%s\nand one package that was not checked, not %q",
				each.types, each.function, strings.Join(used, "\n"), strings.Join(sound, "\n"), got.Unchecked)
		}
	}
}

// With two modules of one path a package is read with each. It is told also when only one of them makes the check fail.
func TestAPackageIsToldThatTheCheckerOfGoFailsOnWithOneOfTwoModulesOfAPath(t *testing.T) {
	const sound, bad = "package x\n\ntype L[E any] []int\n", "package x\n\ntype L[E any] []E\n"
	for name, modules := range map[string][2]string{"with the first": {bad, sound}, "with the second": {sound, bad}, "with both": {bad, bad}, "with none": {sound, sound}} {
		t.Run(name, func(t *testing.T) {
			got := source.Read(find(t, write(t, map[string]string{
				"go.mod":     "module example.com/a\n\nrequire example.com/x v1.0.0\n",
				"use/use.go": "package use\n\nimport \"example.com/x\"\n\ntype T [len(x.L[T]{{}})]int\n",
				"one/go.mod": "module example.com/x\n", "one/x.go": modules[0],
				"two/go.mod": "module example.com/x\n", "two/x.go": modules[1],
			})))

			var want []string
			if modules != [2]string{sound, sound} {
				want = []string{"example.com/a/use"}
			}
			if !slices.Equal(got.Unchecked, want) || len(got.Undecided) == 0 {
				t.Errorf("the packages that were not checked are %q, want %q, and the modules that share the path are %q", got.Unchecked, want, got.Undecided)
			}
		})
	}
}

// What another package uses of a declaration that was not checked whole, and that is not found, is no error of that package.
func TestWhatIsNotFoundWhereTheCheckerOfGoFailsIsNoMistakeOfWhoUsesIt(t *testing.T) {
	got := shopOf(t, "type B struct{ List[[len([]B{{}})]int] }", "func Use(b kit.B) any { return b.Of }")

	if got.TypeErrors != nil || !slices.Equal(got.Missing, []source.Untied{{File: "use/use.go", Names: 1}}) {
		t.Errorf("the errors of types are %+v and the names that were not found %+v, want no error and one name in use.go", got.TypeErrors, got.Missing)
	}
}

// What is written through something whose type was not checked may be of any package, and is told so.
func TestAWriteThroughWhatTheCheckerOfGoFailsOnIsToldAsNotKnown(t *testing.T) {
	for kit, use := range map[string]string{
		"type B struct{ N [len([]B{{}})]int }\n\nvar Last = B{}.N":    "kit.Last[0] = 5",
		"type B struct{ N [len([]B{{}})]int }\n\nvar Last B":          "kit.Last.N[0] = 5",
		"type B struct{ N [len([]B{{}})]int }\n\nvar Last = B{}.Gone": "kit.Last.ID = 5",
	} {
		got := shopOf(t, kit, "func Use() { "+use+" }")

		at := slices.IndexFunc(got.Project.Couplings(), func(each coupling.Coupling) bool {
			return each.Source.ImportPath == "example.com/a/use" && each.Target.ImportPath == "example.com/a/kit"
		})
		if at < 0 || !got.Project.Evidence(got.Project.Couplings()[at]).Untold {
			t.Errorf("with\n%s\nwritten as %s the coupling of use to kit has all its types known, want that one is not", kit, use)
		}
	}
}

// shopOf has this code in the package kit, and that one in a package that uses it.
func shopOf(t *testing.T, kit, use string) *source.Reading {
	t.Helper()
	got := source.Read(find(t, write(t, map[string]string{
		"go.mod":         "module example.com/a\n",
		"store/store.go": shortenedShop["store/store.go"],
		"kit/kit.go":     "package kit\n\nimport \"example.com/a/store\"\n\ntype List[T any] struct{ Of store.Item }\n\n" + kit + "\n",
		"use/use.go":     "package use\n\nimport \"example.com/a/kit\"\n\n" + use + "\n",
	})))
	if !slices.Equal(got.Unchecked, []string{"example.com/a/kit"}) {
		t.Fatalf("the packages that were not checked are %q, want kit", got.Unchecked)
	}
	return got
}

// What another package sees of a declaration has the same names and lengths beside a type on which the check fails as without it.
func TestTheTextOfADeclarationIsTheSameBesideWhatTheCheckerOfGoFailsOn(t *testing.T) {
	const beside = "package shop\n\nconst three = 3\n\ntype error struct{}\n"
	known := source.Known{Own: "m/shop", Packages: map[string]source.KnownPackage{
		"m/shop": {Name: "shop", As: "m/shop", Constants: map[string]constant.Value{"three": constant.MakeInt64(3)}},
	}}
	for _, declaration := range []string{"func F([three / 2]int, [own]int)", "func F(k.T, error, string)", "func F(func([len([3]k.T{})]error))", "var V struct{ T }"} {
		seen := func(before string) string {
			text := "package shop\n\nimport k \"example.org/kit\"\n\n" + before + "const own = 4\n\n" + declaration + "\n"
			all, err := source.AroundOf([]string{text, beside}, nil).Knowing(known).DeclaredIn(text)
			if err != nil {
				t.Fatal(err)
			}
			return all[len(all)-1].Seen
		}

		if got, want := seen("type T0 "+failing+"\n\n"), seen(""); got != want || want == "" {
			t.Errorf("of %s others see\n%s\nwant\n%s", declaration, got, want)
		}
	}
}
