package review

import (
	"cmp"
	"path"
	"slices"
	"strings"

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
	// OthersMissing is what was missing for these, but for what the Gaps say, in the order of the file.
	OthersMissing []MissingOfOthers
}

// MissingOfOthers is one thing that was missing to check these triggers of each of these decisions, by their ids.
type MissingOfOthers struct {
	Missing
	Decisions []string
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
	// Uncompared are its files that changed and were not compared, for which none of its triggers is missing.
	Uncompared []Missing
	// MissesThroughOutside says that CrossTeam is among the Checked, though a use through a type from outside the project was not looked for.
	MissesThroughOutside bool
}

// Fired is a trigger with what fired it: packages when it is Changed, names when it is CrossTeam, and issues when it is another.
type Fired struct {
	Trigger  config.Trigger
	Packages []Neighbour
	Issues   []balance.Change
	Crossed  []Crossed
}

// Gap is a note about what was not read, with the triggers that cannot be checked for that. The note is empty when there was nothing to
// compare the issues with. One that bears on some packages is told with their decisions.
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
	// Reason is the one of the files that were not compared or that have no earlier version, the name of the note for ReferencesNotWhole and
	// for VolatilityNotWhole, and empty for any other.
	Reason Reason
	// Names are those of the patterns, of the directories or of the files.
	Names []string
	// AtRevision says of PatternSelectsNone that the patterns did select a package of the revision, and of ReferencesNotWhole that they are
	// missing there and may not be now.
	AtRevision bool
	// Issues are those of IssuesNotCompared.
	Issues []balance.Issue
}

// Why is what was missing. Its text is short, in kebab-case, and never changes.
type Why string

// What may be missing.
const (
	PatternOutside     Why = "pattern-starts-outside"
	PatternSelectsNone Why = "pattern-selects-no-package"
	// PackagesGone is for packages that a pattern selected at the revision and that are there no more, when it selects others.
	PackagesGone      Why = "packages-gone"
	PlaceNotRead      Why = "place-not-read"
	FilesNotCompared  Why = "files-not-compared"
	FilesNotReadWhole Why = "files-not-read-whole"
	FilesUnversioned  Why = "files-with-no-earlier-version"
	// The importers are files of other packages that import one of the decision.
	ImportersNotCompared Why = "importers-not-compared"
	ImportersUnversioned Why = "importers-with-no-earlier-version"
	IssuesNotCompared    Why = "issues-not-compared"
	// ReferencesNotWhole is for a note that names the packages, from or to which a reference may be missing.
	ReferencesNotWhole Why = "references-not-found-whole"
	// VolatilityNotWhole is for packages whose volatility does not count what their files did in another directory, so that an issue of theirs
	// may be missing or milder.
	VolatilityNotWhole Why = "volatility-not-known-whole"
	// IssuesNotPaired is for packages with an issue that is told as new and that a package which is no more may have had.
	IssuesNotPaired Why = "issues-not-paired"
	// NotComparedWhole is for what the Gaps say.
	NotComparedWhole Why = "issues-not-compared-whole"
	OwnersNotKnown   Why = "owners-not-known"
	// UsersNotRead are files that import a package of the decision with a changed name, or that are in one and import such a package.
	UsersNotRead Why = "users-not-read"
	// UsesNotWhole is for what the Gaps say of the uses, or of the owners of all of them.
	UsesNotWhole Why = "uses-not-found-whole"
)

