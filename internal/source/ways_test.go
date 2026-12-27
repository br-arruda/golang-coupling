package source_test

import (
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// way is a type written in a package, and how an expression of it reaches a field of the type that is at the end of it.
type way struct {
	name, text string
	// declares is what the package declares for it.
	declares string
	to       func(value string) string
	// isSelected says that it is reached by a selection first, so that a pointer to it and what embeds it have the field too.
	isSelected bool
	// isPointer says that it is one, and hasName that it is written as a name, so that it can be embedded when it is none.
	isPointer, hasName bool
}

// waysTo are the ways in which one more declaration, or part of one, can lead to a type.
func waysTo(to way, at int) []way {
	n := fmt.Sprintf("N%d", at)
	add := func(name, text, declares string, reach func(string) string) way {
		return way{name + " " + to.name, text, to.declares + declares, func(value string) string { return to.to(reach(value)) }, false, false, false}
	}
	same := func(value string) string { return value }
	after := func(end string) func(string) string { return func(value string) string { return value + end } }
	selected, element := after(".F"), after("[0]")
	all := []way{
		add("a pointer to", "*"+to.text, "", func(value string) string { return "(*" + value + ")" }),
		add("a list of", "[]"+to.text, "", element),
		add("an array of", "[2]"+to.text, "", element),
		add("a struct with no name with", "struct{ F "+to.text+" }", "", selected),
		add("a field of", n, "type "+n+" struct{ F "+to.text+" }\n", selected),
		add("a type defined as", n, "type "+n+" "+to.text+"\n", same),
		add("an alias of", n, "type "+n+" = "+to.text+"\n", same),
		add("a generic list of", n+"["+to.text+"]", "type "+n+"[V any] []V\n", element),
		add("a generic struct with", n+"["+to.text+"]", "type "+n+"[V any] struct{ F V }\n", selected),
		add("a generic struct, by its second argument, with", n+"[string, "+to.text+"]", "type "+n+"[K comparable, V any] struct{ G K; F []V }\n", after(".F[0]")),
		add("a generic alias of", n+"["+to.text+"]", "type "+n+"[V any] = []V\n", element),
		add("a type from outside with", "outside.Box["+to.text+"]", "", after(".In")),
	}
	for i := range all {
		isSame := i == 5 || i == 6
		all[i].isPointer = i == 0 || isSame && to.isPointer
		all[i].isSelected = strings.HasPrefix(all[i].to("X"), "X.") && !isSame || isSame && to.isSelected
		all[i].hasName = i >= 4
	}
	if to.isPointer {
		all = append(all, add("a map of", "map[string]"+to.text, "", after("[\"a\"]")))
	}
	if to.isSelected && !to.isPointer {
		pointer := add("a pointer, with no star, to", "*"+to.text, "", same)
		pointer.isSelected, pointer.isPointer = true, true
		all = append(all, pointer)
		if to.hasName {
			for star, name := range map[string]string{"": "what embeds", "*": "what embeds a pointer to"} {
				embedding := add(name, n, "type "+n+" struct{ "+star+to.text+" }\n", same)
				embedding.isSelected, embedding.hasName = true, true
				all = append(all, embedding)
			}
		}
	}
	return all
}

// variablesOf are the ways to declare a variable X of a type, with what else the package declares.
func variablesOf(text string) map[string]string {
	mk := "func mk() " + text + " { panic(0) }\n"
	with := func(value string, more ...string) string { return strings.Join(more, "") + "var X = " + value + "\n" }
	id := "func id[T any](t T) T { return t }\n"
	return map[string]string{
		"its type":                                       "var X " + text + "\n",
		"a function":                                     with("mk()", mk),
		"one of two results":                             "func two() (int, " + text + ") { panic(0) }\nvar _, X = two()\n",
		"a method":                                       with("R{}.Mk()", "type R struct{}\nfunc (R) Mk() "+text+" { panic(0) }\n"),
		"a method of an interface":                       with("r.Mk()", "type R interface{ Mk() "+text+" }\nvar r R\n"),
		"a method of a field":                            with("r.R.Mk()", "type R interface{ Mk() "+text+" }\nvar r struct{ R R }\n"),
		"a method expression":                            with("R.Mk(R{})", "type R struct{}\nfunc (R) Mk() "+text+" { panic(0) }\n"),
		"a method value":                                 with("mv()", "type R struct{}\nfunc (R) Mk() "+text+" { panic(0) }\nvar mv = R{}.Mk\n"),
		"a function from outside":                        with("cmp.Or(mk())", mk),
		"two functions from outside":                     with("outside.Must(cmp.Or(mk()))", mk),
		"a function from outside of a field":             with("outside.Must(h.F)", "var h struct{ F "+text+" }\n"),
		"a function from outside of an item":             with("outside.Must(all()[0])", "func all() []"+text+" { panic(0) }\n"),
		"a function from outside of a deref":             with("outside.Must(*pt())", "func pt() *"+text+" { panic(0) }\n"),
		"a function from outside of a copy":              with("outside.Must(id(mk()))", mk, id),
		"a function from outside of a method":            with("outside.Must(R{}.Mk())", "type R struct{}\nfunc (R) Mk() "+text+" { panic(0) }\n"),
		"a function from outside of a value":             with("outside.Must(mv())", "type R struct{}\nfunc (R) Mk() "+text+" { panic(0) }\nvar mv = R{}.Mk\n"),
		"a function from outside of a receive":           with("outside.Must(<-ch)", "var ch chan "+text+"\n"),
		"a function from outside of an assertion":        with("outside.Must(a.("+text+"))", "var a any\n"),
		"a function from outside of a call of a literal": with("outside.Must(func() " + text + " { panic(0) }())"),
		"a function from outside of a function":          with("sync.OnceValue(mk)()", mk),
		"a function from outside of a literal":           with("sync.OnceValue(func() " + text + " { panic(0) })()"),
		"a function from outside of a list":              with("slices.Clone([]"+text+"{mk()})[0]", mk),
		"a method from outside":                          with("outside.New(mk()).Get()", mk),
		"a method from outside, with it":                 with("outside.New(1).With(mk())", mk),
		"a function from outside, of two":                with("outside.Pick(1, mk())", mk),
		"a function from outside, by argument":           with("outside.Make[" + text + "]()"),
		"a function from outside of two results":         "func two() (" + text + ", error) { panic(0) }\nvar X = outside.Must2(two())\n",
		"a generic function":                             with("id(mk())", mk, id),
		"a generic function, by argument":                with("mkOf["+text+"]()", "func mkOf[T any]() T { panic(0) }\n"),
		"a generic function of a function":               with("apply(mk)", mk, "func apply[T any](f func() T) T { return f() }\n"),
		"a generic function of one from outside":         with("id(cmp.Or(mk()))", mk, id),
		"a pointer to a new one":                         with("*new(" + text + ")"),
		"an assertion":                                   with("a.("+text+")", "var a any\n"),
		"a conversion":                                   with("("+text+")(mk())", mk),
		"an element of a literal":                        with("[]" + text + "{}[0]"),
		"a literal of a function":                        with("func() " + text + " { panic(0) }()"),
		"a field of a variable":                          with("h.F", "var h struct{ F "+text+" }\n"),
		"a field of a function":                          with("mkh().F", "type H struct{ F "+text+" }\nfunc mkh() H { panic(0) }\n"),
		"another variable":                               with("y", "var y "+text+"\n"),
		"another variable, set by a function":            with("y", mk, "var y = mk()\n"),
		"another variable, from outside":                 with("y", mk, "var y = cmp.Or(mk())\n"),
		"what a channel gives":                           with("<-ch", "var ch chan "+text+"\n"),
		"what a function gives a channel of":             with("<-mkc()", "func mkc() <-chan "+text+" { panic(0) }\n"),
		"a function in a variable":                       with("fn()", "var fn func() "+text+"\n"),
		"an element of a function":                       with("all()[0]", "func all() []"+text+" { panic(0) }\n"),
		"append":                                         with("append([]"+text+"{}, mk())[0]", mk),
		"append to a function":                           with("append(all(), mk())[0]", mk, "func all() []"+text+" { panic(0) }\n"),
		"a function that a function gives":               with("hook()()", "func hook() func() "+text+" { panic(0) }\n"),
		"in parentheses":                                 with("(mk())", mk),
		"a key of a literal":                             with("map[string]" + text + "{}[\"a\"]"),
	}
}

// shape is a declaration of a variable X with all that it needs, and the write of a part of it from another package.
type shape struct {
	name, declares, write string
}

// ofThreeSteps are the ways of three steps that tell what no shorter one does: what is worked out from code of outside, inside of
// what embeds it, or of another name for what has a list of it.
var ofThreeSteps = regexp.MustCompile(`^(what embeds( a pointer to)? a type from outside with|(a type defined as|an alias of) a (pointer to|generic struct.* with) an? .* of a type from outside)`)

// shapesOf puts a type at the end of every way of two steps, and of those of three that tell more, and declares a variable of
// each of so many steps in every way there is.
func shapesOf(base way, stepsOfValues int) []shape {
	var all []shape
	ways := []way{base}
	for step := range 4 {
		var next []way
		for _, each := range ways {
			if step == 3 && !ofThreeSteps.MatchString(each.name) {
				continue
			}
			variables := map[string]string{"its type": "var X " + each.text + "\n"}
			if step <= stepsOfValues {
				variables = variablesOf(each.text)
			}
			for _, name := range slices.Sorted(maps.Keys(variables)) {
				all = append(all, shape{name + ", " + each.name, each.declares + variables[name], each.to("hub.X")})
			}
			next = append(next, waysTo(each, step+1)...)
		}
		ways = next
	}
	return all
}

// filesOf puts each of them in a package hub of its own, with a package w that writes the variable.
func filesOf(shapes []shape) map[string]string {
	files := map[string]string{"go.mod": "module m\n"}
	for i, each := range shapes {
		imports := ""
		for _, one := range []string{"cmp", "slices", "sync", "net/http", "example.org/outside", "m/dep"} {
			if strings.Contains(each.declares, path.Base(one)+".") {
				imports += fmt.Sprintf("import %q\n", one)
			}
		}
		files[fmt.Sprintf("s%d/hub/hub.go", i)] = "package hub\n\n" + imports + "\n" + each.declares
		files[fmt.Sprintf("s%d/w/w.go", i)] = fmt.Sprintf("package w\n\nimport \"m/s%d/hub\"\n\nfunc f() { %s = 1 }\n", i, each.write)
	}
	return files
}

// Every way in which the type of a variable, or of a step of a write, comes from another is tried with every way in which what is at
// the end of it may not be known. Where one of them drops that, the write is taken for one whose types were all found, and the
// commits that changed none of those lower it to Low.
func TestAWriteTellsThatATypeOfItsWayWasNotFoundWhateverTheWayIs(t *testing.T) {
	t.Parallel()
	const typeOfDep = "package dep\n\ntype S struct{ B int }\n"
	field := func(name string) func(string) string { return func(value string) string { return value + "." + name } }
	ofDep := way{"a type of dep", "dep.S", "", field("B"), true, false, true}
	ofHub := way{"a type of the hub", "S", "type S struct{ B int }\n", field("B"), true, false, true}
	replaced := func(old, by string) func(string) string {
		return func(text string) string { return strings.ReplaceAll(text, old, by) }
	}
	cases := map[string]struct {
		base way
		// stepsOfValues are those to the type with which the variable is declared in every way.
		stepsOfValues int
		// hub is what becomes of the text of each package hub, more what the project has besides, and leaves what is left out.
		hub    func(string) string
		more   map[string]string
		leaves string
		// beside is the start of a file of each package hub that declares the type.
		beside string
		// finds is the type that is told as found, empty when one is told as not found.
		finds string
	}{
		"its package was left out":         {base: ofDep, stepsOfValues: 1, more: map[string]string{"dep/left.go": typeOfDep}, leaves: "left.go"},
		"its package was left out in part": {base: ofDep, more: map[string]string{"dep/left.go": typeOfDep, "dep/dep.go": "package dep\n"}, leaves: "left.go"},
		"its package has an error":         {base: ofDep, more: map[string]string{"dep/dep.go": "package dep\n\ntype S strct{ B int }\n", "dep/more.go": "package dep\n"}},
		"its package is not there":         {base: ofDep, more: map[string]string{"dep/x/x.go": "package x\n"}},
		"its package has another name than its directory": {base: ofDep, hub: replaced("dep.S", "alpha.S"),
			more: map[string]string{"dep/left.go": strings.Replace(typeOfDep, "package dep", "package alpha", 1)}, leaves: "left.go"},
		"its package is imported with a dot": {base: ofDep, more: map[string]string{"dep/left.go": typeOfDep}, leaves: "left.go",
			hub: func(text string) string {
				return strings.ReplaceAll(strings.Replace(text, "import \"m/dep\"", "import . \"m/dep\"", 1), "dep.S", "S")
			}},
		"the file that names it is generated": {base: ofDep, more: map[string]string{"dep/left.go": typeOfDep}, leaves: "left.go",
			hub: func(text string) string { return "// Code generated by a tool. DO NOT EDIT.\n\n" + text }},
		"it is of the package of the variable, in a file that was left out": {base: ofHub, stepsOfValues: 1, leaves: "left.go",
			hub: replaced("type S struct{ B int }\n", ""), beside: "package hub\n\n"},
		"it is of the package of the variable, in a file behind a tag": {base: ofHub,
			hub: replaced("type S struct{ B int }\n", ""), beside: "//go:build some\n\npackage hub\n\n"},
		"it is of C": {base: ofDep, hub: func(text string) string {
			return strings.ReplaceAll(strings.Replace(text, "import \"m/dep\"", "// struct s { int B; };\nimport \"C\"", 1), "dep.S", "C.struct_s")
		}},
		"it was found": {base: ofHub, stepsOfValues: 1, finds: "hub.S"},
		"it was found, and has a field of a type that was not": {
			base:          way{ofHub.name, ofHub.text, "type S struct{ Dep dep.S; B int }\n", field("B"), true, false, true},
			stepsOfValues: 1, more: map[string]string{"dep/left.go": typeOfDep}, leaves: "left.go", finds: "hub.S"},
		"it is from outside, and a package that is not on the way was not read whole": {
			base: way{"a type from outside", "http.Server", "", field("Addr"), true, false, true}, stepsOfValues: 1,
			more: map[string]string{"other/other.go": "package other\n", "other/tagged.go": "//go:build some\n\npackage other\n"}, finds: "none"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shapes := shapesOf(test.base, test.stepsOfValues)
			files := filesOf(shapes)
			for file, text := range files {
				if test.hub != nil && path.Base(file) == "hub.go" {
					files[file] = test.hub(text)
				}
			}
			if test.beside != "" {
				for i := range shapes {
					files[fmt.Sprintf("s%d/hub/left.go", i)] = test.beside + test.base.declares
				}
			}
			maps.Copy(files, test.more)
			found, err := discovery.Find(write(t, files), func(file string) bool { return filepath.Base(file) == test.leaves })
			if err != nil {
				t.Fatal(err)
			}
			project := source.Read(found).Project
			seen := 0
			for _, c := range project.Couplings() {
				var at int
				if !strings.HasSuffix(c.Source.ImportPath, "/w") || !strings.HasSuffix(c.Target.ImportPath, "/hub") {
					continue
				} else if _, err := fmt.Sscanf(c.Source.ImportPath, "m/s%d/w", &at); err != nil {
					t.Fatal(err)
				}
				seen++
				types := []string{"none"}
				for _, each := range project.WrittenTypes(c) {
					types = append(types, path.Base(each.Package.ImportPath)+"."+each.Name)
				}
				isUntold := project.Evidence(c).Untold
				if isUntold == (test.finds == "") && (isUntold || slices.Contains(types, test.finds)) {
					continue
				}
				t.Errorf("%s: a type that was not found is told: %t, among %q, for\n%s\n%s", shapes[at].name, isUntold, types, shapes[at].declares, shapes[at].write)
			}
			if seen != len(shapes) {
				t.Errorf("of the %d writes %d are read", len(shapes), seen)
			}
		})
	}
}
