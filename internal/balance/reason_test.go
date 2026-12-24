package balance

import "testing"

func TestWithNoIssueThatCountsTheReasonIsTheNumberOfInternalCouplings(t *testing.T) {
	diagnostics := []Issue{
		{Kind: AccidentalVolatility, Severity: Medium, Source: a, Target: a},
		{Kind: AccidentalVolatility, Severity: Medium, Source: b, Target: b},
	}
	for _, test := range []struct {
		internal int
		found    []Issue
		want     string
	}{
		{0, nil, "0 internal couplings: too little data to certify balance; grade capped at B."},
		{1, nil, "1 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B."},
		{9, nil, "9 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B."},
		{10, nil, "No surfaced coupling issues across 10 internal coupling(s); grade reflects low issue density."},
		{0, diagnostics, "0 internal couplings: too little data to certify balance; grade capped at B. " +
			"2 diagnostic(s) reported but not graded."},
		{9, diagnostics, "9 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B. " +
			"2 diagnostic(s) reported but not graded."},
		{12, diagnostics, "No surfaced coupling issues across 12 internal coupling(s); grade reflects low issue density. " +
			"2 diagnostic(s) reported but not graded."},
		{12, []Issue{{Kind: PrimitiveObsession, Severity: Low, Source: a, Target: a}},
			"No surfaced coupling issues across 12 internal coupling(s); grade reflects low issue density."},
	} {
		if got := NewReport(projectWith(test.internal), test.found, false).Reason.Summary; got != test.want {
			t.Errorf("with %d internal couplings and %v, the reason is\n%q, want\n%q", test.internal, test.found, got, test.want)
		}
	}
}
