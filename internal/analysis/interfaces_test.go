package analysis_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// interfaceChanges are what can change of an interface T: what it has before and after. The method M is there on both sides, and what its
// callers get is told as any other change, whichever part of it is not as it was.
var interfaceChanges = map[string]struct {
	was, is                string
	isOtherSet, isOtherOfM bool
}{
	"a method that is added":                {"M(a int) int", "M(a int) int; N()", true, false},
	"a method that is taken away":           {"M(a int) int; N()", "M(a int) int", true, false},
	"a hidden method that is added":         {"M(a int) int", "M(a int) int; n()", true, false},
	"a hidden method with another type":     {"M(a int) int; n()", "M(a int) int; n() int", true, false},
	"a method with another type":            {"M(a int) int", "M(a int) uint8", true, true},
	"a parameter with another name":         {"M(a int) int", "M(b int) int", false, true},
	"a hidden one with another name":        {"M(a int) int; n(a int)", "M(a int) int; n(b int)", false, false},
	"the methods in another order":          {"M(a int) int; n(); o()", "M(a int) int; o(); n()", false, false},
	"an embedded one that is added":         {"M(a int) int", "M(a int) int; more", true, false},
	"an embedded one from outside":          {"M(a int) int", "M(a int) int; io.Closer", true, false},
	"an embedded one with one from outside": {"M(a int) int", "M(a int) int; deep", true, false},
	"the embedded in another order":         {"M(a int) int; more; io.Closer", "M(a int) int; io.Closer; more", false, false},
}

// interfaceUsers are the ways in which Get has to do with an interface T, by what it rests on.
var interfaceUsers = map[string]struct {
	text                   string
	restsOnSet, restsOnOfM bool
}{
	"calls a method":                            {"func Get(x T) any { return x.M(1) }", false, true},
	"calls it by a field":                       {"type user struct{ in T }\n\nfunc Get() any { return user{}.in.M(1) }", false, true},
	"names it in a field":                       {"type user struct{ in T }\n\nfunc Get() bool { return user{}.in != nil }", false, false},
	"names it in a parameter":                   {"func Get(x T) bool { return x != nil }", false, false},
	"names it in a result":                      {"func Get() (x T) { return }", false, false},
	"gives a value of its own type":             {"type own struct{}\n\nfunc (own) M(int) int { return 1 }\n\nfunc (own) N() {}\n\nfunc Get() T { return own{} }", false, false},
	"constrains a type by it":                   {"func Get[P T](x P) {}", false, false},
	"constrains one by what embeds it":          {"type user interface{ T; Close() }\n\nfunc Get[P user](x P) {}", false, false},
	"asserts it":                                {"func Get(x any) bool { _, ok := x.(T); return ok }", true, false},
	"asserts it for two variables":              {"var from any\n\nvar Get, other = from.(T)", true, false},
	"asserts it in brackets":                    {"func Get(x any) bool { _, ok := x.((T)); return ok }", true, false},
	"switches on it":                            {"func Get(x any) bool {\n\tswitch x.(type) {\n\tcase error, T:\n\t\treturn true\n\t}\n\treturn false\n}", true, false},
	"asserts one that embeds it":                {"type user interface{ T; Close() }\n\nfunc Get(x any) bool { _, ok := x.(user); return ok }", true, false},
	"asserts one that embeds one":               {"type user interface{ in }\n\ntype in interface{ T }\n\nfunc Get(x any) bool { _, ok := x.(user); return ok }", true, false},
	"asserts an alias of it":                    {"type user = T\n\nfunc Get(x any) bool { _, ok := x.(user); return ok }", true, false},
	"asserts a type of it":                      {"type user T\n\nfunc Get(x any) bool { _, ok := x.(user); return ok }", true, false},
	"asserts one with no name":                  {"func Get(x any) bool { _, ok := x.(interface{ T; Close() }); return ok }", true, false},
	"asserts one of its own":                    {"func Get(x any) bool { type in interface{ T }; _, ok := x.(in); return ok }", true, false},
	"asserts it of a value from outside":        {"func Get() bool { _, ok := list.New().Front().Value.(T); return ok }", true, false},
	"asserts one with it of a value from there": {"func Get() bool { _, ok := list.New().Front().Value.(interface{ T; Close() }); return ok }", true, false},
	"switches on a value from outside":          {"func Get() bool {\n\tswitch list.New().Front().Value.(type) {\n\tcase error, T:\n\t\treturn true\n\t}\n\treturn false\n}", true, false},
	"names it in an argument of one from there": {"func Get(x T) { list.New().PushBack(x).Next() }", false, false},
	"asserts an alias of its own":               {"func Get(x any) bool { type in = T; _, ok := x.(in); return ok }", true, false},
	"asserts one with the name of another":      {"type near interface{ Close() }\n\nfunc other() { type near interface{ T }; var _ near }\n\nfunc Get(x any) bool { _, ok := x.(near); return ok }", false, false},
	"names one that embeds it":                  {"type user interface{ T; Close() }\n\nfunc Get(x user) bool { return x != nil }", false, false},
	"switches on the value of it":               {"func Get(x, y T) bool {\n\tswitch x {\n\tcase y:\n\t\treturn true\n\t}\n\treturn false\n}", false, false},
	"asserts a type that is in it":              {"type user struct{ in T }\n\nfunc Get(x any) bool { _, ok := x.(user); return ok }", false, false},
	"calls a method of one that embeds":         {"type user interface{ T; Close() }\n\nfunc Get(x user) any { return x.M(1) }", false, true},
	"calls a method that a struct takes":        {"type user struct{ T }\n\nfunc Get(x user) any { return x.M(1) }", false, true},
}

