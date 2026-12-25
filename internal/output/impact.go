package output

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Impact is the text about one package: what it depends on, what depends on it and what a change of it may reach. It
// closes as the summary does.
type Impact struct {
	Summary
	// Of is the package of the project that changes.
	Of coupling.Package
	// MaxDepth is how many steps away from it the search goes, 0 for no limit.
	MaxDepth int
	// All asks for every path and for every package of the second order, in place of the first ones.
	All bool
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (i Impact) Write(w io.Writer) error {
	reach := i.Project.Reach(i.Of, i.MaxDepth)
	dependencies, dependents := i.neighbours()
	_, err := io.WriteString(w, joined("\n",
		i.heading(reach),
		listing("Direct Dependencies", dependencies, func(c coupling.Coupling) string {
			return fmt.Sprintf("→ %s (%s, %s)", nameOf(i.Project, c.Target), strengthsOf(c), c.Distance)
		}),
		listing("Direct Dependents", dependents, func(c coupling.Coupling) string {
			return fmt.Sprintf("← %s (%s)", nameOf(i.Project, c.Source), strengthsOf(c))
		}),
		i.cascading(reach), i.notAnalyzed(plain),
	))
	return err
}

// neighbours are the couplings of the package with the others of the project, those that start at it and those that end
// at it, by the import path of the other.
func (i Impact) neighbours() (dependencies, dependents []coupling.Coupling) {
	inside, _ := i.couplings()
	for _, each := range inside {
		switch i.Of {
		case each.Source:
			dependencies = append(dependencies, each)
		case each.Target:
			dependents = append(dependents, each)
		}
	}
	return dependencies, dependents
}

var attentionMarks = map[balance.AttentionLevel]string{
	balance.HighAttention: "🔴", balance.MediumAttention: "🟡", balance.LowAttention: "🟢",
}

func (i Impact) heading(reach coupling.Reach) string {
	attention := balance.AttentionTo(i.Project, i.Of, reach)
	return fmt.Sprintf("Impact Analysis: %s\n"+
		"═══════════════════════════════════════════════════════════\n"+
		"Review attention (heuristic, not failure probability): %s %s (%s%d/100%s)\n",
		nameOf(i.Project, i.Of), attentionMarks[attention.Level], attention.Level,
		atLeast(reach.Cut && attention.Score < 100), attention.Score, i.basis())
}

// basis says what the reader of the score cannot see in the report of the package: that its volatility is not known, and
// that the score counts only the commits that changed what others use of the package, or all where nobody could read that.
func (i Impact) basis() string {
	traits, _ := i.Project.Traits(i.Of)
	evidence, whose, commits := traits.VolatilityForDependents(), "its volatility", ""
	if isRead := traits.Used.Read; (isRead || traits.Used.Unreadable) && evidence.Basis() == coupling.HistoryBasis {
		atLeast, changed, why := atLeast(evidence.HistoryCut), "changed that", ""
		switch {
		case !isRead:
			changed, why = "may have changed that", ", as the earlier versions of its files could not be read"
		case traits.Unfound.Any():
			changed, why = "changed that, or may have", ", as part of what they use was not found in what was read"
		case traits.Used.Uncertain() > 0:
			changed = "changed that, or may have"
		}
		whose = "the volatility of what others use of it"
		commits = fmt.Sprintf(": %s%d of %s%s %s, wide ones included%s", atLeast, evidence.Commits,
			atLeast, numbered(traits.CommitsWithWide(), "%d commit", "%d commits"), changed, why)
	}
	switch level := evidence.Volatility(); {
	case !level.Known():
		return "; " + whose + " is not known, and counts as High" + commits
	case commits != "":
		return fmt.Sprintf("; %s is %s%s", whose, level, commits)
	default:
		return ""
	}
}

// listing has a line for each coupling, below their number and the one of their references.
func listing(title string, couplings []coupling.Coupling, lineOf func(coupling.Coupling) string) string {
	references := 0
	lines := make([]string, len(couplings))
	for at, each := range couplings {
		references += len(each.References)
		lines[at] = lineOf(each)
	}
	if len(lines) == 0 {
		lines = []string{"(none)"}
	}
	return section(fmt.Sprintf("%s (%s, %s):", title, numbered(len(couplings), "%d package", "%d packages"),
		numbered(references, "%d reference", "%d references")), lines...)
}

// strengthCount is how many references of a coupling have a strength.
type strengthCount struct {
	is    coupling.Strength
	count int
}

// countsOf gives the strengths of the references of a coupling, the one with the most references first.
func countsOf(c coupling.Coupling) []strengthCount {
	references := map[coupling.Strength]int{}
	for _, each := range c.References {
		references[each.Kind.Strength()]++
	}
	var counts []strengthCount
	for strength, count := range references {
		counts = append(counts, strengthCount{strength, count})
	}
	slices.SortFunc(counts, func(a, b strengthCount) int {
		return cmp.Or(cmp.Compare(b.count, a.count), cmp.Compare(a.is, b.is))
	})
	return counts
}

func strengthsOf(c coupling.Coupling) string {
	return strings.Join(listOf(countsOf(c), func(each strengthCount) string {
		if each.count == 1 {
			return string(each.is)
		}
		return fmt.Sprintf("%dx %s", each.count, each.is)
	}), ", ")
}

// How many of the packages that a change reaches in two steps are named, and how many of the paths are shown.
const (
	maxSecondOrder = 5
	maxPaths       = 20
)

// cascading tells the packages that a change may reach, with the path to each that is no direct dependent: those have a
// list of their own.
func (i Impact) cascading(reach coupling.Reach) string {
	affected, direct, second := len(reach.Paths), len(reach.At(1)), reach.At(2)
	lines := []string{fmt.Sprintf("Total affected: %s%s (%s of the project)", atLeast(reach.Cut),
		numbered(affected, "%d package", "%d packages"), percentage(affected, len(i.Project.Packages())))}
	if len(second) > 0 {
		lines = append(lines, "2nd-order affected:")
		lines = append(lines, i.first(maxSecondOrder, listOf(second, func(pkg coupling.Package) string {
			return "  - " + nameOf(i.Project, pkg)
		}))...)
	}
	if beyond := affected - direct - len(second); beyond > 0 {
		lines = append(lines, "Beyond the 2nd order: "+numbered(beyond, "%d package", "%d packages"))
	}
	lines = append(lines, "Traversal: "+i.traversal(reach.Cut))
	lines = append(lines, i.first(maxPaths, listOf(reach.Paths[direct:], func(path []coupling.Package) string {
		return "  " + strings.Join(listOf(path, func(each coupling.Package) string { return nameOf(i.Project, each) }), " -> ")
	}))...)
	return section("Cascading Impact:", lines...)
}

// first leaves out the lines beyond this number, unless all are asked for, and says how many they are.
func (i Impact) first(limit int, lines []string) []string {
	if i.All || len(lines) <= limit {
		return lines
	}
	return append(lines[:limit:limit], fmt.Sprintf("  ... and %d more — see --all", len(lines)-limit))
}

func (i Impact) traversal(cut bool) string {
	if i.MaxDepth == 0 {
		return "all reachable packages"
	}
	text := numbered(i.MaxDepth, "%d hop", "%d hops")
	if cut {
		text += " (more paths beyond limit, so the numbers are a lower bound)"
	}
	return text
}
