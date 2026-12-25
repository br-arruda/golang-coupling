package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func TestTheDocumentHasItsFieldsInOneOrderAndIsIndented(t *testing.T) {
	text := written(t, documentOfShop())

	decoder := json.NewDecoder(strings.NewReader(text))
	var fields []string
	for depth := 0; ; {
		token, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		if token == json.Delim('{') {
			depth++
			continue
		}
		if token == json.Delim('}') {
			break
		}
		fields = append(fields, token.(string))
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"schema_version", "analyzer_version", "scoring_version", "summary", "grade_rationale", "analysis_manifest", "history",
		"external_dependencies", "issues", "temporal_couplings", "packages", "hotspots",
	}
	if !slices.Equal(fields, want) {
		t.Errorf("the fields are %q, want %q", fields, want)
	}
	start := "{\n  \"schema_version\": 1,\n  \"analyzer_version\": \"1.2.3\",\n  \"scoring_version\": \"1\",\n  \"summary\": {\n    \"health_grade\": \"D\",\n"
	if !strings.HasPrefix(text, start) || !strings.HasSuffix(text, "\n}\n") {
		t.Errorf("the document is\n%s\nwant it to start with\n%s\nand to end with a line break", text, start)
	}
}

func TestTheDocumentIsTheSameOnEveryRun(t *testing.T) {
	want := written(t, documentOfShop())
	// Each project is made anew, as the order of its maps changes from one to the next.
	for range 20 {
		if got := written(t, documentOfShop()); got != want {
			t.Fatalf("the document is\n%s\nand it was\n%s", got, want)
		}
	}
}

func TestTheDocumentCountsThePackagesTheCouplingsAndTheIssues(t *testing.T) {
	wantField(t, documentOfShop(), "summary", `{"health_grade":"D","health_score":0.7778,"total_packages":8,
		"total_couplings":11,"internal_couplings":9,"external_couplings":2,
		"critical_issues":0,"high_issues":2,"medium_issues":2,"low_issues":1}`)
}

func TestTheDocumentExplainsTheGrade(t *testing.T) {
	document := documentOfShop()
	document.Report.Reason.Summary = "Because of that."
	wantField(t, document, "grade_rationale", `{"summary":"Because of that.","dominant_dimension":"volatility","top_issue_types":[
		{"issue_type":"Cascading Change Risk","count":1,"highest_severity":"High"},
		{"issue_type":"Global Complexity","count":1,"highest_severity":"High"}],
		"note":"Volatility/churn contributes through 1 issue(s), plus 2 diagnostic(s) reported but not graded.",
		"issues_at_worst_case":1}`)

	project := coupling.NewProject(module)
	capped := JSON{Summary: Summary{Project: project, Report: balance.NewReport(project, nil, balance.History{Read: true, Cut: true}, true)}}
	const cap = "0 internal couplings: too little data to certify balance; grade capped at B."
	wantField(t, capped, "grade_rationale", `{"summary":"`+cap+`","top_issue_types":[],"issues_at_worst_case":0,"grade_cap":"`+cap+`"}`)
}

func TestTheDocumentTellsAllThatWasNotLookedAt(t *testing.T) {
	document := documentOfShop()
	document.Manifest = manifest.Manifest{
		BlindSpots: []manifest.BlindSpot{{Name: "teams", Description: "Teams → are not <known> & seen."}, {Name: "timing", Description: "Nor is time."}},
		Notes:      []manifest.Note{{Name: "type-errors", Text: "One has errors."}},
	}
	wantField(t, document, "analysis_manifest", `{"blind_spots":[
		{"area":"teams","description":"Teams → are not <known> & seen."},{"area":"timing","description":"Nor is time."}],
		"notes":[{"area":"type-errors","description":"One has errors."}]}`)
	document.Manifest = manifest.Manifest{}
	wantField(t, document, "analysis_manifest", `{"blind_spots":[],"notes":[]}`)
}