const besidesInterface = "type more interface{ More() }\n\ntype deep interface{ io.Closer }"

// An interface is no reason by its name: who calls a method rests on that method, who asserts it or switches on it on the set of its methods,
// and who does neither on nothing of it. It is so for one that others see and for one that they do not.
func TestAnInterfaceIsFollowedToWhoRestsOnItsMethods(t *testing.T) {
	t.Parallel()
	before, after, want := map[string]string{"go.mod": goModOfShop}, map[string]string{}, map[string]string{}
	at := 0
	for _, name := range []string{"T", "hidden"} {
		for _, change := range slices.Sorted(maps.Keys(interfaceChanges)) {
			for _, user := range slices.Sorted(maps.Keys(interfaceUsers)) {
				of, by := interfaceChanges[change], interfaceUsers[user]
				// What was not read may be what a type has to be, as cmp.Ordered is, and then who is constrained by it takes other types.
				mayTakeOthers := strings.HasSuffix(change, "one from outside") && strings.HasPrefix(user, "constrains")
				directory := fmt.Sprintf("p%d", at)
				at++
				text := "package " + directory + "\n\nimport (\n\t\"container/list\"\n\t\"io\"\n)\n\nvar _ io.Reader\n\nvar _ list.List\n\n" + besidesInterface + "\n\ntype T interface{ %s }\n\n" + by.text + "\n"
				if name != "T" {
					text = renamedT.Replace(text)
				}
				before[directory+"/a.go"], after[directory+"/a.go"] = fmt.Sprintf(text, of.was), fmt.Sprintf(text, of.is)
				want[directory] = fmt.Sprintf("%t: %s, by a function that %s, for the interface %s", by.restsOnSet && of.isOtherSet || by.restsOnOfM && of.isOtherOfM || mayTakeOthers, change, user, name)
			}
		}
	}

	got, _ := usesAfter(t, before, after)

	isReached := map[string]bool{}
	for _, pkg := range got.Packages {
		for _, each := range pkg.Declarations {
			isReached[pkg.Directory] = isReached[pkg.Directory] || slices.Contains(each.ReachedBy, "Get")
		}
	}
	for directory, each := range want {
		if says, _, _ := strings.Cut(each, ": "); says != fmt.Sprint(isReached[directory]) {
			t.Errorf("that Get is reached is %t, want %s", isReached[directory], each)
		}
	}
}

var renamedT = strings.NewReplacer("T interface", "hidden interface", "T;", "hidden;", "(T)", "(hidden)", "x T)", "x hidden)", "in T ", "in hidden ", " T {", " hidden {", "P T]", "P hidden]", ", T:", ", hidden:",
	"interface{ T }", "interface{ hidden }", "= T\n", "= hidden\n", "user T\n", "user hidden\n", "y T)", "y hidden)", "struct{ T }", "struct{ hidden }")

