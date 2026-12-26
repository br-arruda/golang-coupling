package output

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func impactOn(project *coupling.Project, directory string) Impact {
	return Impact{Summary: Summary{Project: project}, Of: in(directory)}
}

const headingOfStore = "Impact Analysis: ./internal/store\n" +
	"═══════════════════════════════════════════════════════════\n"

func TestTheImpactShowsWhatAPackageDependsOnWhatDependsOnItAndWhatAChangeReaches(t *testing.T) {
	expect(t, impactOn(shop(), "internal/store"), headingOfStore+
		`Review attention (heuristic, not failure probability): 🟡 MEDIUM (50/100)

Direct Dependencies (0 packages, 0 references):
  (none)

Direct Dependents (4 packages, 4 references):
  ← ./internal/billing (Model)
  ← ./internal/order (Functional)
  ← ./internal/store/memory (Functional)
  ← ./internal/store/sql (Model)

Cascading Impact:
  Total affected: 6 packages (75% of the project)
  2nd-order affected:
    - ./cmd/shop
    - ./internal/api
  Traversal: all reachable packages
    ./internal/store -> ./internal/billing -> ./internal/api
    ./internal/store -> ./internal/store/sql -> ./cmd/shop

Not Analyzed (blind spots):
`)
}

func TestTheReferencesToAPackageAreCountedByStrengthTheMostFirst(t *testing.T) {
	project := shop()
	order, store := in("internal/order"), in("internal/store")
	for range 2 {
		refer(project, order, store, coupling.Call)
	}
	refer(project, order, store, coupling.FieldRead)

	expect(t, impactOn(project, "internal/order"), `
Direct Dependencies (2 packages, 5 references):
  → ./internal/order/tax (Contract, AdjacentPackage)
  → ./internal/store (2x Contract, Functional, Model, DifferentPackage)

Direct Dependents (1 package, 1 reference):
  ← ./internal/api (Contract)
`)
	expect(t, impactOn(project, "internal/store"), "\n  ← ./internal/order (2x Contract, Functional, Model)\n")
}

func TestAPackageThatNothingDependsOnReachesNothing(t *testing.T) {
	expect(t, impactOn(shop(), "internal/store/memory"), `
Direct Dependents (0 packages, 0 references):
  (none)

Cascading Impact:
  Total affected: 0 packages (0% of the project)
  Traversal: all reachable packages

`)
}

func TestTheAttentionHasTheMarkOfItsLevelAndSaysWhenItRestsOnAVolatilityThatIsNotKnown(t *testing.T) {
	const line = "\nReview attention (heuristic, not failure probability): "
	for directory, want := range map[string]string{
		"internal/billing":   "🟢 LOW (15/100)\n",
		"internal/store":     "🟡 MEDIUM (50/100)\n",
		"internal/store/sql": "🟢 LOW (30/100; its volatility is not known, and counts as High)\n",
	} {
		expect(t, impactOn(shop(), directory), line+want)
	}
	expect(t, impactOn(hub(7, 0), "internal/store"), line+"🔴 HIGH (90/100; its volatility is not known, and counts as High)\n")
}

