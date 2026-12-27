package analysis

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// factsOf gathers what this analysis did not look at. The history and the error are the two that churn.Place.Read gave.
func factsOf(settings rules, found *discovery.Discovery, reading *source.Reading, history churn.History, noHistory error) manifest.Facts {
	facts := factsOfReading(settings, found, reading)
	facts.NoHistory, facts.GitWords = whyNoHistory(noHistory)
	if index, isUnread := errors.AsType[churn.UnreadIndex](noHistory); isUnread {
		facts.IndexRemedy = index.Remedy()
	}
	facts.LackingHistory = lackingIn(noHistory)
	facts.Edges = history.Edges
	facts.WideCommits = history.Wide
	facts.CountedCommits = history.Counted
	facts.MostlyWide = !isEvidence(history)
	facts.ExportsNotRead = exportsNotRead(reading.Project)
	facts.MaxPackages = churn.MaxDirectories
	facts.UnknownVolatility = unknownVolatility(reading.Project)
	facts.Arrivals, facts.ArrivalsNotCounted = arrivalsIn(reading.Project)
	facts.ArrivalsLack, _ = whyNoHistory(history.ArrivalsLack)
	facts.ArrivalsDoubted, _ = whyNoHistory(history.ArrivalsDoubted)
	return facts
}

// factsOfReading gathers what was not taken and what could not be read of the code.
func factsOfReading(settings rules, found *discovery.Discovery, reading *source.Reading) manifest.Facts {
	refused, refusedUnused := notParsed(settings, found)
	facts := manifest.Facts{
		Platform:             discovery.Platform(),
		PartialModule:        partialModule(found),
		ConfigurationOutside: outside(settings.analyzed, settings.File()),
		NotCheckedOut:        leftOut(found, discovery.NotCheckedOut),
		Submodules:           submodulesIn(found, true),
		SubmodulesUnused:     submodulesIn(found, false),
		SparseBelow:          sparseBelow(settings, found),
		InSubmodules:         inSubmodules(settings, found),
		IndexNotRead:         found.IndexNotRead,
		Refused:              refusedIn(found),
		ModulesUnused:        unusedIn(found),
		NotBuilt:             leftOut(found, discovery.NotBuilt),
		BehindTags:           leftOut(found, discovery.BehindTag),
		Tags:                 tagsOf(found),
		Excluded:             leftOut(found, discovery.Excluded),
		Unreadable:           leftOut(found, discovery.Unreadable),
		Closed:               closed(settings, found),
		Mixed:                mixed(found),
		NotParsed:            refused,
		NotParsedUnused:      refusedUnused,
		ForNewerGo:           forNewerGo(settings, found),
		OwnGo:                discovery.OwnGo(),
		OutsideModules:       leftOut(found, discovery.OutsideModules),
		TestSupport:          testSupportIn(found.Root, found.TestSupport),
		MayBeTestSupport:     testSupportIn(found.Root, found.MayBeTestSupport),
		SharingPath:          testSupportIn(found.Root, found.SharingPath),
		Undecided:            directoryNames(found.Root, reading.Undecided),
		Outside:              found.NamedOutside(),
		Unmatched:            unmatched(settings, found, reading.Unread),
	}
	facts.OutsideNotRead = reading.OutsideNotRead
	unread := unreadIn(settings, found.Root, reading.Unread)
	facts.PackagesNotRead, facts.NotSearched, facts.ModulesNotFound, facts.Published = unread.packages, unread.notSearched, unread.modules, unread.published
	facts.BehindGoMod = unread.behindGoMod
	facts.ExcludedNotFound = excludedNotFound(found, unread)
	facts.Unreadable = append(facts.Unreadable, unparsed(reading)...)
	shown := reading.Project.DisplayNames()
	facts.TypeErrors = typeErrors(reading, shown)
	for _, each := range reading.Unchecked {
		facts.Unchecked = append(facts.Unchecked, shown[each])
	}
	for _, each := range reading.NeedTests {
		facts.NeedTests = append(facts.NeedTests, shown[each])
	}
	for _, each := range reading.ManyPrograms {
		facts.ManyPrograms = append(facts.ManyPrograms, shown[each])
	}
	facts.ImportCycles = importCycles(reading, shown)
	facts.Untied, facts.UntiedNames = untiedIn(reading.Untied)
	facts.Missing, facts.MissingNames = untiedIn(reading.Missing)
	facts.UntiedAlone, facts.UntiedAloneNames = untiedIn(reading.Alone)
	return facts
}

