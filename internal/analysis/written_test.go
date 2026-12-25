package analysis_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

// In each project one package writes a variable of the hub, and thirty commits change something.
func TestAWriteIsWeighedByTheTypesOfItsPathToo(t *testing.T) {
	t.Parallel()
	const (
		window = " of the window, the wide ones included, changed "
		itself = "the type or the initial value of the variable"
		ofHub  = "(high volatility of example.com/shop/hub, commits in the window of the history: 30"
		low    = ": its volatility is Low, which neutralizes the distance)."

		leftOut = "[analysis]\nexclude = ['hub/type.go']\n"
		untold  = "; nothing tells every type that the write goes through, so the two packages weigh it)."
	)
	number := func(commit int) string { return []string{"int", "int64"}[(commit+2)%2] }
	file := func(name, text string) func(int) map[string]string {
		return func(commit int) map[string]string {
			return map[string]string{name: "package " + filepath.Dir(name) + "\n\n" + strings.ReplaceAll(text, "NUMBER", number(commit)) + "\n"}
		}
	}
	hub := func(text string) func(int) map[string]string { return file("hub/hub.go", text) }
	// The variable is in a file that changes only inside, and its type in another one.
	apart := func(variable, of string) func(int) map[string]string {
		return func(commit int) map[string]string {
			return together(file("hub/hub.go", variable+fmt.Sprintf("\n\nvar inside = %d", commit))(commit), file("hub/type.go", of)(commit))
		}
	}
	far := func(from, to int) func(int) map[string]string { // the commits from one to the other change the type of the other package
		return func(commit int) map[string]string {
			return map[string]string{
				"hub/hub.go": fmt.Sprintf("package hub\n\nimport \"example.com/shop/far\"\n\nvar X = far.F{B: %d}\n", min(commit, 3)),
				"far/far.go": fmt.Sprintf("package far\n\ntype F struct{ B int; A [%d]int }\n\nvar inside = %d\n", max(from, min(commit, to)), commit),
			}
		}
	}
	fromFar := func(text string) func(int) map[string]string { // seven commits change it
		return func(commit int) map[string]string {
			return map[string]string{
				"hub/hub.go": "package hub\n\nimport \"example.com/shop/far\"\n\nvar X = far.New()\n",
				"far/far.go": fmt.Sprintf("package far\n\n"+text+"\n\nvar inside = %d\n", max(1, min(commit, 8)), commit),
			}
		}
	}
	const farWritten = "the type or the initial value of the variable, or the type example.com/shop/far.F, which this write depends on"
	cases := map[string]struct {
		write, settings string
		change          func(commit int) map[string]string
		is              balance.Severity
		says            string
	}{
		"a field of a type with a name": {"hub.X.B = 2", "", hub("type S struct{ B NUMBER }\n\nvar X S"),
			balance.High, ofHub + "; 30 commits of the window changed the type S, which this write depends on)."},
		"a field of a type with no name": {"hub.X.B = 2", "", hub("var X struct{ B NUMBER }"),
			balance.High, ofHub + "; 30 commits of the window changed " + itself + ")."},
		"a field of a type that does not change": {"hub.X.B = 2", "", hub("type S struct{ B int }\n\nvar X S\n\ntype T struct{ C NUMBER }"),
			balance.Low, "(no commit" + window + itself + ", nor the type S, which this write depends on" + low},
		"the whole variable": {"hub.X = hub.S{}", "", hub("type S struct{ B NUMBER }\n\nvar X S"),
			balance.High, ofHub + "; 30 commits of the window changed the type S, which this write depends on)."},
		"through four types": {"hub.X.A.B.C.D = 2", "", hub("type S struct{ A T }\ntype T struct{ B U }\ntype U struct{ C V }\ntype V struct{ D NUMBER }\n\nvar X S\n\nvar Y V"),
			balance.High, ofHub + "; 30 commits of the window changed the type V, which this write depends on)."},
		"through four types that do not change": {"hub.X.A.B.C.D, hub.Y = 2, hub.V{}", "",
			hub("type S struct{ A T }\ntype T struct{ B U }\ntype U struct{ C V }\ntype V struct{ D int }\n\nvar X S\n\nvar Y V\n\ntype W NUMBER"),
			balance.Low, "(no commit" + window + "the type or the initial value of any of the 2 variables, nor the types S, T, U and 1 more, " +
				"which these writes depend on: their volatility is Low, which neutralizes the distance)."},
		"a type from outside the project": {"hub.X.B = 2", "", func(commit int) map[string]string {
			return map[string]string{"hub/hub.go": fmt.Sprintf("package hub\n\nimport \"example.org/outside\"\n\nvar X outside.T\n\nvar Y = %d\n", commit)}
		}, balance.Low, "(no commit" + window + itself + low},

		"a type of another package, which 7 commits changed, 2 of them with the variable, that 4 changed": {"hub.X.B = 2", "", far(1, 8),
			balance.Medium, "(9 commits" + window + farWritten + ": its volatility is Medium, so the severity is Medium at most)."},
		"a type of another package that the project declares volatile": {"hub.X.B = 2", "[subdomains]\ncore = ['far']\n", far(3, 3),
			balance.High, "(high volatility of example.com/shop/far, which has the type F that the write depends on, Core subdomain; 4 commits of the window changed " + itself + ")."},
		"a type of another package that the project declares stable": {"hub.X.B = 2", "[subdomains]\ngeneric = ['far']\n", far(3, 28),
			balance.Low, "(low volatility neutralizes the distance; 4 commits of the window changed " + itself + ")."},

		"a type of another package, with the hub declared stable": {"hub.X.B = 2", "[subdomains]\ngeneric = ['hub']\n", far(3, 28),
			balance.Medium, "(25 commits" + window + "the type example.com/shop/far.F, which this write depends on: its volatility is Medium, so the severity is Medium at most)."},
		"a type of another package that does not change, with the hub declared stable": {"hub.X.B = 2", "[subdomains]\ngeneric = ['hub']\n", far(3, 3),
			balance.Low, "(low volatility neutralizes the distance)."},
		"a type of the hub, with the hub declared stable": {"hub.X.B = 2", "[subdomains]\ngeneric = ['hub']\n", hub("type S struct{ B NUMBER }\n\nvar X S"),
			balance.Low, "(low volatility neutralizes the distance)."},
		"a type of another package, with the hub declared volatile": {"hub.X.B = 2", "[subdomains]\ncore = ['hub']\n", far(3, 28),
			balance.High, "(high volatility of example.com/shop/hub, Core subdomain; 25 commits of the window changed the type example.com/shop/far.F, which this write depends on)."},
		"a type of another package that is declared volatile, with the hub declared stable": {"hub.X.B = 2", "[subdomains]\ngeneric = ['hub']\ncore = ['far']\n", far(3, 28),
			balance.High, "(high volatility of example.com/shop/far, which has the type F that the write depends on, Core subdomain)."},

		"a type in a file that was not read": {"hub.X.B = 2", leftOut, apart("var X S", "type S struct{ B NUMBER }"),
			balance.High, ofHub + "; 30 commits of the window may have changed the variable, as a type that the variable rests on was not found in what was read" + untold},
		"a type that does not change, in a file that was not read": {"hub.X.B = 2", leftOut, apart("var X S", "type S struct{ B int }"),
			balance.High, ofHub + untold},
		"a variable and its type in a file that was not read": {"hub.X.B = 2", leftOut, apart("", "type S struct{ B NUMBER }\n\nvar X S"),
			balance.High, ofHub + "; 30 commits of the window may have changed the variable, as 1 name that others use of the other package was not found in what was read" + untold},
		"a variable of a type of Go in a file that was not read": {"hub.X = 2", leftOut, apart("", "type S struct{ B NUMBER }\n\nvar X struct{ B int }"),
			balance.High, ofHub + untold},
		"a type of another package in a file that was not read": {"hub.X.B = 2", "[analysis]\nexclude = ['far/far.go']\n", far(3, 28),
			balance.High, "(29 commits" + window + farWritten + ": its volatility is High, so the severity is not lowered" + untold},

		"a field that is no type argument": {"hub.X.C = 2", "", hub("type T struct{ N NUMBER }\n\ntype Box[V any] struct{ In V; C int }\n\nvar X Box[T]"),
			balance.Low, "(no commit" + window + itself + ", nor the type Box, which this write depends on" + low},
		"a field that is a type argument": {"hub.X.In.N = 2", "", hub("type T struct{ N NUMBER }\n\ntype Box[V any] struct{ In V; C int }\n\nvar X Box[T]"),
			balance.High, ofHub + "; 30 commits of the window changed the type T, which this write depends on)."},
		"a whole variable of a generic type": {"hub.X = hub.Box[hub.T]{}", "", hub("type T struct{ N NUMBER }\n\ntype Box[V any] struct{ In V; C int }\n\nvar X Box[T]"),
			balance.High, ofHub + "; 30 commits of the window changed the type T, which this write depends on)."},
		"an element of a map, by its key": {"hub.X[hub.K{}].C = 2", "", hub("type K struct{ N NUMBER }\n\ntype S struct{ C int }\n\nvar X map[K]*S"),
			balance.High, ofHub + "; 30 commits of the window changed the type K, which this write depends on)."},
		"an array with a length from outside the project": {"hub.X[0].N = 2", "", func(commit int) map[string]string {
			return map[string]string{"hub/hub.go": "package hub\n\nimport \"example.org/outside\"\n\ntype T struct{ N " + number(commit) + " }\n\nvar X [outside.N]T\n"}
		}, balance.High, ofHub + "; 30 commits of the window changed the type T, which this write depends on)."},

		"a function that gives the variable": {"hub.X = nil", "", hub("func New() *NUMBER { return nil }\n\nvar X = New()"),
			balance.High, ofHub + "; 30 commits of the window changed the function New, which the variable is set from)."},
		"a function that is not exported": {"hub.X = nil", "", hub("func build() *NUMBER { return nil }\n\nvar X = build()"),
			balance.High, ofHub + "; 30 commits of the window changed the function build, which the variable is set from)."},
		"a function that changes only inside": {"hub.X = nil", "", hub("func build() *int { var _ NUMBER; return nil }\n\nvar X = build()"),
			balance.Low, "(no commit" + window + itself + ", nor the function build, which the variable is set from" + low},
		"a method": {"hub.X = nil", "", hub("type S struct{}\n\nfunc (S) Do() *NUMBER { return nil }\n\nvar X = S{}.Do()"),
			balance.High, ofHub + "; 30 commits of the window changed the method S.Do, which the variable is set from)."},
		"a function and the type that it gives": {"hub.X.B = 2", "", hub("type S struct{ B NUMBER }\n\nfunc New(NUMBER) *S { return nil }\n\nvar X = New(0)"),
			balance.High, ofHub + "; 30 commits of the window changed the type S, which this write depends on, or the function New, which the variable is set from)."},
		"a function and a type that do not change": {"hub.X.B, hub.Y = 2, 2", "", hub("type S struct{ B int }\n\nfunc New() *S { return nil }\n\nvar X = New()\n\nvar y = 1\n\nvar Y = y\n\ntype T NUMBER"),
			balance.Low, "(no commit" + window + "the type or the initial value of any of the 2 variables, nor the type S, which these writes depend on, " +
				"nor the function New and the variable y, which the variables are set from: their volatility is Low, which neutralizes the distance)."},
		"a function of another package": {"hub.X = nil", "", fromFar("func New() *[%d]int { return nil }"),
			balance.Medium, "(7 commits" + window + "the function example.com/shop/far.New, which the variable is set from: its volatility is Medium, so the severity is Medium at most)."},
		"a function of another package that the project declares volatile": {"hub.X = nil", "[subdomains]\ncore = ['far']\n", fromFar("func New() *[%d]int { return nil }"),
			balance.High, "(high volatility of example.com/shop/far, which has the function New that the write depends on, Core subdomain)."},
		"a function of another package in a file that was not read": {"hub.X = nil", "[analysis]\nexclude = ['far/far.go']\n", fromFar("func New() *[%d]int { return nil }"),
			balance.Medium, "(7 commits" + window + "the declaration example.com/shop/far.New, which the variable is set from: its volatility is Medium, so the severity is Medium at most" + untold},
		"a function in a file that was not read": {"hub.X = nil", leftOut, apart("var X = New()", "func New() *NUMBER { return nil }"),
			balance.High, ofHub + "; 30 commits of the window may have changed the variable, as a type that the variable rests on was not found in what was read" + untold},
		"a function that is not exported, in versions that cannot be parsed": {"hub.X = nil", "", func(commit int) map[string]string {
			broken := map[bool]string{true: "\n\nvar = 1"}[commit >= 0 && commit%2 == 0]
			return map[string]string{
				"hub/hub.go":   fmt.Sprintf("package hub\n\nvar X = build()\n\nvar inside = %d\n", commit),
				"hub/build.go": "package hub\n\nfunc build() *int { return nil }" + broken + "\n",
			}
		}, balance.High, ofHub + "; 30 commits of the window may have changed the variable, or the function build, which the variable is set from, as a version of a file could not be parsed)."},
		"a function from outside the project": {"hub.X = nil", "", hub("import \"example.org/outside\"\n\nvar X = outside.New()\n\nfunc New(NUMBER) {}"),
			balance.Low, "(no commit" + window + itself + low},
	}
	directories, projects := inDirectories(cases), map[string]thirtyCommits{}
	for name, test := range cases {
		writer := map[string]string{"far/doc.go": "package far\n", "w/w.go": "package w\n\nimport \"example.com/shop/hub\"\n\nfunc f() { " + test.write + " }\n"}
		projects[directories[name]] = thirtyCommits{together(test.change(-1), writer), test.change, test.settings}
	}

	got := run(t, analysis.Options{Path: repositoryOfProjects(t, projects), AllIssues: true})

	for name, test := range cases {
		t.Run(name, func(t *testing.T) { wantOfWriteIn(t, got, directories[name], test.is, test.says) })
	}
}

