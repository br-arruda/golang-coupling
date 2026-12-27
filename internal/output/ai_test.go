package output

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func TestTheTextForAnAgentHasEachIssueWithItsProblemAndItsFix(t *testing.T) {
	order, store := in("internal/order").ImportPath, in("internal/store").ImportPath
	report := balance.Report{
		Grade: balance.GradeC, Score: 0.816, Reason: balance.Reason{Summary: "Because of that."},
		Issues: []balance.Issue{
			{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: order, Target: store, Description: "It is tied.", Action: "Untie it."},
			{Kind: balance.HiddenCoupling, Severity: balance.High, Source: order, Target: store, Description: "They moved.", Action: "Look."},
			{Kind: balance.GodPackage, Severity: balance.Medium, Source: store, Target: "130 functions, 12 types", Description: "It is big.", Action: "Split it."},
		},
	}

	got := written(t, AI{Summary: Summary{Name: "shop", Project: shop(), Report: report}})

	const want = `Coupling Issues in shop:
────────────────────────────────────────────────────────────

Grade: C (from the issues) | Balance Score (mean of the couplings): 0.82 | Issues: 1 High, 1 Medium
Why this grade: Because of that.

Issues:

1. 🟠 ./internal/order → ./internal/store
   Type: Cascading Change Risk
   Problem: It is tied.
   Fix: Untie it.

2. 🟡 ./internal/store → 130 functions, 12 types
   Type: God Package
   Problem: It is big.
   Fix: Split it.

`
	if !strings.HasPrefix(got, want) || strings.Contains(got, "\n3. ") {
		t.Errorf("the text is\n%s\nwant it to start with\n%s\nand to number no other issue", got, want)
	}
}

func TestAnAgentIsToldOfTenIssuesAndOfHowManyMoreThereAre(t *testing.T) {
	for count, want := range map[int]string{10: "", 11: "\n... and 1 more issue\n\n", 12: "\n... and 2 more issues\n\n"} {
		got := written(t, aiOf(balance.Report{Issues: issuesOf(balance.Medium, count)}))

		if !strings.Contains(got, "\n10. 🟡 ") || strings.Contains(got, "\n11. ") || !strings.Contains(got, want) {
			t.Errorf("with %d issues the text is\n%s\nwant ten of them and %q", count, got, want)
		}
		if want == "" && strings.Contains(got, "... and ") {
			t.Errorf("with %d issues the text says that there are more:\n%s", count, got)
		}
	}
}

// No detector gives a Critical issue today, and one that is left out of the numbers would read as none.
func TestTheNumbersForAnAgentHaveTheCriticalIssuesWhenThereAreAny(t *testing.T) {
	issues := slices.Concat(issuesOf(balance.Critical, 1), issuesOf(balance.High, 2), issuesOf(balance.Medium, 3))

	expect(t, aiOf(balance.Report{Issues: issues}), " | Issues: 1 Critical, 2 High, 3 Medium\n")
}

func TestWithNoIssueToActOnTheAgentIsToldWhatTheSummaryTells(t *testing.T) {
	const none = " | Issues: 0 High, 0 Medium\nWhy this grade: \n\n"
	for _, test := range []struct {
		report balance.Report
		want   string
	}{
		{balance.Report{}, "✅ No coupling issues detected.\n"},
		{balance.Report{LowLeftOut: 7}, "Detected Issues: None above Low\n  ⚪ Low: 7 not listed — see --all"},
		{balance.Report{Issues: diagnosticsOf(balance.High, balance.Medium)},
			"Detected Issues:\n  🟠 High: 1\n  🟡 Medium: 1\n  Of these, 2 are diagnostics: places to look into, and no verdict.\n"},
		{balance.Report{Issues: diagnosticsOf(balance.High), LowLeftOut: 7},
			"Detected Issues:\n  🟠 High: 1\n  Of these, 1 is a diagnostic: a place to look into, and no verdict.\n  ⚪ Low: 7 not listed — see --all"},
	} {
		text := aiOf(test.report)
		withoutFlag := ""
		if test.report.LowLeftOut > 0 {
			withoutFlag = ", without --ai\n" // as --ai refuses --all
		}

		got := written(t, text)

		if !strings.Contains(got, none+test.want+withoutFlag+"\n") {
			t.Errorf("the text is\n%s\nwant in it\n%s", got, none+test.want+withoutFlag)
		}
		if isClean := len(test.report.Issues) == 0 && test.report.LowLeftOut == 0; strings.Contains(got, "✅") != isClean {
			t.Errorf("the text is\n%s\nand says that nothing was detected, or does not, of %+v", got, test.report)
		}
		if summary := written(t, text.Summary); test.report.LowLeftOut+len(test.report.Issues) > 0 && !strings.Contains(summary, "\n"+test.want+"\n") {
			t.Errorf("the summary is\n%s\nwant it to say the same\n%s", summary, test.want)
		}
	}
	expect(t, aiOf(balance.Report{Issues: issuesOf(balance.Medium, 1), LowLeftOut: 7}), "   Fix: \n\n⚪ Low: 7 not listed — see --all, without --ai\n\n")
}

