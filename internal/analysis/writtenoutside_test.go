package analysis_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

// Thirty commits change what a function of the hub does and, where the text has NUMBER, a type. Code from outside the project
// counts as found, so a type that is worked out from it and from what was read is found too. What was left out is not.
func TestAWriteOfWhatIsWorkedOutFromCodeOfOutsideIsWeighedByWhatWasRead(t *testing.T) {
	t.Parallel()
	const (
		itself  = "the type or the initial value of the variable"
		ofHub   = "(high volatility of example.com/shop/hub, commits in the window of the history: 30"
		changed = ofHub + "; 30 commits of the window changed the type "
		untold  = "; nothing tells every type that the write goes through, so the two packages weigh it)."
	)
	stable := func(also string) string {
		return "(no commit of the window, the wide ones included, changed " + itself + also + ": its volatility is Low, which neutralizes the distance)."
	}
	const (
		slicesOf = "import \"slices\"\n\nvar y []T\n\nvar X = slices.Clone(y)\n\n"
		box      = "import \"net/http\"\n\ntype Box[V any] struct{ In V; N int }\n\n"
		withDep  = "import (\n\t\"slices\"\n\n\t\"example.com/shop/dep\"\n)\n\n"
		withHTTP = "import \"net/http\"\n\ntype S struct{ http.Server }\n\nvar X S"
	)
	tests := map[string]struct {
		hub, write string
		excluded   string
		more       map[string]string // files that no commit changes
		is         balance.Severity
		says       string
	}{
		"a type argument from outside":                                 {box + "var X Box[http.Client]", "hub.X.N = 1", "", nil, balance.Low, stable(", nor the type Box, which this write depends on")},
		"a type argument from outside, with another package left out":  {box + "var X Box[http.Client]", "hub.X.N = 1", "dep/**", nil, balance.Low, stable(", nor the type Box, which this write depends on")},
		"a type argument from outside, in a generic type that changes": {strings.Replace(box, "N int", "N NUMBER", 1) + "var X Box[http.Client]", "hub.X.N = 1", "", nil, balance.High, changed + "Box, which this write depends on)."},
		"a type argument of the project, for a type from outside":      {"import \"example.org/outside\"\n\ntype T struct{ N U }\n\ntype U struct{ C NUMBER }\n\nvar X outside.Box[T]", "hub.X.In.N.C = 1", "", nil, balance.High, changed + "U, which this write depends on)."},
		"a copy":                          {slicesOf + "type T struct{ N int }", "hub.X = nil", "", nil, balance.Low, stable(", nor the type T, which this write depends on, nor the variable y, which the variable is set from")},
		"a field of an element of a copy": {slicesOf + "type T struct{ In U }\n\ntype U struct{ N int }", "hub.X[0].In.N = 1", "", nil, balance.Low, stable(", nor the types T and U, which this write depends on, nor the variable y, which the variable is set from")},
		"a field of an element of a copy that changes": {slicesOf + "type T struct{ In U }\n\ntype U struct{ N NUMBER }", "hub.X[0].In.N = 1", "", nil, balance.High, changed + "U, which this write depends on)."},
		"what a function is remembered to give":        {"import \"sync\"\n\ntype T struct{ N int }\n\nfunc newT() *T { return nil }\n\nvar X = sync.OnceValue(newT)", "hub.X = nil", "", nil, balance.Low, stable(", nor the type T, which this write depends on, nor the function newT, which the variable is set from")},
		"the first of two values":                      {"import \"cmp\"\n\ntype T int\n\nconst Default T = 3\n\nvar X = cmp.Or(Default, 4)", "hub.X = 1", "", nil, balance.Low, stable(", nor the type T, which this write depends on, nor the constant Default, which the variable is set from")},
		"a text":                                       {"import \"fmt\"\n\ntype T string\n\nconst Name T = \"a\"\n\nvar X = fmt.Sprintf(\"%s\", Name)", "hub.X = \"\"", "", nil, balance.Low, stable(", nor the type T, which this write depends on, nor the constant Name, which the variable is set from")},
		"an array with a length from outside":          {"import \"syscall\"\n\ntype T struct{ N int }\n\nvar X [syscall.O_CREAT]T", "hub.X[0].N = 1", "", nil, balance.Low, stable(", nor the type T, which this write depends on")},
		"a field that a type from outside gives":       {withHTTP, "hub.X.Addr = \"\"", "", nil, balance.Low, stable(", nor the type S, which this write depends on")},
		"a field that a type from outside gives, with a file of the hub left out": {withHTTP, "hub.X.Addr = \"\"", "hub/left.go", nil, balance.Low, stable(", nor the type S, which this write depends on")},

		"a copy of what was left out":                        {withDep + "var y []dep.S\n\nvar X = slices.Clone(y)", "hub.X = nil", "dep/**", nil, balance.High, untold},
		"a copy of what a method gives that was left out":    {withDep + "type T struct{ dep.S }\n\nvar y T\n\nvar X = slices.Clone(y.All())", "hub.X = nil", "dep/**", nil, balance.High, untold},
		"a copy of what a function gives that was left out":  {withDep + "func all() []dep.S { return nil }\n\nvar X = slices.Clone(all())", "hub.X = nil", "dep/**", nil, balance.High, untold},
		"a field of a copy, of what was left out":            {withDep + "type T struct{ In dep.S }\n\nvar y []T\n\nvar X = slices.Clone(y)", "hub.X[0].In.B = 1", "dep/**", nil, balance.High, untold},
		"a field of a copy, beside what was left out":        {withDep + "type T struct{ In dep.S; N int }\n\nvar y []T\n\nvar X = slices.Clone(y)", "hub.X[0].N = 1", "dep/**", nil, balance.Low, stable(", nor the type T, which this write depends on, nor the variable y, which the variable is set from")},
		"a field of a copy, that what was left out may give": {withDep + "type T struct{ dep.S }\n\nvar y []T\n\nvar X = slices.Clone(y)", "hub.X[0].B = 1", "dep/**", nil, balance.High, untold},

		"what one of two type arguments has": {"import \"net/http\"\n\ntype T struct{ N NUMBER }\n\ntype Two[A, B any] struct{ In []A; Out B }\n\nvar X Two[T, http.Client]", "hub.X.In[0].N = 1", "", nil, balance.High,
			changed + "T, which this write depends on)."},
		"a type of a package that only a published version has": {"import \"example.com/lib/gone\"\n\nvar X gone.T", "hub.X.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n",
		}, balance.Low, stable("")},
		"a type of a package of a module that is put here, and that is not there": {"import \"example.com/lib/gone\"\n\nvar X gone.T", "hub.X.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n\nreplace example.com/lib => ./lib\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n",
		}, balance.High, untold},
		"a type of a module that is in two places, of which a go.work uses the second": {"import \"example.com/lib/gone\"\n\nvar X gone.T", "hub.X.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "go.work": "use (\n\t.\n\t./second\n)\n",
			"first/go.mod": "module example.com/lib\n", "first/lib.go": "package lib\n", "second/go.mod": "module example.com/lib\n", "second/lib.go": "package lib\n",
		}, balance.High, untold},
		"a type of a module that is in two places, of which nothing says which": {"import \"example.com/lib/gone\"\n\nvar X gone.T", "hub.X.N = 1", "", map[string]string{
			"first/go.mod": "module example.com/lib\n", "first/lib.go": "package lib\n", "second/go.mod": "module example.com/lib\n", "second/lib.go": "package lib\n",
		}, balance.High, strings.TrimSuffix(untold, ").") + "; the project puts example.com/lib/gone in more than one place (./first/gone and ./second/gone), and nothing says which of them this is, so the most volatile of them counts)."},
		"a type of a module that is in two places, both of which the build passes over": {"import \"example.com/lib/gone\"\n\nvar X gone.T", "hub.X.N = 1", "", map[string]string{
			"go.mod":       "module example.com/shop\n\nrequire example.com/lib v1.0.0\n",
			"first/go.mod": "module example.com/lib\n", "first/lib.go": "package lib\n", "second/go.mod": "module example.com/lib\n", "second/lib.go": "package lib\n",
		}, balance.Low, stable("")},
		"a field of a type of another version of a module": {"import \"example.com/lib\"\n\nvar X lib.T", "hub.X.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n\ntype T struct{}\n",
		}, balance.High, untold},
		"a type of a cycle of imports": {"import \"example.com/shop/ring\"\n\nvar X ring.T\n\ntype Y struct{ N NUMBER }", "hub.X.N.N = 1", "", map[string]string{
			"ring/ring.go": "package ring\n\nimport \"example.com/shop/hub\"\n\ntype T struct{ N hub.Y }\n",
		}, balance.High, untold},
		"a field in a declaration that cannot be parsed": {"import \"net/http\"\n\nvar X S\n\nvar _ http.Client", "hub.X.N = 1", "", map[string]string{
			"hub/broken.go": "package hub\n\ntype S struct {\n\tA int\n\t3\n\tN int\n}\n",
		}, balance.High, untold},
		"a field that the type does not have, with a file of the hub left out": {"type S struct{ A int }\n\nvar X S", "hub.X.N = 1", "hub/left.go", nil, balance.Low, stable(", nor the type S, which this write depends on")},
		"a field that the type does not have, with a file of another package left out": {"type S struct{ A int }\n\nvar X S", "hub.X.N = 1", "dep/dep.go", map[string]string{"dep/more.go": "package dep\n"}, balance.Low,
			stable(", nor the type S, which this write depends on")},
		"a copy of what a method gives, that is in a file that was left out": {"import \"slices\"\n\ntype T struct{}\n\nvar y T\n\nvar X = slices.Clone(y.All())", "hub.X = nil", "hub/left.go", map[string]string{
			"hub/left.go": "package hub\n\nfunc (T) All() []int { return nil }\n",
		}, balance.High, untold},
		"a copy of a variable in a file that was left out": {"import \"slices\"\n\nvar X = slices.Clone(y)", "hub.X = nil", "hub/left.go", map[string]string{
			"hub/left.go": "package hub\n\nvar y []int\n",
		}, balance.High, untold},

		"a field of a type that is defined as one that is worked out": {"import \"net/http\"\n\ntype Box[V any] struct{ In V; N U }\n\ntype U struct{ C NUMBER }\n\ntype A = Box[http.Client]\n\ntype B A\n\nvar X *B", "hub.X.N.C = 1", "", nil, balance.High,
			changed + "U, which this write depends on)."},
		"a mistake, with a package that only a published version has": {"import _ \"example.com/lib/gone\"\n\nvar X Nowhere", "hub.X.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n",
		}, balance.Low, stable("")},
		"a type of a module that only the hub requires, with the path of the project in front": {"import \"example.com/shop/api/gone\"\n\nvar X gone.T", "hub.X.N = 1", "", map[string]string{
			"hub/go.mod": "module example.com/shop/hub\n\nrequire example.com/shop/api v1.0.0\n",
		}, balance.Low, stable("")},
		"a mistake before a dot, with all that is read": {"import \"slices\"\n\nvar X = slices.Clone(nowhere.F)", "hub.X = nil", "", nil, balance.Low, stable("")},
		"a type of one of two packages that only a published version has, under names that no path tells": {"import (\n\t\"example.com/lib/one\"\n\t\"example.com/lib/two\"\n)\n\nvar X alpha.T\n\nvar _ beta.T", "hub.X.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n",
		}, balance.Low, stable("")},
		"a type of one of two packages from outside, under names that no path tells": {"import (\n\t\"example.org/one\"\n\t\"example.org/two\"\n)\n\nvar X alpha.T\n\nvar _ beta.T", "hub.X.N = 1", "hub/left.go", nil, balance.Low, stable("")},
		"a type of a module that is put here, with nothing of it here": {"import \"example.com/lib/gone\"\n\nvar X gone.T", "hub.X.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n\nreplace example.com/lib => ./lib\n",
		}, balance.High, untold},
		"a mistake inside, with all that is read":      {"import \"slices\"\n\nvar X = slices.Clone(nowhere)", "hub.X = nil", "", nil, balance.Low, stable("")},
		"a mistake, with all that is read":             {"var X Nowhere", "hub.X.N = 1", "", nil, balance.Low, stable("")},
		"a type argument from outside, inside a field": {box + "var X Box[[]http.Client]", "hub.X.In = nil", "hub/left.go", nil, balance.Low, stable(", nor the type Box, which this write depends on")},
		"what a function gives, from outside": {"import \"example.org/outside\"\n\nfunc newX() outside.T { return outside.T{} }\n\nvar X = newX()", "hub.X.N = 1", "hub/left.go", nil, balance.Low,
			stable(", nor the function newX, which the variable is set from")},
		"a field of what a function gives, that is worked out": {"import \"net/http\"\n\ntype Box[V any] struct{ In V; N U }\n\ntype U struct{ C NUMBER }\n\nfunc newX() Box[http.Client] { return Box[http.Client]{} }\n\nvar X = newX()", "hub.X.N.C = 1", "", nil, balance.High,
			changed + "U, which this write depends on)."},
		"a type argument beside what was left out": {"import (\n\t\"net/http\"\n\n\t\"example.com/shop/dep\"\n)\n\ntype T struct{ dep.S; N int }\n\ntype Two[A, B any] struct{ One A; Out B }\n\nvar X Two[T, http.Client]", "hub.X.One.N = 1", "dep/**", nil, balance.Low,
			stable(", nor the types T and Two, which this write depends on")},
		"a field that a type from outside gives, to one of another version of a module": {"import \"example.com/lib\"\n\nvar X lib.T", "hub.X.Addr = \"\"", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n\nimport \"net/http\"\n\ntype T struct{ http.Server }\n",
		}, balance.Low, stable(", nor the type example.com/lib.T, which this write depends on")},
		"a field of a type from outside that is made with one of another version of a module": {"import (\n\t\"example.com/lib\"\n\t\"example.org/outside\"\n)\n\nvar X outside.Box[lib.T]", "hub.X.In.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n\ntype T struct{ N int }\n",
		}, balance.Low, stable(", nor the type example.com/lib.T, which this write depends on")},
		"a type of one of two packages that were left out, under names that no path tells": {"import (\n\t\"example.com/shop/dep/one\"\n\t\"example.com/shop/dep/two\"\n)\n\nvar X alpha.T\n\nvar _ beta.T", "hub.X.N = 1", "dep/**", map[string]string{
			"dep/one/a.go": "package alpha\n\ntype T struct{ N int }\n", "dep/two/b.go": "package beta\n\ntype T struct{ N int }\n",
		}, balance.High, untold},
		"a copy of a field of a variable in a file that was left out": {"import \"slices\"\n\nvar X = slices.Clone(y.F)", "hub.X = nil", "hub/left.go", map[string]string{
			"hub/left.go": "package hub\n\nvar y struct{ F []int }\n",
		}, balance.High, untold},

		"a field of an embedded type that is defined as one that was left out": {"type E S\n\ntype T struct{ E }\n\nvar X T", "hub.X.B = 1", "hub/left.go", map[string]string{
			"hub/left.go": "package hub\n\ntype S struct{ B int }\n",
		}, balance.High, untold},
		"a field of an embedded type that is defined as one that was read": {"type E S\n\ntype T struct{ E }\n\nvar X T", "hub.X.B = 1", "", map[string]string{
			"hub/left.go": "package hub\n\ntype S struct{ B int }\n",
		}, balance.Low,
			stable(", nor the types E, S and T, which this write depends on")},
		"a field of an embedded type that is defined as one of a package that was left out":         {"import \"example.com/shop/dep\"\n\ntype E dep.S\n\ntype T struct{ E }\n\nvar X T", "hub.X.B = 1", "dep/**", nil, balance.High, untold},
		"a field of an embedded generic type with an argument that was left out":                    {"import \"example.com/shop/dep\"\n\ntype G[V any] struct{ F V }\n\ntype T struct{ G[dep.S] }\n\nvar X T", "hub.X.F.B = 1", "dep/**", nil, balance.High, untold},
		"a field of an embedded pointer to a generic type with a second argument that was left out": {"import \"example.com/shop/dep\"\n\ntype G[K comparable, V any] struct{ F V }\n\nvar X struct{ *G[string, *dep.S] }", "hub.X.F.B = 1", "dep/**", nil, balance.High, untold},
		"the first of what a function gives that was left out":                                      {"import (\n\t\"cmp\"\n\n\t\"example.com/shop/dep\"\n)\n\nfunc mk() *dep.S { return nil }\n\nvar X = cmp.Or(mk())", "hub.X.B = 1", "dep/**", nil, balance.High, untold},
		"the first of what a function gives": {"import (\n\t\"cmp\"\n\n\t\"example.com/shop/dep\"\n)\n\nfunc mk() *dep.S { return nil }\n\nvar X = cmp.Or(mk())", "hub.X.B = 1", "", nil, balance.Low,
			stable(", nor the type example.com/shop/dep.S, which this write depends on, nor the function mk, which the variable is set from")},
		"a field that an alias of a type from outside gives, with a file behind a tag elsewhere": {"import \"net/http\"\n\ntype E = http.Server\n\ntype S struct{ E }\n\nvar X S", "hub.X.Addr = \"\"", "", map[string]string{
			"other/other.go": "package other\n", "other/tagged.go": "//go:build some\n\npackage other\n",
		}, balance.Low,
			stable(", nor the type S, which this write depends on")},
		"a field that a type from outside gives, with a file behind a tag elsewhere": {withHTTP, "hub.X.Addr = \"\"", "", map[string]string{
			"other/other.go": "package other\n", "other/tagged.go": "//go:build some\n\npackage other\n",
		}, balance.Low, stable(", nor the type S, which this write depends on")},
		"a field that what was left out may hide": {"import \"example.com/shop/dep\"\n\ntype U struct{ B int }\n\nvar X struct{ dep.S; F }\n\ntype F struct{ U }", "hub.X.B = 1", "dep/**", nil, balance.High, untold},
		"a field that hides what was left out": {"import \"example.com/shop/dep\"\n\ntype U struct{ B int }\n\nvar X struct{ F; U }\n\ntype F struct{ dep.S }", "hub.X.B = 1", "dep/**", nil, balance.Low,
			stable(", nor the type U, which this write depends on")},
		"a type of C, which a comment declares": {"// struct s { int B; };\nimport \"C\"\n\nvar X C.struct_s", "hub.X.B = 1", "", nil, balance.High, untold},
		"a type that C has everywhere":          {"import \"C\"\n\nvar X C.int", "hub.X = 1", "", nil, balance.Low, stable("")},
	}
	// Whether the project lacks code anywhere decides these, so they are in no repository with others that lack some.
	apart := map[string]string{
		"a type of a cycle of imports":                                "the cycle",
		"a mistake, with a package that only a published version has": "all is read", "a mistake, with all that is read": "all is read",
		"a mistake inside, with all that is read": "all is read", "a mistake before a dot, with all that is read": "all is read",
	}
	in, projects := inDirectories(tests), map[string]map[string]thirtyCommits{}
	for name, test := range tests {
		change := func(commit int) map[string]string {
			number := []string{"int", "int64"}[(commit+2)%2]
			return map[string]string{
				"hub/hub.go":  "package hub\n\n" + strings.ReplaceAll(test.hub, "NUMBER", number) + "\n",
				"hub/busy.go": fmt.Sprintf("package hub\n\nfunc busy() int { return %d }\n", commit),
			}
		}
		if projects[apart[name]] == nil {
			projects[apart[name]] = map[string]thirtyCommits{}
		}
		projects[apart[name]][in[name]] = thirtyCommits{
			first: together(change(-1), map[string]string{
				"dep/dep.go":  "package dep\n\ntype S struct{ B int }\n\nfunc (S) All() []S { return nil }\n",
				"hub/left.go": "package hub\n\nfunc left() {}\n",
				"w/w.go":      "package w\n\nimport \"example.com/shop/hub\"\n\nfunc f() { " + test.write + " }\n",
			}, test.more),
			change:   change,
			settings: map[bool]string{true: "[analysis]\nexclude = ['" + test.excluded + "']\n"}[test.excluded != ""],
		}
	}
	got := map[string]*analysis.Analysis{}
	for of, each := range projects {
		got[of] = run(t, analysis.Options{Path: repositoryOfProjects(t, each), AllIssues: true})
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) { wantOfWriteIn(t, got[apart[name]], in[name], test.is, test.says) })
	}
}
