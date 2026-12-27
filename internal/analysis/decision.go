package analysis

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/ownership"
	"github.com/br-arruda/golang-coupling/internal/regular"
	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// decidedFor are the decisions about the package in this directory, nil when there is no context, or when it has none.
func (a *Analysis) decidedFor(directory string) *review.Recorded {
	if a.context == nil || len(a.context.Decisions) == 0 {
		return nil
	}
	recorded := &review.Recorded{File: NameInside(a.Root, a.context.File())}
	for _, each := range a.context.Decisions {
		if a.selects(each.Packages, directory) {
			recorded.Decisions = append(recorded.Decisions, each)
		}
	}
	return recorded
}

// Decide has a review tell its answer to each decision of the context of this analysis, which is the one of now, as NowToReview gives it. The
// analysis of the revision and the comparison with it are the ones that the review tells, nil where nothing was compared, and the owners are
// those of Owners.
func (a *Analysis) Decide(of *review.Review, then *Analysis, comparison *balance.Comparison, owners *ownership.Told) {
	if of.Decided == nil {
		return
	}
	sides, grounds := []*discovery.Discovery{a.found}, review.Grounds{
		Decisions: a.context.Decisions, Comparison: comparison, Now: a.notesForDecisions(false), ThroughOutside: a.reading.OutsideNotRead, Crossed: owners.Crossed, NoOwners: owners.Note(),
		Selects: func(of config.Decision, directory string) bool { return a.selects(of.Packages, directory) },
	}
	if then != nil {
		sides, grounds.Then = append(sides, then.found), then.notesForDecisions(true)
		if comparison != nil {
			grounds.NotPaired = a.notPaired(then, comparison)
		}
	}
	grounds.Packages = neighboursIn(sides...)
	there := neighboursIn(a.found)
	grounds.Unseen = func(of config.Decision) []review.Missing { return a.unseenOf(of.Packages, there, grounds.Packages) }
	grounds.Imports = importsOfUnread(a.found)
	if grounds.NoOwners == nil && slices.ContainsFunc(a.context.Decisions, func(each config.Decision) bool { return slices.Contains(each.ReviewOn, config.CrossTeam) }) {
		users := a.hiddenUsers(of, then)
		grounds.Unread, grounds.Reach = users.of(owners), users.reach
	}
	grounds.Within = func(note manifest.Note, atRevision bool) *review.Within {
		if atRevision {
			return then.within(note)
		}
		return a.within(note)
	}
	of.Decide(grounds)
}

// notesForDecisions are those of the analysis and, when it has a name that nothing declares, one that bears on every decision: a note that names
// some packages bears where these are known to lead, and such a name may lead anywhere.
func (a *Analysis) notesForDecisions(isRevision bool) []manifest.Note {
	var names []string
	shown := a.reading.Project.DisplayNames()
	for _, of := range a.reading.Undeclared {
		for _, name := range of.Names {
			names = append(names, name+" in "+shown[of.Package])
		}
	}
	if len(names) == 0 {
		return a.Manifest.Notes
	}
	return append(slices.Clone(a.Manifest.Notes), manifest.NamesNowhere(names, isRevision))
}

// importsOfUnread gives the packages of now that a file names in its imports, or in a //go:linkname, which needs no import. One that is gone keeps no decision by itself.
func importsOfUnread(found *discovery.Discovery) func(file string) ([]string, bool) {
	directories := map[string][]string{} // by the import path that files write, which two modules may share
	for _, each := range slices.Concat(found.Packages, found.TestSupport) {
		directories[each.Written()] = append(directories[each.Written()], pathFrom(found.Root, each.Dir))
	}
	return func(file string) ([]string, bool) {
		imported, _, isRead := importedBy(filepath.Join(found.Root, filepath.FromSlash(file)), directories, false)
		return imported, isRead
	}
}

// importedBy gives the packages, by the import path that files write, that a file or those below a directory name in their imports or in a
// //go:linkname, and how many files there are. It is false when one cannot be read. Those that a tool wrote count only when they are asked for.
func importedBy(place string, directories map[string][]string, withGenerated bool) (imported []string, count int, isRead bool) {
	files, err := goFilesAt(place)
	if err != nil {
		return nil, 0, false
	}
	for _, each := range files {
		text, err := regular.Read(each)
		if err != nil {
			return nil, 0, false
		}
		if isGenerated, err := discovery.SaysGenerated(each); !withGenerated && err == nil && isGenerated {
			continue
		}
		_, imports, err := source.ImportsIn(string(text))
		if err != nil {
			return nil, 0, false
		}
		for _, written := range append(imports, source.LinkedIn(string(text))...) {
			imported = append(imported, directories[written]...)
		}
	}
	return imported, len(files), true
}

