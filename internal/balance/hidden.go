package balance

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// The numbers of ADR-005. A few commits may all be of one change, so High takes a pattern that goes on.
const (
	minCommitsTogether  = 3
	minRatioTogether    = 0.5
	highCommitsTogether = 8
	highRatioTogether   = 0.8
)

// History is how much was read of the commits that the pairs of files and the volatility come from.
type History struct {
	// Read says whether there was one to read; when there was not, only Months is known.
	Read bool
	// Months is the window that was asked for.
	Months int
	// Cut says whether the history lacks commits, as in a shallow clone, so that every number of commits is a lower bound.
	Cut bool
	// Counted is the number of commits of the window that say something of the packages, and Wide that of those left out
	// because they changed too many packages at once.
	Counted, Wide int
}

// CoChange is a file of one package of the project and a file of another that the same commits changed.
type CoChange struct {
	First, Second         coupling.Package
	FirstFile, SecondFile string
	// Commits is the number of commits that changed both files.
	Commits int
	// Tied is how many of them have, before or after them, an import of one of the two packages in the other. It is only of the
	// pairs that IsHidden tells without it: at those commits the code showed the tie.
	Tied int
	// HistoryCut says whether the history lacks commits, as in a shallow clone, so that Commits is a lower bound.
	HistoryCut bool
	// Ratio is Commits over the commits of the file that changed less, from 0 to 1.
	Ratio float64
}

// untied is what is left of the change without the commits at which the packages were tied. The commits of the file that changed
// less stay as they are, so that to leave some out never makes the ratio higher.
func (c CoChange) untied() CoChange {
	if c.Tied == 0 {
		return c
	}
	ofLess := math.Round(float64(c.Commits) / c.Ratio)
	c.Commits, c.Tied = c.Commits-c.Tied, 0
	c.Ratio = float64(c.Commits) / ofLess
	return c
}

// severity is how much the files change together with no tie between their packages at the commit; 0 when it is not enough to
// tell.
func (c CoChange) severity() Severity {
	c = c.untied()
	switch {
	case c.Commits < minCommitsTogether || c.Ratio < minRatioTogether:
		return 0
	case c.Commits >= highCommitsTogether && c.Ratio >= highRatioTogether:
		return High
	default:
		return Medium
	}
}

// HiddenCouplings finds the packages of the project that change together with no tie between them that the code shows. Two
// packages are one finding, whatever their order in the changes, with the pair of files that shows it best.
func HiddenCouplings(project *coupling.Project, together []CoChange) []Issue {
	var hidden []CoChange
	for _, change := range together {
		if IsHidden(project, change) {
			hidden = append(hidden, change.inOrder())
		}
	}
	slices.SortFunc(hidden, func(a, b CoChange) int { return cmp.Or(comparePairs(a, b), compareFiles(a, b)) })
	hidden = slices.CompactFunc(hidden, func(a, b CoChange) bool { return comparePairs(a, b) == 0 })
	var found []Issue
	for _, change := range hidden {
		found = append(found, hiddenCoupling(change))
	}
	return found
}

// IsHidden says whether two files show a hidden coupling between their packages.
func IsHidden(project *coupling.Project, change CoChange) bool {
	return change.severity() > 0 && !isExpectedTogether(project, change.First, change.Second)
}

// Percentage is the ratio without its decimals: rounded up, it could read as one that the code takes for more severe. It
// goes down from the nearest one because in floating point a ratio of 0.57 times 100 is less than 57.
func (c CoChange) Percentage() int {
	nearest := math.Round(c.Ratio * 100)
	if nearest/100 > c.Ratio {
		nearest--
	}
	return int(nearest)
}

// inOrder puts first the package whose import path sorts first.
func (c CoChange) inOrder() CoChange {
	if c.First.ImportPath > c.Second.ImportPath {
		c.First, c.Second = c.Second, c.First
		c.FirstFile, c.SecondFile = c.SecondFile, c.FirstFile
	}
	return c
}

func comparePairs(a, b CoChange) int {
	return cmp.Or(
		cmp.Compare(a.First.ImportPath, b.First.ImportPath),
		cmp.Compare(a.Second.ImportPath, b.Second.ImportPath),
	)
}

// MostTogether gives the pairs in the order in which every output has them: from the highest ratio.
func MostTogether(pairs []CoChange) []CoChange {
	return slices.SortedFunc(slices.Values(pairs), compareRatios)
}

func compareRatios(a, b CoChange) int {
	return cmp.Or(
		cmp.Compare(b.Ratio, a.Ratio),
		cmp.Compare(b.Commits, a.Commits),
		cmp.Compare(a.FirstFile, b.FirstFile),
		cmp.Compare(a.SecondFile, b.SecondFile),
	)
}

// compareFiles puts first the files that show a hidden coupling best: a pair with a higher ratio may have too few commits to
// be as severe.
func compareFiles(a, b CoChange) int {
	return cmp.Or(cmp.Compare(b.severity(), a.severity()), compareRatios(a.untied(), b.untied()))
}

// isExpectedTogether says whether something explains that two packages change together: they are near, the code of one
// shows its tie to the other, or one is an entrypoint, which changes with all that it wires.
func isExpectedTogether(project *coupling.Project, one, other coupling.Package) bool {
	return project.Distance(one, other) == coupling.AdjacentPackage ||
		project.IsEntrypoint(one) || project.IsEntrypoint(other) ||
		showsTie(project, one, other) || showsTie(project, other, one)
}

// showsTie says whether a package refers to the other or a test file of it imports the other.
func showsTie(project *coupling.Project, from, to coupling.Package) bool {
	return slices.Contains(project.Dependencies(from), to) || slices.Contains(project.TestImports(from), to)
}

func hiddenCoupling(change CoChange) Issue {
	left, leavingOut := change.untied(), ""
	if change.Tied > 0 {
		leavingOut = fmt.Sprintf(", leaving out %d more, before or after which one of the two packages imported the other", change.Tied)
	}
	return Issue{
		Kind:     HiddenCoupling,
		Severity: change.severity(),
		Source:   change.First.ImportPath,
		Target:   change.Second.ImportPath,
		Description: fmt.Sprintf(
			"Strong temporal co-change without code dependency: %s and %s changed together in %s commits (%d%% ratio)%s.",
			legible.Name(change.FirstFile), legible.Name(change.SecondFile), countOf(left.Commits, change.HistoryCut), left.Percentage(), leavingOut),
		Action: "Confirm a shared change requirement before choosing a shared abstraction " +
			"or retaining separate implementations.",
		Score: 1 - left.Ratio,
	}
}
