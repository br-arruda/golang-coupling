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
	const (
		window = " of the window, the wide ones included, changed "
		itself = "the type or the initial value of the variable"
		ofHub  = "(high volatility of the other package, commits in the window of the history: 30"
		low    = ": its volatility is Low, which neutralizes the distance)."

		leftOut = "[analysis]\nexclude = ['hub/type.go']\n"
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
	for name, test := range map[string]struct {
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
			balance.High, "(high volatility of the other package, Core subdomain; 25 commits of the window changed the type example.com/shop/far.F, which this write depends on)."},
		"a type of another package that is declared volatile, with the hub declared stable": {"hub.X.B = 2", "[subdomains]\ngeneric = ['hub']\ncore = ['far']\n", far(3, 28),
			balance.High, "(high volatility of example.com/shop/far, which has the type F that the write depends on, Core subdomain)."},

		"a type in a file that was not read": {"hub.X.B = 2", leftOut, apart("var X S", "type S struct{ B NUMBER }"),
			balance.High, ofHub + "; 30 commits of the window may have changed the variable, as a type that the variable rests on was not found in what was read)."},
		"a type that does not change, in a file that was not read": {"hub.X.B = 2", leftOut, apart("var X S", "type S struct{ B int }"),
			balance.Low, "(no commit" + window + itself + ", nor may have, though a type that the variable rests on was not found in what was read" + low},
		"a variable and its type in a file that was not read": {"hub.X.B = 2", leftOut, apart("", "type S struct{ B NUMBER }\n\nvar X S"),
			balance.High, ofHub + "; 30 commits of the window may have changed the variable, as 1 name that others use of the other package was not found in what was read)."},
		"a variable of a type of Go in a file that was not read": {"hub.X = 2", leftOut, apart("", "type S struct{ B NUMBER }\n\nvar X struct{ B int }"),
			balance.Low, "(no commit" + window + itself + ", nor may have, though 1 name that others use of the other package was not found in what was read" + low},
		"a type of another package in a file that was not read": {"hub.X.B = 2", "[analysis]\nexclude = ['far/far.go']\n", far(3, 28),
			balance.High, "(29 commits" + window + farWritten + ": its volatility is High, so the severity is not lowered)."},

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
			balance.Medium, "(7 commits" + window + "the declaration example.com/shop/far.New, which the variable is set from: its volatility is Medium, so the severity is Medium at most)."},
		"a function in a file that was not read": {"hub.X = nil", leftOut, apart("var X = New()", "func New() *NUMBER { return nil }"),
			balance.High, ofHub + "; 30 commits of the window may have changed the variable, as a type that the variable rests on was not found in what was read)."},
		"a function that is not exported, in versions that cannot be parsed": {"hub.X = nil", "", func(commit int) map[string]string {
			broken := map[bool]string{true: "\n\nvar = 1"}[commit >= 0 && commit%2 == 0]
			return map[string]string{
				"hub/hub.go":   fmt.Sprintf("package hub\n\nvar X = build()\n\nvar inside = %d\n", commit),
				"hub/build.go": "package hub\n\nfunc build() *int { return nil }" + broken + "\n",
			}
		}, balance.High, ofHub + "; 30 commits of the window may have changed the variable, or the function build, which the variable is set from, as a version of a file could not be parsed)."},
		"a function from outside the project": {"hub.X = nil", "", hub("import \"example.org/outside\"\n\nvar X = outside.New()\n\nfunc New(NUMBER) {}"),
			balance.Low, "(no commit" + window + itself + low},
	} {
		t.Run(name, func(t *testing.T) {
			writer := map[string]string{"w/w.go": "package w\n\nimport \"example.com/shop/hub\"\n\nfunc f() { " + test.write + " }\n"}
			repository := repositoryThatChanged(t, together(test.change(-1), writer, map[string]string{"far/doc.go": "package far\n", ".coupling.toml": test.settings}), test.change)
			got := run(t, analysis.Options{Path: repository, AllIssues: true})

			at := slices.IndexFunc(got.Report.Issues, func(issue balance.Issue) bool {
				return issue.Kind == balance.GlobalComplexity || issue.Kind == balance.CascadingChangeRisk
			})
			if at < 0 {
				t.Fatalf("there is no issue of the write among %+v", got.Report.Issues)
			}
			if issue := got.Report.Issues[at]; issue.Severity != test.is || !strings.HasSuffix(issue.Description, test.says) {
				t.Errorf("the issue is %s and says\n%q, want a %s one that ends with\n%q", issue.Severity, issue.Description, test.is, test.says)
			}
		})
	}
}