// Grounds are what the answers rest on, besides the review itself. Directories are named as Package has them.
type Grounds struct {
	Decisions []config.Decision
	// Selects says whether the patterns of a decision select this directory.
	Selects func(of config.Decision, directory string) bool
	// Unseen is what of the patterns of a decision stands for nothing that was read.
	Unseen func(of config.Decision) []Missing
	// Imports are the packages that a file names in its imports, by directory, as it is now: none for one that is gone, and for one of which the
	// model takes no coupling. It is false when they cannot be read.
	Imports func(file string) (directories []string, isRead bool)
	// Packages are those of the project, now and at the revision, each once.
	Packages []Neighbour
	// Comparison is nil when the directory had no package to analyze at the revision.
	Comparison *balance.Comparison
	// Crossed are the changed names with a use of other owners, where the name or the use is in one of these packages, and the files of such
	// uses of which the owners are not known. NoOwners is why nobody is known to own any file, nil when a person declared it.
	Crossed  func(isOf func(directory string) bool) ([]Crossed, []string)
	NoOwners *manifest.Note
	// Unread are the files of now in which no use is looked for, and that may have one of a changed name, across owners.
	Unread []UnreadUser
	// Reach is the packages of either side of a use that a changed file which was not compared may have or may declare the name of. It is false
	// when nobody knows them.
	Reach func(file string) (directories []string, isKnown bool)
	// Now and Then are what was not read of each side.
	Now, Then []manifest.Note
	// ThroughOutside says that the project uses packages from outside it, whose types were not read.
	ThroughOutside bool
	// NotPaired is where an issue of now may be one of the revision that got worse, though it is told as new, as nothing shows that its package
	// is one that is no more. It is nil when there is none.
	NotPaired *Within
	// Within is where such a note of a side bears, nil when it bears on any package.
	Within func(note manifest.Note, atRevision bool) *Within
}

// Within are the packages that a note names, and those that may be an end of what is missing for it, by directory. What is missing is a
// reference, but for one that says otherwise.
type Within struct {
	Why             Why
	Packages, Reach []string
}

// UnreadUser is such a file, with its package and those with the names, by directory.
type UnreadUser struct {
	File        string
	Directories []string
}

var (
	ofIssues      = []config.Trigger{config.NewIssue, config.WorsenedIssue}
	ofChanges     = []config.Trigger{config.Changed}
	ofWorseIssues = []config.Trigger{config.WorsenedIssue}
	ofOwners      = []config.Trigger{config.CrossTeam}
)

// Decide gives the answer of the change to each decision. None is kept for what was not checked.
func (r *Review) Decide(on Grounds) {
	decided := r.Decided
	importers, hidden := r.importers(on)
	uncompared := r.uncomparedForOwners(on)
	gaps, partial := gapsOf(on, hidden)
	decided.Gaps = gaps
	for _, each := range on.Decisions {
		of, isTouched := r.answerTo(each, on, importers, uncompared, gaps, partial)
		switch {
		case isTouched || len(of.Fired) > 0:
			decided.Told = append(decided.Told, of)
		case len(of.Missing) > 0:
			decided.OthersNotKnown++
			decided.missOfOther(of)
			fallthrough
		default:
			decided.Others++
		}
	}
	slices.SortStableFunc(decided.Told, func(a, b Decision) int { return slices.Index(Answers, a.Answer) - slices.Index(Answers, b.Answer) })
}

// missOfOther keeps what was missing for a decision that is only counted, once for all those for which it is the same.
func (d *Decided) missOfOther(of Decision) {
	for _, each := range of.Missing {
		if each.Why == NotComparedWhole || each.Why == UsesNotWhole {
			continue
		}
		at := slices.IndexFunc(d.OthersMissing, func(one MissingOfOthers) bool { return one.isSameAs(each) })
		if at < 0 {
			at = len(d.OthersMissing)
			d.OthersMissing = append(d.OthersMissing, MissingOfOthers{Missing: each})
		}
		d.OthersMissing[at].Decisions = append(d.OthersMissing[at].Decisions, of.ID)
	}
}

func (m Missing) isSameAs(other Missing) bool {
	return m.Why == other.Why && m.Reason == other.Reason && m.AtRevision == other.AtRevision && slices.Equal(m.Triggers, other.Triggers) &&
		slices.Equal(m.Names, other.Names) && slices.Equal(m.Issues, other.Issues)
}

