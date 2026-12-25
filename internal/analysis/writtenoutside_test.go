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
	for name, test := range map[string]struct {
		hub, write string
		excluded   string
		more       map[string]string // files that no commit changes
		is         balance.Severity
		says       string
	}{
		"a field that a type from outside gives":                                  {withHTTP, "hub.X.Addr = \"\"", "", nil, balance.Low, stable(", nor the type S, which this write depends on")},
		"a field that a type from outside gives, with a file of the hub left out": {withHTTP, "hub.X.Addr = \"\"", "hub/left.go", nil, balance.Low, stable(", nor the type S, which this write depends on")},
		"a field of a type of another version of a module": {"import \"example.com/lib\"\n\nvar X lib.T", "hub.X.N = 1", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n\ntype T struct{}\n",
		}, balance.High, untold},
		"a field in a declaration that cannot be parsed": {"import \"net/http\"\n\nvar X S\n\nvar _ http.Client", "hub.X.N = 1", "", map[string]string{
			"hub/broken.go": "package hub\n\ntype S struct {\n\tA int\n\t3\n\tN int\n}\n",
		}, balance.High, untold},
		"a field that the type does not have, with a file of the hub left out": {"type S struct{ A int }\n\nvar X S", "hub.X.N = 1", "hub/left.go", nil, balance.Low, stable(", nor the type S, which this write depends on")},
		"a field that the type does not have, with a file of another package left out": {"type S struct{ A int }\n\nvar X S", "hub.X.N = 1", "dep/dep.go", map[string]string{"dep/more.go": "package dep\n"}, balance.Low,
			stable(", nor the type S, which this write depends on")},
		"a field that a type from outside gives, to one of another version of a module": {"import \"example.com/lib\"\n\nvar X lib.T", "hub.X.Addr = \"\"", "", map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "lib/go.mod": "module example.com/lib\n", "lib/lib.go": "package lib\n\nimport \"net/http\"\n\ntype T struct{ http.Server }\n",
		}, balance.Low, stable(", nor the type example.com/lib.T, which this write depends on")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			change := func(commit int) map[string]string {
				number := []string{"int", "int64"}[(commit+2)%2]
				return map[string]string{
					"hub/hub.go":  "package hub\n\n" + strings.ReplaceAll(test.hub, "NUMBER", number) + "\n",
					"hub/busy.go": fmt.Sprintf("package hub\n\nfunc busy() int { return %d }\n", commit),
				}
			}
			repository := repositoryThatChanged(t, together(change(-1), map[string]string{
				".coupling.toml": map[bool]string{true: "[analysis]\nexclude = ['" + test.excluded + "']\n"}[test.excluded != ""],
				"dep/dep.go":     "package dep\n\ntype S struct{ B int }\n\nfunc (S) All() []S { return nil }\n",
				"hub/left.go":    "package hub\n\nfunc left() {}\n",
				"w/w.go":         "package w\n\nimport \"example.com/shop/hub\"\n\nfunc f() { " + test.write + " }\n",
			}, test.more), change)

			wantOfWrite(t, run(t, analysis.Options{Path: repository, AllIssues: true}), test.is, test.says)
		})
	}
}