func TestTheAttentionSaysHowManyCommitsChangedWhatOthersUseWhereThatWasRead(t *testing.T) {
	uncertain := coupling.UseEvidence{Read: true, Changes: []coupling.UseChange{{Altered: []string{"Open"}}, {Unparsed: true}}}
	notFound := coupling.UseEvidence{Read: true}
	history := func(commits int, cut bool) coupling.VolatilityEvidence {
		return coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: cut, Commits: commits}
	}
	declared := history(426, false)
	declared.Override = coupling.MediumVolatility
	for _, test := range []struct {
		volatility coupling.VolatilityEvidence
		used       coupling.UseEvidence
		want       string
	}{
		{history(426, false), usedAfter(4, 9), "(10/100; the volatility of what others use of it is Low: 4 of 435 commits changed that, wide ones included)"},
		{history(1, false), usedAfter(0, 0), "(10/100; the volatility of what others use of it is Low: 0 of 1 commit changed that, wide ones included)"},
		{history(9, false), uncertain, "(10/100; the volatility of what others use of it is Low: 2 of 9 commits changed that, or may have, wide ones included)"},
		{history(9, false), notFound, "(10/100; the volatility of what others use of it is Low: 0 of 9 commits changed that, or may have, wide ones included, as part of what they use was not found in what was read)"},
		{history(426, true), usedAfter(4, 9),
			"(30/100; the volatility of what others use of it is not known, and counts as High: at least 4 of at least 435 commits changed that, wide ones included)"},
		{history(1, false), coupling.UseEvidence{Unreadable: true, Wide: 7}, "(20/100; the volatility of what others use of it is Medium: " +
			"8 of 8 commits may have changed that, wide ones included, as the earlier versions of its files could not be read)"},
		{history(2, true), coupling.UseEvidence{Unreadable: true}, "(30/100; the volatility of what others use of it is not known, and counts as High: " +
			"at least 2 of at least 2 commits may have changed that, wide ones included, as the earlier versions of its files could not be read)"},
		{declared, coupling.UseEvidence{Unreadable: true}, "(20/100)"},
		{history(426, false), coupling.UseEvidence{}, "(30/100)"},
		{declared, usedAfter(4, 9), "(20/100)"},
	} {
		project, store := hub(1, 0), in("internal/store")
		traits := coupling.Traits{Directory: directoryOf(store), Volatility: test.volatility, Used: test.used}
		if reflect.DeepEqual(test.used, notFound) {
			traits.Unfound.Files = 1
		}
		project.Describe(store, traits)

		expect(t, impactOn(project, "internal/store"), " 🟢 LOW "+test.want+"\n")
	}
}

// usedAfter is the evidence of a package that so many commits changed in what others use, and so many wide ones in any way.
func usedAfter(changes, wide int) coupling.UseEvidence {
	one := []coupling.UseChange{{Altered: []string{"Open"}}}
	return coupling.UseEvidence{Read: true, Wide: wide, Changes: slices.Repeat(one, changes)}
}

// hub makes a project where a package has these direct dependents and, through the first one, these others.
func hub(direct, through int) *coupling.Project {
	project := analyzed(module)
	add := func(directory, target string) {
		pkg := in(directory)
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg)})
		if target != "" {
			refer(project, pkg, in(target), coupling.Call)
		}
	}
	add("internal/store", "")
	for i := range direct {
		add(fmt.Sprintf("near/%d", i), "internal/store")
	}
	for i := range through {
		add(fmt.Sprintf("far/%d", i), "near/0")
	}
	return project
}

func TestTheFirstFiveOfTheSecondOrderAreNamedAndTheOthersCounted(t *testing.T) {
	const five = "\n  2nd-order affected:\n    - ./far/0\n    - ./far/1\n    - ./far/2\n    - ./far/3\n    - ./far/4\n"
	expect(t, impactOn(hub(1, 5), "internal/store"), five+"  Traversal: ")
	expect(t, impactOn(hub(1, 7), "internal/store"), five+"    ... and 2 more — see --all\n  Traversal: ")

	all := impactOn(hub(1, 7), "internal/store")
	all.All = true
	expect(t, all, five+"    - ./far/5\n    - ./far/6\n  Traversal: ")
}

// The direct dependents have a list of their own, so a path of one step tells nothing more.
func TestTheFirstTwentyPathsOfTwoStepsOrMoreAreListedAndTheOthersCountedUnlessAllAreAskedFor(t *testing.T) {
	// The second order comes by name: ./far/9 is the last one of any number of them.
	const last, end = "\n    ./internal/store -> ./near/0 -> ./far/9\n", "\nNot Analyzed"
	for _, test := range []struct {
		through int
		all     bool
		listed  int
		end     string
	}{
		{20, false, 20, last + end},
		{21, false, 20, "\n    ./internal/store -> ./near/0 -> ./far/8\n    ... and 1 more — see --all\n" + end},
		{35, false, 20, "    ... and 15 more — see --all\n" + end},
		{35, true, 35, last + end},
	} {
		impact := impactOn(hub(10, test.through), "internal/store")
		impact.All = test.all

		got := written(t, impact)

		if listed := strings.Count(got, "\n    ./internal/store -> "); listed != test.listed || !strings.Contains(got, test.end) {
			t.Errorf("of %d paths, with all asked for: %t, the text lists %d:\n%s\nwant %d, and then\n%s",
				test.through, test.all, listed, got, test.listed, test.end)
		}
	}
}

