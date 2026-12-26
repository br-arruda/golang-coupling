package analysis

import (
	"path"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// packagesNamed are the packages that a note is about, when they were read and what they import is known. They are not known for any other
// note, also for one about something that is no package here.
func (a *Analysis) packagesNamed(note string) (named []coupling.Package, areKnown bool) {
	var paths, files []string
	switch note {
	case "type-errors":
		for _, each := range a.reading.TypeErrors {
			paths = append(paths, each.Package)
		}
	case "types-not-checked":
		paths = a.reading.Unchecked
	case "names-of-tests":
		paths = a.reading.NeedTests
	case "programs-in-one-directory": // where a name that several declare has the type that the first gives it
		paths = a.reading.ManyPrograms
	case "modules-for-a-newer-go":
		newer := a.found.ForNewerGo()
		for _, each := range a.found.Packages {
			if slices.Contains(newer, filepath.Join(each.Module.Dir, "go.mod")) {
				paths = append(paths, each.ImportPath)
			}
		}
	case "files-from-elsewhere":
		for _, each := range a.reading.Project.Packages() {
			if traits, _ := a.reading.Project.Traits(each); traits.MayLackArrived() {
				paths = append(paths, each.ImportPath)
			}
		}
	case "import-cycles":
		paths = slices.Concat(a.reading.Cycles...)
	case "package-names-untied":
		files, _ = untiedIn(a.reading.Untied)
	case "names-alone-untied":
		files, _ = untiedIn(a.reading.Alone)
	case "names-not-found":
		files, _ = untiedIn(a.reading.Missing)
	default:
		return nil, false
	}
	at := map[string]coupling.Package{} // by the import path and by the directory
	for _, each := range a.found.Packages {
		of := coupling.Package{ImportPath: each.ImportPath, ModulePath: each.Module.Path}
		at[each.ImportPath], at[each.Dir] = of, of
	}
	for _, each := range files {
		paths = append(paths, filepath.Join(a.found.Root, filepath.FromSlash(path.Dir(each))))
	}
	for _, each := range paths {
		of, isRead := at[each]
		if !isRead {
			return nil, false
		}
		if !slices.Contains(named, of) {
			named = append(named, of)
		}
	}
	return named, true
}

// within gives where a note bears. A name with no type leaves unknown what is used through it, also where another package uses it, so a
// reference may be missing from the packages of the note and from all that use them, to any package from which these may have a type.
func (a *Analysis) within(note manifest.Note) *review.Within {
	named, areKnown := a.packagesNamed(note.Name)
	if !areKnown {
		return nil
	}
	project := a.reading.Project
	if note.Name == "files-from-elsewhere" { // an issue is of a package or of a coupling, and rests on the volatility of what it is of alone
		coupled := slices.Clone(named)
		for _, each := range named {
			coupled = slices.Concat(coupled, project.Dependents(each), project.Dependencies(each))
		}
		return &review.Within{Why: review.VolatilityNotWhole, Packages: a.directoriesOf(named), Reach: a.directoriesOf(coupled)}
	}
	users := allFrom(named, func(of coupling.Package) []coupling.Package {
		return slices.Concat(project.Dependents(of), project.OnlyGeneratedDependents(of))
	})
	used := allFrom(users, func(of coupling.Package) []coupling.Package {
		return slices.Concat(project.Dependencies(of), project.OnlyGeneratedDependencies(of))
	})
	return &review.Within{Packages: a.directoriesOf(named), Reach: a.directoriesOf(used)}
}

// directoriesOf are those of these packages of the project, by their paths from the analyzed one, in the same order.
func (a *Analysis) directoriesOf(packages []coupling.Package) []string {
	directories := make([]string, 0, len(packages))
	for _, each := range packages {
		traits, _ := a.reading.Project.Traits(each)
		directories = append(directories, pathFrom(a.found.Root, traits.Directory))
	}
	return directories
}

// notPaired gives the packages of now with an issue that is told as new and that a package of the revision may have had, as that one is no
// more and this one is new, or has the code of it now. The reach is either end of these issues. It is nil when there is none.
func (a *Analysis) notPaired(then *Analysis, comparison *balance.Comparison) *review.Within {
	project := a.reading.Project
	moves := slices.Concat(project.PackageMoves(then.Project), then.Moves.Pairs())
	all := func(balance.Issue) bool { return true } // as a decision is about a Low one too
	_, mayHave := comparison.NotPaired(all, project, then.Project, moves, then.Moves.Joined)
	names, had := project.DisplayNames(), then.Project.DisplayNames()
	for _, each := range then.Moves.Joined {
		if slices.ContainsFunc(comparison.Resolved, func(issue balance.Issue) bool { return had[issue.Source] == each.Was || had[issue.Target] == each.Was }) {
			mayHave = append(mayHave, each.Now)
		}
	}
	var named, reached []coupling.Package
	for _, issue := range comparison.New {
		var ends, are []coupling.Package
		for _, each := range project.Packages() {
			if each.ImportPath != issue.Source && each.ImportPath != issue.Target {
				continue
			}
			if ends = append(ends, each); slices.Contains(mayHave, names[each.ImportPath]) {
				are = append(are, each)
			}
		}
		if len(are) > 0 {
			named, reached = append(named, are...), append(reached, ends...)
		}
	}
	if len(named) == 0 {
		return nil
	}
	return &review.Within{Why: review.IssuesNotPaired, Packages: slices.Compact(slices.Sorted(slices.Values(a.directoriesOf(named)))), Reach: a.directoriesOf(reached)}
}

// allFrom are these packages and those that are next to one of them, however many steps away.
func allFrom(packages []coupling.Package, next func(coupling.Package) []coupling.Package) []coupling.Package {
	all, isIn := slices.Clone(packages), map[coupling.Package]bool{}
	for _, each := range all {
		isIn[each] = true
	}
	for at := 0; at < len(all); at++ {
		for _, each := range next(all[at]) {
			if !isIn[each] {
				isIn[each] = true
				all = append(all, each)
			}
		}
	}
	return all
}
