package output

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

func TestAScoreIsRoundedToAnEndOfTheScaleOnlyWhenItIsThere(t *testing.T) {
	for score, want := range map[float64]string{
		0: "0.00", 0.0001: "0.01", 0.004: "0.01", 0.375: "0.38", 0.816: "0.82",
		0.994: "0.99", 0.9951: "0.99", 0.998: "0.99", 0.99999: "0.99", 1: "1.00",
	} {
		if got := scoreText(score); got != want {
			t.Errorf("the score %v is shown as %s, want %s", score, got, want)
		}
	}
}

func TestEveryTextRoundsAScoreInTheSameWay(t *testing.T) {
	for score, want := range map[float64]string{0.004: "0.01", 0.998: "0.99", 1: "1.00"} {
		issue := balance.Issue{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: "a", Target: "b", Score: score}
		summary := Summary{Project: shop(), Report: balance.Report{Score: score, Issues: []balance.Issue{issue}}}
		for name, text := range map[string]string{
			"the summary": written(t, summary),
			"the gate":    written(t, Gate{Summary: summary}),
			"the report":  written(t, Report{Summary: summary}),
		} {
			if !strings.Contains(text, "Balance Score (mean of the couplings): "+want+"/1.00") && !strings.Contains(text, "| Balance Score (mean of the couplings) | "+want+"/1.00 |") {
				t.Errorf("with the score %v, %s is\n%s\nwant in it the balance score %s", score, name, text, want)
			}
		}
		expect(t, Report{Summary: summary}, "- **Balance Score**: "+want+"\n")
	}
}

func TestADocumentRoundsAScoreToAnEndOfTheScaleOnlyWhenItIsThere(t *testing.T) {
	for score, want := range map[float64]string{
		1: "1", 0.99996: "0.9999", 0.99994: "0.9999", 0.5: "0.5", 0.12345: "0.1235", 0.00004: "0.0001", 0: "0",
		66.666666: "66.6667", // a percentage is a number of a document too
	} {
		got, err := json.Marshal(rounded(score))

		if err != nil || string(got) != want {
			t.Errorf("in a document %v is %s (error %v), want %s", score, got, err, want)
		}
	}

	report := balance.Report{Score: 0.99996}
	document := JSON{Summary: Summary{Project: shop(), Report: report}}
	if text := written(t, document.Summary); !strings.Contains(text, "| Balance Score (mean of the couplings): 0.99/1.00 |") {
		t.Errorf("the summary is\n%s\nwant its score below 1", text)
	}
	if text := written(t, document); !strings.Contains(text, "\"health_score\": 0.9999,\n") {
		t.Errorf("the document is\n%s\nwant its score below 1, as the one of the summary", text)
	}
}
