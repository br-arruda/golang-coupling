package balance

import (
	"cmp"
	"math"
	"regexp"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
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
	// NotCompared are the issues that would be in the first three lists and are about packages of which nobody knows what they
	// were: those of the later report, and then those of the earlier one.
	NotCompared []Issue
	// OfTestSupport are issues that only the earlier report has, and that are not resolved: what they rest on is test support in the
	// later project, which reads it as test files, and was of the product in the earlier one.
	OfTestSupport []Issue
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
	pairs := pairsOf(before, after)
	isThere := map[int]bool{}
	for at, issue := range after.Issues {
		was, isOld := pairs[at]
		if !isOld {
			comparison.New = append(comparison.New, issue)
			continue
		}
		isThere[was] = true
		if old := before.Issues[was]; issue.isWorseThan(old) {
			comparison.Worsened = append(comparison.Worsened, Change{Issue: issue, Was: old})
		} else {
			comparison.Unchanged++
		}
	}
	for at, issue := range before.Issues {
		if !isThere[at] {
			comparison.Resolved = append(comparison.Resolved, issue)
		}
	}
	return comparison
}

// Ends are the import paths of the two packages of a coupling.
type Ends struct{ Source, Target string }

// Unsure is what of the later project cannot be compared, as what it was is not known: every coupling of some packages, by their
// import paths, and some couplings.
type Unsure struct {
	Packages  map[string]bool
	Couplings map[Ends]bool
}

// SetAside is the comparison with the issues about these couplings of the later project as not compared. One that counts the
// couplings of a package is about each of them.
func (c Comparison) SetAside(unsure Unsure, project *coupling.Project) Comparison {
	if len(unsure.Packages)+len(unsure.Couplings) == 0 {
		return c
	}
	near := map[string]bool{}
	for _, each := range project.Couplings() {
		if ends := (Ends{each.Source.ImportPath, each.Target.ImportPath}); unsure.has(ends) {
			near[ends.Source], near[ends.Target] = true, true
		}
	}
	isUnsure := func(issue Issue) bool {
		if issue.Kind == HighEfferentCoupling || issue.Kind == HighAfferentCoupling {
			return near[issue.Source] || near[issue.Target]
		}
		return unsure.has(Ends{issue.Source, issue.Target})
	}
	var worsened []Issue
	c.Worsened = slices.DeleteFunc(slices.Clone(c.Worsened), func(each Change) bool {
		if isUnsure(each.Issue) {
			worsened = append(worsened, each.Issue)
		}
		return isUnsure(each.Issue)
	})
	of := func(issues []Issue, isWanted bool) []Issue {
		return slices.DeleteFunc(slices.Clone(issues), func(each Issue) bool { return isUnsure(each) != isWanted })
	}
	c.NotCompared = slices.Concat(of(c.New, true), worsened, of(c.Resolved, true))
	c.New, c.Resolved = of(c.New, false), of(c.Resolved, false)
	return c
}

// SetTestSupportAside is the comparison with the issues that went away only because a package of the earlier project is test support
// in the later one told as such, and not as resolved. They are those about the package, and those of a hub that would be one still with
// these dependents. A package is the same as it is for an issue, by its directory or by its import path.
func (c Comparison) SetTestSupportAside(before, now *coupling.Project, limits Limits) Comparison {
	isSupport := map[string]bool{}
	for _, each := range now.TestSupport() {
		isSupport[now.DisplayName(each)], isSupport[each.ImportPath] = true, true
	}
	left := func(pkg coupling.Package) bool {
		return isSupport[before.DisplayName(pkg)] || isSupport[pkg.ImportPath]
	}
	isLeft, dependents := map[string]bool{}, map[string]int{}
	for _, each := range before.Packages() {
		isLeft[each.ImportPath] = left(each)
		for _, dependent := range before.Dependents(each) {
			if left(dependent) {
				dependents[before.DisplayName(each)]++
			}
		}
	}
	for _, each := range now.Packages() {
		if name := now.DisplayName(each); dependents[name] > 0 {
			dependents[name] += len(now.Dependents(each))
		}
	}
	names := before.DisplayNames()
	isOfSupport := func(issue Issue) bool {
		isStillOne := issue.Kind == HighAfferentCoupling && dependents[names[issue.Target]] > int(limits.Dependents)
		return isLeft[issue.Source] || isLeft[issue.Target] || isStillOne
	}
	c.OfTestSupport = slices.DeleteFunc(slices.Clone(c.Resolved), func(each Issue) bool { return !isOfSupport(each) })
	c.Resolved = slices.DeleteFunc(slices.Clone(c.Resolved), isOfSupport)
	return c
}

func (u Unsure) has(ends Ends) bool {
	return u.Packages[ends.Source] || u.Packages[ends.Target] || u.Couplings[ends]
}

// pairsOf gives, by its place in the later report, the place in the earlier one of each issue that is in both. An issue is
// looked for by the directories of its packages, and only when every one was, by their import paths among the issues that are
// left: the directories stay when a module gets another path, and the import paths when a module goes to another directory.
func pairsOf(before, after Report) map[int]int {
	pairs, isPaired := map[int]int{}, map[int]bool{}
	for _, by := range []struct{ before, after map[string]string }{{before.places, after.places}, {}} {
		earlier := map[Key]int{}
		for at, issue := range before.Issues {
			if !isPaired[at] {
				earlier[issue.compared(by.before)] = at
			}
		}
		for at, issue := range after.Issues {
			if _, isDone := pairs[at]; isDone {
				continue
			}
			if was, isThere := earlier[issue.compared(by.after)]; isThere {
				pairs[at], isPaired[was] = was, true
			}
		}
	}
	return pairs
}

// compared is the key by which an issue is found in another report, with the places of its packages where they are given, and
// their import paths where not. A strong coupling to a distant package is one issue, a cascading change risk or a global
// complexity by what the history shows of it, and never both: one that takes the other kind did not go away, and has to be
// told as what it became. The two packages of a hidden coupling have no order, as the first is the one whose import path
// sorts first. Its Key, from which its identifier in a document comes, keeps the kind and the import paths.
func (i Issue) compared(places map[string]string) Key {
	key := i.Key()
	if place, isPackage := places[i.Source]; isPackage {
		key.Source = place
	}
	if place, isPackage := places[i.Target]; isPackage {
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
