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

Grade: D (from the issues) | Balance Score (mean of the couplings): 0.78/1.00 | Packages: 8
Why this grade: Driven by 2 high/critical issue(s), led by Cascading Change Risk (1), Global Complexity (1); volatility is the largest contributor. Volatility/churn contributes through 1 issue(s), plus 2 diagnostic(s) reported but not graded. 1 of 2 high/critical issue(s) at worst case, for a volatility that is not known: the whole history or declared subdomains would settle this.

3-Dimensional Analysis:
  Couplings:  9 between packages of the project / 2 to packages outside it, not in the shares below
  Strength:   Contract 33% / Model 33% / Functional 33% / Intrusive 0%
  Distance:   Adjacent 33% / Different 67%
  Volatility: Low 33% / Medium 11% / High 33% / Unknown 22%

Balance State:
  ✅ High Cohesion (strong+close): 1 (11%)
  ✅ Loose Coupling (weak): 6 (67%)
  ❌ Pain Zone (strong+far+volatile): 1 (11%)
  ❔ Not Classified (strong+far, volatility unknown): 1 (11%)

Detected Issues:
  🟠 High: 2 (should fix)
  🟡 Medium: 2
  Of these, 2 are diagnostics: places to look into, and no verdict.
  ⚪ Low: 1 not listed — see --all

Top Priorities:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
  - [High] Global Complexity: ./cmd/shop → ./internal/store/sql
  - [Medium] Hidden Coupling: ./internal/billing → ./internal/order

Not Analyzed (blind spots):
Run-specific notes:
  - 1 commit of the window is at the edge of a shallow clone, so what it changed is not known and commits before it may be missing: the commits of a package are a lower bound, a volatility that the missing ones would decide is told as not known, and the findings that it weighs are at their worst case; the whole history can only make such a volatility known, and those findings the same or milder; fetch the whole history with 'git fetch --unshallow', or with 'fetch-depth: 0' in the checkout of a GitHub workflow.
  - 1 file (internal/store/lock_windows.go) does not build for linux/amd64 with cgo, so the couplings in it are unknown.
  - The volatility of 3 packages (./cmd/shop, ./internal/store/memory and ./internal/store/sql) is not known, so the findings that it weighs are at their worst case, and, of the couplings that it weighs, only a strong one to a distant package scores as if it were High; declare their subdomains in the configuration to have it known.
  - The packages outside the project were not read, so references that pass through their types may be missing.
ℹ 11 structural blind spots not analyzed — see --blind-spots.
`

const goldenReport = `# Coupling Analysis Report

**Project**: 'shop'

## Executive Summary

**Health Grade**: 🟠 D (from the issues)

**Why this grade**: Driven by 2 high/critical issue(s), led by Cascading Change Risk (1), Global Complexity (1); volatility is the largest contributor. Volatility/churn contributes through 1 issue(s), plus 2 diagnostic(s) reported but not graded. 1 of 2 high/critical issue(s) at worst case, for a volatility that is not known: the whole history or declared subdomains would settle this.

| Metric | Value |
|--------|-------|
| Files Analyzed | 21 |
| Total Packages | 8 |
| Couplings Between Packages of the Project | 9 |
| Couplings to Packages Outside It | 2 |
| Balance Score (mean of the couplings) | 0.78/1.00 |
| Balanced | 7 (78%) |
| Issues Surfaced | 4 (1 Low not listed — see --all) |

**⚠️ Action Required**

- 🟠 **2 High** priority issues should be addressed soon
- 🟡 2 Medium priority issues to review
- Of these, 2 are diagnostics: places to look into, and no verdict.

## 🔧 Refactoring Priorities

### Immediate Actions

**1. 🟠 './internal/order' → './internal/store'**

- **Issue**: Cascading Change Risk - Functional coupling to a distant package: writes the variable Limit at internal/order/order.go:48 (high volatility of example.com/shop/internal/order, Core subdomain).
- **Why**: Strong coupling to a distant package where changes are frequent means that they will cascade from one package to the other. Each of them requires updates in both.
- **Action**: If the package has to change this state, consider a function of the other package that sets it, so that only its owner changes it.
- **Balance Score**: 0.00

**2. 🟠 './cmd/shop' → './internal/store/sql'**

- **Issue**: Global Complexity - Functional coupling to a distant package: writes the variable Address at cmd/shop/main.go:21 (its volatility is not known, and what is not known is not taken as stable, so the severity is not lowered).
- **Why**: Strong coupling to a distant package increases cognitive load. The system is harder to understand and modify.
- **Action**: If the package has to change this state, consider a function of the other package that sets it, so that only its owner changes it.
- **Balance Score**: 0.00

