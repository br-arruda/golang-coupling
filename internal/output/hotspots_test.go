package output

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func hotspotsOf(project *coupling.Project, issues ...balance.Issue) Hotspots {
	return Hotspots{Summary: Summary{Project: project, Report: balance.Report{Issues: issues}}}
}

const headingOfHotspots = " Refactoring Targets\n═══════════════════════════════════════════════════════════\n\n"

func TestTheHotspotsAreShownWithTheWeightAndTheReachApartAndTheIssuesThatCount(t *testing.T) {
	project := shop()

	expect(t, hotspotsOf(project, documentOfShop().Report.Issues...), "Top 5"+headingOfHotspots+
		`#1 ./internal/store (weight of its issues: 4; a change may reach 6 packages)
   🟠 High: Cascading Change Risk — ./internal/order → ./internal/store
   ⚪ 1 other does not count for the grade — see --all
   → Review: `+review+`

#2 ./internal/order (weight of its issues: 4; a change may reach 2 packages)
   🟠 High: Cascading Change Risk — ./internal/order → ./internal/store
   ⚪ 1 other does not count for the grade — see --all
   → Review: `+review+`

#3 ./internal/store/sql (weight of its issues: 4; a change may reach 1 package)
   🟠 High: Global Complexity — ./cmd/shop → ./internal/store/sql
   → Review: `+review+`

#4 ./cmd/shop (weight of its issues: 4; a change may reach 0 packages)
   🟠 High: Global Complexity — ./cmd/shop → ./internal/store/sql
   → Review: `+review+`

Not Analyzed (blind spots):
`)
}

func TestWithAllTheIssuesThatDoNotCountAreToldAsWhatTheyAre(t *testing.T) {
	project := shop()
	hotspots := hotspotsOf(project, documentOfShop().Report.Issues...)
	hotspots.All = true

	got := written(t, hotspots)

	for _, want := range []string{
		"\n   🟠 High: Cascading Change Risk — ./internal/order → ./internal/store\n   ⚪ Low: God Package — ./internal/store → 130 functions, 12 types\n   → ",
		"\n   🟡 Medium: Hidden Coupling — ./internal/billing → ./internal/order (a diagnostic: a place to look into, and no verdict)\n   → ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the text is\n%s\nwant in it\n%s", got, want)
		}
	}
	if strings.Contains(got, "see --all") {
		t.Errorf("the text is\n%s\nwant nothing left out", got)
	}
}

func TestSeveralIssuesThatDoNotCountAreCounted(t *testing.T) {
	store := in("internal/store").ImportPath
	issues := issuesOf(balance.Low, 2)
	for i := range issues {
		issues[i].Source, issues[i].Target = store, fmt.Sprint(i)
	}
	issues = append(issues, balance.Issue{Kind: balance.GodPackage, Severity: balance.High, Source: store, Target: "130 functions, 12 types"})

	expect(t, hotspotsOf(shop(), issues...), "\n   ⚪ 2 others do not count for the grade — see --all\n")
}

// manyHotspots has this many packages with an issue, from the first by name.
func manyHotspots(count int) Hotspots {
	project := analyzed(module)
	var issues []balance.Issue
	for i := range count {
		pkg := in(fmt.Sprintf("p%02d", i))
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg)})
		issues = append(issues, balance.Issue{Kind: balance.GodPackage, Severity: balance.Medium, Source: pkg.ImportPath, Target: "130 functions, 12 types"})
	}
	return hotspotsOf(project, issues...)
}

