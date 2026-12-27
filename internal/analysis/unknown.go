package analysis

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// lack is a use of a package of the project by another one, by their import paths, of which something was not found.
type lack struct {
	source, target string
	// name is what the package does not declare, empty when there is no package.
	name string
	// isUnread says that there is no package, also where the code names only what has something of it.
	isUnread bool
}

// at is the lack with the names of the packages in the place of their import paths, which a module may have changed since the revision.
func (l lack) at(names map[string]string) lack {
	l.source, l.target = cmp.Or(names[l.source], l.source), cmp.Or(names[l.target], l.target)
	return l
}

// ofMember is the name of a use of what a type may have from one that was not found, whose package no name in the code tells.
const ofMember = "."

// lacks are those of the reading. A package that the configuration leaves out is none: it is left out of both sides, there or not.
func (a *Analysis) lacks() map[lack]bool {
	lacks := map[lack]bool{}
	for _, each := range a.reading.Lost {
		lacks[lack{source: each.Source.ImportPath, target: each.Target.ImportPath, name: each.Reference.Name}] = true
	}
	isUnread := map[string]bool{}
	for _, each := range a.reading.Unread {
		isUnread[each.ImportPath] = each.ImportPath != "" && !a.settings.Excludes(filepath.Join(each.Directory, "any.go"))
	}
	isRead := map[string]bool{}
	for _, each := range a.found.Packages {
		isRead[each.ImportPath] = true
	}
	for each := range a.reading.MayUse {
		if target := each.Target.ImportPath; isRead[target] || isUnread[target] {
			lacks[lack{each.Source.ImportPath, target, ofMember, isUnread[target]}] = true
		}
	}
	for _, each := range a.reading.Project.Couplings() {
		if isUnread[each.Target.ImportPath] {
			lacks[lack{source: each.Source.ImportPath, target: each.Target.ImportPath, isUnread: true}] = true
		}
	}
	return lacks
}

// unknown are the names of the packages with which the code of the revision has a coupling that is not sure: those of which one may have
// been a strong one, and those of which it only read what is not there.
type unknown struct {
	mayBeStrong, onlyRead []string
	// names is where what is not there is.
	names lackedNames
}

func (u unknown) all() []string { return slices.Concat(u.mayBeStrong, u.onlyRead) }

// findUnknown keeps, in the analysis of a revision, the couplings of which nobody knows what they were: those of the code of the
// revision that names what the files of the revision do not have.
// Only that code decides, and not what became of a file that git did not have: it may be ignored still, be in git now, be gone
// or be elsewhere. It keeps too which of them were no strong ones.
func (a *Analysis) findUnknown(now *Analysis) unknown {
	places := a.directoriesOfNow(now)
	nowAt, nowBy := map[string]string{}, map[string]string{} // the import paths of now by directory, and the names by import path
	for importPath, name := range now.directories() {
		nowAt[name], nowBy[importPath] = importPath, name
	}
	lacksNow, strong := map[lack]bool{}, mayBeStrongIn(a.reading)
	for each := range now.lacks() {
		lacksNow[each.at(nowBy)] = true
	}
	isStrong := map[balance.Ends]bool{} // of the revision
	var counted []lack
	for each := range a.lacks() {
		ends := balance.Ends{Source: each.source, Target: each.target}
		a.Unsure.Lacking[ends] = true
		if each.isUnread && lacksNow[each.at(places)] {
			continue // what the code does with a package that was read on no side is told by the code alone, on both
		}
		counted = append(counted, each)
		isStrong[ends] = isStrong[ends] || each.name == "" || strong[ends]
	}
	// ofNow are the ends of a coupling in the project of now: those with its import paths, and those with its directories.
	ofNow := func(ends balance.Ends) []balance.Ends {
		both := []balance.Ends{ends, {Source: nowAt[places[ends.Source]], Target: nowAt[places[ends.Target]]}}
		return slices.DeleteFunc(both, func(each balance.Ends) bool { return nowBy[each.Source] == "" || nowBy[each.Target] == "" })
	}
	mayBe, onlyRead, sure := map[string]bool{}, map[string]bool{}, map[balance.Ends]bool{}
	for _, each := range a.hiddenWrites(now, counted) {
		counted = append(counted, each)
		for _, both := range ofNow(balance.Ends{Source: each.source, Target: each.target}) {
			a.Unsure.Hidden[both], onlyRead[nowBy[both.Target]] = true, true
		}
	}
	for ends, isOne := range isStrong {
		name := places[ends.Target]
		for _, both := range ofNow(ends) {
			name = nowBy[both.Target]
			isOne = isOne || a.countedOfNone[both.Source]
			a.Unsure.Couplings[both] = true
			sure[both] = sure[both] || isOne
		}
		if isOne {
			mayBe[name] = true
		} else {
			onlyRead[name] = true
		}
	}
	for both := range a.Unsure.Couplings {
		if !sure[both] {
			a.Unsure.OnlyRead[both] = true
		}
	}
	maps.DeleteFunc(onlyRead, func(name string, _ bool) bool { return mayBe[name] })
	return unknown{slices.Sorted(maps.Keys(mayBe)), slices.Sorted(maps.Keys(onlyRead)), a.whereAre(counted)}
}

