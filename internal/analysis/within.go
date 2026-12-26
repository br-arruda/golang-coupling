package analysis

import (
	"path"
	"path/filepath"
	"slices"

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
	users := allFrom(named, func(of coupling.Package) []coupling.Package {
		return slices.Concat(project.Dependents(of), project.OnlyGeneratedDependents(of))
	})
	used := allFrom(users, func(of coupling.Package) []coupling.Package {
		return slices.Concat(project.Dependencies(of), project.OnlyGeneratedDependencies(of))
	})
	in := func(of coupling.Package) string {
		traits, _ := project.Traits(of)
		return pathFrom(a.found.Root, traits.Directory)
	}
	within := &review.Within{}
	for _, each := range named {
		within.Packages = append(within.Packages, in(each))
	}
	for _, each := range used {
		within.Reach = append(within.Reach, in(each))
	}
	return within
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
