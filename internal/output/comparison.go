package output

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// Baseline is the analysis of a revision of the same directory, and what changed from it.
type Baseline struct {
	// Revision is as the person named it.
	Revision string
	// Commit is the whole name of the one that the revision is.
	Commit   string
	Project  *coupling.Project
	Manifest manifest.Manifest
	// CoChanges are the pairs of files that had changed together.
	CoChanges  []balance.CoChange
	Comparison balance.Comparison
	// Moves are the packages that are in another directory than at the revision, as what they declare shows.
	Moves coupling.InferredMoves
}

// Comparison is the text that tells a person what changed from a revision. It closes as the summary does.
type Comparison struct {
	Summary
	Baseline Baseline
	// All lists the issues of Low severity too, in place of their number.
	All bool
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (c Comparison) Write(w io.Writer) error {
	changed := c.Baseline.Comparison
	numbers := []string{
		fmt.Sprintf("New: %d", len(changed.New)),
		fmt.Sprintf("Resolved: %d", len(changed.Resolved)),
		fmt.Sprintf("Worsened: %d", len(changed.Worsened)),
		fmt.Sprintf("Unchanged: %d", changed.Unchanged),
	}
	notCompared := ""
	if len(changed.NotCompared) > 0 {
		numbers = append(numbers, fmt.Sprintf("Not compared: %d", len(changed.NotCompared)))
		notCompared = c.list("Issues Not Compared:", namesOf(c.Project), balance.NewOnes(changed.NotCompared))
	}
	if len(changed.OfTestSupport) > 0 {
		numbers = append(numbers, fmt.Sprintf("Of test support now: %d", len(changed.OfTestSupport)))
	}
	return writeText(w, joined("\n",
		c.heading("Coupling Baseline Diff"),
		section("Issues:", numbers...),
		c.list("New Issues:", namesOf(c.Project), balance.NewOnes(changed.New)),
		c.list("Resolved Issues:", namesOf(c.Baseline.Project), balance.NewOnes(changed.Resolved)),
		c.list("Worsened Issues:", namesOf(c.Project), changed.Worsened),
		c.lessSevere(),
		notCompared,
		c.ofTestSupport(),
		c.closing(),
	))
}

// ofTestSupport tells the issues that are not resolved, as what they rest on is test support now, and is empty when there is none.
func (c Comparison) ofTestSupport() string {
	issues := c.Baseline.Comparison.OfTestSupport
	if len(issues) == 0 {
		return ""
	}
	return c.list("Issues Not Resolved, as What They Rest On Is Test Support Now:", namesOf(c.Baseline.Project), balance.NewOnes(issues))
}

// lessSevere tells the issues of packages in other directories that have a lower severity than they had, each one whatever its severity is
// now, and is empty when there is none.
func (c Comparison) lessSevere() string {
	return section("Less Severe Issues of Packages in Other Directories:", linesOfLessSevere(c.Baseline.Comparison.LessSevere, namesOf(c.Project))...)
}

// linesOfLessSevere are none for no issue.
func linesOfLessSevere(issues []balance.Change, names names) []string {
	if len(issues) == 0 {
		return nil
	}
	return append(listOf(issues, names.change), "None is resolved: where its package is may be all that changed, as the commits made before a move count for "+
		"the directory that had the files.")
}

func (c Comparison) heading(title string) string {
	changed := c.Baseline.Comparison
	return fmt.Sprintf("%s\n"+
		"═══════════════════════════════════════════════════════════\n"+
		"Baseline: %s (%s)\nGrade: %s -> %s\n%s"+scoreDelta+": %s\n",
		title, legible.Name(c.Baseline.Revision), ShortCommit(c.Baseline.Commit), changed.Before, changed.After,
		linesOf(c.Report.Reason.WorstCaseNote, c.Report.Cap()), deltaText(changed.ScoreDelta, 3))
}

// list tells issues of now or of the revision, with the names that the packages have there: an import path may be that of
// another directory since then.
func (c Comparison) list(title string, names names, issues []balance.Change) string {
	low, diagnostics := 0, 0
	var lines []string
	for _, issue := range issues {
		if issue.Severity == balance.Low && !c.All {
			low++
			continue
		}
		if issue.Kind.Diagnostic() {
			diagnostics++
		}
		lines = append(lines, names.change(issue))
	}
	if note := amongThese(diagnostics); note != "" {
		lines = append(lines, note)
	}
	if low > 0 {
		lines = append(lines, lowNotListed(low))
	}
	if len(lines) == 0 {
		lines = []string{"(none)"}
	}
	return section(title, lines...)
}

// notes are those of the pairs, and those of the analysis of the revision that the current one does not have.
func (b Baseline) notes(current Summary) []manifest.Note {
	notes := b.notesOfPairs(current, func(manifest.Naming) string { return "the baseline" })
	for _, note := range b.Manifest.Notes {
		if !slices.Contains(current.Manifest.Notes, note) {
			notes = append(notes, note)
		}
	}
	return notes
}

// notesOfPairs are how the issues of now were found in the analysis of the revision, when the packages are not where they were
// or not of the modules that they were, and what a resolved one says less than it seems to. The function names the revision.
func (b Baseline) notesOfPairs(current Summary, revision func(in manifest.Naming) string) []manifest.Note {
	var notes []manifest.Note
	if changes := current.Project.ModuleChanges(b.Project); len(changes) > 0 {
		notes = append(notes, manifest.NoteOf("module-path", func(in manifest.Naming) string { return toldChanges(changes, in, revision(in)) }))
	}
	byPath := current.Project.PackageMoves(b.Project)
	if len(byPath) > 0 {
		notes = append(notes, manifest.NoteOf("moved-packages", func(in manifest.Naming) string { return toldMoves(byPath, in, revision(in)) }))
	}
	inferred := slices.DeleteFunc(b.Moves.Pairs(), func(each coupling.PackageMove) bool { return slices.Contains(byPath, each) })
	if len(inferred) > 0 {
		notes = append(notes, manifest.NoteOf("packages-from-elsewhere", func(in manifest.Naming) string {
			return toldInferred(inferred, current.toldArrivals(), in, revision(in))
		}))
	}
	if joined := b.Moves.Joined; len(joined) > 0 {
		notes = append(notes, manifest.NoteOf("packages-in-others", func(in manifest.Naming) string { return toldJoined(joined, in, revision(in)) }))
	}
	if gone, came := b.notPaired(current.Project, slices.Concat(byPath, inferred)); len(gone) > 0 {
		notes = append(notes, manifest.NoteOf("packages-not-paired", func(in manifest.Naming) string {
			name := func(each string) string { return in.Name(each) }
			return "Issues of the same kinds are told as resolved with packages that are no more (" + startOf(gone, "%d more", "%d more", name) +
				") and as new with others that " + revision(in) + " does not have (" + startOf(came, "%d more", "%d more", name) +
				"). What these declare does not show that one is the other: a package that was renamed and written again in one change, generated code that moved and another package of the same template all look so."
		}))
	}
	if gone := b.resolvedElsewhere(current.Project, slices.Concat(byPath, inferred)); gone > 0 {
		notes = append(notes, manifest.NoteOf("resolved-elsewhere", func(in manifest.Naming) string {
			inFormat := strings.ReplaceAll(revision(in), "%", "%%")
			return numbered(gone,
				"%d issue of "+inFormat+" is told as resolved, and has", "%d issues of "+inFormat+" are told as resolved, and have") +
				" a package that is in another directory now. The move may be all that changed, as the commits made before it count for the directory that had the files."
		}))
	}
	if resolved := len(b.Comparison.Resolved); resolved > 0 && current.Report.NotCheckedOut > 0 {
		notes = append(notes, manifest.NoteOf("resolved-issues", func(in manifest.Naming) string {
			inFormat := strings.ReplaceAll(revision(in), "%", "%%")
			return numbered(resolved,
				"%d issue of "+inFormat+" is told as resolved, and may be", "%d issues of "+inFormat+" are told as resolved, and may be") +
				" in the Go files that are not in this checkout, which is sparse."
		}))
	}
	return notes
}

// notPaired are the packages that are no more and those that are new, where the first ones had the kinds of issue that count in the grade and that the others have, and
// nothing shows that any of them is the same one: a person may know it. So are those that a package has such an issue with, as generated code
// that moved and that another package writes in.
func (b Baseline) notPaired(now *coupling.Project, moves []coupling.PackageMove) (gone, came []string) {
	places, was := namesOf(now), namesOf(b.Project)
	isTold := map[string]bool{}
	for _, each := range moves {
		isTold[each.Was], isTold[each.Now] = true, true
	}
	for _, each := range b.Moves.Joined {
		isTold[each.Was] = true
	}
	// of has the packages by the kind of the issue and, for those at the other end of it, by the package that the issue is of.
	of := func(issues []balance.Issue, side, other names) map[[2]string][]string {
		isThere, found := map[string]bool{}, map[[2]string][]string{}
		for _, place := range other {
			isThere[place] = true
		}
		for _, issue := range issues {
			if issue.Severity <= balance.Low || issue.Kind.Diagnostic() {
				continue
			}
			for as, end := range map[[2]string]string{{string(issue.Kind)}: issue.Source, {string(issue.Kind), "with " + side[issue.Source]}: issue.Target} {
				if place, isPackage := side[end]; isPackage && !isThere[place] && !isTold[place] {
					found[as] = append(found[as], place)
				}
			}
		}
		return found
	}
	resolved, added := of(b.Comparison.Resolved, was, places), of(b.Comparison.New, places, was)
	for kind, packages := range resolved {
		if len(added[kind]) > 0 {
			gone, came = append(gone, packages...), append(came, added[kind]...)
		}
	}
	slices.Sort(gone)
	slices.Sort(came)
	return slices.Compact(gone), slices.Compact(came)
}

// resolvedElsewhere is how many of the resolved issues have a package that is no more where it was, and that is in another directory now.
func (b Baseline) resolvedElsewhere(now *coupling.Project, moves []coupling.PackageMove) int {
	hasMoved := map[string]bool{}
	for _, each := range moves {
		hasMoved[each.Was] = true
	}
	for _, place := range namesOf(now) {
		delete(hasMoved, place)
	}
	then, count := namesOf(b.Project), 0
	for _, each := range b.Comparison.Resolved {
		if hasMoved[then[each.Source]] || hasMoved[then[each.Target]] {
			count++
		}
	}
	return count
}

func toldChanges(changes []coupling.ModuleChange, in manifest.Naming, revision string) string {
	all := 0
	for _, each := range changes {
		all += each.Packages
	}
	named := startOf(changes, "%d more path", "%d more paths", func(each coupling.ModuleChange) string {
		text := fmt.Sprintf("%s where it was %s", in.Name(each.Now), in.Name(each.Was))
		if len(changes) > 1 {
			text += numbered(each.Packages, " (%d package)", " (%d packages)")
		}
		return text
	})
	return fmt.Sprintf("The module path of %[1]s is not the one of %[3]s: %[2]s. "+
		"An issue is looked for at %[3]s by the directories of its packages first.",
		numbered(all, "%d package", "%d packages"), named, revision)
}

// toldMoves has the directories in brackets, so that the full stop never touches one: the analyzed directory is ".".
func toldMoves(moves []coupling.PackageMove, in manifest.Naming, revision string) string {
	revision = strings.ReplaceAll(revision, "%", "%%")
	return numbered(len(moves), "%d package is in another directory than at "+revision+", with the same import path",
		"%d packages are in other directories than at "+revision+", with the same import paths") +
		" (" + startOf(moves, "%d more", "%d more", func(each coupling.PackageMove) string {
		return fmt.Sprintf("%s where it was %s", in.Name(each.Now), in.Name(each.Was))
	}) + "). An issue that the directories do not find there is looked for by the import paths of its packages."
}

// toldArrivals are the packages of which the notes of now say where files came from, by their names.
func (s Summary) toldArrivals() map[string]coupling.Arrival {
	told := map[string]coupling.Arrival{}
	for _, pkg := range s.Project.Packages() {
		if traits, _ := s.Project.Traits(pkg); traits.Arrival != nil {
			told[s.Project.DisplayName(pkg)] = *traits.Arrival
		}
	}
	return told
}

// toldInferred says which packages came from another directory, that nobody declares it, and what is made of it. Where these arrivals tell of
// the same move, it is not told again from where.
func toldInferred(moves []coupling.PackageMove, arrivals map[string]coupling.Arrival, in manifest.Naming, revision string) string {
	revision = strings.ReplaceAll(revision, "%", "%%")
	why := "Git keeps no moves: this is inferred, from what the packages declare."
	if len(arrivals) > 0 {
		why = "This is inferred from what the packages declare."
	}
	return numbered(len(moves), "%d package has its code from another directory of "+revision,
		"%d packages have their code from other directories of "+revision) +
		" (" + startOf(moves, "%d more", "%d more", func(each coupling.PackageMove) string {
		if slices.ContainsFunc(arrivals[each.Now].From, func(from coupling.Origin) bool { return from.Directory == each.Was }) {
			return in.Name(each.Now)
		}
		return fmt.Sprintf("%s came from %s", in.Name(each.Now), in.Name(each.Was))
	}) + "). " + why +
		" An issue that neither the directories nor the import paths find there is looked for where the code was." + allInDocument(len(moves))
}

// toldJoined says which packages are no more by themselves, as their issues are told as resolved.
func toldJoined(joined []coupling.InferredMove, in manifest.Naming, revision string) string {
	revision = strings.ReplaceAll(revision, "%", "%%")
	return numbered(len(joined), "%d package of "+revision+" is in another one now", "%d packages of "+revision+" are in others now") +
		" (" + startOf(joined, "%d more", "%d more", func(each coupling.InferredMove) string {
		return fmt.Sprintf("%s in %s", in.Name(each.Was), in.Name(each.Now))
	}) + "), as what they declare shows. An issue of such a package is told as resolved, also where the code that it is about is in the other one, " +
		"which then has it as its own." + allInDocument(len(joined))
}

// allInDocument says where the packages are that a note does not name, if any.
func allInDocument(count int) string {
	if count <= maxOfNote {
		return ""
	}
	return " The JSON document has each of them, with how much the two declare alike."
}

// maxOfNote is how many of the things that changed a note names.
const maxOfNote = 3

// startOf enumerates the first of these things, 1 or more, and counts the others in the words given.
func startOf[T any](all []T, oneMore, manyMore string, told func(T) string) string {
	names := listOf(all[:min(maxOfNote, len(all))], told)
	if more := len(all) - maxOfNote; more > 0 {
		names = append(names, numbered(more, oneMore, manyMore))
	}
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// closing tells what was not analyzed, now and at the revision.
func (c Comparison) closing() string {
	return c.notAnalyzed(plain, section("Notes of the baseline:", noteLines(plain, c.Baseline.notes(c.Summary))...))
}
