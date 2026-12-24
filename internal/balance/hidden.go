package balance

import (
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// The numbers of ADR-005. A few commits may all be of one change, so High takes a pattern that goes on.
const (
	minCommitsTogether  = 3
	minRatioTogether    = 0.5
	highCommitsTogether = 8
	highRatioTogether   = 0.8
)

// CoChange is a file of one package of the project and a file of another that the same commits changed.
type CoChange struct {
	First, Second         coupling.Package
	FirstFile, SecondFile string
	// Commits is the number of commits that changed both files.
	Commits int
	// Ratio is Commits over the commits of the file that changed less, from 0 to 1.
	Ratio float64
}

// severity is how much the files change together, whatever ties their packages; 0 when it is not enough to tell.
func (c CoChange) severity() Severity {
	switch {
	case c.Commits < minCommitsTogether || c.Ratio < minRatioTogether:
		return 0
	case c.Commits >= highCommitsTogether && c.Ratio >= highRatioTogether:
		return High
	default:
		return Medium
	}
}

// HiddenCouplings finds the packages of the project that change together with no reference between them.
func HiddenCouplings(project *coupling.Project, together []CoChange) []Issue {
	var found []Issue
	for _, change := range together {
		if change.severity() > 0 && !isExpectedTogether(project, change.First, change.Second) {
			found = append(found, hiddenCoupling(change))
		}
	}
	return found
}

// isExpectedTogether says whether something explains that two packages change together: they are near, one refers to the
// other, or one is an entrypoint, which changes with all that it wires.
func isExpectedTogether(project *coupling.Project, one, other coupling.Package) bool {
	return project.Distance(one, other) == coupling.AdjacentPackage ||
		project.IsEntrypoint(one) || project.IsEntrypoint(other) ||
		slices.Contains(project.Dependencies(one), other) || slices.Contains(project.Dependencies(other), one)
}

func hiddenCoupling(change CoChange) Issue {
	return Issue{
		Kind:     HiddenCoupling,
		Severity: change.severity(),
		Source:   change.First.ImportPath,
		Target:   change.Second.ImportPath,
		Score:    1 - change.Ratio,
	}
}