// answerTo gives also whether a package of the decision changed or may have changed.
func (r *Review) answerTo(decision config.Decision, on Grounds, importers, uncompared []importer, gaps []Gap, partial []partialGap) (Decision, bool) {
	at := func(directory string) bool { return on.Selects(decision, directory) }
	of := Decision{Decision: decision, Changed: r.changedAt(at)}
	fire := func(trigger config.Trigger, by Fired) {
		if by.Trigger = trigger; len(by.Packages)+len(by.Issues)+len(by.Crossed) > 0 && slices.Contains(decision.ReviewOn, trigger) {
			of.Fired = append(of.Fired, by)
		}
	}
	fire(config.Changed, Fired{Packages: of.Changed})
	files := r.uncomparedAt(at, on.Packages)
	of.Uncompared = slices.DeleteFunc(slices.Clone(files), func(each Missing) bool { return hasOneOf(decision, each.Triggers) })
	missing := slices.Concat(on.Unseen(decision), files, importersOf(at, importers, files))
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
	crossed, unknown := on.Crossed(at)
	fire(config.CrossTeam, Fired{Crossed: crossed})
	if len(unknown) > 0 {
		missing = append(missing, Missing{Triggers: ofOwners, Why: OwnersNotKnown, Names: unknown})
	}
	missing = append(missing, ofUsers(at, on.Unread, uncompared)...)
	missing = append(missing, ofSome(at, partial)...)
	for _, each := range gaps {
		missing = append(missing, Missing{Triggers: each.Triggers, Why: NotComparedWhole}, Missing{Triggers: each.Triggers, Why: UsesNotWhole})
	}
	of.settle(missing)
	of.MissesThroughOutside = on.ThroughOutside && slices.Contains(of.Checked, config.CrossTeam)
	return of, len(of.Changed)+len(files) > 0
}