// wantOfWrite fails unless the issue of the package w, which writes a variable of the hub, is this one.
func wantOfWrite(t *testing.T, got *analysis.Analysis, is balance.Severity, says string) {
	t.Helper()
	wantOfWriteIn(t, got, "", is, says)
}

// wantOfWriteIn is wantOfWrite for the project in one directory of a repository of many, of which the same is said as of one alone.
func wantOfWriteIn(t *testing.T, got *analysis.Analysis, directory string, is balance.Severity, says string) {
	t.Helper()
	at := slices.IndexFunc(got.Report.Issues, func(issue balance.Issue) bool {
		return (issue.Kind == balance.GlobalComplexity || issue.Kind == balance.CascadingChangeRisk) && strings.HasSuffix(issue.Source, "/w") && strings.Contains(issue.Source, directory)
	})
	if at < 0 {
		t.Fatalf("there is no issue of the write among %+v", got.Report.Issues)
	}
	issue := got.Report.Issues[at]
	if directory != "" {
		issue.Description = strings.ReplaceAll(issue.Description, directory+"/", "")
	}
	if issue.Severity != is || !strings.HasSuffix(issue.Description, says) {
		t.Errorf("the issue is %s and says\n%q, want a %s one that ends with\n%q", issue.Severity, issue.Description, is, says)
	}
}