// goFilesAt is the file itself, or those below it when it is a directory, as a submodule is, and none when it is not there or is a link that
// leads nowhere. A submodule with nothing in it is one that is not checked out, of which nobody knows what it has.
func goFilesAt(place string) ([]string, error) {
	info, err := os.Stat(place)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.IsDir() {
		return []string{place}, err
	}
	var files []string
	isEmpty := true
	err = filepath.WalkDir(place, func(file string, entry os.DirEntry, err error) error {
		isEmpty = isEmpty && file == place
		if err == nil && !entry.IsDir() && strings.HasSuffix(file, ".go") && !strings.HasSuffix(file, "_test.go") {
			files = append(files, file)
		}
		return err
	})
	if isEmpty && err == nil {
		err = os.ErrNotExist
	}
	return files, err
}

// unseenOf is what these patterns stand for and that nobody read. The packages that are there now are given, and those of either side.
func (a *Analysis) unseenOf(packages []string, there, read []review.Neighbour) []review.Missing {
	var notRead []string
	for _, each := range slices.Concat(a.facts.PackagesNotRead, a.facts.NotSearched, a.facts.ModulesNotFound, a.facts.BehindGoMod, a.facts.Submodules, a.facts.Closed, a.facts.Mixed) {
		notRead = append(notRead, strings.TrimSuffix(strings.TrimPrefix(each, "./"), "/go.mod"))
	}
	for _, each := range a.facts.NotCheckedOut {
		notRead = append(notRead, path.Dir(each))
	}
	gone := slices.DeleteFunc(slices.Clone(read), func(each review.Neighbour) bool {
		return slices.ContainsFunc(there, func(is review.Neighbour) bool { return is.Directory == each.Directory })
	})
	in := func(directory string) string { return filepath.Join(a.Root, filepath.FromSlash(directory)) }
	why := map[review.Why][]string{}
	var emptied []string // the patterns with packages of the revision alone
	for _, each := range packages {
		pattern, isSelected := config.Pattern{Pattern: each}, func(directory string) bool { return a.selects([]string{each}, directory) }
		selectsOne := slices.ContainsFunc(there, func(each review.Neighbour) bool { return isSelected(each.Directory) })
		var itsGone []string
		for _, each := range gone {
			if isSelected(each.Directory) {
				itsGone = append(itsGone, each.Directory)
			}
		}
		var places []string
		for _, directory := range notRead {
			if isSelected(directory) || !selectsOne && a.context.StartsIn(in(directory), pattern) {
				places = append(places, directory)
			}
		}
		switch {
		case !a.context.StartsIn(a.Root, pattern):
			why[review.PatternOutside] = append(why[review.PatternOutside], each)
		case len(places) > 0:
			why[review.PlaceNotRead] = append(why[review.PlaceNotRead], places...)
		case !selectsOne && len(itsGone) > 0:
			emptied = append(emptied, each)
		case len(itsGone) > 0:
			why[review.PackagesGone] = append(why[review.PackagesGone], itsGone...)
		case !selectsOne:
			why[review.PatternSelectsNone] = append(why[review.PatternSelectsNone], each)
		}
	}
	// Whether a package that is gone changed is known: it did.
	ofIssues := []config.Trigger{config.NewIssue, config.WorsenedIssue}
	var missing []review.Missing
	add := func(each review.Missing) {
		if each.Names = slices.Compact(slices.Sorted(slices.Values(each.Names))); len(each.Names) > 0 {
			missing = append(missing, each)
		}
	}
	add(review.Missing{Triggers: config.Triggers, Why: review.PatternOutside, Names: why[review.PatternOutside]})
	add(review.Missing{Triggers: config.Triggers, Why: review.PatternSelectsNone, Names: why[review.PatternSelectsNone]})
	add(review.Missing{Triggers: ofIssues, Why: review.PatternSelectsNone, AtRevision: true, Names: emptied})
	add(review.Missing{Triggers: ofIssues, Why: review.PackagesGone, Names: why[review.PackagesGone]})
	add(review.Missing{Triggers: config.Triggers, Why: review.PlaceNotRead, Names: why[review.PlaceNotRead]})
	return missing
}