// settle gives the answer, by what fired and by what was missing to check the other triggers.
func (d *Decision) settle(missing []Missing) {
	open := slices.DeleteFunc(slices.Clone(d.ReviewOn), func(each config.Trigger) bool {
		return slices.ContainsFunc(d.Fired, func(fired Fired) bool { return fired.Trigger == each })
	})
	unchecked := map[config.Trigger]bool{}
	for _, each := range missing {
		isOut := func(trigger config.Trigger) bool {
			isOfUses := trigger == config.CrossTeam
			return !slices.Contains(each.Triggers, trigger) || each.Why == NotComparedWhole && isOfUses || each.Why == UsesNotWhole && !isOfUses
		}
		each.Triggers = slices.DeleteFunc(slices.Clone(open), isOut)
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
	if missing.Why == NotComparedWhole || missing.Why == UsesNotWhole {
		if at := slices.IndexFunc(d.Missing, func(each Missing) bool { return each.Why == missing.Why }); at >= 0 {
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

// importer is a file that no issue tells of, or not whether it is new, with the packages that it imports.
type importer struct {
	file        string
	why         Why
	reason      Reason
	directories []string
}

// importers are the changed files that no analysis read, and those with no earlier version: an issue of one has as its other end a package
// that it imports. The hidden ones are those of which nobody knows what they import.
func (r *Review) importers(on Grounds) (importers []importer, hidden []string) {
	take := func(why Why, all []NotCompared) {
		for _, each := range all {
			for _, file := range each.Files {
				if isOfTests(file) || why == ImportersNotCompared && !isUnread(each.Reason, file) {
					continue
				}
				if directories, isRead := on.Imports(file); !isRead {
					hidden = append(hidden, file)
				} else if len(directories) > 0 {
					importers = append(importers, importer{file, why, each.Reason, directories})
				}
			}
		}
	}
	if slices.ContainsFunc(on.Decisions, func(each config.Decision) bool { return hasOneOf(each, ofIssues) }) {
		take(ImportersNotCompared, r.Unknown.NotCompared)
		take(ImportersUnversioned, r.Unknown.Unversioned)
	}
	return importers, hidden
}

func hasOneOf(decision config.Decision, triggers []config.Trigger) bool {
	return slices.ContainsFunc(decision.ReviewOn, func(each config.Trigger) bool { return slices.Contains(triggers, each) })
}

// importersOf are the files that import a package there, but for these, which are told already.
func importersOf(isOf func(directory string) bool, importers []importer, told []Missing) []Missing {
	var all []Missing
	for _, each := range importers {
		isTold := slices.ContainsFunc(told, func(one Missing) bool { return slices.Contains(one.Names, each.file) })
		if isTold || !slices.ContainsFunc(each.directories, isOf) {
			continue
		}
		at := slices.IndexFunc(all, func(one Missing) bool { return one.Why == each.why && one.Reason == each.reason })
		if at < 0 {
			at = len(all)
			all = append(all, Missing{Triggers: ofIssues, Why: each.why, Reason: each.reason})
		}
		all[at].Names = append(all[at].Names, each.file)
	}
	return all
}

// notAnalyzed are the reasons of the changed files of which no issue tells, though they are code that the project may have.
var notAnalyzed = []Reason{NotBuilt, BehindTag, Excluded, NotCheckedOut, NeverRead, Links, Submodules, InNoModule, InMixedPlace, InClosedPlace}

// isUnread says whether no issue tells of a changed file that may be code of the project. Of one that is Filtered nobody knows whether it is read.
func isUnread(reason Reason, file string) bool {
	return slices.Contains(notAnalyzed, reason) || reason == Filtered && strings.HasSuffix(file, ".go")
}

// uncomparedAt are the files that changed there, or may have changed, and were not compared, by reason. Those of tests are none of them.
func (r *Review) uncomparedAt(isOf func(directory string) bool, packages []Neighbour) []Missing {
	var all []Missing
	add := func(why Why, reason Reason, files []string) {
		for _, file := range files {
			if reason == NotGo && r.Decided.HasChanged && file == r.Decided.File {
				continue // which the review tells by itself
			}
			triggers := ofChanges
			if why == FilesNotCompared && isUnread(reason, file) || why == FilesUnversioned {
				triggers = append(slices.Clone(ofChanges), ofIssues...)
			}
			at := slices.IndexFunc(all, func(each Missing) bool {
				return each.Why == why && each.Reason == reason && slices.Equal(each.Triggers, triggers)
			})
			if at < 0 {
				at = len(all)
				all = append(all, Missing{Triggers: triggers, Why: why, Reason: reason})
			}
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

// uncomparedForOwners are the Go files that changed anywhere and were not compared: a name of one may have changed, and have users of other
// owners, and one may use what others own. It has no directories where any package may be of such a use.
func (r *Review) uncomparedForOwners(on Grounds) []importer {
	if !slices.ContainsFunc(on.Decisions, func(each config.Decision) bool { return hasOneOf(each, ofOwners) }) {
		return nil
	}
	var all []importer
	for _, each := range r.uncomparedAt(func(string) bool { return true }, on.Packages) {
		for _, file := range each.Names {
			if !strings.HasSuffix(file, ".go") && each.Reason != Submodules {
				continue
			}
			directories, isKnown := on.Reach(file)
			if !isKnown {
				directories = nil
			}
			all = append(all, importer{file, each.Why, each.Reason, directories})
		}
	}
	return all
}

// ofUsers are the files for which nobody knows whether a changed name crosses to other owners from or to a package there.
func ofUsers(isOf func(directory string) bool, unread []UnreadUser, uncompared []importer) []Missing {
	var all []Missing
	isTold := map[string]bool{}
	add := func(why Why, reason Reason, file string, directories []string) {
		if isTold[file] || len(directories) > 0 && !slices.ContainsFunc(directories, isOf) {
			return
		}
		isTold[file] = true
		at := slices.IndexFunc(all, func(one Missing) bool { return one.Why == why && one.Reason == reason })
		if at < 0 {
			at = len(all)
			all = append(all, Missing{Triggers: ofOwners, Why: why, Reason: reason})
		}
		all[at].Names = append(all[at].Names, file)
	}
	for _, each := range uncompared {
		add(each.why, each.reason, each.file, each.directories)
	}
	for _, each := range unread {
		add(UsersNotRead, "", each.File, each.Directories)
	}
	return all
}

// hidesNoIssue are the notes that take nothing from the comparison of the issues: what a project does not build with, what it left out by
// itself, what an analysis never reads, and what was found to be otherwise and is set aside issue by issue. Any other note does, also one
// that is not known here, so that a new one never makes a decision kept.
var hidesNoIssue = []string{
	"wide-commits", "volatility-unknown", "commits-from-elsewhere", "submodules-unused", "files-in-submodules", "packages-published", "modules-unused", "module-files-not-used",
	"files-not-built", "files-behind-tags", "files-excluded", "packages-excluded-not-found", "files-in-no-module",
	"test-support", "test-support-not-known", "test-support-sharing-a-path", "imports-of-a-shared-path",
	"patterns-unmatched", "configuration-outside", "rules-unmatched", "rules-removed", "context-outside", "outside-packages-not-read",
	"files-of-no-revision", "prepared-not-known", "links-and-submodules", "names-not-at-the-revision",
}

// gapsOf are the notes that keep the triggers of the issues and of the owners from being checked, where a decision has them. The history of either side weighs on what is new and on what is worse,
// and code of the revision that was not read only on what is worse: an issue that it hid is told as new. Code of either side that was not
// read may have a use of a name. The partial ones bear only on some packages.
func gapsOf(on Grounds, hidden []string) (gaps []Gap, partial []partialGap) {
	add := func(gap Gap) {
		gap.Triggers = slices.DeleteFunc(slices.Clone(gap.Triggers), func(trigger config.Trigger) bool {
			return !slices.ContainsFunc(on.Decisions, func(each config.Decision) bool { return slices.Contains(each.ReviewOn, trigger) })
		})
		if len(gap.Triggers) == 0 {
			return
		}
		if gap.Note.Name != "" {
			if within := on.Within(gap.Note, gap.AtRevision); within != nil {
				partial = append(partial, partialGap{gap, *within})
				return
			}
		}
		gaps = append(gaps, gap)
	}
	if on.Comparison == nil {
		add(Gap{Triggers: ofIssues})
	}
	if on.NoOwners != nil {
		add(Gap{Triggers: ofOwners, Note: *on.NoOwners})
	}
	bears := func(note manifest.Note, onIssues []config.Trigger) []config.Trigger {
		var triggers []config.Trigger
		if on.Comparison != nil {
			triggers = append(triggers, onIssues...)
		}
		if on.NoOwners == nil && !note.OnlyForFindings() {
			triggers = append(triggers, ofOwners...)
		}
		return triggers
	}
	if len(hidden) > 0 && on.Comparison != nil {
		add(Gap{Triggers: ofIssues, Note: manifest.ImportsNotRead(hidden)})
	}
	hides := func(note manifest.Note) bool { return !slices.Contains(hidesNoIssue, note.Name) }
	for _, each := range on.Now {
		if hides(each) {
			add(Gap{Triggers: bears(each, ofIssues), Note: each})
		}
	}
	for _, each := range on.Then {
		isTold := slices.ContainsFunc(on.Now, func(note manifest.Note) bool { return note.Name == each.Name })
		if !hides(each) || isTold && on.Within(each, true) == nil {
			continue
		}
		onIssues := ofWorseIssues
		if each.OnlyForFindings() {
			onIssues = ofIssues
		}
		add(Gap{Triggers: bears(each, onIssues), Note: each, AtRevision: true})
	}
	if on.NotPaired != nil {
		partial = append(partial, partialGap{Gap{Triggers: ofWorseIssues}, *on.NotPaired})
	}
	return gaps, partial
}

type partialGap struct {
	Gap
	within Within
}

// ofSome are the notes for which a reference from or to a package there, or an issue of it, may be missing. What is so on both sides is told of now.
func ofSome(isOf func(directory string) bool, partial []partialGap) []Missing {
	var all []Missing
	for _, each := range partial {
		if !slices.ContainsFunc(each.within.Reach, isOf) {
			continue
		}
		missing := Missing{Triggers: each.Triggers, Why: cmp.Or(each.within.Why, ReferencesNotWhole), Reason: Reason(each.Note.Name), Names: each.within.Packages, AtRevision: each.AtRevision}
		if !slices.ContainsFunc(all, func(one Missing) bool { return one.Reason == missing.Reason && slices.Equal(one.Names, missing.Names) }) {
			all = append(all, missing)
		}
	}
	return all
}
