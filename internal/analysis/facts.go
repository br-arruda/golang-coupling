package analysis

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// factsOf gathers what this analysis did not look at. The history and the error are the two that churn.Read gave.
func factsOf(settings rules, found *source.Discovery, reading *source.Reading, history churn.History, noHistory error) manifest.Facts {
	facts := factsOfReading(settings, found, reading)
	facts.NoHistory, facts.GitWords = whyNoHistory(noHistory)
	facts.LackingHistory = lackingIn(noHistory)
	facts.Edges = history.Edges
	facts.WideCommits = history.Wide
	facts.CountedCommits = history.Counted
	facts.MostlyWide = !isEvidence(history)
	facts.ExportsNotRead = exportsNotRead(reading.Project)
	facts.MaxPackages = churn.MaxDirectories
	facts.UnknownVolatility = unknownVolatility(reading.Project)
	return facts
}

// factsOfReading gathers what was not taken and what could not be read of the code.
func factsOfReading(settings rules, found *source.Discovery, reading *source.Reading) manifest.Facts {
	facts := manifest.Facts{
		Platform:             source.Platform(),
		PartialModule:        partialModule(found),
		ConfigurationOutside: outside(settings.analyzed, settings.File()),
		NotCheckedOut:        leftOut(found, source.NotCheckedOut),
		Submodules:           submodulesIn(found, true),
		SubmodulesUnused:     submodulesIn(found, false),
		InSubmodules:         inSubmodules(found),
		ModulesUnused:        unusedIn(found),
		NotBuilt:             leftOut(found, source.NotBuilt),
		BehindTags:           leftOut(found, source.BehindTag),
		Tags:                 tagsOf(found),
		Excluded:             leftOut(found, source.Excluded),
		Unreadable:           leftOut(found, source.Unreadable),
		Closed:               closed(found),
		Mixed:                mixed(found),
		OutsideModules:       leftOut(found, source.OutsideModules),
		Unmatched:            unmatched(settings, found),
	}
	facts.OutsideNotRead = reading.OutsideNotRead
	facts.PackagesNotRead = notFound(settings, found.Root, reading.Unread)
	facts.Unreadable = append(facts.Unreadable, unparsed(reading)...)
	shown := reading.Project.DisplayNames()
	facts.TypeErrors = typeErrors(reading, shown)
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

func partialModule(found *source.Discovery) string {
	if !found.Partial {
		return ""
	}
	return found.Modules[0].Path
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

func leftOut(found *source.Discovery, reason source.Reason) []string {
	var files []string
	for _, each := range found.LeftOut {
		if each.Reason == reason {
			files = append(files, pathFrom(found.Root, each.Path))
		}
	}
	return files
}

// tagsOf are the tags with which the files that are left out for want of one are built, each once and in alphabetical order.
func tagsOf(found *source.Discovery) []string {
	var tags []string
	for _, each := range found.LeftOut {
		if each.Tags != "" {
			tags = append(tags, strings.Split(each.Tags, ",")...)
		}
	}
	slices.Sort(tags)
	return slices.Compact(tags)
}

// submodulesIn are those that are not checked out and that the configuration does not leave out: the ones with which the project
// is built, or the others.
func submodulesIn(found *source.Discovery, isUsed bool) []string {
	var names []string
	for _, each := range found.Submodules {
		if each.IsUsed == isUsed && !each.IsExcluded && !each.IsGone {
			names = append(names, pathFrom(found.Root, each.Dir))
		}
	}
	return names
}

// inSubmodules are the files that were read in the directories of the submodules that are not checked out.
func inSubmodules(found *source.Discovery) []string {
	var files []string
	for _, pkg := range found.Packages {
		for _, file := range pkg.Files {
			if inNotCheckedOut(found, file.Path) {
				files = append(files, pathFrom(found.Root, file.Path))
			}
		}
	}
	return files
}

// notFound are the names of the packages in these directories, but for those that the configuration would leave out.
func notFound(settings rules, root string, directories []string) []string {
	var names []string
	for _, each := range directories {
		if !settings.Excludes(filepath.Join(each, "any.go")) {
			names = append(names, coupling.DirectoryName(pathFrom(root, each)))
		}
	}
	return names
}

// unusedIn are the directories of the modules of other repositories that would be read if the project were built with them.
func unusedIn(found *source.Discovery) []string {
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

func closed(found *source.Discovery) []string {
	var directories []string
	for _, each := range found.Closed {
		directories = append(directories, pathFrom(found.Root, each))
	}
	return directories
}

func mixed(found *source.Discovery) []string {
	var directories []string
	for _, each := range found.Mixed {
		directories = append(directories, pathFrom(found.Root, each.Dir))
	}
	return directories
}

// unmatched are the patterns that selected no directory with a Go file and, of exclude, those that left no file out. One
// whose package could not be read, or would be in a submodule that was not or in a module that is not used, is no mistake of
// the configuration.
func unmatched(settings rules, found *source.Discovery) []string {
	var notRead []string
	for _, each := range found.Submodules {
		notRead = append(notRead, each.Dir)
	}
	for _, each := range found.Unused {
		notRead = append(notRead, each.Dir)
	}
	var directories, excluded []string
	for _, each := range found.Closed {
		directories = append(directories, strings.TrimSuffix(each, string(filepath.Separator)+"go.mod"))
	}
	for _, each := range found.Packages {
		directories = append(directories, each.Dir)
	}
	for _, each := range found.Mixed {
		directories = append(directories, each.Dir)
	}
	for _, each := range found.LeftOut {
		directories = append(directories, filepath.Dir(each.Path))
		if each.Reason == source.Excluded {
			excluded = append(excluded, each.Path)
		}
	}
	var patterns []string
	for _, each := range settings.Unmatched(directories, excluded) {
		if slices.ContainsFunc(notRead, func(directory string) bool { return settings.StartsIn(directory, each) }) {
			continue
		}
		patterns = append(patterns, each.Key+": "+each.Pattern)
	}
	return patterns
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
