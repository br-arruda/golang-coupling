package balance_test

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

func TestALowIssueAndADiagnosticDoNotCountInTheGrade(t *testing.T) {
	for issue, want := range map[balance.Issue]bool{
		{Kind: balance.GlobalComplexity, Severity: balance.Medium}:     true,
		{Kind: balance.GlobalComplexity, Severity: balance.Low}:        false,
		{Kind: balance.HiddenCoupling, Severity: balance.Medium}:       false,
		{Kind: balance.AccidentalVolatility, Severity: balance.Medium}: false,
	} {
		if got := balance.CountsInGrade(issue); got != want {
			t.Errorf("%s with the severity %v counts: %t, want %t", issue.Kind, issue.Severity, got, want)
		}
	}
}