// The check of Go leaves the type of an assertion as soon as it does not know the value, so its names are found by their places.
func TestTheTypeInAnAssertionOfAValueFromOutsideIsReadByItsNames(t *testing.T) {
	t.Parallel()
	const a = "package a\n\nimport (\n\t\"container/list\"\n\n\t\"example.com/shop/b\"\n)\n\nvar of list.List\n\ntype used = %s\n\nfunc Close() { _ = %[2]d }\n\ntype g[P any] interface{ M(P)%[3]s }\n\ntype h[P, Q any] interface{ M(P, Q)%[3]s }\n\n" +
		"func In(x used) bool { _, ok := of.Front().Value.(interface{ Do(used) }); return ok }\n\nfunc Map() bool { _, ok := of.Front().Value.(map[string]*used); return ok }\n\n" +
		"func Named() bool { _, ok := of.Front().Value.(interface{ Close(used int) }); return ok }\n\nfunc Local() bool { type used int; _, ok := of.Front().Value.(used); return ok }\n\n" +
		"func Generic() bool { _, ok := of.Front().Value.((g[int])); return ok }\n\nfunc Two() bool { _, ok := of.Front().Value.(h[int, int]); return ok }\n\nfunc Of() bool { _, ok := of.Front().Value.(b.Close); return ok }\n"
	got, _ := usesAfter(t, map[string]string{"go.mod": goModOfShop, "a/a.go": fmt.Sprintf(a, "int", 1, ""), "b/b.go": "package b\n\ntype Close struct{}\n"},
		map[string]string{"a/a.go": fmt.Sprintf(a, "uint8", 2, "; n()")})

	if names, want := reachedIn(got), "used of a by In,Map\ng of a by Generic\nh of a by Two\n"; names != want {
		t.Errorf("what changed is reached\n%s\nwant\n%s", names, want)
	}
}

// The package use has Get, and far uses that one.
func TestWhoAssertsAnInterfaceOfAnotherPackageIsReachedByAReasonOfItsOwn(t *testing.T) {
	t.Parallel()
	const store = "package a\n\nimport \"io\"\n\nvar _ io.Reader\n\n" + besidesInterface + "\n\ntype T interface{ %s }\n"
	const far = "far example.com/shop/far from .: 2 away by Get of use\n"
	reasons := map[string]string{
		"asserts it for two variables": "use example.com/shop/use from .: 1 away, Get,other asserts T of a\n" + far,
		"asserts one that embeds it":   "use example.com/shop/use from .: 1 away, Get asserts user of use\n" + far,
		"asserts one that embeds one":  "use example.com/shop/use from .: 1 away, Get asserts user of use\n" + far,
		"asserts an alias of it":       "use example.com/shop/use from .: 1 away, Get asserts user of use\n" + far,
		"asserts a type of it":         "use example.com/shop/use from .: 1 away, Get asserts user of use\n" + far,
	}
	for user, by := range interfaceUsers {
		for change, of := range interfaceChanges {
			if strings.Contains(change, "hidden") || strings.Contains(change, "embedded") || strings.Contains(change, "order") {
				continue // the type itself is told as changed, with who names it
			}
			t.Run(change+", and one that "+user, func(t *testing.T) {
				t.Parallel()
				text := strings.NewReplacer("hidden", "a.T").Replace(renamedT.Replace(by.text))
				got, _ := usesAfter(t, map[string]string{
					"go.mod": goModOfShop, "a/a.go": fmt.Sprintf(store, of.was), "use/use.go": "package use\n\nimport (\n\t\"container/list\"\n\n\t\"example.com/shop/a\"\n)\n\nvar _ list.List\n\n" + text + "\n", "use/a_test.go": "package use\n",
					"far/far.go": "package far\n\nimport \"example.com/shop/use\"\n\nfunc F() any { return use.Get }\n", "far/a_test.go": "package far\n",
				}, map[string]string{"a/a.go": fmt.Sprintf(store, of.is)})

				want := ""
				switch {
				case by.restsOnOfM && of.isOtherOfM:
					want = "use example.com/shop/use from .: uses T.M of a\n"
				case by.restsOnSet && of.isOtherSet && reasons[user] != "":
					want = reasons[user]
				case by.restsOnSet && of.isOtherSet:
					want = "use example.com/shop/use from .: 1 away, Get asserts T of a\n" + far
				}
				wantTests(t, got, want+"without a example.com/shop/a\n")
			})
		}
	}
}

