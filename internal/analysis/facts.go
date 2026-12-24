package analysis

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// platform is the one whose files internal/source reads, which that package decides and does not tell yet.
const platform = "linux/amd64 with cgo"

// factsOf gathers what this analysis did not look at. The history and the error are the two that churn.Read gave.
func factsOf(settings *config.Config, found *source.Discovery, project *coupling.Project, history churn.History, noHistory error) manifest.Facts {
	reason, words := whyNoHistory(noHistory)
	return manifest.Facts{
		Platform:             platform,
		NoHistory:            reason,
		GitWords:             words,
		Edges:                history.Edges,
		PartialModule:        partialModule(found),
		ConfigurationOutside: outside(found.Root, settings.File()),
		OutsideNotRead:       true,
		NotBuilt:             leftOut(found, source.NotBuilt),
		Excluded:             leftOut(found, source.Excluded),
		Unreadable:           leftOut(found, source.Unreadable),
		Mixed:                mixed(found),
		OutsideModules:       leftOut(found, source.OutsideModules),
		// source.Read does not tell yet the packages with errors of types, the cycles of imports, nor the files that did
		// not parse, which go with the unreadable ones.
		TypeErrors:        nil,
		ImportCycles:      nil,
		Unmatched:         unmatched(settings, found),
		UnknownVolatility: unknownVolatility(project),
	}
}

// whyNoHistory gives the reason and, when git failed, its words.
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
	default:
		return manifest.GitFailed, strings.TrimPrefix(err.Error(), churn.ErrGitFailed.Error()+": ")
	}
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

func mixed(found *source.Discovery) []string {
	var directories []string
	for _, each := range found.Mixed {
		directories = append(directories, pathFrom(found.Root, each.Dir))
	}
	return directories
}

// unmatched are the patterns that selected no directory with a Go file and, of exclude, those that left no file out. One
// whose package could not be read is no mistake of the configuration.
func unmatched(settings *config.Config, found *source.Discovery) []string {
	var directories, excluded []string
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
		patterns = append(patterns, each.Key+": "+each.Pattern)
	}
	return patterns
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