// hiddenWrites are the couplings of the revision of which a write goes through something that was not found, where the revision is known to
// lack it: the code of the package uses one of these names, or that of now has it or does not go through it.
func (a *Analysis) hiddenWrites(now *Analysis, counted []lack) []lack {
	placesNow, isLackedNow := now.directories(), map[lack]map[coupling.WrittenType]bool{}
	for _, each := range now.reading.Project.Couplings() {
		isLackedNow[writeOf(each).at(placesNow)] = now.lackedBy(each, placesNow)
	}
	places := a.directoriesOfNow(now)
	var hidden []lack
	for _, each := range a.reading.Project.Couplings() {
		of := writeOf(each)
		lacked, isCounted := a.lackedBy(each, places), slices.ContainsFunc(counted, func(one lack) bool { return one.source == of.source })
		maps.DeleteFunc(lacked, func(name coupling.WrittenType, _ bool) bool { return !isCounted && isLackedNow[of.at(places)][name] })
		if len(lacked) > 0 {
			hidden = append(hidden, of)
		}
	}
	return hidden
}

func writeOf(c coupling.Coupling) lack {
	return lack{source: c.Source.ImportPath, target: c.Target.ImportPath, name: ofMember}
}

// lackedBy is what the writes of a coupling go through that was not found, with the package of each by these names, as a module may have
// another path at the revision.
func (a *Analysis) lackedBy(c coupling.Coupling, names map[string]string) map[coupling.WrittenType]bool {
	lacked := map[coupling.WrittenType]bool{}
	for _, each := range a.reading.Project.LackingOnTheWay(c) {
		at := cmp.Or(names[each.Package.ImportPath], each.Package.ImportPath)
		lacked[coupling.WrittenType{Package: coupling.Package{ImportPath: at}, Name: each.Name}] = true
	}
	return lacked
}

// mayBeStrongIn are the packages of which one may do more than read what the other one lacks. A strong coupling by what is there is
// known, and shows by itself what it was.
func mayBeStrongIn(reading *source.Reading) map[balance.Ends]bool {
	strong := map[balance.Ends]bool{}
	for _, each := range reading.Lost {
		if !each.OnlyReads {
			strong[balance.Ends{Source: each.Source.ImportPath, Target: each.Target.ImportPath}] = true
		}
	}
	return strong
}

// lackedByRevision is the name of the note of what the code of the revision uses and its files do not have.
const lackedByRevision = "names-not-at-the-revision"

// howToHaveNames is how a person has a comparison with nothing unknown for the code that git did not have.
const howToHaveNames = " To compare with generated code as it was, prepare the revision with it in a directory, and name that one with --baseline-tree beside --baseline."

// howToPrepareAgain is the same for a revision that was prepared.
const howToPrepareAgain = " The directory of --baseline-tree does not have them either: if a tool generates them, it did not run there or it failed, so run it there and compare again."

// withUnknown adds the note of these packages, which findUnknown gave for the analysis of the revision. It says how to have what is not
// there.
func (a *Analysis) withUnknown(notes []manifest.Note, of unknown, isPrepared bool) []manifest.Note {
	if len(of.all()) == 0 {
		return notes
	}
	return append(slices.Clone(notes), manifest.NoteOf(lackedByRevision, func(in manifest.Naming) string {
		text := "The code of the revision uses names that were not found there, as those " + of.names.text(in, a.found.Root, a.Platform) + "."
		add := func(packages []string, words string) {
			if len(packages) > 0 {
				text += fmt.Sprintf(words, counted(len(packages), "package", "packages"), discovery.FirstNames(in.All(packages)))
			}
		}
		add(of.mayBeStrong, " It may do more than read those of %s (%s), as write one, give its address away or convert to it, so its couplings there are not compared: "+
			"an issue about them is told apart, and fails no gate.")
		add(of.onlyRead, " It only reads those of %s (%s), so a strong coupling there that is new or worse is told as such, unless what it wrote went through a type that was not found, "+
			"while an issue about how many couplings a package has, or about what changes together, is told apart where one more would make it no new one, and fails no gate.")
		if of.names.isElsewhere {
			text += map[bool]string{true: howToPrepareAgain, false: howToHaveNames}[isPrepared]
		}
		return text
	}))
}

// directories are the names of the directories of the packages, by import path, with those of the packages that were not read.
func (a *Analysis) directories() map[string]string {
	names := unreadPackages(a.found.Root, a.reading.Unread)
	for _, each := range a.found.Packages {
		names[each.ImportPath] = directoryName(a.found.Root, each.Dir)
	}
	return names
}
