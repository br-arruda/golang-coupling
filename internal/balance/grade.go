package balance

import (
	"slices"
	"strings"
)

// Grade is the health of the coupling of a project. A greater one is better.
type Grade int

// The grades, from the worst to the best.
const (
	GradeF Grade = iota + 1
	GradeD
	GradeC
	GradeB
	GradeA
)

var gradeNames = map[Grade]struct{ letter, label string }{
	GradeA: {"A", "Well-balanced"},
	GradeB: {"B", "Healthy"},
	GradeC: {"C", "Room for improvement"},
	GradeD: {"D", "Attention needed"},
	GradeF: {"F", "Immediate action required"},
}

// String is the letter of the grade.
func (g Grade) String() string { return gradeNames[g].letter }

// Label says what the grade means.
func (g Grade) Label() string { return gradeNames[g].label }

// ParseGrade reads the letter of a grade, in upper or lower case; false when it is none. S, the best grade of older
// versions of the original, is never given and is read as A.
func ParseGrade(letter string) (Grade, bool) {
	letter = strings.ToUpper(letter)
	if letter == "S" {
		return GradeA, true
	}
	for grade, names := range gradeNames {
		if names.letter == letter {
			return grade, true
		}
	}
	return 0, false
}

// enoughCouplings is the number of internal couplings below which the absence of issues is no evidence of balance.
const enoughCouplings = 10

// evidence is what a grade rests on besides the issues: the internal couplings, those whose volatility is not known, the
// files that a sparse checkout leaves out, the submodules with code of the project that were not read, the other packages of
// it that are imported and were not, those that only one of the modules with their path has, and the code that could not be read whole.
// The couplings are those of the reading that gives the grade, and fewer is how many more are counted, as an import of which nothing tells
// the module may give them.
type evidence struct {
	fewer                                                              int
	couplings, unknown, notCheckedOut, submodules, packages, ofAnother int
	isSparseNotAsked                                                   bool
	sparseNotAskedBelow                                                int
	notReadWhole                                                       []NotReadWhole
}

// certifies says whether the absence of issues is a sign of balance. What is not known is not taken as stable (ADR-005).
func (e evidence) certifies() bool {
	return e.isEnough() && e.notCheckedOut+e.submodules+e.packages+e.ofAnother+len(e.notReadWhole)+e.sparseNotAskedBelow == 0 && !e.isSparseNotAsked
}

// isEnough is certifies for what was read.
func (e evidence) isEnough() bool { return e.couplings >= enoughCouplings && e.unknown == 0 }

// gradeOf follows the graded issues over the number of internal couplings. With no coupling there is no share of issues to
// speak of, and only the rules that count them hold.
func gradeOf(issues severities, on evidence) Grade {
	critical, high, medium := issues[Critical], issues[High], issues[Medium]
	over := func(issues int, share float64) bool {
		return on.couplings > 0 && float64(issues)/float64(on.couplings) > share
	}
	switch {
	case critical > 3:
		return GradeF
	case critical > 0 || over(high, 0.05):
		return GradeD
	case high > 0 || over(medium, 0.25):
		return GradeC
	case over(medium, 0.10) || !on.certifies():
		return GradeB
	default:
		return GradeA
	}
}

// Graded says whether the issue counts for the grade. The diagnostics and the Low issues never do.
func (i Issue) Graded() bool { return !i.Kind.Diagnostic() && i.Severity != Low }

// graded leaves out of a list the issues that do not count for the grade.
func graded(listed []Issue) []Issue {
	return slices.DeleteFunc(slices.Clone(listed), func(issue Issue) bool { return !issue.Graded() })
}
