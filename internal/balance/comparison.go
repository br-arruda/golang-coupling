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
	// Moves are the packages of the later project that were in another directory in the earlier one. It is inferred from what they declare,
	// and says where an issue was only when neither its directories nor its import paths do.
	Moves []coupling.PackageMove
	// LessSevere are those of Unchanged and of Worsened that have a lower severity now and that the directories of their packages did not find:
	// where a package is may be all that changed. One of Worsened grew by what it counts, and a list that leaves out the Low ones would not
	// say what it was.
	LessSevere []Change
	// NotReadWhole is the code of the later report that could not be read whole, with which no gate passes. That of the revision is not here:
	// an issue of it may be missing, and is then told as new.
	NotReadWhole []NotReadWhole
	// ScoreDelta is the later balance score less the earlier one.
	ScoreDelta    float64
	Before, After Grade
	// had is the severity that the import of an issue already had, by the key of the issue, where the import may be of more than one package.
	had map[Key]Severity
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
// it becomes a Medium one. The moves are those of the packages that were in another directory in the earlier one.
func Compare(before, after Report, moves ...coupling.PackageMove) Comparison {
	comparison := Comparison{
		Before: before.Grade, After: after.Grade, NotReadWhole: after.NotReadWhole, Moves: moves, had: severitiesOfImports(before, after, moves),
	}
	if !isSameScore(before.Score, after.Score) {
		comparison.ScoreDelta = after.Score - before.Score
	}
	pairs := pairsOf(before, after, moves)
	isThere := map[int]bool{}
	for at, issue := range after.Issues {
		was, isOld := pairs[at]
		if !isOld {
			comparison.New = append(comparison.New, issue)
			continue
		}
		isThere[was.at] = true
		old := before.Issues[was.at]
		if was.isElsewhere && issue.Severity < old.Severity {
			comparison.LessSevere = append(comparison.LessSevere, Change{Issue: issue, Was: old})
		}
		if issue.isWorseThan(old) {
			comparison.Worsened = append(comparison.Worsened, Change{Issue: issue, Was: old})
			continue
		}
		comparison.Unchanged++
	}
	for at, issue := range before.Issues {
		if !isThere[at] {
			comparison.Resolved = append(comparison.Resolved, issue)
		}
	}
	return comparison
}

// severitiesOfImports gives, for each issue of the later report about a strong coupling by an import that may be of more than one package, in
// either report, the severity of the worst one that the same import had in the earlier report: by the directory of the package that imports and
// the path that its files write. For a package that moved it is the directory where it was, unless the import is still there or is the one of
// another package that came from it. As one of these packages alone is the one, another that the import may
// be of now is no more than that.
func severitiesOfImports(before, after Report, moves []coupling.PackageMove) map[Key]Severity {
	if len(before.undecided)+len(after.undecided) == 0 {
		return nil
	}
	importOf := func(issue Issue, places map[string]string) Ends {
		return Ends{cmp.Or(places[issue.Source], issue.Source), coupling.WrittenPath(issue.Target)}
	}
	worst, isUndecided := map[Ends]Severity{}, map[Ends]bool{}
	for _, each := range before.Issues {
		if each.isOfStrongCoupling() {
			of := importOf(each, before.places)
			worst[of] = max(worst[of], each.Severity)
			isUndecided[of] = isUndecided[of] || before.undecided[Ends{each.Source, each.Target}]
		}
	}
	by := map[Ends]string{} // the package of now that has each of these imports
	for _, each := range after.Issues {
		if each.isOfStrongCoupling() {
			by[importOf(each, after.places)] = each.Source
		}
	}
	had, were := map[Key]Severity{}, placesBefore(after.places, moves)
	for _, each := range after.Issues {
		of := importOf(each, after.places)
		if _, isThere := worst[of]; !isThere && each.isOfStrongCoupling() {
			of = importOf(each, were)
			if by[of] = cmp.Or(by[of], each.Source); by[of] != each.Source {
				continue
			}
		}
		if each.isOfStrongCoupling() && (isUndecided[of] || after.undecided[Ends{each.Source, each.Target}]) {
			had[each.Key()] = worst[of]
		}
	}
	return had
}

// pair is the place of an issue in the earlier report.
type pair struct {
	at int
	// isElsewhere says that it was not found by the directories of its packages.
	isElsewhere bool
}

// pairsOf gives, by its place in the later report, the place in the earlier one of each issue that is in both. An issue is
// looked for by the directories of its packages, and only when every one was, by their import paths among the issues that are
// left: the directories stay when a module gets another path, and the import paths when a module goes to another directory. What is
// still left is looked for by where the files of its packages were, which is only inferred.
func pairsOf(before, after Report, moves []coupling.PackageMove) map[int]pair {
	pairs, isPaired := map[int]pair{}, map[int]bool{}
	for i, by := range []struct{ before, after map[string]string }{
		{before.places, after.places}, {coupling.PathsBeside(before.places, after.places), coupling.PathsBeside(after.places, before.places)},
		{before.places, placesBefore(after.places, moves)},
	} {
		earlier := map[Key][]int{} // more than one of some packages that share a path and went to other directories together
		for at, issue := range before.Issues {
			if !isPaired[at] {
				key := issue.compared(by.before)
				earlier[key] = append(earlier[key], at)
			}
		}
		for at, issue := range after.Issues {
			key := issue.compared(by.after)
			if _, isDone := pairs[at]; isDone || len(earlier[key]) == 0 {
				continue
			}
			was := earlier[key][0]
			earlier[key] = earlier[key][1:]
			pairs[at], isPaired[was] = pair{was, i > 0}, true
		}
	}
	return pairs
}

// placesBefore are the places of the packages with, for each that moved, the one where most of its files were.
func placesBefore(places map[string]string, moves []coupling.PackageMove) map[string]string {
	if len(moves) == 0 {
		return places
	}
	was := map[string]string{}
	for _, each := range moves {
		was[each.Now] = each.Was
	}
	before := map[string]string{}
	for importPath, place := range places {
		before[importPath] = cmp.Or(was[place], place)
	}
	return before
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
	// NotReadWhole is the code with which no gate passes, whatever the issues are.
	NotReadWhole []NotReadWhole
	// Blocking are the new issues that block and then those that rose to the severity, none when the project passes.
	Blocking []Change
	// Already is how many worsened issues do not block because they had this severity, or one above, before the change, and
	// Below how many because they do not reach it now. The diagnostics are in none of the two.
	Already, Below int
	// OfOneImport is how many do not block, new or worse, because the same import, which may be of more than one package, had an issue of this
	// severity, or one above, before the change.
	OfOneImport int
}

// Passed says whether nothing blocks the project.
func (r Ratchet) Passed() bool { return len(r.NotReadWhole)+len(r.Blocking) == 0 }

// Ratchet judges the change. It fails on an issue of this severity or above, DefaultRatchet when it is 0, that is new or
// was below it, and never on a diagnostic. One that only grew within the severity that it had does not fail it: a gate that
// stops every import in a package that is already told is one that a person turns off. Code of now that could not be read whole fails it.
func (c Comparison) Ratchet(failOn Severity) Ratchet {
	verdict := Ratchet{FailOn: cmp.Or(failOn, DefaultRatchet), NotReadWhole: c.NotReadWhole}
	for _, issue := range slices.Concat(NewOnes(c.New), c.Worsened) {
		isNew := issue.Was == Issue{}
		switch {
		case issue.Kind.Diagnostic():
		case issue.Severity >= verdict.FailOn && issue.Was.Severity < verdict.FailOn && c.had[issue.Key()] >= verdict.FailOn:
			verdict.OfOneImport++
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