// The hub has only a variable, which nothing changes. What thirty commits change is in the package dep, in a file or in all of
// it that is not read, and the write goes through a type of it or not.
func TestAWriteThroughAPackageThatWasNotReadIsNotTakenAsStable(t *testing.T) {
	t.Parallel()
	const (
		untold = "nothing tells every type that the write goes through, so the two packages weigh it)."
		ofS    = "(30 commits of the window, the wide ones included, changed the type example.com/shop/dep.S, which this write depends on: its volatility is High, so the severity is not lowered; " + untold
		stable = "(no commit of the window, the wide ones included, changed the type or the initial value of the variable: its volatility is Low, which neutralizes the distance)."
	)
	hub := func(text string) string {
		return "package hub\n\nimport \"example.com/shop/dep\"\n\nvar _ dep.Kept\n\n" + text + "\n"
	}
	dep := func(commit int) string {
		return fmt.Sprintf("package dep\n\ntype S struct{ B int; A [%d]int }\n\ntype Kept struct{ B int }\n\nfunc New() *S { return nil }\n", commit+2)
	}
	other := func(write string) string {
		return "package v\n\nimport \"example.com/shop/hub\"\n\nfunc f() { " + write + " }\n"
	}
	gone := func(commit int) map[string]string {
		return map[string]string{"dep/dep.go": dep(1), "hub/gone.go": fmt.Sprintf("package hub\n\ntype Gone struct{ B int; A [%d]int }\n\nfunc New() *Gone { return nil }\n", commit+2)}
	}
	const unread = "[analysis]\nexclude = ['dep/**']\n"
	cases := map[string]struct {
		hub, write, settings string
		files                func(commit int) map[string]string // those of dep, its only file for nil
		is                   balance.Severity
		says                 string
	}{
		"left out":                           {hub("var X dep.S"), "hub.X.B = 2", unread, nil, balance.High, ofS},
		"left out, and written whole":        {hub("var X *dep.S"), "hub.X = nil", unread, nil, balance.High, ofS},
		"left out, by another name":          {strings.Replace(hub("var X other.S\n\nvar _ other.Kept"), "import ", "import other ", 1), "hub.X.B = 2", unread, nil, balance.High, ofS},
		"left out, imported with a dot":      {"package hub\n\nimport . \"example.com/shop/dep\"\n\nvar X S\n", "hub.X.B = 2", unread, nil, balance.High, ofS},
		"left out, in a field":               {hub("type T struct{ In dep.S }\n\nvar X T"), "hub.X.In.B = 2", unread, nil, balance.High, strings.TrimPrefix(ofS, "(")},
		"left out, in what is embedded":      {hub("type T struct{ *dep.S }\n\nvar X T"), "hub.X.B = 2", unread, nil, balance.High, ofS},
		"left out, in an element":            {hub("var X map[string][]*dep.S"), "hub.X[\"a\"][0].B = 2", unread, nil, balance.High, ofS},
		"left out, in an alias":              {hub("type T = dep.S\n\nvar X T"), "hub.X.B = 2", unread, nil, balance.High, ofS},
		"left out, in a type argument":       {hub("type Box[V any] struct{ In V }\n\nvar X Box[dep.S]"), "hub.X.In.B = 2", unread, nil, balance.High, ofS},
		"left out, by a function of the hub": {hub("func New() (*dep.S, error) { return nil, nil }\n\nvar X, _ = New()"), "hub.X.B = 2", unread, nil, balance.High, "changed the type example.com/shop/dep.S, which this write depends on: its volatility is High, so the severity is not lowered; " + untold},
		"left out, by a method of an interface of the hub": {hub("type I interface{ Make() *dep.S }\n\nvar doer I\n\nvar X = doer.Make()"), "hub.X.B = 2", unread, nil, balance.High,
			"changed the type example.com/shop/dep.S, which this write depends on: its volatility is High, so the severity is not lowered; " + untold},
		"left out, in a generated file of the hub": {"// Code generated by x. DO NOT EDIT.\n\n" + hub("var X dep.S"), "hub.X.B = 2", unread, nil, balance.High, ofS},
		"left out, and not on the way":             {hub("type T struct{ In dep.S; C int }\n\nvar X T"), "hub.X.C = 2", unread, nil, balance.Low, stableOf("T")},
		"left out, in a type argument that is not on the way, of which the check of Go does not tell": {hub("type Box[V any] struct{ In V; C int }\n\nvar X Box[dep.S]"), "hub.X.C = 2", unread, nil, balance.High, ofS},
		"left out, of which another type changes only": {hub("var X dep.Kept"), "hub.X.B = 2", unread, nil, balance.Low,
			"(low volatility neutralizes the distance; " + untold},
		"left out, beside a type from outside that is written": {hub("var X outside.T"), "hub.X.B = 2", unread, nil, balance.Low, stable},
		"left out, and declared volatile": {hub("var X dep.Kept"), "hub.X.B = 2", unread + "[subdomains]\ncore = ['dep']\n", nil, balance.High,
			"(high volatility of example.com/shop/dep, which has the type Kept that the write depends on, Core subdomain; " + untold},
		"behind a tag": {hub("var X dep.S"), "hub.X.B = 2", "", func(commit int) map[string]string {
			return map[string]string{"dep/dep.go": "//go:build enterprise\n\n" + dep(commit)}
		}, balance.High, ofS},
		"absent from the disk": {hub("var X dep.S"), "hub.X.B = 2", "", func(commit int) map[string]string {
			return map[string]string{"dep/dep.go": dep(commit)}
		}, balance.High, ofS},
		"absent from the disk, of a module that a go.mod puts there": {strings.ReplaceAll(hub("var X dep.S"), "example.com/shop/dep", "example.com/dep/in"), "hub.X.B = 2", "", func(commit int) map[string]string {
			return map[string]string{"dep/in/dep.go": dep(commit), "dep/go.mod": "module example.com/dep\n", "go.mod": "module example.com/shop\n\nreplace example.com/dep => ./dep\n"}
		}, balance.High, strings.ReplaceAll(ofS, "example.com/shop/dep", "example.com/dep/in")},
		"left out in part": {hub("var X dep.S"), "hub.X.B = 2", "[analysis]\nexclude = ['dep/dep.go']\n", func(commit int) map[string]string {
			return map[string]string{"dep/dep.go": dep(commit), "dep/more.go": "package dep\n"}
		}, balance.High, ofS},
		"left out in part, in a generated file of the hub": {"// Code generated by x. DO NOT EDIT.\n\n" + hub("var X dep.S"), "hub.X.B = 2", "[analysis]\nexclude = ['dep/dep.go']\n", func(commit int) map[string]string {
			return map[string]string{"dep/dep.go": dep(commit), "dep/more.go": "package dep\n"}
		}, balance.High, ofS},
		"left out in part, and on the way of another writer only": {hub("var X dep.In"), "hub.X.C = 2", "[analysis]\nexclude = ['dep/dep.go']\n", func(commit int) map[string]string {
			return map[string]string{"dep/dep.go": dep(commit), "dep/more.go": "package dep\n\ntype In struct{ S S; C int }\n", "v/v.go": other("hub.X.S.B = 2")}
		}, balance.Low, "nor the type example.com/shop/dep.In, which this write depends on: its volatility is Low, which neutralizes the distance)."},
		"left out in part, and on the way of a type that was read": {hub("var X dep.In"), "hub.X.S.B = 2", "[analysis]\nexclude = ['dep/dep.go']\n", func(commit int) map[string]string {
			return map[string]string{"dep/dep.go": dep(commit), "dep/more.go": "package dep\n\ntype In struct{ S S; C int }\n"}
		}, balance.High, "may have changed the type or the initial value of the variable, or the type example.com/shop/dep.In, which this write depends on, as a type that example.com/shop/dep.In rests on was not found in what was read: its volatility is High, so the severity is not lowered; " + untold},
		"a file of the hub, and on the way of another writer only": {hub("type S struct{ In Gone; C int }\n\nvar X S"), "hub.X.C = 2", "[analysis]\nexclude = ['hub/gone.go']\n", func(commit int) map[string]string {
			return together(gone(commit), map[string]string{"v/v.go": other("hub.X.In.B = 2")})
		}, balance.Low, stableOf("S")},
		"a file of the hub, and on the way": {hub("type S struct{ In Gone; C int }\n\nvar X S"), "hub.X.In.B = 2", "[analysis]\nexclude = ['hub/gone.go']\n", gone, balance.High,
			"30 commits of the window may have changed the variable, or the type S, which this write depends on, as a type that the variable rests on was not found in what was read; " + untold},
		"of another module": {strings.ReplaceAll(hub("var X dep.S"), "example.com/shop/dep", "example.com/dep"), "hub.X.B = 2", unread, func(commit int) map[string]string {
			return map[string]string{"dep/dep.go": dep(commit), "dep/go.mod": "module example.com/dep\n"}
		}, balance.High, strings.ReplaceAll(ofS, "example.com/shop/dep", "example.com/dep")},
		"that the history does not have": {hub("var X dep.S"), "hub.X.B = 2", unread, func(int) map[string]string {
			return map[string]string{"notes": ""}
		}, balance.Low, untold},
		"that the history does not have, in a busy hub": {hub("var X dep.S"), "hub.X.B = 2", unread, func(commit int) map[string]string {
			return map[string]string{"hub/more.go": fmt.Sprintf("package hub\n\nvar inside = %d\n", commit)}
		}, balance.High, "(high volatility of example.com/shop/hub, commits in the window of the history: 30; " + untold},
	}
	directories, projects := inDirectories(cases), map[string]thirtyCommits{}
	for name, test := range cases {
		files := test.files
		if files == nil {
			files = func(commit int) map[string]string { return map[string]string{"dep/dep.go": dep(commit)} }
		}
		if strings.Contains(test.hub, "outside.") {
			test.hub = strings.Replace(test.hub, "import ", "import \"example.org/outside\"\nimport ", 1)
		}
		writer := map[string]string{"w/w.go": "package w\n\nimport \"example.com/shop/hub\"\n\nfunc f() { " + test.write + " }\n", "hub/hub.go": test.hub}
		projects[directories[name]] = thirtyCommits{together(files(-1), writer), files, test.settings}
	}
	whole := repositoryOfProjects(t, projects)
	sparse := checkoutOf(t, whole, "--sparse")
	patterns := []string{"/*"}
	for name := range cases {
		if strings.HasPrefix(name, "absent from the disk") {
			patterns = append(patterns, "!/"+directories[name]+"/dep/")
		}
		if strings.HasPrefix(name, "that the history does not have") {
			write(t, filepath.Join(sparse, directories[name], "dep", "dep.go"), dep(1))
		}
	}
	git(t, sparse, "sparse-checkout", "init", "--no-cone") // git 2.34 takes this option of "set" for a pattern
	git(t, sparse, append([]string{"sparse-checkout", "set"}, patterns...)...)

	got := run(t, analysis.Options{Path: sparse, AllIssues: true})

	for name, test := range cases {
		t.Run(name, func(t *testing.T) { wantOfWriteIn(t, got, directories[name], test.is, test.says) })
	}
}