func TestTheFirstFiveHotspotsAreShownUnlessAnotherNumberIsAskedFor(t *testing.T) {
	for count, want := range map[int]struct{ title, last, next string }{
		0:  {"Top 5", "\n#5 ./p04 (weight of its issues: 2; a change may reach 0 packages)\n", "#6"},
		2:  {"Top 2", "\n#2 ./p01 (weight of its issues: 2; a change may reach 0 packages)\n", "#3"},
		7:  {"Top 7", "\n#7 ./p06 (weight of its issues: 2; a change may reach 0 packages)\n", "#8"},
		50: {"Top 50", "\n#8 ./p07 (weight of its issues: 2; a change may reach 0 packages)\n", "#9"},
	} {
		hotspots := manyHotspots(8)
		hotspots.Count = count

		got := written(t, hotspots)

		if !strings.HasPrefix(got, want.title+headingOfHotspots) || !strings.Contains(got, want.last) || strings.Contains(got, want.next) {
			t.Errorf("of the first %d hotspots the text is\n%s\nwant %q, up to %q", count, got, want.title, want.last)
		}
	}
}

func TestWithNoIssueThatCountsNoHotspotIsShownAndNothingIsPromised(t *testing.T) {
	expect(t, hotspotsOf(shop()), "Top 5"+headingOfHotspots+`✅ No significant hotspots detected.
   No matching findings in the analyzed scope; check coverage before concluding safety.

Not Analyzed (blind spots):
`)
}

func TestTheExplanationOfItsKindIsBelowEachIssue(t *testing.T) {
	project, store := shop(), in("internal/store").ImportPath
	hotspots := hotspotsOf(project,
		balance.Issue{Kind: balance.HighAfferentCoupling, Severity: balance.High, Source: "45 dependents", Target: store},
		balance.Issue{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: store, Target: store})
	hotspots.Verbose, hotspots.All = true, true
	hub, volatile := balance.HighAfferentCoupling.Explanation(), balance.AccidentalVolatility.Explanation()

	expect(t, hotspots, `
   🟠 High: High Afferent Coupling — 45 dependents → ./internal/store

   💡 What it means:
      `+hub.Meaning+`

   ⚠️  Why it's a problem:
      • `+hub.Reasons[0]+`
      • `+hub.Reasons[1]+`

   🔧 Before changing:
      `+hub.Check+`
      `+hub.Example+`

   🟡 Medium: Accidental Volatility — ./internal/store (a diagnostic: a place to look into, and no verdict)

   💡 What it means:
      `+volatile.Meaning+`

   ⚠️  Why it's a problem:
      • `+volatile.Reasons[0]+`
      • `+volatile.Reasons[1]+`

   🔧 Before changing:
      `+volatile.Check+`

Not Analyzed (blind spots):
`)
	hotspots.All = false
	expect(t, hotspots, "\n      "+hub.Example+"\n\n   ⚪ 1 other does not count for the grade — see --all\n\nNot Analyzed")
	if got := written(t, hotspots); strings.Contains(got, "→ Review") {
		t.Errorf("the text is\n%s\nwant what to check below each issue only", got)
	}
}

func TestWhatWasNotLookedAtClosesTheHotspots(t *testing.T) {
	hotspots := manyHotspots(1)
	hotspots.Manifest = manifest.Manifest{Notes: []manifest.Note{{Name: "history-not-read", Text: "The history was not read."}}}

	const end = "\n\nNot Analyzed (blind spots):\nRun-specific notes:\n  - The history was not read.\nℹ 0 structural blind spots not analyzed — see --blind-spots.\n"
	if got := written(t, hotspots); !strings.HasSuffix(got, end) {
		t.Errorf("the text is\n%s\nwant it to end with\n%s", got, end)
	}
}

func TestAFailureToWriteTheHotspotsIsReturned(t *testing.T) {
	full := errors.New("no space left")

	if err := manyHotspots(1).Write(brokenWriter{full}); !errors.Is(err, full) {
		t.Errorf("the error is %v, want %v", err, full)
	}
	if err := (HotspotsJSON{Hotspots: manyHotspots(1)}).Write(brokenWriter{full}); !errors.Is(err, full) {
		t.Errorf("the error of the document is %v, want %v", err, full)
	}
}