// One that asserts several interfaces of a package is told once, with all of them.
func TestWhoAssertsTwoInterfacesIsToldOnce(t *testing.T) {
	t.Parallel()
	const a = "package a\n\ntype T interface{ M()%[1]s }\n\ntype U interface{ O()%[1]s }\n"
	got, _ := usesAfter(t, map[string]string{
		"go.mod": goModOfShop, "a/a.go": fmt.Sprintf(a, ""), "use/a_test.go": "package use\n",
		"use/use.go": "package use\n\nimport \"example.com/shop/a\"\n\nfunc Is(x any) bool {\n\tswitch x.(type) {\n\tcase a.T, a.U:\n\t\treturn true\n\t}\n\treturn false\n}\n",
	}, map[string]string{"a/a.go": fmt.Sprintf(a, "; N()")})

	wantTests(t, got, "use example.com/shop/use from .: 1 away, Is asserts T,U of a\nwithout a example.com/shop/a\n")
}

// Go refuses an interface that is made of itself, and what else the code has is read all the same.
func TestAnInterfaceThatIsMadeOfItselfEndsTheFollowing(t *testing.T) {
	t.Parallel()
	const a = "package a\n\ntype T interface{ U; %s }\n\ntype U interface{ T; error }\n\ntype W interface{ W; ~int }\n\ntype G[P any] interface{ H[P] }\n\ntype H[P any] interface{ G[P] }\n\nfunc F[P U, Q W, R G[int]](P, Q, R) {}\n\n" +
		"func Is(x any) bool { type in interface{ in; T }; _, ok := x.(in); return ok }\n\nfunc Not(x any) bool { _, ok := x.(error); return ok }\n\nfunc of() {%s}\n\nfunc Of() { of() }\n"

	got, _ := usesAfter(t, map[string]string{"go.mod": goModOfShop, "a/a.go": fmt.Sprintf(a, "M()", "")}, map[string]string{"a/a.go": fmt.Sprintf(a, "M(); N()", " _ = 1 ")})

	if names := reachedIn(got); !strings.Contains(names, "of of a by Of\n") || strings.Contains(names, "Not") {
		t.Errorf("what changed is reached\n%s\nwant Of there, and Not nowhere", names)
	}
}

// The interface that the last package asserts is of the one between: its own methods are not as they were, by what it embeds.
func TestWhoAssertsAnInterfaceThatEmbedsOneOfAnotherPackageIsReached(t *testing.T) {
	t.Parallel()
	got, _ := usesAfter(t, map[string]string{
		"go.mod": goModOfShop, "a/a.go": "package a\n\ntype T interface{ M() }\n",
		"between/b.go": "package between\n\nimport \"example.com/shop/a\"\n\ntype Wide interface{ a.T; Close() }\n\nfunc Taken(Wide) {}\n", "between/a_test.go": "package between\n",
		"far/far.go":     "package far\n\nimport \"example.com/shop/between\"\n\nfunc Is(x any) bool { _, ok := x.(between.Wide); return ok }\n\nfunc Not() { between.Taken(nil) }\n",
		"far/a_test.go":  "package far\n",
		"last/l.go":      "package last\n\nimport \"example.com/shop/far\"\n\nvar V = far.Is(1)\n",
		"last/a_test.go": "package last\n", "none/n.go": "package none\n\nimport \"example.com/shop/far\"\n\nfunc N() { far.Not() }\n", "none/a_test.go": "package none\n",
	}, map[string]string{"a/a.go": "package a\n\ntype T interface{ M(); N() }\n"})

	wantTests(t, got, "far example.com/shop/far from .: 2 away, Is asserts Wide of between\nlast example.com/shop/last from .: 3 away by Is of far\nwithout a example.com/shop/a\n")
}