**3. 🟡 './internal/billing' → './internal/order'**

- **Issue**: Hidden Coupling - Strong temporal co-change without code dependency: internal/billing/invoice.go and internal/order/order.go changed together in at least 9 commits (75% ratio).
- **Why**: Files of two packages frequently change together with no reference between the packages. This suggests implicit shared knowledge or a missing abstraction. This is a diagnostic: a place to look into, and no verdict. It does not count for the grade.
- **Action**: Confirm a shared change requirement before choosing a shared abstraction or retaining separate implementations.
- **Balance Score**: 0.25

**4. 🟡 './internal/billing'**

- **Issue**: Accidental Volatility - The package is Supporting but changed on at least 8 days, in at least 12 commits (top-quartile threshold: 8 days).
- **Why**: A package of a supporting or generic subdomain changes frequently despite being expected to be stable. This suggests churn from design or ownership issues rather than essential business volatility. This is a diagnostic: a place to look into, and no verdict. It does not count for the grade.
- **Action**: Separate volatile policy from stable supporting/generic implementation.
- **Balance Score**: 0.50

## Issue Triage

### Structural — in the code until it is changed (2)

- **Cascading Change Risk** './internal/order' → './internal/store'
- **Global Complexity** './cmd/shop' → './internal/store/sql'

### From the history — may leave with the commits of the window (2)

- **Hidden Coupling** './internal/billing' → './internal/order'
- **Accidental Volatility** './internal/billing'

Of these, 2 are diagnostics: places to look into, and no verdict.

> An issue is Low when it is expected by design (the many dependencies of an entrypoint), when what it is about is stable, as it hardly changed in the window or the project declares it so (a large package, one with many dependencies, what the others use of a package with many dependents, the target of a strong coupling, its source too when that writes a variable of the target, or the variable alone when no commit changed it), or when it is a Primitive Obsession, always Low because only a person can say whether its parameters hide a meaning. 1 Low issue is not listed here — see --all.

## Issues by Category

### Cascading Change Risk (1 instance)

> Strong coupling to a distant package where changes are frequent means that they will cascade from one package to the other. Each of them requires updates in both.

**Action**: If the package has to change this state, consider a function of the other package that sets it, so that only its owner changes it.

- 🟠 **High** './internal/order' → './internal/store' — told above as priority 1

### Global Complexity (1 instance)

> Strong coupling to a distant package increases cognitive load. The system is harder to understand and modify.

**Action**: If the package has to change this state, consider a function of the other package that sets it, so that only its owner changes it.

- 🟠 **High** './cmd/shop' → './internal/store/sql' — told above as priority 2

### Accidental Volatility (1 instance)

> A package of a supporting or generic subdomain changes frequently despite being expected to be stable. This suggests churn from design or ownership issues rather than essential business volatility. This is a diagnostic: a place to look into, and no verdict. It does not count for the grade.

**Action**: Separate volatile policy from stable supporting/generic implementation.

- 🟡 **Medium** './internal/billing' — told above as priority 4

### Hidden Coupling (1 instance)

> Files of two packages frequently change together with no reference between the packages. This suggests implicit shared knowledge or a missing abstraction. This is a diagnostic: a place to look into, and no verdict. It does not count for the grade.

**Action**: Confirm a shared change requirement before choosing a shared abstraction or retaining separate implementations.

- 🟡 **Medium** './internal/billing' → './internal/order' — told above as priority 3

## Coupling Distribution

The shares are over the 9 couplings between packages of the project.

### By Integration Strength

| Strength | Count | % | What the source relies on |
|---|---|---|---|
| Contract | 3 | 33% | What the other package offers: its functions, types, constants and interfaces |
| Model | 3 | 33% | The shape of its data: the fields of its structs |
| Functional | 3 | 33% | A state that the two share: it writes a variable of the other package |
| Intrusive | 0 | 0% | What the other package does not offer, reached with go:linkname or unsafe |

### By Distance

| Distance | Count | % | Where the target is |
|---|---|---|---|
| Adjacent | 3 | 33% | Above, below or beside the source, in the directories of one module |
| Different | 6 | 67% | Anywhere else in the project |

### By Volatility

| Volatility | Count | % | Effect on the balance |
|---|---|---|---|
| Low | 3 | 33% | What does not change makes up for any strength and distance |
| Medium | 1 | 11% | Makes up for them in part |
| High | 3 | 33% | Makes up for nothing: the strength and the distance have to |
| Unknown | 2 | 22% | Not known, so it weighs as High |

### Worst Balanced Couplings

Below a score of 1: 2 of 9 couplings between packages of the project, from the lowest score.

