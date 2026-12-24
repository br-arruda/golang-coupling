// Package analysis joins the reading of the code, the configuration and the history of git into one analysis of a project.
package analysis

import (
	"os"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// VolatilitySources says what the volatility of the packages could not rest on, for a report to declare it.
type VolatilitySources struct {
	// NoHistory is why no package has commits, as churn.Read gave it, or nil when the history was read.
	NoHistory error
	// Edges is the number of commits of the window at the edge of a shallow clone. With any, the commits of every package
	// are a lower bound.
	Edges int
	// Unmatched are the patterns of subdomains and of volatility that selected no package of the project.
	Unmatched []config.Pattern
}

// DescribeVolatility gives each package of the project whose directory is known all the evidence there is of its
// volatility: what the configuration declares for it, and its commits. What the reading of the code learned of it stays.
// The history and the error are the two that churn.Read gave.
func DescribeVolatility(project *coupling.Project, settings *config.Config, history churn.History, noHistory error) VolatilitySources {
	var directories []string
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		if traits.Directory == "" {
			continue
		}
		directories = append(directories, traits.Directory)
		traits.Prelude = settings.IsPrelude(traits.Directory)
		traits.Volatility = declaredFor(traits.Directory, settings)
		if noHistory == nil {
			addCommits(&traits.Volatility, traits.Directory, history)
		}
		project.Describe(pkg, traits)
	}
	return VolatilitySources{NoHistory: noHistory, Edges: history.Edges, Unmatched: settings.Unmatched(directories)}
}

func declaredFor(directory string, settings *config.Config) coupling.VolatilityEvidence {
	var evidence coupling.VolatilityEvidence
	evidence.Subdomain, _ = settings.Subdomain(directory)
	evidence.Override, _ = settings.VolatilityOverride(directory)
	return evidence
}

func addCommits(evidence *coupling.VolatilityEvidence, directory string, history churn.History) {
	if place, covered := placeIn(history.Root, directory); covered {
		evidence.HistoryRead = true
		evidence.HistoryCut = history.IsCut()
		evidence.Commits = history.DirectoryCommits[place]
	}
}

// placeIn is the name that a history gives to a directory: its path from the root of the repository, with "/". The
// history has its links resolved, and the directories of the project keep the one by which the person gave the path.
// It is false for a directory that the history does not cover, whose commits are elsewhere.
func placeIn(root, directory string) (string, bool) {
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return "", false
	}
	relative, err := filepath.Rel(root, resolved)
	if err != nil || !filepath.IsLocal(relative) || inNestedRepository(root, relative) {
		return "", false
	}
	return filepath.ToSlash(relative), true
}

// inNestedRepository says whether a directory below the root belongs to a repository of its own, as a submodule does.
func inNestedRepository(root, relative string) bool {
	for ; relative != "."; relative = filepath.Dir(relative) {
		if _, err := os.Lstat(filepath.Join(root, relative, ".git")); err == nil {
			return true
		}
	}
	return false
}
