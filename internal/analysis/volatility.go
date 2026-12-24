// Package analysis joins the reading of the code, the configuration and the history of git into one analysis of a project.
package analysis

import (
	"os"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Declarations are what a configuration says of the package in a directory, given as an absolute path.
type Declarations interface {
	IsPrelude(directory string) bool
	Subdomain(directory string) (coupling.Subdomain, bool)
	VolatilityOverride(directory string) (coupling.Volatility, bool)
}

// DescribeVolatility gives each package of the project whose directory is known all the evidence there is of its
// volatility: what the configuration declares for it, and its commits with their days. What the reading of the code
// learned of it stays. The history and the error are the two that churn.Read gave. One that is no evidence counts for no
// package, as if it had not been read.
func DescribeVolatility(project *coupling.Project, settings Declarations, history churn.History, noHistory error) {
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		if traits.Directory == "" {
			continue
		}
		traits.Prelude = settings.IsPrelude(traits.Directory)
		traits.Volatility = declaredFor(traits.Directory, settings)
		if noHistory == nil && isEvidence(history) {
			addCommits(&traits.Volatility, traits.Directory, history)
		}
		project.Describe(pkg, traits)
	}
}

// maxWideShare is the share of wide commits, of all those that changed Go files, above which a history is no evidence. A
// wide commit is left out as the exception, a sweep. Where most commits are wide the width is how the project works, and a
// package that the few others did not change is not stable for that. Half is where the exception becomes the rule.
const maxWideShare = 0.5

// isEvidence says whether the commits that a history counted tell which packages change and which change together. A
// history with no commit does: nothing changed in its window.
func isEvidence(history churn.History) bool {
	return float64(history.Wide) <= maxWideShare*float64(history.Wide+history.Counted)
}

func declaredFor(directory string, settings Declarations) coupling.VolatilityEvidence {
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
		evidence.Days = history.DirectoryDays[place]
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
	if err != nil || !filepath.IsLocal(relative) || nestedRepository(root, relative) != "" {
		return "", false
	}
	return filepath.ToSlash(relative), true
}

// nestedRepository is the repository of its own that a directory below the root belongs to, as a submodule is, by its path
// from the root: the outermost one, and empty for none.
func nestedRepository(root, relative string) string {
	nested := ""
	for ; relative != "."; relative = filepath.Dir(relative) {
		if _, err := os.Lstat(filepath.Join(root, relative, ".git")); err == nil {
			nested = relative
		}
	}
	return nested
}