// whyNoHistory gives the reason and, when it needs more than that, the words of the error.
func whyNoHistory(err error) (reason manifest.NoHistory, words string) {
	switch {
	case err == nil:
		return "", ""
	case errors.Is(err, errTurnedOff):
		return manifest.TurnedOff, ""
	case errors.Is(err, churn.ErrNoRepository):
		return manifest.NoRepository, ""
	case errors.Is(err, churn.ErrNoGit):
		return manifest.NoGit, ""
	case isOldGit(err):
		return manifest.OldGit, err.Error()
	case whyUnread(err) != "":
		return manifest.UnreadIndex, whyUnread(err)
	case lackingIn(err) != "":
		return manifest.PartialClone, ""
	default:
		return manifest.GitFailed, strings.TrimPrefix(err.Error(), churn.ErrGitFailed.Error()+": ")
	}
}

func isOldGit(err error) bool {
	_, isOld := errors.AsType[churn.OldGit](err)
	return isOld
}

// whyUnread says what the index of the repository is, when that is the error, and is empty when it is another or there is none.
func whyUnread(err error) string {
	if index, isUnread := errors.AsType[churn.UnreadIndex](err); isUnread {
		return index.Reason()
	}
	return ""
}

// lackingIn is what a partial clone does not have, when that is the error, and empty when it is another or there is none.
func lackingIn(err error) string {
	partial, _ := errors.AsType[churn.Partial](err)
	return partial.Lacks
}

func partialModule(found *discovery.Discovery) string {
	if !found.Partial {
		return ""
	}
	return found.Modules[0].Declared()
}

// outside is how a report shows a file that is not in the analyzed directory, and empty for one that is and for none.
func outside(root, file string) string {
	if file == "" {
		return ""
	}
	if relative, err := filepath.Rel(root, file); err == nil && filepath.IsLocal(relative) {
		return ""
	}
	return pathFrom(root, file)
}

func leftOut(found *discovery.Discovery, reason discovery.Reason) []string {
	var files []string
	for _, each := range found.LeftOut {
		if each.Reason == reason {
			files = append(files, pathFrom(found.Root, each.Path))
		}
	}
	return files
}

// tagsOf are the tags with which the files that are left out for want of one are built, each once and in alphabetical order.
func tagsOf(found *discovery.Discovery) []string {
	var tags []string
	for _, each := range found.LeftOut {
		if each.Tags != "" {
			tags = append(tags, strings.Split(each.Tags, ",")...)
		}
	}
	slices.Sort(tags)
	return slices.Compact(tags)
}

// testSupportIn are the names of these packages, as DisplayName gives those of the project.
func testSupportIn(root string, support []discovery.Package) []string {
	var directories []string
	for _, each := range support {
		directories = append(directories, each.Dir)
	}
	return directoryNames(root, directories)
}

func directoryNames(root string, directories []string) []string {
	var names []string
	for _, each := range directories {
		names = append(names, directoryName(root, each))
	}
	return names
}

// submodulesIn are those that are not checked out and that the configuration does not leave out: the ones with which the project
// is built, or the others.
func submodulesIn(found *discovery.Discovery, isUsed bool) []string {
	var names []string
	for _, each := range found.Submodules {
		if each.IsUsed == isUsed && !each.IsExcluded && !each.IsGone {
			names = append(names, pathFrom(found.Root, each.Dir))
		}
	}
	return names
}

