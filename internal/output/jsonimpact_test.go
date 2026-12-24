package output

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func TestTheDocumentOfAnImpactHasWhatTheTextTells(t *testing.T) {
	project := shop()
	refer(project, in("internal/order"), in("internal/order/tax"), coupling.Call)
	refer(project, in("internal/order"), in("internal/order/tax"), coupling.FieldRead)
	impact := impactOn(project, "internal/order")
	impact.Manifest = manifest.Manifest{Notes: []manifest.Note{{Name: "type-errors", Text: "One has <errors>."}}}

	got := written(t, ImpactJSON{Impact: impact, Version: "1.2.3"})

	want := `{"schema_version":1,"analyzer_version":"1.2.3","scoring_version":"1",
		"package":{"import_path":"example.com/shop/internal/order","directory":"internal/order"},
		"volatility":{"level":"High","basis":"Subdomain","history":{"commits":14,"days":9,"is_cut":true}},
		"risk_score":35,"risk_level":"LOW","risk_volatility":"High","risk_meaning":"a heuristic of the attention that a change asks for, not a probability of failure",
		"dependencies":[
			{"package":{"import_path":"example.com/shop/internal/order/tax","directory":"internal/order/tax"},"distance":"AdjacentPackage",
				"strengths":[{"strength":"Contract","count":2},{"strength":"Model","count":1}],"total_count":3},
			{"package":{"import_path":"example.com/shop/internal/store","directory":"internal/store"},"distance":"DifferentPackage",
				"strengths":[{"strength":"Functional","count":1}],"total_count":1}],
		"dependents":[
			{"package":{"import_path":"example.com/shop/internal/api","directory":"internal/api"},"distance":"DifferentPackage",
				"strengths":[{"strength":"Contract","count":1}],"total_count":1}],
		"cascading_impact":{"total_affected":2,"percentage":25,
			"second_order":[{"import_path":"example.com/shop/cmd/shop","directory":"cmd/shop"}],
			"paths":[
				{"package":{"import_path":"example.com/shop/internal/api","directory":"internal/api"},
					"path":["example.com/shop/internal/order","example.com/shop/internal/api"]},
				{"package":{"import_path":"example.com/shop/cmd/shop","directory":"cmd/shop"},
					"path":["example.com/shop/internal/order","example.com/shop/internal/api","example.com/shop/cmd/shop"]}],
			"truncated":false},
		"analysis_manifest":{"blind_spots":[],"notes":[{"area":"type-errors","description":"One has <errors>."}]}}`
	if got, want := onOneLine(t, got), onOneLine(t, want); got != want {
		t.Errorf("the document is\n%s\nwant\n%s", got, want)
	}
	if !strings.HasPrefix(got, "{\n  \"schema_version\": 1,\n") || !strings.HasSuffix(got, "\n}\n") || !strings.Contains(got, "<errors>") {
		t.Errorf("the document is\n%s\nwant it indented, with a line break at the end and with its texts as they are", got)
	}
}

func TestTheDocumentOfAnImpactSaysWhereTheSearchStopped(t *testing.T) {
	for depth, want := range map[int]string{1: `"max_depth":1,"truncated":true}`, 2: `"max_depth":2,"truncated":false}`, 0: `],"truncated":false}`} {
		impact := impactOn(shop(), "internal/order")
		impact.MaxDepth = depth

		if got := onOneLine(t, written(t, ImpactJSON{Impact: impact})); !strings.Contains(got, want) {
			t.Errorf("with a limit of %d the document is\n%s\nwant in it %s", depth, got, want)
		}
	}
}

func TestTheDocumentOfAnImpactAlwaysHasEveryPath(t *testing.T) {
	got := onOneLine(t, written(t, ImpactJSON{Impact: impactOn(hub(10, 35), "internal/store")}))

	if paths := strings.Count(got, `"path":[`); paths != 45 {
		t.Errorf("the document has %d paths, want 45:\n%s", paths, got)
	}
}

// The level of the package is then not the one that the score rests on.
func TestTheDocumentOfAnImpactTellsTheVolatilityThatItsScoreCounts(t *testing.T) {
	project, store := hub(1, 0), in("internal/store")
	project.Describe(store, coupling.Traits{
		Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 426, Days: 90}, Exports: coupling.ExportEvidence{Read: true, Commits: 4},
	})

	got := onOneLine(t, written(t, ImpactJSON{Impact: impactOn(project, "internal/store")}))

	const history = `"volatility":{"level":"High","basis":"History","history":{"commits":426,`
	if !strings.Contains(got, history) || !strings.Contains(got, `"risk_score":10,"risk_level":"LOW","risk_volatility":"Low",`) {
		t.Errorf("the document is\n%s\nwant a volatility that is High, and a score of 10 for one that is Low", got)
	}
}

func TestTheListsOfAnImpactThatAreEmptyAreNotNull(t *testing.T) {
	project := analyzed(module)
	project.AddPackage(in("alone"))

	got := onOneLine(t, written(t, ImpactJSON{Impact: impactOn(project, "alone")}))

	var document map[string]any
	if err := json.Unmarshal([]byte(got), &document); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"package":{"import_path":"example.com/shop/alone"}`, `"volatility":{"level":"Unknown","basis":"None"}`, `"risk_score":20`,
		`"dependencies":[],"dependents":[]`, `"total_affected":0,"percentage":0,"second_order":[],"paths":[]`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it %s", got, want)
		}
	}
}

func TestTheShareOfAnImpactIsAPercentageThatIsNotRoundedToAWholeNumber(t *testing.T) {
	if got, want := onOneLine(t, written(t, ImpactJSON{Impact: impactOn(hub(2, 0), "internal/store")})), `"percentage":66.6667`; !strings.Contains(got, want) {
		t.Errorf("the document is\n%s\nwant in it %s", got, want)
	}
}

func TestADocumentOfAnImpactThatCannotBeWrittenIsAnError(t *testing.T) {
	full := errors.New("no space left")

	if err := (ImpactJSON{Impact: impactOn(shop(), "internal/store")}).Write(brokenWriter{full}); !errors.Is(err, full) {
		t.Errorf("the error is %v, want %v", err, full)
	}
}