func TestWhatWasNotLookedAtClosesTheTextForAnAgentAsItDoesTheSummary(t *testing.T) {
	unseen := manifest.Manifest{
		BlindSpots: []manifest.BlindSpot{{Name: "teams", Description: "Teams are not known."}},
		Notes:      []manifest.Note{{Name: "lost", Text: "The history was not read."}},
	}
	for inFull, last := range map[bool]string{
		false: "ℹ 1 structural blind spots not analyzed — see --blind-spots.\n",
		true:  "Structural blind spots:\n  - teams: Teams are not known.\n",
	} {
		for _, issues := range [][]balance.Issue{nil, issuesOf(balance.Medium, 1)} {
			text := aiOf(balance.Report{Issues: issues})
			text.Manifest, text.BlindSpots = unseen, inFull
			got, want := written(t, text), "\n\nNot Analyzed (blind spots):\nRun-specific notes:\n  - The history was not read.\n"+last

			if !strings.HasSuffix(got, want) || !strings.HasSuffix(written(t, text.Summary), want) {
				t.Errorf("the text is\n%s\nwant it, and the summary, to end with\n%s", got, want)
			}
		}
	}
}

func TestAnAgentIsToldWhatTheGradeRestsOnWhenAVolatilityIsNotKnown(t *testing.T) {
	project := shop()
	report := balance.NewReport(project, issuesOfShop(project), balance.History{Read: true, Cut: true}, false)
	if report.Reason.WorstCaseNote == "" {
		t.Fatal("no issue of this test is at its worst case")
	}
	_, why, _ := strings.Cut(written(t, AI{Summary: Summary{Project: project, Report: report}}), "\nWhy this grade: ")
	if why, _, _ = strings.Cut(why, "\n"); !strings.Contains(why, report.Reason.WorstCaseNote) {
		t.Errorf("the reason is %q, want in it %q", why, report.Reason.WorstCaseNote)
	}

	capped := balance.NewReport(project, nil, balance.History{}, false)
	if capped.Cap() == "" {
		t.Fatal("the grade of this test is not capped")
	}
	expect(t, aiOf(capped), fmt.Sprintf("\nWhy this grade: %s\n\n✅ No coupling issues detected.\n", capped.Cap()))
}

func TestTheFilesThatChangedTogetherAreEvidenceForAnAgentAndNoIssue(t *testing.T) {
	project, api, order := shop(), in("internal/api"), in("internal/order") // api refers to order, and order not to billing
	together := []balance.CoChange{
		{First: api, Second: order, FirstFile: "a/a.go", SecondFile: "b/b.go", Commits: 14, Ratio: 0.49},
		{First: api, Second: order, FirstFile: "a/a.go", SecondFile: "c/c.go", Commits: 4, HistoryCut: true, Ratio: 0.57},
		{First: api, Second: order, FirstFile: "a/a.go", SecondFile: "d/d.go", Commits: 3, Ratio: 1},
		{First: api, Second: order, FirstFile: "a/a.go", SecondFile: "e/e.go", Commits: 5, Tied: 3, Ratio: 0.5},
		togetherInShop[1],
		{First: order, Second: in("internal/billing"), FirstFile: "internal/order/a.go", SecondFile: "internal/billing/a.go", Commits: 3, Ratio: 0.6},
	}
	report := balance.Report{Issues: balance.HiddenCouplings(project, together)}

	got := written(t, AI{Summary: Summary{Project: project, Report: report}, CoChanges: together})

	const want = `
Detected Issues:
  🟡 Medium: 1
  Of these, 1 is a diagnostic: a place to look into, and no verdict.

Temporal Coupling (implicit dependencies):
  Evidence of the history for a person or an agent to look into, and no finding.
  internal/billing/invoice.go ↔ internal/order/order.go (at least 9 co-changes, 75% ratio) — Hidden Coupling: no reference between their packages
  a/a.go ↔ d/d.go (3 co-changes, 100% ratio)
  internal/order/a.go ↔ internal/billing/a.go (3 co-changes, 60% ratio) — Hidden Coupling: no reference between their packages
  a/a.go ↔ c/c.go (at least 4 co-changes, 57% ratio)
  a/a.go ↔ e/e.go (5 co-changes, 3 of them with an import between the packages, 50% ratio)

Not Analyzed`
	if !strings.Contains(got, want) {
		t.Errorf("the text is\n%s\nwant in it\n%s", got, want)
	}
}