// sparseBelow are the repositories whose sparse checkout leaves out a file, empty when it is only the one of the analyzed directory.
func sparseBelow(settings rules, found *discovery.Discovery) []string {
	var names []string
	for _, each := range found.LeftOut {
		if each.Reason == discovery.NotCheckedOut {
			names = append(names, pathFrom(settings.analyzed, settings.repositoryOf(each.Path)))
		}
	}
	slices.Sort(names)
	if names = slices.Compact(names); len(names) == 1 && names[0] == "." {
		return nil
	}
	return names
}

// whyUnasked are the reasons why git was not asked, as the note of the history has them.
var whyUnasked = map[churn.Unasked]manifest.NoHistory{
	churn.NotInstalled: manifest.NoGit, churn.IndexUnread: manifest.UnreadIndex, churn.ListsMissing: manifest.PartialClone,
}

// refusedIn are the repositories of which git tells nothing, by the names of their directories.
func refusedIn(found *discovery.Discovery) []manifest.RefusedRepository {
	var all []manifest.RefusedRepository
	for _, each := range found.Refused {
		all = append(all, manifest.RefusedRepository{
			Name: pathFrom(found.Root, each.Dir), IsOfAnotherOwner: each.IsOfAnotherOwner, Words: each.Words, IsSparse: each.IsSparse,
			Unasked: whyUnasked[churn.Unasked(each.Unasked)], IndexRemedy: each.Remedy,
		})
	}
	return all
}

// repositoryOf is the directory of the nearest repository below the analyzed directory that holds a file of the tree in the
// checkout, and the analyzed directory when there is none.
func (r rules) repositoryOf(file string) string {
	directory := filepath.Dir(r.placeOf(file))
	for ; directory != r.analyzed && directory != filepath.Dir(directory); directory = filepath.Dir(directory) {
		if _, err := os.Lstat(filepath.Join(directory, ".git")); err == nil {
			return directory
		}
	}
	return r.analyzed
}

// inSubmodules are the files that were read in the directories of the submodules that are not checked out and are of none: what
// is in another repository there, as a submodule of the one that is not there, is of that one.
func inSubmodules(settings rules, found *discovery.Discovery) []string {
	var files []string
	for _, pkg := range found.Packages {
		for _, file := range pkg.Files {
			place, repository := settings.placeOf(file.Path), settings.repositoryOf(file.Path)
			if slices.ContainsFunc(found.Submodules, func(each discovery.Submodule) bool {
				submodule := settings.placeOf(each.Dir)
				return !each.IsGone && isWithin(submodule, place) && isWithin(repository, submodule)
			}) {
				files = append(files, pathFrom(found.Root, file.Path))
			}
		}
	}
	return files
}

// isWithin says whether a path is this directory or below it.
func isWithin(directory, path string) bool {
	inside, err := filepath.Rel(directory, path)
	return err == nil && filepath.IsLocal(inside)
}

func directoryName(root, directory string) string {
	return coupling.DirectoryName(pathFrom(root, directory))
}

// unreadPackages are the names of the directories of these packages, by import path.
func unreadPackages(root string, all []discovery.Unread) map[string]string {
	names := map[string]string{}
	for _, each := range all {
		if each.ImportPath != "" {
			names[each.ImportPath] = directoryName(root, each.Directory)
		}
	}
	return names
}

// unread is the code that the project is built with and that was not read, by the names of the directories where it would be.
type unread struct {
	packages, notSearched, modules, closed, behindGoMod []string
	// excluded are those that the configuration would leave out: they are in no other list, and no grade is that of a part by them.
	excluded []string
	// published are the import paths of what the build takes from outside the checkout.
	published []string
	// ofAnother are those that another module with the same path has, where nothing tells of which of the two the import is.
	ofAnother []string
}

