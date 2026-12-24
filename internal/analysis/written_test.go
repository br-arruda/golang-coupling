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
