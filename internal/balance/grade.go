package balance

import "slices"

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

// certifiable is the number of internal couplings below which the absence of issues is no evidence of balance.
const certifiable = 10

// gradeOf follows the graded issues over the number of internal couplings. The Low ones never count.
func gradeOf(graded []Issue, internalCouplings int) Grade {
	critical, high, medium := count(graded, Critical), count(graded, High), count(graded, Medium)
	over := func(issues int, share float64) bool { return float64(issues)/float64(internalCouplings) > share }
	switch {
	case internalCouplings == 0:
		return GradeB
	case critical > 3:
		return GradeF
	case critical > 0 || over(high, 0.05):
		return GradeD
	case high > 0 || over(medium, 0.25):
		return GradeC
	case over(medium, 0.10) || internalCouplings < certifiable:
		return GradeB
	default:
		return GradeA
	}
}

// graded leaves the diagnostics out of a list of issues.
func graded(listed []Issue) []Issue {
	return slices.DeleteFunc(slices.Clone(listed), func(issue Issue) bool { return issue.Kind.Diagnostic() })
}
