package analysis

import (
	"fmt"
	"maps"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// lack is a use of a package of the project by another one, by their import paths, of which something was not found.
type lack struct {
	source, target string
	// name is what the package does not declare, empty when there is no package.
	name string
}

// lacksIn are those of a reading.
func lacksIn(reading *source.Reading) map[lack]bool {
	lacks := map[lack]bool{}
	for _, each := range reading.Lost {
		lacks[lack{each.Source.ImportPath, each.Target.ImportPath, each.Reference.Name}] = true
	}
	isUnread := map[string]bool{}
	for _, each := range reading.Unread {
		isUnread[each.ImportPath] = each.ImportPath != ""
	}
	for _, each := range reading.Project.Couplings() {
		if isUnread[each.Target.ImportPath] {
			lacks[lack{source: each.Source.ImportPath, target: each.Target.ImportPath}] = true
		}
	}
	return lacks
}

// unknown are the names of the packages of now that do not have what the code of the revision uses of them: those of which a coupling
// may have been a strong one, and those of which the code of one only read what is gone.
type unknown struct{ mayBeStrong, onlyRead []string }

func (u unknown) all() []string { return slices.Concat(u.mayBeStrong, u.onlyRead) }

// findUnknown keeps, in the analysis of a revision, the couplings of now of which nobody knows whether the revision had them, as
// its code uses there what was not found and the package of now has a file that no revision has: what is there is not what the
// revision was built with. It keeps too which of them were no strong ones.
func (a *Analysis) findUnknown(now *Analysis) unknown {
	places := a.directories()
	nowAt, nowBy := map[string]string{}, map[string]string{} // the import paths of now by directory, and the names by import path
	for importPath, name := range now.directories() {
		nowAt[name], nowBy[importPath] = importPath, name
	}
	lacksNow, strong, isStrong := lacksIn(now.reading), mayBeStrongIn(a.reading), map[balance.Ends]bool{}
	for each := range lacksIn(a.reading) {
		if lacksNow[each] {
			continue
		}
		for _, both := range []balance.Ends{{Source: each.source, Target: each.target}, {Source: nowAt[places[each.source]], Target: nowAt[places[each.target]]}} {
			if a.ofNoRevision[both.Target] && nowBy[both.Source] != "" {
				a.Unsure.Couplings[both] = true
				isStrong[both] = isStrong[both] || each.name == "" || strong[balance.Ends{Source: each.source, Target: each.target}] || a.countedOfNone[both.Source]
			}
		}
	}
	mayBe, onlyRead := map[string]bool{}, map[string]bool{}
	for both := range a.Unsure.Couplings {
		if isStrong[both] {
			mayBe[nowBy[both.Target]] = true
		} else {
			onlyRead[nowBy[both.Target]], a.Unsure.OnlyRead[both] = true, true
		}
	}
	return unknown{slices.Sorted(maps.Keys(mayBe)), slices.Sorted(maps.Keys(onlyRead))}
}

// mayBeStrongIn are the packages of which one is coupled with the other by more than a read, or may be so by what the code does with
// a name that was not found.
func mayBeStrongIn(reading *source.Reading) map[balance.Ends]bool {
	strong := map[balance.Ends]bool{}
	for _, each := range reading.Lost {
		if !each.OnlyReads {
			strong[balance.Ends{Source: each.Source.ImportPath, Target: each.Target.ImportPath}] = true
		}
	}
	for each := range reading.MayConvert {
		strong[balance.Ends{Source: each.Source.ImportPath, Target: each.Target.ImportPath}] = true
	}
	for _, each := range reading.Project.Couplings() {
		if each.Strength.IsStrong() {
			strong[balance.Ends{Source: each.Source.ImportPath, Target: each.Target.ImportPath}] = true
		}
	}
	return strong
}

// withUnknown adds these packages, which findUnknown gave, to the note of the files that no revision has.
func withUnknown(notes []manifest.Note, of unknown) []manifest.Note {
	notes = slices.Clone(notes)
	for _, each := range []struct {
		names         []string
		ofOne, ofMany string
	}{
		{of.mayBeStrong,
			"%s with such a file (%s) does not have there what the code of the revision uses of it, and that code may do more than read it, as write it, give its address away " +
				"or convert it, so its couplings with that code are not compared: an issue about them is told apart, and fails no gate.",
			"%s with such files (%s) do not have there what the code of the revision uses of them, and that code may do more than read it, as write it, give its address away " +
				"or convert it, so their couplings with that code are not compared: an issue about them is told apart, and fails no gate."},
		{of.onlyRead,
			"%s with such a file (%s) does not have there what the code of the revision only reads of it, so a strong coupling of that code with it that is new is told as new, " +
				"while an issue about how many couplings a package has, or about what changes together, is told apart where it rests on these, and fails no gate.",
			"%s with such files (%s) do not have there what the code of the revision only reads of them, so a strong coupling of that code with them that is new is told as new, " +
				"while an issue about how many couplings a package has, or about what changes together, is told apart where it rests on these, and fails no gate."},
	} {
		if len(each.names) == 0 {
			continue
		}
		words := each.ofOne
		if len(each.names) > 1 {
			words = each.ofMany
		}
		text := manifest.NoteOf(ofNoRevision, func(in manifest.Naming) string {
			return fmt.Sprintf(words, counted(len(each.names), "package", "packages"), source.FirstNames(in.All(each.names)))
		})
		at := slices.IndexFunc(notes, func(each manifest.Note) bool { return each.Name == ofNoRevision })
		notes[at].Text += " " + text.Text
		notes[at].Quoted += " " + text.Quoted
	}
	return notes
}

// directories are the names of the directories of the packages, by import path, with those of the packages that were not read.
func (a *Analysis) directories() map[string]string {
	names := unreadPackages(a.found.Root, a.reading.Unread)
	for _, each := range a.found.Packages {
		names[each.ImportPath] = directoryName(a.found.Root, each.Dir)
	}
	return names
}
