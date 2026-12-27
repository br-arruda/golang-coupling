package output

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

func ratchetOf(comparison Comparison, failOn balance.Severity) Ratchet {
	return Ratchet{Comparison: comparison, Verdict: comparison.Baseline.Comparison.Ratchet(failOn)}
}

func TestTheRatchetTellsItsVerdictAndEachIssueThatBlocks(t *testing.T) {
	const (
		start = `Coupling Ratchet Gate
═══════════════════════════════════════════════════════════
Baseline: main (0123456789ab)
Grade: B -> C
Balance Score delta (mean of the couplings): -0.012
`
		end = `
Not Analyzed (blind spots):
Run-specific notes:
  - In both.
  - Only now.
Notes of the baseline:
  - Issues of the same kinds are told as resolved with packages that are no more (./internal/old) and as new with others that the baseline does not have (./internal/store). What these declare does not show that one is the other: a package that was renamed and written again in one change, generated code that moved and another package of the same template all look so.
  - Only then.
ℹ 0 structural blind spots not analyzed — see --blind-spots.
`
	)
	for failOn, want := range map[balance.Severity]string{
		balance.Critical: "New issues: 4 (fail-on: Critical or higher)\nWorsened issues: 1\nWorsened with no failure: 1 below Critical.\nStatus: ✅ PASSED\n",
		balance.High: `New issues: 4 (fail-on: High or higher)
Worsened issues: 1
Worsened with no failure: 1 below High.
Status: ❌ FAILED

Blocking New/Worsened Issues:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
`,
		balance.Low: `New issues: 4 (fail-on: Low or higher)
Worsened issues: 1
Worsened with no failure: 1 already Low or higher at the baseline.
Status: ❌ FAILED

Blocking New/Worsened Issues:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
  - [Medium] Global Complexity: ./internal/order → ./internal/store
  - [Low] Primitive Obsession: ./internal/order → Save: 3 of 3 parameters
  - [Low] Primitive Obsession: ./internal/order → Load: 3 of 3 parameters
`,
	} {
		if got := written(t, ratchetOf(changed(), failOn)); got != start+want+end {
			t.Errorf("the gate is\n%s\nwant\n%s", got, start+want+end)
		}
	}
}

func TestTheRatchetSaysThatADiagnosticDoesNotBlock(t *testing.T) {
	comparison := changed()
	diagnostic := balance.Issue{Kind: balance.AccidentalVolatility, Severity: balance.High, Source: in("internal/store").ImportPath}
	comparison.Baseline.Comparison.New = []balance.Issue{diagnostic}

	expect(t, ratchetOf(comparison, balance.High), "Worsened issues: 1\nOf these, 1 is a diagnostic, and no gate fails on it.\nWorsened with no failure: 1 below High.\nStatus: ✅ PASSED\n\nNot Analyzed")

	comparison.Baseline.Comparison.Worsened = []balance.Change{{Issue: diagnostic, Was: diagnostic}}

	expect(t, ratchetOf(comparison, balance.High), "Worsened issues: 1\nOf these, 2 are diagnostics, and no gate fails on them.\nStatus: ✅ PASSED\n\nNot Analyzed")
}

func TestTheRatchetTellsAnIssueThatRoseFromThoseThatOnlyGrew(t *testing.T) {
	comparison := changed()
	issue := func(severity balance.Severity, target string) balance.Issue {
		return balance.Issue{Kind: balance.HighEfferentCoupling, Severity: severity, Source: in("internal/order").ImportPath, Target: target}
	}
	comparison.Baseline.Comparison.New = nil
	comparison.Baseline.Comparison.Worsened = []balance.Change{
		{Issue: issue(balance.High, "148 dependencies"), Was: issue(balance.High, "145 dependencies")},
		{Issue: issue(balance.Medium, "32 dependencies"), Was: issue(balance.Medium, "31 dependencies")},
	}

	expect(t, ratchetOf(comparison, balance.High), "Worsened issues: 2\n"+
		"Worsened with no failure: 1 already High or higher at the baseline, 1 below High.\nStatus: ✅ PASSED\n\nNot Analyzed")

	rose := balance.Change{Issue: issue(balance.High, "61 dependencies"), Was: issue(balance.Medium, "60 dependencies")}
	comparison.Baseline.Comparison.Worsened = []balance.Change{rose}

	expect(t, ratchetOf(comparison, balance.High), "Worsened issues: 1\nStatus: ❌ FAILED\n\nBlocking New/Worsened Issues:\n"+
		"  - [High] (was Medium) High Efferent Coupling: ./internal/order → 61 dependencies (was 60)\n\nNot Analyzed")
}
