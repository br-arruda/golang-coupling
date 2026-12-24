package output

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// changed is a comparison of a project of the packages order and store with a revision that had order and old.
func changed() Comparison {
	order, store, old := in("internal/order"), in("internal/store"), in("internal/old")
	tie := func(kind balance.Kind, severity balance.Severity, target string) balance.Issue {
		return balance.Issue{Kind: kind, Severity: severity, Source: order.ImportPath, Target: target}
	}
	return Comparison{
		Summary: Summary{
			Project:  withPackages(order, store),
			Manifest: manifest.Manifest{Notes: []manifest.Note{{Name: "a", Text: "In both."}, {Name: "b", Text: "Only now."}}},
		},
		Baseline: Baseline{
			Revision: "main",
			Project:  withPackages(order, old),
			Manifest: manifest.Manifest{Notes: []manifest.Note{{Name: "a", Text: "In both."}, {Name: "b", Text: "Only then."}}},
			Comparison: balance.Comparison{
				New: []balance.Issue{
					tie(balance.CascadingChangeRisk, balance.High, store.ImportPath), tie(balance.GlobalComplexity, balance.Medium, store.ImportPath),
					tie(balance.PrimitiveObsession, balance.Low, "Save: 3 of 3 parameters"), tie(balance.PrimitiveObsession, balance.Low, "Load: 3 of 3 parameters"),
				},
				Resolved:   []balance.Issue{tie(balance.GlobalComplexity, balance.High, old.ImportPath)},
				Worsened:   []balance.Issue{tie(balance.GodPackage, balance.Low, "31 functions")},
				Unchanged:  12,
				ScoreDelta: -0.0124,
				Before:     balance.GradeB,
				After:      balance.GradeC,
			},
		},
	}
}

func withPackages(packages ...coupling.Package) *coupling.Project {
	project := analyzed(module)
	for _, pkg := range packages {
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg)})
	}
	return project
}

func TestTheComparisonTellsWhatChangedAndEachIssueOfIt(t *testing.T) {
	const want = `Coupling Baseline Diff
═══════════════════════════════════════════════════════════
Baseline: main
Grade: B -> C
Balance Score delta: -0.012

Issues:
  New: 4
  Resolved: 1
  Worsened: 1
  Unchanged: 12

New Issues:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
  - [Medium] Global Complexity: ./internal/order → ./internal/store
  ⚪ Low: 2 not listed — see --all

Resolved Issues:
  - [High] Global Complexity: ./internal/order → ./internal/old

Worsened Issues:
  ⚪ Low: 1 not listed — see --all

Not Analyzed (blind spots):
Run-specific notes:
  - In both.
  - Only now.
Notes of the baseline:
  - Only then.
ℹ 0 structural blind spots not analyzed — see --blind-spots.
`
	if got := written(t, changed()); got != want {
		t.Errorf("the comparison is\n%s\nwant\n%s", got, want)
	}
}

func TestTheComparisonListsTheLowIssuesWhenAllAreAskedFor(t *testing.T) {
	comparison := changed()
	comparison.All = true

	expect(t, comparison, `
  - [Medium] Global Complexity: ./internal/order → ./internal/store
  - [Low] Primitive Obsession: ./internal/order → Save: 3 of 3 parameters
  - [Low] Primitive Obsession: ./internal/order → Load: 3 of 3 parameters

Resolved Issues:
`)
	expect(t, comparison, "\nWorsened Issues:\n  - [Low] God Package: ./internal/order → 31 functions\n\nNot Analyzed")
}

func TestAComparisonWithNoChangeHasNoIssueInItsLists(t *testing.T) {
	comparison := changed()
	comparison.Baseline.Comparison = balance.Comparison{ScoreDelta: -0.0001, Before: balance.GradeA, After: balance.GradeA}

	expect(t, comparison, "Grade: A -> A\nBalance Score delta: +0.000\n")
	expect(t, comparison, "\nNew Issues:\n  (none)\n\nResolved Issues:\n  (none)\n\nWorsened Issues:\n  (none)\n\nNot Analyzed")
}