| Source | Target | Strength | Distance | Volatility | Score | Classification | Strongest Reference |
|---|---|---|---|---|---|---|---|
| './cmd/shop' | './internal/store/sql' | Functional | Different | Unknown | 0.00 | ❔ Not Classified | VariableWrite of 'Address' at cmd/shop/main.go:21 |
| './internal/order' | './internal/store' | Functional | Different | High | 0.00 | ❌ Pain Zone | VariableWrite of 'Limit' at internal/order/order.go:48 |

## Package Statistics

8 of 8 packages, from the one with the most couplings inside the project.

| Package | Subdomain | Functions | Types | Depends On | Depended On By | Uses Outside the Project | Volatility |
|---|---|---|---|---|---|---|---|
| './internal/store' | Generic | 130 | 12 | 0 | 4 | 0 | Low (Generic subdomain) |
| './internal/api' | — | 0 | 0 | 2 | 1 | 0 | Medium (declared) |
| './internal/order' | Core | 0 | 0 | 2 | 1 | 1 | High (Core subdomain) |
| './cmd/shop' | — | 0 | 0 | 2 | 0 | 0 | Unknown (at least 3 commits) |
| './internal/billing' | Supporting | 0 | 0 | 1 | 1 | 0 | Low (Supporting subdomain) |
| './internal/store/sql' | — | 0 | 0 | 1 | 1 | 1 | Unknown (at least 3 commits) |
| './internal/order/tax' | Core | 0 | 0 | 0 | 1 | 0 | High (Core subdomain) |
| './internal/store/memory' | — | 0 | 0 | 1 | 0 | 0 | Unknown (at least 1 commit) |

## Change History

### Packages with High Volatility

2 of 2 packages, from the one with the most commits of the window.

| Package | Commits | Rests On |
|---|---|---|
| './internal/order' | at least 14 | Core subdomain |
| './internal/order/tax' | at least 2 | Core subdomain |

### Files That Changed Together

This is what the history shows, evidence to confirm and not issues: the two files may share knowledge, or have changed together by chance. Pairs between packages that refer to each other are listed too.

2 of 2 pairs of files of different packages, from the highest ratio: the commits that changed both over those of the file that changed less.

| File | File | Commits Together | Ratio |
|---|---|---|---|
| 'internal/api/order.go' | 'internal/order/order.go' | at least 3 | 100% |
| 'internal/order/order.go' | 'internal/billing/invoice.go' | at least 9 | 75% |

## Balance Guidelines

The goal is **balanced coupling**, not zero coupling. Strong is Functional or Intrusive, far is Different, and volatile is High; a volatility that is not known weighs as High.

### Ideal Patterns ✅

| Pattern | Example | Why It Works |
|---|---|---|
| Strong + close | A package and the helpers in its own 'internal/', whose state it sets | Cohesion: what changes together is together |
| Weak, close or far | A package that uses an interface that another package offers | Loose coupling: a change stays on its side of the boundary |

### Patterns to Review

| Pattern | Effect | Review Question |
|---|---|---|
| Strong + far + volatile | Global complexity, the Pain Zone | Can a narrower contract or a closer boundary contain the changes? |
| Strong + far, with medium volatility | Global complexity, with less pressure to change | What would make the target more volatile? |
| Strong + far, with low volatility | Acceptable: a stable target makes up for it | What would make the target volatile? |

The model also names a local complexity, two things that share little and sit together. A reference between two neighbouring directories does not show one, so none is told here.

## Not Analyzed (blind spots)

Run-specific notes:

- 1 commit of the window is at the edge of a shallow clone, so what it changed is not known and commits before it may be missing: the commits of a package are a lower bound, a volatility that the missing ones would decide is told as not known, and the findings that it weighs are at their worst case; the whole history can only make such a volatility known, and those findings the same or milder; fetch the whole history with 'git fetch --unshallow', or with 'fetch-depth: 0' in the checkout of a GitHub workflow.
- 1 file (internal/store/lock_windows.go) does not build for linux/amd64 with cgo, so the couplings in it are unknown.
- The volatility of 3 packages (./cmd/shop, ./internal/store/memory and ./internal/store/sql) is not known, so the findings that it weighs are at their worst case, and, of the couplings that it weighs, only a strong one to a distant package scores as if it were High; declare their subdomains in the configuration to have it known.
- The packages outside the project were not read, so references that pass through their types may be missing.