// unreadIn sorts it by why it was not read. What the search does not go into is told by where it is in the checkout: the copy of a
// revision has no link to a directory.
func unreadIn(settings rules, root string, all []discovery.Unread) unread {
	var found unread
	for _, each := range all {
		isExcluded := settings.Excludes(filepath.Join(each.Directory, "any.go"))
		name, place := directoryName(root, each.Directory), settings.placeOf(each.Directory)
		isThere := func(file string) bool { _, err := os.Stat(filepath.Join(place, file)); return err == nil }
		switch {
		case isExcluded && (each.Why == discovery.InClosed || each.Why == discovery.BehindGoMod): // the directory that cannot be read is told, and so is code in no module
		case isExcluded:
			found.excluded = append(found.excluded, name)
		case each.Why == discovery.Published:
			found.published = append(found.published, coupling.WrittenPath(each.ImportPath))
		case each.Why == discovery.MayBeOfAnother:
			found.ofAnother = append(found.ofAnother, name)
		case each.Why == discovery.BehindGoMod:
			found.behindGoMod = append(found.behindGoMod, name)
		case each.Why == discovery.InClosed:
			found.closed = append(found.closed, name)
		case each.Why == discovery.NotFound && isThere(".") && discovery.IsNeverImported(settings.analyzed, place),
			each.Why == discovery.ModuleNotFound && isThere("go.mod") && discovery.IsNeverSearched(settings.analyzed, place):
			found.notSearched = append(found.notSearched, name)
		case each.Why == discovery.ModuleNotFound:
			found.modules = append(found.modules, name)
		default:
			found.packages = append(found.packages, name)
		}
	}
	found.published = slices.Compact(slices.Sorted(slices.Values(found.published))) // one for each place of its module, when there are two
	return found
}

