package balance

import (
	"cmp"
	"slices"
)

// Comparison is what changed from the report of a revision to a later one of the same project.
type Comparison struct {
	// New are the issues that only the later report has, Resolved those that only the earlier one has, and Worsened those
	// of both that have now a higher severity, a lower score or a larger count, as they are now. Each list is in the order
	// of its report.
	New, Resolved, Worsened []Issue
	// Unchanged is how many of the other issues are in both, those that got better too.
	Unchanged int
	// ScoreDelta is the later balance score less the earlier one.
	ScoreDelta    float64
	Before, After Grade
}

// Compare says what changed between two reports, both with all the issues: a Low one that is not listed would look new when
// it becomes a Medium one.
func Compare(before, after Report) Comparison {
	comparison := Comparison{ScoreDelta: after.Score - before.Score, Before: before.Grade, After: after.Grade}
	earlier, later := byKey(before.Issues), byKey(after.Issues)
	for _, issue := range after.Issues {
		switch old, isOld := earlier[issue.Key()]; {
		case !isOld:
			comparison.New = append(comparison.New, issue)
		case issue.isWorseThan(old):
			comparison.Worsened = append(comparison.Worsened, issue)
		default:
			comparison.Unchanged++
		}
	}
	for _, issue := range before.Issues {
		if _, isThere := later[issue.Key()]; !isThere {
			comparison.Resolved = append(comparison.Resolved, issue)
		}
	}
	return comparison
}

func byKey(issues []Issue) map[Key]Issue {
	all := map[Key]Issue{}
	for _, issue := range issues {
		all[issue.Key()] = issue
	}
	return all
}

// sameScore is how far two scores may be for their difference to come from the order of the sums alone.
const sameScore = 1e-9

func (i Issue) isWorseThan(before Issue) bool {
	return i.Severity > before.Severity || i.Score < before.Score-sameScore || i.TimesLimit > before.TimesLimit
}

// DefaultRatchet is the severity from which a new or a worsened issue blocks when none is asked for.
const DefaultRatchet = High

// Ratchet is the verdict of a gate that lets nothing get worse than it was.
type Ratchet struct {
	// FailOn is the severity from which an issue blocks.
	FailOn Severity
	// Blocking are the new issues that block and then the worsened ones, none when the project passes.
	Blocking []Issue
}

// Passed says whether nothing blocks the project.
func (r Ratchet) Passed() bool { return len(r.Blocking) == 0 }

// Ratchet judges the change. It fails on the new and on the worsened issues of this severity or above, DefaultRatchet when
// it is 0, and never on a diagnostic.
func (c Comparison) Ratchet(failOn Severity) Ratchet {
	failOn = cmp.Or(failOn, DefaultRatchet)
	return Ratchet{FailOn: failOn, Blocking: slices.DeleteFunc(slices.Concat(c.New, c.Worsened), func(issue Issue) bool {
		return issue.Kind.Diagnostic() || issue.Severity < failOn
	})}
}