func TestThePackagesBeyondTheSecondOrderAreCounted(t *testing.T) {
	project := hub(1, 1)
	refer(project, in("farther"), in("far/0"), coupling.Call)
	expect(t, impactOn(project, "internal/store"), "\n    - ./far/0\n  Beyond the 2nd order: 1 package\n  Traversal: ")

	refer(project, in("farthest"), in("farther"), coupling.Call)
	expect(t, impactOn(project, "internal/store"), "\n    - ./far/0\n  Beyond the 2nd order: 2 packages\n  Traversal: ")
}

func TestASearchThatWasCutSaysThatItsNumbersAreALowerBound(t *testing.T) {
	impact := impactOn(shop(), "internal/store")
	impact.MaxDepth = 1
	expect(t, impact, "🟡 MEDIUM (at least 40/100)\n")
	expect(t, impact, `
Cascading Impact:
  Total affected: at least 4 packages (50% of the project)
  Traversal: 1 hop (more paths beyond limit, so the numbers are a lower bound)

`)

	impact.MaxDepth = 2
	expect(t, impact, "🟡 MEDIUM (50/100)\n")
	expect(t, impact, "\n  Total affected: 6 packages (75% of the project)\n")
	expect(t, impact, "\n  Traversal: 2 hops\n    ./internal/store -> ./internal/billing -> ./internal/api\n")

	whole := impactOn(hub(10, 1), "internal/store")
	whole.MaxDepth = 1
	expect(t, whole, "🔴 HIGH (100/100; its volatility is not known, and counts as High)\n")
}

func TestWhatWasNotLookedAtClosesTheImpactAsItDoesTheSummary(t *testing.T) {
	impact := impactOn(shop(), "internal/store")
	impact.Manifest = manifest.Manifest{
		BlindSpots: []manifest.BlindSpot{{Name: "teams", Description: "Teams are not seen."}},
		Notes:      []manifest.Note{{Name: "type-errors", Text: "One has errors."}},
	}
	const notes = "\nNot Analyzed (blind spots):\nRun-specific notes:\n  - One has errors.\n"

	if got, end := written(t, impact), notes+"ℹ 1 structural blind spots not analyzed — see --blind-spots.\n"; !strings.HasSuffix(got, end) {
		t.Errorf("the impact is\n%s\nwant it to end with\n%s", got, end)
	}
	impact.BlindSpots = true
	if got, end := written(t, impact), notes+"Structural blind spots:\n  - teams: Teams are not seen.\n"; !strings.HasSuffix(got, end) {
		t.Errorf("the impact is\n%s\nwant it to end with\n%s", got, end)
	}
}

func TestTheImpactIsTheSameOnEveryRun(t *testing.T) {
	want := written(t, impactOn(shop(), "internal/store"))
	// Each project is made anew, as the order of its maps changes from one to the next.
	for range 20 {
		if got := written(t, impactOn(shop(), "internal/store")); got != want {
			t.Fatalf("the impact is\n%s\nand it was\n%s", got, want)
		}
	}
}

func TestAFailureToWriteTheImpactIsReturned(t *testing.T) {
	full := errors.New("no space left")

	if err := impactOn(shop(), "internal/store").Write(brokenWriter{full}); !errors.Is(err, full) {
		t.Errorf("the error is %v, want %v", err, full)
	}
}

func TestTheAttentionOfTheTextIsTheOneOfTheBalance(t *testing.T) {
	project := shop()
	attention := balance.AttentionTo(project, in("internal/order"), project.Reach(in("internal/order"), 0))

	expect(t, impactOn(project, "internal/order"), fmt.Sprintf(" %s (%d/100)\n", attention.Level, attention.Score))
}
