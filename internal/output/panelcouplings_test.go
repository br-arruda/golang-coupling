package output

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

type panelTies struct {
	Packages  []panelPackage
	Couplings []panelCoupling
	Modules   []panelModule
	Levels    panelLevels
	Issues    []panelIssue
}

func tiesIn(t *testing.T, panel Panel) panelTies {
	t.Helper()
	var ties panelTies
	if err := json.Unmarshal([]byte(written(t, panel)), &ties); err != nil {
		t.Fatal(err)
	}
	return ties
}

// told is a coupling in words, for a test to compare.
func (p panelTies) told(c panelCoupling) string {
	target, issue := "", ""
	if c.Target != nil {
		target = p.Packages[*c.Target].Path
	} else {
		target = p.Modules[*c.Module].Path
	}
	if c.Issue != nil {
		issue = string(p.Issues[*c.Issue].Kind)
	}
	return strings.TrimRight(fmt.Sprintf("%s > %s|%s|%s|%s|%s|%s|%d|%t|%s", p.Packages[c.Source].Path, target,
		c.Classification, c.Strength, c.Distance, c.Volatility, c.Score, c.References, c.History, issue), "|")
}

func TestThePanelHasEachCouplingOnceTheWorstFirstThenWhatOnlyTheHistoryTies(t *testing.T) {
	project := shop()
	refer(project, in("internal/order"), in("internal/order/tax"), coupling.Call)
	panel := Panel{Summary: documentWith(project, issuesOfShop(project)...).Summary, CoChanges: togetherInShop, Outside: balance.Outside{Modules: []balance.OutsideModule{
		{Path: "x.io/sql", Required: []coupling.Requirement{{Path: "x.io/sql", Version: "v0.1.0"}},
			Uses: []balance.OutsideUse{{User: in("internal/store/sql"), Strength: coupling.Model, References: 4}}},
	}}}

	ties := tiesIn(t, panel)

	want := []string{
		"cmd/shop > internal/store/sql|Not Classified|Functional|Different||0.00|1|false|Global Complexity",
		"internal/order > internal/store|Pain Zone|Functional|Different|High|0.00|1|false|Cascading Change Risk",
		"internal/store/memory > internal/store|High Cohesion|Functional|Adjacent||1.00|1|false",
		"internal/api > internal/billing|Loose Coupling|Model|Different|Low|1.00|1|false",
	}
	got := listOf(ties.Couplings, ties.told)
	if inside, _ := panel.couplings(); len(got) != len(inside)+2 || !slices.Equal(got[:len(want)], want) {
		t.Errorf("the couplings are\n%s\nwant the %d of the project, one hidden and one of a module, first\n%s", strings.Join(got, "\n"), len(inside), strings.Join(want, "\n"))
	}
	if want := "internal/billing > internal/order|||||" + "|0|true|Hidden Coupling"; got[len(got)-2] != want {
		t.Errorf("after them there is %q, want %q", got[len(got)-2], want)
	}
	if want := "internal/store/sql > x.io/sql||Model||||4|false"; got[len(got)-1] != want || ties.Modules[0].Versions != "version: v0.1.0" {
		t.Errorf("the last is %q, of %+v, want %q", got[len(got)-1], ties.Modules, want)
	}
	if most := slices.IndexFunc(got, func(each string) bool { return strings.HasPrefix(each, "internal/order > internal/order/tax") }); !strings.Contains(got[most], "|2|") ||
		!strings.Contains(got[most+1], "|1|") {
		t.Errorf("the couplings are\n%s\nwant the most used first among equals", strings.Join(got, "\n"))
	}
}

// Among couplings with one score, which is what a person reads, those with an issue are the ones to look at.
func TestThePanelHasThoseWithAnIssueFirstAmongTheCouplingsWithOneScore(t *testing.T) {
	stable := "internal/api > internal/billing"
	project := shop()
	refer(project, in("internal/order"), in("internal/order/tax"), coupling.Call)
	panel := Panel{Summary: documentWith(project, balance.Issue{Kind: balance.GlobalComplexity, Severity: balance.Low, Source: in("internal/api").ImportPath, Target: in("internal/billing").ImportPath}).Summary}

	ties := tiesIn(t, panel)

	best := slices.DeleteFunc(slices.Clone(ties.Couplings), func(c panelCoupling) bool { return c.Score != "1.00" })
	if got := ties.told(best[0]); !strings.HasPrefix(got, stable) || !strings.HasSuffix(got, "Global Complexity") {
		t.Errorf("the first of those with the best score is %q, want %s, which has an issue", got, stable)
	}
}

// The words of a level are those that the report explains it with, and a page has the names of no other.
func TestThePanelHasEveryLevelThatACouplingMayHaveWithWhatItSays(t *testing.T) {
	ties := tiesIn(t, panelOf(shop()))
	names := func(levels []panelLevel) string {
		return strings.Join(listOf(levels, func(each panelLevel) string {
			if each.Meaning == "" {
				t.Errorf("nothing says what %s is", each.Name)
			}
			return each.Name
		}), ", ")
	}

	for got, want := range map[string]string{
		names(ties.Levels.Classifications): "Pain Zone, Not Classified, Global Complexity, Acceptable, Loose Coupling, High Cohesion",
		names(ties.Levels.Strengths):       "Intrusive, Functional, Model, Contract",
		names(ties.Levels.Distances):       "Adjacent, Different",
		names(ties.Levels.Volatilities):    "High, Medium, Low, Not known",
		names(ties.Levels.Issues):          "Cascading Change Risk, Global Complexity, Hidden Coupling",
	} {
		if got != want {
			t.Errorf("the levels are %s, want %s", got, want)
		}
	}
	for _, each := range ties.Couplings {
		if !strings.Contains(names(ties.Levels.Classifications), each.Classification) || !strings.Contains(names(ties.Levels.Strengths), each.Strength) {
			t.Errorf("%s has a level that is not told", ties.told(each))
		}
	}
}

func TestAProjectWithNoCouplingHasEmptyListsInThePanel(t *testing.T) {
	fields := panelFields(t, panelOf(withHistory()))

	if got := fields["couplings"] + fields["modules"]; got != "[][]" {
		t.Errorf("the couplings and the modules are %s, want two empty lists", got)
	}
}