func TestAnAgentIsToldOfFivePairsOfFilesAndOfHowManyMoreThereAre(t *testing.T) {
	for count, want := range map[int]string{
		5: "↔ b4.go (3 co-changes, 100% ratio)\n\nNot Analyzed",
		6: "↔ b4.go (3 co-changes, 100% ratio)\n  ... and 1 more pair\n\nNot Analyzed",
		7: "↔ b4.go (3 co-changes, 100% ratio)\n  ... and 2 more pairs\n\nNot Analyzed",
	} {
		text := aiOf(balance.Report{})
		for at := range count {
			text.CoChanges = append(text.CoChanges, balance.CoChange{FirstFile: "a.go", SecondFile: fmt.Sprintf("b%d.go", at), Commits: 3, Ratio: 1})
		}

		expect(t, text, want)
	}
}

func TestAnAccidentalVolatilityIsToldApartFromThePairsOfFilesAndIsNoIssueEither(t *testing.T) {
	project := shop()
	report := balance.Report{Issues: []balance.Issue{{
		Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: in("internal/store").ImportPath, Target: in("internal/store").ImportPath,
		Description: "The package is Generic subdomain but changed on 12 days.", Action: "Separate them.",
	}}}

	expect(t, AI{Summary: Summary{Project: project, Report: report}, CoChanges: togetherInShop[:1]}, `
Detected Issues:
  🟡 Medium: 1
  Of these, 1 is a diagnostic: a place to look into, and no verdict.

Temporal Coupling (implicit dependencies):
  Evidence of the history for a person or an agent to look into, and no finding.
  internal/api/order.go ↔ internal/order/order.go (at least 3 co-changes, 100% ratio)

Accidental Volatility (packages that should be stable):
  Evidence of the history for a person or an agent to look into, and no finding.
  ./internal/store: The package is Generic subdomain but changed on 12 days.

Not Analyzed`)
	report.Issues = slices.Repeat(report.Issues, 6)
	expect(t, AI{Summary: Summary{Project: project, Report: report}}, "changed on 12 days.\n  ... and 1 more package\n\nNot Analyzed")
}

func TestAnAgentIsToldOfNoEvidenceOfTheHistoryWhenThereIsNone(t *testing.T) {
	text := aiOf(balance.Report{})
	text.CoChanges = []balance.CoChange{{FirstFile: "a.go", SecondFile: "b.go", Commits: 9, Ratio: 0.49}}

	expect(t, text, "\n✅ No coupling issues detected.\n\nNot Analyzed")
}

func TestAPromptClosesTheBodyWhenThereIsAnIssueToActOn(t *testing.T) {
	const prompt = `
────────────────────────────────────────────────────────────

💡 To refactor with AI, copy this output and use this prompt:

` + "```" + `
Analyze the coupling issues above from ` + "`golang-coupling --ai`" + `.
For each finding, verify the shared knowledge, structural distance, and expected changes.
Compare retaining the boundary with concrete alternatives. Preserve runtime and release constraints, name the behavior that a change must keep, and identify the checks that show it; syntax and co-change alone do not justify a refactor.
` + "```" + `

Not Analyzed`
	text := aiOf(balance.Report{Issues: issuesOf(balance.Medium, 1)})
	expect(t, text, "   Fix: \n"+prompt)
	text.CoChanges = togetherInShop
	expect(t, text, "75% ratio)\n"+prompt)

	text.Report.Issues, text.Report.LowLeftOut = diagnosticsOf(balance.Medium, balance.Medium), 3
	if got := written(t, text); strings.Contains(got, "prompt") {
		t.Errorf("with only evidence of the history the text is\n%s\nwant no prompt to act on it", got)
	}
}

func TestTheTextForAnAgentIsTheSameOnEveryRun(t *testing.T) {
	text := func() string {
		project := shop() // made anew, as the order of its maps changes from one to the next
		report := balance.NewReport(project, issuesOfShop(project), balance.History{Read: true, Cut: true}, false)
		return written(t, AI{Summary: Summary{Name: "shop", Project: project, Report: report}, CoChanges: togetherInShop})
	}
	first := text()
	for range 20 {
		if again := text(); again != first {
			t.Fatalf("the text is\n%s\nand then\n%s", first, again)
		}
	}
}

func TestAFailureToWriteTheTextForAnAgentIsReturned(t *testing.T) {
	broken := errors.New("no space left")

	if err := aiOf(balance.Report{}).Write(brokenWriter{broken}); !errors.Is(err, broken) {
		t.Errorf("the error is %v, want %v", err, broken)
	}
}

// aiOf is the text for an agent about a project that lost nothing, with no pair of files that changed together.
func aiOf(report balance.Report) AI { return AI{Summary: Summary{Project: shop(), Report: report}} }
