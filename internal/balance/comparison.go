package balance

import (
	"cmp"
	"math"
	"regexp"
	"slices"
)

// Comparison is what changed from the report of a revision to a later one of the same project.
type Comparison struct {
	// New are the issues that only the later report has, and Resolved those that only the earlier one has. Each list is in
	// the order of its report.
	New, Resolved []Issue
	// Worsened are those of both that have now a higher severity, a lower score or a larger count.
	Worsened []Change
	// Unchanged is how many of the other issues are in both, those that got better too.
	Unchanged int
	// ScoreDelta is the later balance score less the earlier one.
	ScoreDelta    float64
	Before, After Grade
}

// Change is an issue as it is now, with what it was: the zero Issue for one that is new.
type Change struct {
	Issue
	Was Issue
}

// ScoreMoved says whether the score is another one, and not only the same with its parts summed in another order.
func (c Change) ScoreMoved() bool { return !isSameScore(c.Score, c.Was.Score) }

// NewOnes gives new issues as changes from nothing.
func NewOnes(issues []Issue) []Change {
	changes := make([]Change, len(issues))
	for i, issue := range issues {
		changes[i].Issue = issue
	}
	return changes
}

// countText finds the count that an issue has in the place of an import path, or after the name of a function.
var countText = regexp.MustCompile(`\d+ (dependents|dependencies|functions, \d+ types|of \d+ parameters)$`)

// Count is the text of the count that the issue is about, which its key leaves out, and is empty when it is about none.
func (i Issue) Count() string {
	return cmp.Or(countText.FindString(i.Target), countText.FindString(i.Source))
}

// Compare says what changed between two reports, both with all the issues: a Low one that is not listed would look new when
// it becomes a Medium one.
func Compare(before, after Report) Comparison {
	comparison := Comparison{Before: before.Grade, After: after.Grade}
	if !isSameScore(before.Score, after.Score) {
		comparison.ScoreDelta = after.Score - before.Score
	}
	earlier, later := before.byKey(), after.byKey()
	for _, issue := range after.Issues {
		switch old, isOld := earlier[after.compared(issue)]; {
		case !isOld:
			comparison.New = append(comparison.New, issue)
		case issue.isWorseThan(old):
			comparison.Worsened = append(comparison.Worsened, Change{Issue: issue, Was: old})
		default:
			comparison.Unchanged++
		}
	}
	for _, issue := range before.Issues {
		if _, isThere := later[before.compared(issue)]; !isThere {
			comparison.Resolved = append(comparison.Resolved, issue)
		}
	}
	return comparison
}

// compared is the key by which an issue is found in another report. A strong coupling to a distant package is one issue, a
// cascading change risk or a global complexity by what the history shows of it, and never both: one that takes the other
// kind did not go away, and has to be told as what it became. A package is the directory that it is in, as its import path
// changes with the path of its module, which also changes which package of a hidden coupling is the first of the two. Its
// Key, from which its identifier in a document comes, keeps the kind and the import paths.
func (r Report) compared(issue Issue) Key {
	key := issue.Key()
	if place, isPackage := r.places[issue.Source]; isPackage {
		key.Source = place
	}
	if place, isPackage := r.places[issue.Target]; isPackage {
		key.Target = place
	}
	switch key.Kind {
	case CascadingChangeRisk:
		key.Kind = GlobalComplexity
	case HiddenCoupling:
		key.Source, key.Target = min(key.Source, key.Target), max(key.Source, key.Target)
	}
	return key
}

func (r Report) byKey() map[Key]Issue {
	all := map[Key]Issue{}
	for _, issue := range r.Issues {
		all[r.compared(issue)] = issue
	}
	return all
}

// sameScore is how far two scores may be for their difference to come from the order of the sums alone.
const sameScore = 1e-9

func isSameScore(one, other float64) bool { return math.Abs(one-other) <= sameScore }

func (i Issue) isWorseThan(before Issue) bool {
	return i.Severity > before.Severity || i.Score < before.Score-sameScore || i.TimesLimit > before.TimesLimit
}

// DefaultRatchet is the severity from which an issue blocks when none is asked for.
const DefaultRatchet = High

// Ratchet is the verdict of a gate on what a change did, whatever was there before.
type Ratchet struct {
	// FailOn is the severity from which an issue blocks.
	FailOn Severity
	// Blocking are the new issues that block and then those that rose to the severity, none when the project passes.
	Blocking []Change
	// Already is how many worsened issues do not block because they had this severity, or one above, before the change, and
	// Below how many because they do not reach it now. The diagnostics are in none of the two.
	Already, Below int
}

// Passed says whether nothing blocks the project.
func (r Ratchet) Passed() bool { return len(r.Blocking) == 0 }

// Ratchet judges the change. It fails on an issue of this severity or above, DefaultRatchet when it is 0, that is new or
// was below it, and never on a diagnostic. One that only grew within the severity that it had does not fail it: a gate that
// stops every import in a package that is already told is one that a person turns off.
func (c Comparison) Ratchet(failOn Severity) Ratchet {
	verdict := Ratchet{FailOn: cmp.Or(failOn, DefaultRatchet)}
	for _, issue := range slices.Concat(NewOnes(c.New), c.Worsened) {
		isNew := issue.Was == Issue{}
		switch {
		case issue.Kind.Diagnostic():
		case issue.Severity >= verdict.FailOn && issue.Was.Severity < verdict.FailOn:
			verdict.Blocking = append(verdict.Blocking, issue)
		case isNew:
		case issue.Severity >= verdict.FailOn:
			verdict.Already++
		default:
			verdict.Below++
		}
	}
	return verdict
}