func TestTheDocumentSaysHowMuchOfTheHistoryWasRead(t *testing.T) {
	document := documentOfShop()
	for _, test := range []struct {
		history balance.History
		want    string
	}{
		{balance.History{Read: true, Months: 6, Counted: 40, Wide: 3},
			`{"was_read":true,"months":6,"is_cut":false,"counted_commits":40,"wide_commits":3}`},
		{balance.History{Read: true, Months: 1, Cut: true}, `{"was_read":true,"months":1,"is_cut":true,"counted_commits":0,"wide_commits":0}`},
		{balance.History{Months: 6}, `{"was_read":false}`},
	} {
		document.History = test.history

		wantField(t, document, "history", test.want)
	}
}

func TestADocumentThatCannotBeWrittenIsAnError(t *testing.T) {
	full := errors.New("no space left")

	if err := documentOfShop().Write(brokenWriter{full}); !errors.Is(err, full) {
		t.Errorf("the error is %v, want %v", err, full)
	}
}

func documentOfShop() JSON {
	project := shop()
	return JSON{
		Summary: Summary{Name: "shop", Project: project, Report: balance.NewReport(project, issuesOfShop(project), balance.History{Read: true, Cut: true}, true)},
		Version: "1.2.3", CoChanges: togetherInShop,
	}
}

// field is the value of one of the fields of the document, on one line and with no space between its parts.
func field(t *testing.T, document JSON, name string) string {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(written(t, document)), &fields); err != nil {
		t.Fatal(err)
	}
	return onOneLine(t, string(fields[name]))
}

func wantField(t *testing.T, document JSON, name, want string) {
	t.Helper()
	if got, want := field(t, document, name), onOneLine(t, want); got != want {
		t.Errorf("the field %s is\n%s\nwant\n%s", name, got, want)
	}
}

func onOneLine(t *testing.T, text string) string {
	t.Helper()
	var line bytes.Buffer
	if err := json.Compact(&line, []byte(text)); err != nil {
		t.Fatalf("%v in %s", err, text)
	}
	return line.String()
}

func TestADocumentEscapesWhatIsNotReadAsItIsAndKeepsItsValue(t *testing.T) {
	const name = "é 日本\u00a0😀 \x1b\x7f\u009b\u200b\u202e\U000e0041\n<b>"
	var text strings.Builder
	if err := writeIndented(&text, []string{name}); err != nil {
		t.Fatal(err)
	}

	want := "[\n  \"é 日本\u00a0😀 \\u001b\\u007f\\u009b\\u200b\\u202e\\udb40\\udc41\\n<b>\"\n]\n"
	if text.String() != want {
		t.Errorf("the document is\n%q\nwant\n%q", text.String(), want)
	}
	var got []string
	if err := json.Unmarshal([]byte(text.String()), &got); err != nil || len(got) != 1 || got[0] != name {
		t.Errorf("a program reads %q (%v), want %q", got, err, name)
	}
}

// The text names the first five, and a document each one: for the manifest, for the notes of a baseline and for the points of a series.
func TestADocumentHasEveryNameOfANoteThatIsCut(t *testing.T) {
	names := []string{"a", "b", "c", "d", "e", "f"}
	unseen := manifest.New(manifest.Facts{TestSupport: names, NoHistory: manifest.TurnedOff})
	const want = `,"names":["a","b","c","d","e","f"]}`
	document := documentOfShop()
	document.Baseline = &Baseline{Project: analyzed(module), Manifest: unseen}

	if got := field(t, document, "diff"); strings.Count(got, `"names"`) != 1 || !strings.Contains(got, want) {
		t.Errorf("the notes of the baseline are\n%s\nwant in them, once\n%s", got, want)
	}

	document.Manifest, document.Baseline = unseen, nil
	if got := field(t, document, "analysis_manifest"); strings.Count(got, `"names"`) != 1 || !strings.Contains(got, want) {
		t.Errorf("the notes are\n%s\nwant in them, once\n%s", got, want)
	}
}