func stableOf(name string) string {
	return "(no commit of the window, the wide ones included, changed the type or the initial value of the variable, nor the type " + name +
		", which this write depends on: its volatility is Low, which neutralizes the distance)."
}

// Each write goes through what thirty commits change, behind something that was not read. A count of commits on what was found
// can only be a part of it, so it does not make the write stable: the two packages weigh it.
func TestAWriteWithSomethingNotFoundOnItsWayIsWeighedByThePackages(t *testing.T) {
	t.Parallel()
	const (
		untold = "nothing tells every type that the write goes through, so the two packages weigh it)."
		quiet  = "(low volatility neutralizes the distance; " + untold
		busy   = "(high volatility of example.com/shop/hub, commits in the window of the history: 30; " + untold
	)
	ofDep := func(text string) string {
		return "package hub\n\nimport \"example.com/shop/dep\"\n\n" + text + "\n"
	}
	grows := func(name string, commit int) string {
		return fmt.Sprintf("package %s\n\ntype T struct{ C int; A [%d]int }\n", name, commit+2)
	}
	depWithFar := func(commit int) map[string]string {
		return map[string]string{"far/far.go": grows("far", commit), "dep/dep.go": "package dep\n\nimport \"example.com/shop/far\"\n\ntype S struct{ In far.T }\n"}
	}
	dep := func(commit int) map[string]string { return map[string]string{"dep/dep.go": grows("dep", commit)} }
	cases := map[string]struct {
		hub, left, write, settings string // left is the text of a file of the hub
		leftOut                    string
		files                      func(commit int) map[string]string
		changed                    string
	}{
		"a type that goes on to another": {ofDep("var X dep.S"), "package hub\n", "hub.X.In.C = 2", "", "dep/**", depWithFar, "far.T"},
		"a type of a package that is declared stable, and that goes on to another": {
			ofDep("var X dep.S"), "package hub\n", "hub.X.In.C = 2", "[subdomains]\ngeneric = ['dep']\n", "dep/**", depWithFar, "far.T"},
		"the variable":                   {"package hub\n", ofDep("var X dep.T"), "hub.X.C = 2", "", "hub/left.go", dep, "dep.T"},
		"an alias":                       {"package hub\n\nvar X A\n", ofDep("type A = dep.T"), "hub.X.C = 2", "", "hub/left.go", dep, "dep.T"},
		"a function that gives the type": {"package hub\n\nvar X = New()\n", ofDep("func New() *dep.T { return nil }"), "hub.X.C = 2", "", "hub/left.go", dep, "dep.T"},
	}
	type variant struct {
		name            string
		isBusy, isWhole bool
	}
	variants, projects := map[string]variant{}, map[string]thirtyCommits{}
	for name := range cases {
		for _, isBusy := range []bool{false, true} {
			for _, isWhole := range []bool{true, false} {
				variants[fmt.Sprintf("%s, busy %t, whole %t", name, isBusy, isWhole)] = variant{name, isBusy, isWhole}
			}
		}
	}
	directories := inDirectories(variants)
	for title, each := range variants {
		test := cases[each.name]
		files := func(commit int) map[string]string {
			if each.isBusy {
				return together(test.files(commit), map[string]string{"hub/more.go": fmt.Sprintf("package hub\n\nvar inside = %d\n", commit)})
			}
			return test.files(commit)
		}
		settings := test.settings
		if !each.isWhole {
			settings = "[analysis]\nexclude = ['" + test.leftOut + "']\n\n" + settings
		}
		projects[directories[title]] = thirtyCommits{together(files(-1), map[string]string{
			"hub/hub.go": test.hub, "hub/left.go": test.left,
			"w/w.go": "package w\n\nimport \"example.com/shop/hub\"\n\nfunc f() { " + test.write + " }\n",
		}), files, settings}
	}

	got := run(t, analysis.Options{Path: repositoryOfProjects(t, projects), AllIssues: true})

	for title, each := range variants {
		t.Run(title, func(t *testing.T) {
			switch {
			case each.isWhole:
				changed := "30 commits of the window changed the type example.com/shop/" + cases[each.name].changed + ", which this write depends on"
				if !each.isBusy {
					changed = "(30 commits of the window, the wide ones included, changed the type example.com/shop/" + cases[each.name].changed +
						", which this write depends on: its volatility is High, so the severity is not lowered"
				}
				wantOfWriteIn(t, got, directories[title], balance.High, changed+").")
			case each.isBusy:
				wantOfWriteIn(t, got, directories[title], balance.High, busy)
			default:
				wantOfWriteIn(t, got, directories[title], balance.Low, quiet)
			}
		})
	}
}
