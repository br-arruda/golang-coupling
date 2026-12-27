// Package analysis joins the reading of the code, the configuration and the history of git into one analysis of a project.
package analysis

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// Declarations are what a configuration says of the package in a directory, given as an absolute path.
type Declarations interface {
	IsPrelude(directory string) bool
	Subdomain(directory string) (coupling.Subdomain, bool)
	VolatilityOverride(directory string) (coupling.Volatility, bool)
}

// DescribeVolatility gives each package of the project whose directory is known all the evidence there is of its
// volatility: what the configuration declares for it, and its commits with their days. What the reading of the code
// learned of it stays. The history and the error are the two that churn.Place.Read gave. One that is no evidence counts for no
// package, as if it had not been read.
func DescribeVolatility(project *coupling.Project, settings Declarations, history churn.History, noHistory error) {
	for _, pkg := range slices.Concat(project.Packages(), project.NotRead()) {
		traits, _ := project.Traits(pkg)
		if len(traits.Candidates) > 0 {
			traits.Volatility = ofCandidates(traits.Candidates, settings, history, noHistory == nil && isEvidence(history))
			describe(project, pkg, traits)
			continue
		}
		if traits.Directory == "" {
			continue
		}
		traits.Prelude = settings.IsPrelude(traits.Directory)
		traits.Volatility = declaredFor(traits.Directory, settings)
		if noHistory == nil && isEvidence(history) {
			if place, covered := placeOf(project, pkg, history.Root); covered {
				addCommits(&traits.Volatility, place, history)
			}
		}
		describe(project, pkg, traits)
	}
}

// ofCandidates is the evidence of the most volatile of the directories of which one is that of a package that was not read. The wide
// commits count, as nothing tells what any commit changed there.
func ofCandidates(directories []string, settings Declarations, history churn.History, isEvidence bool) coupling.VolatilityEvidence {
	var all []coupling.VolatilityEvidence
	for _, directory := range directories {
		evidence := declaredFor(directory, settings)
		if resolved, err := resolveMissing(directory); isEvidence && err == nil {
			if place, covered := placeOfResolved(history.Root, resolved); covered {
				addCommits(&evidence, place, history)
				evidence.Commits += history.CountOf(place).Wide
			}
		}
		all = append(all, evidence)
	}
	return coupling.MostVolatile(all)
}

// partsOf tells what each directory of the checkout is to the project, for the commits that the history counts. Of the product are
// those that the search goes through, and that of each package, as the search passes over one that is read, or told as not read,
// because an import names it. Test support is of the tests. What is outside of the analyzed directory is judged by its path from the
// nearest one above both.
func partsOf(project *coupling.Project, testSupport []discovery.Package, settings rules) func(directory string) churn.Part {
	known := map[string]churn.Part{}
	for _, pkg := range slices.Concat(project.Packages(), project.NotRead()) {
		traits, _ := project.Traits(pkg)
		for _, directory := range append(slices.Clone(traits.Candidates), traits.Directory) {
			if directory != "" {
				known[settings.placeOf(directory)] = churn.OfProduct
			}
		}
	}
	for _, each := range testSupport {
		known[settings.placeOf(each.Dir)] = churn.OfTests
	}
	return func(directory string) churn.Part {
		if part, isKnown := known[directory]; isKnown {
			return part
		}
		inside, err := filepath.Rel(settings.analyzed, directory)
		if err != nil {
			return churn.OfProduct
		}
		inside = filepath.ToSlash(inside)
		for inside == ".." || strings.HasPrefix(inside, "../") {
			inside = strings.TrimPrefix(inside[len(".."):], "/")
		}
		if discovery.IsPassedOver(inside) {
			return churn.NoPart
		}
		return churn.OfProduct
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

func addCommits(evidence *coupling.VolatilityEvidence, place string, history churn.History) {
	count := history.CountOf(place)
	evidence.HistoryRead = true
	evidence.Commits, evidence.Days = count.Commits, count.Days
	// Where a file may be one of another directory and nothing tells, the commits that it had there may be missing.
	evidence.HistoryCut = history.IsCut() || coupling.VolatilityOfCommits(history.MostOf(place).Commits) != coupling.VolatilityOfCommits(count.Commits)
}

// placeOf is the place of the directory of a package, as placeIn gives it. The directory of a package of which nothing was read
// may not be there, as in a sparse checkout, and the history covers it all the same.
func placeOf(project *coupling.Project, pkg coupling.Package, root string) (string, bool) {
	traits, _ := project.Traits(pkg)
	if !slices.Contains(project.NotRead(), pkg) {
		return placeIn(root, traits.Directory)
	}
	resolved, err := resolveMissing(traits.Directory)
	if err != nil {
		return "", false
	}
	return placeOfResolved(root, resolved)
}

// placeIn is the name that a history gives to a directory: its path from the root of the repository, with "/". The
// history has its links resolved, and the directories of the project keep the one by which the person gave the path.
// It is false for a directory that the history does not cover, whose commits are elsewhere.
func placeIn(root, directory string) (string, bool) {
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return "", false
	}
	return placeOfResolved(root, resolved)
}

func placeOfResolved(root, resolved string) (string, bool) {
	relative, err := filepath.Rel(root, resolved)
	if err != nil || !filepath.IsLocal(relative) || nestedRepository(root, relative) != "" {
		return "", false
	}
	return filepath.ToSlash(relative), true
}

// resolveMissing resolves the links of a directory, or of the nearest one above it that is there.
func resolveMissing(directory string) (string, error) {
	resolved, err := filepath.EvalSymlinks(directory)
	above := filepath.Dir(directory)
	if !errors.Is(err, fs.ErrNotExist) || above == directory {
		return resolved, err
	}
	resolved, err = resolveMissing(above)
	return filepath.Join(resolved, filepath.Base(directory)), err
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