// excludedNotFound are the names of what the project is built with, that the configuration leaves out and of which there was no
// file, those of the submodules that are not checked out too.
func excludedNotFound(found *discovery.Discovery, unread unread) []string {
	names := unread.excluded
	for _, each := range found.Submodules {
		if each.IsUsed && each.IsExcluded && !each.IsGone {
			names = append(names, directoryName(found.Root, each.Dir))
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

// ofProject are the names of what is of the project, each once, whatever tells it: a grade without it is that of a part.
func (u unread) ofProject() []string {
	return slices.Compact(slices.Sorted(slices.Values(slices.Concat(u.packages, u.notSearched, u.modules, u.closed, u.behindGoMod))))
}

// unusedIn are the directories of the modules of other repositories that would be read if the project were built with them.
func unusedIn(found *discovery.Discovery) []string {
	var names []string
	for _, each := range found.Unused {
		if each.HasPackages {
			names = append(names, pathFrom(found.Root, each.Dir))
		}
	}
	return names
}

// unparsed are the files of the packages that were not read whole.
func unparsed(reading *source.Reading) []string {
	var files []string
	for _, each := range reading.Unparsed {
		files = append(files, each.File)
	}
	return files
}

// untiedIn are the files with names that are tied to nothing, and the number of these names.
func untiedIn(untied []source.Untied) (files []string, names int) {
	for _, each := range untied {
		files = append(files, each.File)
		names += each.Names
	}
	return files, names
}

func typeErrors(reading *source.Reading, shown map[string]string) []string {
	var packages []string
	for _, each := range reading.TypeErrors {
		packages = append(packages, shown[each.Package])
	}
	return packages
}

// importCycles are the cycles, each ending with the package that it starts with.
func importCycles(reading *source.Reading, shown map[string]string) []string {
	var cycles []string
	for _, packages := range reading.Cycles {
		names := make([]string, len(packages))
		for i, each := range packages {
			names[i] = shown[each]
		}
		cycles = append(cycles, strings.Join(append(names, names[0]), " -> "))
	}
	return cycles
}

// closed are the directories and the go.mod files that could not be read, but for the go.mod files that are told with those that Go refuses.
func closed(settings rules, found *discovery.Discovery) []string {
	used, unused := found.NotParsed(settings.Excludes)
	refused := slices.Concat(used, unused)
	var directories []string
	for _, each := range found.Closed {
		if !slices.Contains(refused, each) {
			directories = append(directories, pathFrom(found.Root, each))
		}
	}
	return directories
}

func notParsed(settings rules, found *discovery.Discovery) (used, unused []string) {
	used, unused = found.NotParsed(settings.Excludes)
	for _, all := range [][]string{used, unused} {
		for i, each := range all {
			all[i] = pathFrom(found.Root, each)
		}
	}
	return used, unused
}

func forNewerGo(settings rules, found *discovery.Discovery) []string {
	var files []string
	for _, each := range found.ForNewerGo() {
		if !settings.Excludes(each) {
			files = append(files, pathFrom(found.Root, each))
		}
	}
	return files
}

func mixed(found *discovery.Discovery) []string {
	var directories []string
	for _, each := range found.Mixed {
		directories = append(directories, pathFrom(found.Root, each.Dir))
	}
	return directories
}

// unmatched are the patterns that selected no directory with a Go file and, of exclude, those that left no file out.
func unmatched(settings rules, found *discovery.Discovery, unread []discovery.Unread) []string {
	places := placesOf(found, unread)
	var patterns []string
	for _, each := range places.withNothing(func(directories []string) []config.Pattern { return settings.Unmatched(directories, places.excluded) }, settings.StartsIn) {
		patterns = append(patterns, each.Key+": "+each.Pattern)
	}
	return patterns
}

// places are where the patterns of a file are looked for: the directories with a Go file, also one that could not be read, the
// files that were left out by a pattern, and the directories of what was not read. All are absolute paths.
type places struct{ directories, excluded, notRead []string }

func placesOf(found *discovery.Discovery, unread []discovery.Unread) places {
	var all places
	for _, each := range found.Submodules {
		all.notRead = append(all.notRead, each.Dir)
	}
	for _, each := range found.Unused {
		all.notRead = append(all.notRead, each.Dir)
	}
	for _, each := range found.Closed {
		all.directories = append(all.directories, strings.TrimSuffix(each, string(filepath.Separator)+"go.mod"))
	}
	for _, each := range slices.Concat(found.Packages, found.TestSupport) {
		all.directories = append(all.directories, each.Dir)
	}
	for _, each := range found.Mixed {
		all.directories = append(all.directories, each.Dir)
	}
	for _, each := range found.LeftOut {
		all.directories = append(all.directories, filepath.Dir(each.Path))
		if each.Reason == discovery.Excluded {
			all.excluded = append(all.excluded, each.Path)
		}
	}
	for _, each := range unread {
		all.notRead, all.directories = append(all.notRead, each.Directory), append(all.directories, each.Directory)
		all.excluded = append(all.excluded, filepath.Join(each.Directory, "any.go"))
	}
	return all
}

// withNothing are the patterns that the first function gives for these directories, but for those that start, as the second one tells,
// in what was not read. A pattern whose package could not be read, or would be in a submodule that was not or in a module that is not
// used, is no mistake of who wrote it, and neither is one for a package that the project is built with and that is not there.
func (p places) withNothing(unmatched func(directories []string) []config.Pattern, startsIn func(directory string, pattern config.Pattern) bool) []config.Pattern {
	return slices.DeleteFunc(unmatched(p.directories), func(each config.Pattern) bool {
		return slices.ContainsFunc(p.notRead, func(directory string) bool { return startsIn(directory, each) })
	})
}

func exportsNotRead(project *coupling.Project) bool {
	return slices.ContainsFunc(project.Packages(), func(pkg coupling.Package) bool {
		traits, _ := project.Traits(pkg)
		return traits.Used.Unreadable
	})
}

func unknownVolatility(project *coupling.Project) []string {
	var packages []string
	for _, pkg := range project.Packages() {
		if traits, _ := project.Traits(pkg); !traits.Volatility.Volatility().Known() {
			packages = append(packages, project.DisplayName(pkg))
		}
	}
	return packages
}
