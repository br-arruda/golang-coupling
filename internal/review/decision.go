package review

import (
	"path"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// Recorded are the decisions that a person recorded about a package that is about to change. There is no answer of any.
type Recorded struct {
	// File is as the one of Shared.
	File string
	// Decisions are in the order of the file.
	Decisions []config.Decision
}

// Decided are the decisions that a person recorded, with the answer that the change gives to each. They excuse nothing: the issues and
// the grade are what they are without them.
type Decided struct {
	// File and HasChanged are as those of Shared.
	File       string
	HasChanged bool
	// Gaps are what keeps a trigger from being checked for every decision.
	Gaps []Gap
	// Told are those with a package that changed or may have changed, and those with a trigger that fired: the ones to review, the ones of which
	// it is not known and the ones to keep, each in the order of the file.
	Told []Decision
	// Others is how many more the file has, and OthersNotKnown of how many of these a trigger was not checked.
	Others, OthersNotKnown int
}

// Answer is what the change says of a decision. Its text is short, in kebab-case, and never changes.
type Answer string

// The answers.
const (
	// ToReview is for a decision with a trigger that fired.
	ToReview Answer = "to-review"
	// NotKnown is for one with none that fired and one that was not checked.
	NotKnown Answer = "not-known"
	// Kept is only for one whose triggers were all checked, when none fired.
	Kept Answer = "kept"
)

// Answers are all of them, in the order of a report.
var Answers = []Answer{ToReview, NotKnown, Kept}

// Decision is one with its answer.
type Decision struct {
	config.Decision
	Answer Answer
	// Changed are its packages that changed.
	Changed []Neighbour
	// Fired are the triggers that brought it back, and Checked those that were checked and did not.
	Fired   []Fired
	Checked []config.Trigger
	// Missing is why the others were not checked.
	Missing []Missing
}

// Fired is a trigger with what fired it: packages when it is Changed, and issues when it is another.
type Fired struct {
	Trigger  config.Trigger
	Packages []Neighbour
	Issues   []balance.Change
}

// Gap is a note about what was not read, with the triggers that cannot be checked for that. The note is empty when there was nothing to
// compare the issues with.
type Gap struct {
	Triggers []config.Trigger
	Note     manifest.Note
	// AtRevision says that it is about the revision alone.
	AtRevision bool
}

// Missing is one thing that was missing to check these triggers of a decision.
type Missing struct {
	Triggers []config.Trigger
	Why      Why
	// Reason is the one of FilesNotCompared and of FilesUnversioned, and empty for any other.
	Reason Reason
	// Names are those of the patterns, of the directories or of the files.
	Names []string
	// Issues are those of IssuesNotCompared.
	Issues []balance.Issue
}

// Why is what was missing. Its text is short, in kebab-case, and never changes.
type Why string

// What may be missing.
const (
	PatternOutside     Why = "pattern-starts-outside"
	PatternSelectsNone Why = "pattern-selects-no-package"
	PlaceNotRead       Why = "place-not-read"
	FilesNotCompared   Why = "files-not-compared"
	FilesNotReadWhole  Why = "files-not-read-whole"
	FilesUnversioned   Why = "files-with-no-earlier-version"
	IssuesNotCompared  Why = "issues-not-compared"
	// NotComparedWhole is for what the Gaps say.
	NotComparedWhole Why = "issues-not-compared-whole"
)

// Grounds are what the answers rest on, besides the review itself. Directories are named as Package has them.
type Grounds struct {
	Decisions []config.Decision
	// Selects says whether the patterns of a decision select this directory.
	Selects func(of config.Decision, directory string) bool
	// Unseen is what of the patterns of a decision stands for nothing that was read.
	Unseen func(of config.Decision) []Missing
	// Packages are those of the project, now and at the revision, each once.
	Packages []Neighbour
	// Comparison is nil when the directory had no package to analyze at the revision.
	Comparison *balance.Comparison
	// Now and Then are what was not read of each side.
	Now, Then []manifest.Note
}

var (
	ofIssues      = []config.Trigger{config.NewIssue, config.WorsenedIssue}
	ofChanges     = []config.Trigger{config.Changed}
	ofWorseIssues = []config.Trigger{config.WorsenedIssue}
)

// Decide gives the answer of the change to each decision. None is kept for what was not checked.
func (r *Review) Decide(on Grounds) {
	decided := r.Decided
	decided.Gaps = gapsOf(on)
	for _, each := range on.Decisions {
		of, isTouched := r.answerTo(each, on, decided.Gaps)
		switch {
		case isTouched || len(of.Fired) > 0:
			decided.Told = append(decided.Told, of)
		case len(of.Missing) > 0:
			decided.OthersNotKnown++
			fallthrough
		default:
			decided.Others++
		}
	}
	slices.SortStableFunc(decided.Told, func(a, b Decision) int { return slices.Index(Answers, a.Answer) - slices.Index(Answers, b.Answer) })
}

// answerTo gives also whether a package of the decision changed or may have changed.
func (r *Review) answerTo(decision config.Decision, on Grounds, gaps []Gap) (Decision, bool) {
	at := func(directory string) bool { return on.Selects(decision, directory) }
	of := Decision{Decision: decision, Changed: r.changedAt(at)}
	fire := func(trigger config.Trigger, by Fired) {
		if by.Trigger = trigger; len(by.Packages)+len(by.Issues) > 0 && slices.Contains(decision.ReviewOn, trigger) {
			of.Fired = append(of.Fired, by)
		}
	}
	fire(config.Changed, Fired{Packages: of.Changed})
	files := r.uncomparedAt(at, on.Packages)
	missing := slices.Concat(on.Unseen(decision), files)
	if on.Comparison != nil {
		isOf := func(issue balance.Issue) bool {
			return slices.ContainsFunc(on.Packages, func(each Neighbour) bool {
				return (each.ImportPath == issue.Source || each.ImportPath == issue.Target) && at(each.Directory)
			})
		}
		about := func(all []balance.Change) []balance.Change {
			return slices.DeleteFunc(slices.Clone(all), func(each balance.Change) bool { return !isOf(each.Issue) })
		}
		fire(config.NewIssue, Fired{Issues: about(balance.NewOnes(on.Comparison.New))})
		fire(config.WorsenedIssue, Fired{Issues: about(on.Comparison.Worsened)})
		if aside := slices.DeleteFunc(slices.Clone(on.Comparison.NotCompared), func(each balance.Issue) bool { return !isOf(each) }); len(aside) > 0 {
			missing = append(missing, Missing{Triggers: ofIssues, Why: IssuesNotCompared, Issues: aside})
		}
	}
	for _, each := range gaps {
		missing = append(missing, Missing{Triggers: each.Triggers, Why: NotComparedWhole})
	}
	of.settle(missing)
	return of, len(of.Changed)+len(files) > 0
}

// settle gives the answer, by what fired and by what was missing to check the other triggers.
func (d *Decision) settle(missing []Missing) {
	open := slices.DeleteFunc(slices.Clone(d.ReviewOn), func(each config.Trigger) bool {
		return slices.ContainsFunc(d.Fired, func(fired Fired) bool { return fired.Trigger == each })
	})
	unchecked := map[config.Trigger]bool{}
	for _, each := range missing {
		each.Triggers = slices.DeleteFunc(slices.Clone(open), func(trigger config.Trigger) bool { return !slices.Contains(each.Triggers, trigger) })
		for _, trigger := range each.Triggers {
			unchecked[trigger] = true
		}
		d.miss(each)
	}
	for _, each := range open {
		if !unchecked[each] {
			d.Checked = append(d.Checked, each)
		}
	}
	switch {
	case len(d.Fired) > 0:
		d.Answer = ToReview
	case len(d.Missing) > 0:
		d.Answer = NotKnown
	default:
		d.Answer = Kept
	}
}

// miss adds what was missing to check a trigger, and is once for what the Gaps say of it.
func (d *Decision) miss(missing Missing) {
	if len(missing.Triggers) == 0 {
		return
	}
	if missing.Why == NotComparedWhole {
		if at := slices.IndexFunc(d.Missing, func(each Missing) bool { return each.Why == NotComparedWhole }); at >= 0 {
			if len(missing.Triggers) > len(d.Missing[at].Triggers) {
				d.Missing[at] = missing
			}
			return
		}
	}
	d.Missing = append(d.Missing, missing)
}

func (r *Review) changedAt(isOf func(directory string) bool) []Neighbour {
	var changed []Neighbour
	for _, each := range r.Packages {
		if each.HasChanged() && isOf(each.Directory) {
			changed = append(changed, Neighbour{ImportPath: each.ImportPath, Directory: each.Directory})
		}
	}
	return changed
}

// notAnalyzed are the reasons of the changed files of which no issue tells, though they are code that the project may have.
var notAnalyzed = []Reason{NotBuilt, BehindTag, Excluded, NotCheckedOut, NeverRead, Links, Submodules, InNoModule, InMixedPlace, InClosedPlace}

// uncomparedAt are the files that changed there, or may have changed, and were not compared, by reason. Those of tests are none of them.
func (r *Review) uncomparedAt(isOf func(directory string) bool, packages []Neighbour) []Missing {
	var all []Missing
	add := func(why Why, reason Reason, files []string) {
		at := slices.IndexFunc(all, func(each Missing) bool { return each.Why == why && each.Reason == reason })
		if at < 0 {
			at = len(all)
			all = append(all, Missing{Triggers: ofChanges, Why: why, Reason: reason})
			if slices.Contains(notAnalyzed, reason) && why == FilesNotCompared {
				all[at].Triggers = config.Triggers
			}
		}
		for _, file := range files {
			if !slices.Contains(all[at].Names, file) { // a submodule may have more than one of the packages
				all[at].Names = append(all[at].Names, file)
			}
		}
	}
	for _, each := range r.Uncompared(packages) {
		switch {
		case !isOf(each.Directory):
		case each.Reason == NotReadWhole:
			add(FilesNotReadWhole, "", each.Files)
		default:
			add(FilesNotCompared, each.Reason, each.Files)
		}
	}
	for _, each := range r.Unknown.Unversioned {
		for _, file := range each.Files {
			if !isOfTests(file) && isOf(path.Dir(file)) {
				add(FilesUnversioned, each.Reason, []string{file})
			}
		}
	}
	return all
}

// hidesNoIssue are the notes that take nothing from the comparison of the issues: what a project does not build with, what it left out by
// itself, what an analysis never reads, and what was found to be otherwise and is set aside issue by issue. Any other note does, also one
// that is not known here, so that a new one never makes a decision kept.
var hidesNoIssue = []string{
	"wide-commits", "volatility-unknown", "submodules-unused", "files-in-submodules", "packages-published", "modules-unused",
	"files-not-built", "files-behind-tags", "files-excluded", "packages-excluded-not-found", "files-in-no-module",
	"test-support", "test-support-not-known", "test-support-sharing-a-path", "imports-of-a-shared-path",
	"patterns-unmatched", "configuration-outside", "rules-unmatched", "rules-removed", "context-outside", "outside-packages-not-read",
	"files-of-no-revision", "prepared-not-known", "links-and-submodules", "names-not-at-the-revision",
}

// gapsOf are the notes that keep the issue triggers from being checked, where a decision has them. The history of either side weighs on what is new and on what is worse,
// and code of the revision that was not read only on what is worse: an issue that it hid is told as new.
func gapsOf(on Grounds) []Gap {
	var gaps []Gap
	add := func(gap Gap) {
		if slices.ContainsFunc(on.Decisions, func(each config.Decision) bool {
			return slices.ContainsFunc(each.ReviewOn, func(trigger config.Trigger) bool { return slices.Contains(gap.Triggers, trigger) })
		}) {
			gaps = append(gaps, gap)
		}
	}
	if on.Comparison == nil {
		add(Gap{Triggers: ofIssues})
		return gaps
	}
	hides := func(note manifest.Note) bool { return !slices.Contains(hidesNoIssue, note.Name) }
	for _, each := range on.Now {
		if hides(each) {
			add(Gap{Triggers: ofIssues, Note: each})
		}
	}
	for _, each := range on.Then {
		isTold := slices.ContainsFunc(on.Now, func(note manifest.Note) bool { return note.Name == each.Name })
		if !hides(each) || isTold {
			continue
		}
		gap := Gap{Triggers: ofWorseIssues, Note: each, AtRevision: true}
		if each.OnlyForFindings() {
			gap.Triggers = ofIssues
		}
		add(gap)
	}
	return gaps
}