// A type that a method of an interface names is used by who calls that method. The set of the methods rests on it only where its name stands for
// another type, as an alias does: another type under the name of its own is the same one for an assertion.
func TestWhatAMethodOfAnInterfaceNamesIsFollowedByThatMethod(t *testing.T) {
	t.Parallel()
	const users = "\n\ntype T interface{ M() used; N() }\n\nfunc Calls(x T) any { return x.M() }\n\nfunc Other(x T) { x.N() }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }\n\nfunc Taken(T) {}"
	const constrained = "\n\nfunc F[P T](x P) {}\n\ntype W interface{ T; ~int }\n\nfunc G[P W](x P) {}\n\nfunc G2() { G(1) }"
	for name, test := range map[string]struct{ was, is, want string }{
		"a type":               {"type used []int" + users, "type used []int64" + users, "used of a by Calls,T.M\n"},
		"an alias":             {"type used = int" + users, "type used = int64" + users, "used of a by Calls,Is,T.M\n"},
		"an alias of an alias": {"type used = in\n\ntype in = int" + users, "type used = in\n\ntype in = int64" + users, "in of a by Calls,Is,T.M,used\n"},
		"a length":             {"const n = 1\n\ntype used = [n]int" + users, "const n = 2\n\ntype used = [n]int" + users, "used of a by Calls,Is,T.M\nn of a by Calls,Is,T.M\n"},
		"a method that others see and one that they do not": {"type T interface{ M() int }\n\nfunc Calls(x T) any { return x.M() }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }", "type T interface{ M() uint8; n() }\n\nfunc Calls(x T) any { return x.M() }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }",
			"T of a by Is\nT.M of a by Calls,Is\n"},
		"a method of a constraint": {"type T interface{ ~int }\n\nfunc F[P T](x P) {}", "type T interface{ ~int; n() }\n\nfunc F[P T](x P) {}", ""},
		"a length in the type itself": {"const n = 1\n\ntype T interface{ M() [n]int }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }\n\nfunc Taken(T) {}", "const n = 2\n\ntype T interface{ M() [n]int }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }\n\nfunc Taken(T) {}",
			"T.M of a by Is\nn of a by Is\n"},
		"an alias in a type from outside": {"import \"container/list\"\n\ntype used = int\n\ntype T interface{ M() (of list.List[used]) }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }\n\nfunc Taken(T) {}", "import \"container/list\"\n\ntype used = int64\n\ntype T interface{ M() (of list.List[used]) }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }\n\nfunc Taken(T) {}",
			"used of a by Is,T.M\n"},
		"a constraint": {"type T interface{ ~int }" + constrained, "type T interface{ ~int | ~int8 }" + constrained, "T of a by F,G,G2,W\n"},
		"a constraint of what was not read": {"import (\"cmp\"; \"io\")\n\ntype T interface{ cmp.Ordered }\n\nvar _ io.Reader\n\nfunc F[P T](x P) {}", "import (\"cmp\"; \"io\")\n\ntype T interface{ io.Reader }\n\nvar _ cmp.Ordered\n\nfunc F[P T](x P) {}",
			"T of a by F\n"},
		"an embedded one for another": {"type T interface{ in }\n\ntype in interface{ M() }\n\ntype other interface{ N() }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }\n\nfunc Taken(T) {}",
			"type T interface{ other }\n\ntype in interface{ M() }\n\ntype other interface{ N() }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }\n\nfunc Taken(T) {}", "T of a by Is\n"},
		"one that is generic now":   {"type T interface{ M() }\n\nfunc Taken(T) {}", "type T[P any] interface{ M() }\n\nfunc Taken(T) {}", "T of a by Taken\n"},
		"one that was no interface": {"type T int\n\nfunc Taken(T) {}", "type T interface{ M() }\n\nfunc Taken(T) {}", "T of a by Taken\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _ := usesAfter(t, map[string]string{"go.mod": goModOfShop, "a/a.go": "package a\n\n" + test.was + "\n"}, map[string]string{"a/a.go": "package a\n\n" + test.is + "\n"})

			if names := reachedIn(got); names != test.want {
				t.Errorf("what changed is reached\n%s\nwant\n%s", names, test.want)
			}
		})
	}
}
