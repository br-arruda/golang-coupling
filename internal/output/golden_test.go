package output

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// golden is in the source, and not in a file, because git may end the lines of a file with "\r\n" on Windows. A
// raw string holds no "`": its place is taken by "'".
const golden = `Balanced Coupling Analysis: shop
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Grade: D | Score: 0.53/1.00 | Packages: 8
Why this grade: Driven by 2 high/critical issue(s), led by Cascading Change Risk (1), Global Complexity (1); volatility is the largest contributor. Volatility/churn contributes through 2 issue(s), plus 1 accidental-volatility diagnostic(s) reported but not graded.

3-Dimensional Analysis:
  Couplings:  9 between packages of the project / 2 to packages outside it, not in the shares below
  Strength:   Contract 33% / Model 33% / Functional 33% / Intrusive 0%
  Distance:   Adjacent 33% / Different 67%
  Volatility: Low 33% / Medium 11% / High 33% / Unknown 22%

Balance State:
  ✅ High Cohesion (strong+close): 1 (11%)
  ✅ Loose Coupling (weak+far): 4 (44%)
  🤔 Acceptable (strong+far or weak+close, low/medium volatility): 1 (11%)
  ❌ Pain Zone (strong+far+volatile): 1 (11%)
  🔍 Local Complexity (weak+close+volatile): 1 (11%)
  ❔ Not Classified (strong+far or weak+close, volatility unknown): 1 (11%)

Detected Issues:
  🟠 High: 2 (should fix)
  🟡 Medium: 2
  ⚪ Low: 1 not listed — see --all

Top Priorities:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
  - [High] Global Complexity: ./cmd/shop → ./internal/store/sql
  - [Medium] Hidden Coupling: ./internal/billing → ./internal/order

Not Analyzed (blind spots):
Run-specific notes:
  - 1 commit of the window is at the edge of a shallow clone, so what it changed is not known, commits before it may be missing and the churn may be higher than counted; fetch the whole history with 'git fetch --unshallow', or with 'fetch-depth: 0' in the checkout of a GitHub workflow.
  - 1 file (internal/store/lock_windows.go) does not build for linux/amd64 with cgo, so the couplings in it are unknown.
  - The volatility of 3 packages (./cmd/shop, ./internal/store/memory and ./internal/store/sql) is not known, so their findings keep their base severity and the couplings to them score as if it were High; declare their subdomains in the configuration to have it known.
  - The packages outside the project were not read, so references that pass through their types may be missing.
ℹ 8 structural blind spots not analyzed — see --blind-spots.
`

func TestTheWholeSummaryOfASmallProject(t *testing.T) {
	facts := manifest.Facts{
		Platform: "linux/amd64 with cgo", Edges: 1, OutsideNotRead: true,
		NotBuilt:          []string{"internal/store/lock_windows.go"},
		UnknownVolatility: []string{"./cmd/shop", "./internal/store/memory", "./internal/store/sql"},
	}
	// Each project is made anew, as the order of its maps changes from one to the next.
	for range 20 {
		project := shop()
		got := written(t, Summary{
			Name: "shop", Project: project, Report: balance.NewReport(project, issuesOfShop(project), false),
			Manifest: manifest.New(facts),
		})
		if want := backquoted(golden); got != want {
			t.Fatalf("the summary is\n%s\nwant\n%s", got, want)
		}
	}
}

func backquoted(text string) string { return strings.ReplaceAll(text, "'", "`") }

// shop is a small project with a coupling of each classification. Its history is cut, so the volatility is known only
// of the packages for which the project declares it.
func shop() *coupling.Project {
	command, api, order, tax := in("cmd/shop"), in("internal/api"), in("internal/order"), in("internal/order/tax")
	billing, store := in("internal/billing"), in("internal/store")
	sql, memory := in("internal/store/sql"), in("internal/store/memory")
	project := coupling.NewProject(module)
	for pkg, traits := range map[coupling.Package]coupling.Traits{
		command: {Command: true, Volatility: coupling.VolatilityEvidence{Commits: 3}},
		api:     {Volatility: coupling.VolatilityEvidence{Commits: 4, Override: coupling.MediumVolatility}},
		order:   {Volatility: coupling.VolatilityEvidence{Commits: 14, Subdomain: coupling.Core}},
		tax:     {Volatility: coupling.VolatilityEvidence{Commits: 2, Subdomain: coupling.Core}},
		billing: {Volatility: coupling.VolatilityEvidence{Commits: 12, Subdomain: coupling.Supporting}},
		store:   {Functions: 130, Types: 12, Volatility: coupling.VolatilityEvidence{Commits: 1, Subdomain: coupling.Generic}},
		sql:     {Volatility: coupling.VolatilityEvidence{Commits: 3}},
		memory:  {Volatility: coupling.VolatilityEvidence{Commits: 1}},
	} {
		traits.Volatility.HistoryRead, traits.Volatility.HistoryCut = true, true
		project.AddPackage(pkg)
		project.Describe(pkg, traits)
	}
	refer(project, command, api, coupling.Call)
	refer(project, command, sql, coupling.VariableWrite)
	refer(project, api, order, coupling.Call)
	refer(project, api, billing, coupling.LiteralField)
	refer(project, order, tax, coupling.Call)
	refer(project, order, store, coupling.VariableWrite)
	refer(project, order, coupling.Package{ImportPath: "net/http"}, coupling.Call)
	refer(project, billing, store, coupling.FieldRead)
	refer(project, sql, store, coupling.FieldRead)
	refer(project, sql, coupling.Package{ImportPath: "database/sql"}, coupling.Call)
	refer(project, memory, store, coupling.VariableWrite)
	return project
}

// issuesOfShop are those that the detectors give, so that the text is one that the tool can print.
func issuesOfShop(project *coupling.Project) []balance.Issue {
	together := []balance.CoChange{{
		First: in("internal/order"), Second: in("internal/billing"),
		FirstFile: "internal/order/order.go", SecondFile: "internal/billing/invoice.go",
		Commits: 9, Ratio: 0.75,
	}}
	return slices.Concat(
		balance.Structure(project, balance.Limits{Dependencies: 30, Dependents: 20}),
		balance.StrongCouplings(project),
		balance.HiddenCouplings(project, together),
		balance.AccidentalVolatilities(project),
	)
}
