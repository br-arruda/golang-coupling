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
Baseline: main
Grade: B -> C
Balance Score delta: -0.012
`
		end = `
Not Analyzed (blind spots):
Run-specific notes:
  - In both.
  - Only now.
Notes of the baseline:
  - Only then.
ℹ 0 structural blind spots not analyzed — see --blind-spots.
`
	)
	for failOn, want := range map[balance.Severity]string{
		balance.Critical: "New issues: 4 (fail-on: Critical or higher)\nWorsened issues: 1\nStatus: ✅ PASSED\n",
		balance.High: `New issues: 4 (fail-on: High or higher)
Worsened issues: 1
Status: ❌ FAILED

Blocking New/Worsened Issues:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
`,
		balance.Low: `New issues: 4 (fail-on: Low or higher)
Worsened issues: 1
Status: ❌ FAILED

Blocking New/Worsened Issues:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
  - [Medium] Global Complexity: ./internal/order → ./internal/store
  - [Low] Primitive Obsession: ./internal/order → Save: 3 of 3 parameters
  - [Low] Primitive Obsession: ./internal/order → Load: 3 of 3 parameters
  - [Low] God Package: ./internal/order → 31 functions, 9 types (was 30 functions, 9 types)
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

	expect(t, ratchetOf(comparison, balance.High), "Worsened issues: 1\nOf these, 1 is a diagnostic, and no gate fails on it.\nStatus: ✅ PASSED\n\nNot Analyzed")

	comparison.Baseline.Comparison.Worsened = []balance.Change{{Issue: diagnostic, Was: diagnostic}}

	expect(t, ratchetOf(comparison, balance.High), "Worsened issues: 1\nOf these, 2 are diagnostics, and no gate fails on them.\nStatus: ✅ PASSED\n\nNot Analyzed")
}