ℹ 11 structural blind spots not analyzed — see --blind-spots.
`

func TestTheWholeSummaryAndTheWholeReportOfASmallProject(t *testing.T) {
	facts := manifest.Facts{
		Platform: "linux/amd64 with cgo", Edges: 1, OutsideNotRead: true,
		NotBuilt:          []string{"internal/store/lock_windows.go"},
		UnknownVolatility: []string{"./cmd/shop", "./internal/store/memory", "./internal/store/sql"},
	}
	// Each project is made anew, as the order of its maps changes from one to the next.
	for range 20 {
		project := shop()
		summary := Summary{
			Name: "shop", Project: project, Report: balance.NewReport(project, issuesOfShop(project), balance.History{Read: true, Cut: true}, false),
			Manifest: manifest.New(facts),
		}
		if got, want := written(t, summary), backquoted(golden); got != want {
			t.Fatalf("the summary is\n%s\nwant\n%s", got, want)
		}
		if got, want := written(t, Report{Summary: summary, Files: 21, CoChanges: togetherInShop}), backquoted(goldenReport); got != want {
			t.Fatalf("the report is\n%s\nwant\n%s", got, want)
		}
	}
}

func backquoted(text string) string { return strings.ReplaceAll(text, "'", "`") }

// shop is a small project with strong and weak couplings, near and far. Its history is cut, so the volatility is known only
// of the packages for which the project declares it.
func shop() *coupling.Project {
	command, api, order, tax := in("cmd/shop"), in("internal/api"), in("internal/order"), in("internal/order/tax")
	billing, store := in("internal/billing"), in("internal/store")
	sql, memory := in("internal/store/sql"), in("internal/store/memory")
	project := analyzed(module)
	for pkg, traits := range map[coupling.Package]coupling.Traits{
		command: {Command: true, Volatility: coupling.VolatilityEvidence{Commits: 3, Days: 2}},
		api:     {Volatility: coupling.VolatilityEvidence{Commits: 4, Days: 4, Override: coupling.MediumVolatility}},
		order:   {Volatility: coupling.VolatilityEvidence{Commits: 14, Days: 9, Subdomain: coupling.Core}},
		tax:     {Volatility: coupling.VolatilityEvidence{Commits: 2, Days: 2, Subdomain: coupling.Core}},
		billing: {Volatility: coupling.VolatilityEvidence{Commits: 12, Days: 8, Subdomain: coupling.Supporting}},
		store:   {Functions: 130, Types: 12, Volatility: coupling.VolatilityEvidence{Commits: 1, Days: 1, Subdomain: coupling.Generic}},
		sql:     {Volatility: coupling.VolatilityEvidence{Commits: 3, Days: 3}},
		memory:  {Volatility: coupling.VolatilityEvidence{Commits: 1, Days: 1}},
	} {
		traits.Volatility.HistoryRead, traits.Volatility.HistoryCut = true, true
		traits.Directory = directoryOf(pkg)
		project.AddPackage(pkg)
		project.Describe(pkg, traits)
	}
	refer(project, command, api, coupling.Call)
	project.AddReference(command, sql, coupling.Reference{Kind: coupling.VariableWrite, File: "cmd/shop/main.go", Line: 21, Name: "Address"})
	refer(project, api, order, coupling.Call)
	refer(project, api, billing, coupling.LiteralField)
	refer(project, order, tax, coupling.Call)
	project.AddReference(order, store, coupling.Reference{Kind: coupling.VariableWrite, File: "internal/order/order.go", Line: 48, Name: "Limit"})
	refer(project, order, coupling.Package{ImportPath: "net/http"}, coupling.Call)
	refer(project, billing, store, coupling.FieldRead)
	refer(project, sql, store, coupling.FieldRead)
	refer(project, sql, coupling.Package{ImportPath: "database/sql"}, coupling.Call)
	refer(project, memory, store, coupling.VariableWrite)
	return project
}

// togetherInShop has a pair of packages that refer to each other, which is no hidden coupling. The history is cut, as that
// of the packages.
var togetherInShop = []balance.CoChange{
	{First: in("internal/api"), Second: in("internal/order"),
		FirstFile: "internal/api/order.go", SecondFile: "internal/order/order.go", Commits: 3, HistoryCut: true, Ratio: 1},
	{First: in("internal/order"), Second: in("internal/billing"),
		FirstFile: "internal/order/order.go", SecondFile: "internal/billing/invoice.go", Commits: 9, HistoryCut: true, Ratio: 0.75},
}

// issuesOfShop are those that the detectors give, so that the text is one that the tool can print.
func issuesOfShop(project *coupling.Project) []balance.Issue {
	return slices.Concat(
		balance.Structure(project, balance.Limits{Dependencies: 30, Dependents: 20}),
		balance.StrongCouplings(project),
		balance.HiddenCouplings(project, togetherInShop),
		balance.AccidentalVolatilities(project),
	)
}
