package output

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// golden is in the source, and not in a file, because git may end the lines of a file with "\r\n" on Windows.
const golden = `Balanced Coupling Analysis: shop
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Grade: D | Score: 0.44/1.00 | Packages: 7
Why this grade: Driven by 1 high/critical issue(s), led by Cascading Change Risk (1), God Package (1), Hidden Coupling (1); volatility is the largest contributor. Volatility/churn contributes through 2 issue(s).

3-Dimensional Analysis:
  Couplings:  8 between packages of the project / 1 to packages outside it, not in the shares below
  Strength:   Contract 25% / Model 50% / Functional 12% / Intrusive 12%
  Distance:   Adjacent 50% / Different 50%
  Volatility: Low 25% / Medium 12% / High 50% / Unknown 12%

Balance State:
  ✅ High Cohesion (strong+close): 1 (12%)
  ✅ Loose Coupling (weak+far): 3 (38%)
  🤔 Acceptable (strong+far or weak+close, low/medium volatility): 1 (12%)
  ❌ Global Complexity (strong+far+volatile): 1 (12%)
  🔍 Local Complexity (weak+close+volatile): 1 (12%)
  ❔ Not Classified (strong+far or weak+close, volatility unknown): 1 (12%)

Detected Issues:
  🟠 High: 1 (should fix)
  🟡 Medium: 3
  ⚪ Low: 1 not listed — see --all

Top Priorities:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
  - [Medium] High Afferent Coupling: 25 dependents → ./internal/store
  - [Medium] God Package: ./internal/store → 130 functions, 12 types

Not Analyzed (blind spots):
Run-specific notes:
  - The history was not read because it was turned off, so churn and co-change are unknown: the volatility is known only where the project declared it, and elsewhere a finding keeps its base severity.
  - 1 file does not build for linux/amd64 with cgo, so the couplings in it are unknown: internal/store/lock_windows.go.
  - The packages outside the project were not read, so references that pass through their types may be missing.
ℹ 8 structural blind spots not analyzed — see --blind-spots.
`

func TestTheWholeSummaryOfASmallProject(t *testing.T) {
	order, store := in("internal/order").ImportPath, in("internal/store").ImportPath
	found := []balance.Issue{
		{Kind: balance.GodPackage, Severity: balance.Medium, Source: store, Target: "130 functions, 12 types", Score: 0.2},
		{Kind: balance.HighAfferentCoupling, Severity: balance.Medium, Source: "25 dependents", Target: store, Score: 0.1},
		{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: order, Target: store, Score: 0.25},
		{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: order, Target: in("internal/billing").ImportPath, Score: 0.5},
		{Kind: balance.PrimitiveObsession, Severity: balance.Low, Source: order, Target: order, Score: 0.7},
	}
	facts := manifest.Facts{
		Platform: "linux/amd64 with cgo", NoHistory: manifest.TurnedOff, OutsideNotRead: true,
		NotBuilt: []string{"internal/store/lock_windows.go"},
	}
	// Each project is made anew, as the order of its maps changes from one to the next.
	for range 20 {
		project := shop()
		got := written(t, Summary{
			Name: "shop", Project: project, Report: balance.NewReport(project, found, false), Manifest: manifest.New(facts),
		})
		if got != golden {
			t.Fatalf("the summary is\n%s\nwant\n%s", got, golden)
		}
	}
}
