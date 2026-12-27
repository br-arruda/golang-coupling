package analysis

import (
	"cmp"
	"maps"
	"path"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// touched is what changed in a directory.
type touched struct {
	// code says that a file changed that is no test, isHere that the working tree has one of those, and test that a test did, or
	// a file of test support.
	code, isHere, test bool
	// isUncompared says that one of the files was not compared, so that what it declares may be otherwise.
	isUncompared bool
}

// touch keeps what a changed file does to its directory, by the reason why it is not compared.
func (r *reviewer) touch(file churn.Difference, reason review.Reason) {
	directory := path.Dir(file.Path)
	at := r.touched[directory]
	switch reason {
	case "", review.Generated, review.NotBuilt, review.BehindTag:
		at.code, at.isHere = true, at.isHere || file.After
		at.isUncompared = at.isUncompared || reason != ""
	case review.TestSupport:
		at.test, at.isUncompared = true, true
		if r.before.isOfProduct(directory) || r.now.isOfProduct(directory) { // it is test support on the other side alone
			at.code, at.isHere = true, at.isHere || file.After
		}
	case review.Tests:
		at.test = true
		changed := review.TestFile{Path: file.Path}
		if !file.Before {
			changed.Change = review.Added
		} else if !file.After {
			changed.Change = review.Removed
		}
		r.review.Tests.Files = append(r.review.Tests.Files, changed)
	default:
		return
	}
	r.touched[directory] = at
}

// findTests finds the packages whose tests may cover the change, once the uses are known. The test files are read for it alone.
func (r *reviewer) findTests(settings rules) {
	if len(r.touched) == 0 {
		return
	}
	tests, unread := r.testsByDirectory(settings)
	uses, changed := r.usesByDirectory(), r.changedForTests()
	var all []review.Candidate
	for directory, each := range tests {
		candidate := r.candidateIn(directory, each)
		candidate.Changed, candidate.Uses = r.touched[directory].code || r.touched[directory].test, uses[directory]
		if r.takeFiles(&candidate, each, changed) {
			all = append(all, candidate)
		}
	}
	slices.SortFunc(all, func(a, b review.Candidate) int {
		return cmp.Or(cmp.Compare(a.FirstReason(), b.FirstReason()), byPlace(a.Neighbour, b.Neighbour))
	})
	r.review.Tests.Packages = all
	r.review.Tests.Reached, r.review.Tests.Tested = r.reachedAmong(tests, all), len(tests)
	r.findUntested(tests, unread)
}

// candidateIn is the one of a directory with these tests, with no reason.
func (r *reviewer) candidateIn(directory string, tested discovery.Tested) review.Candidate {
	return review.Candidate{
		Neighbour: review.Neighbour{ImportPath: tested.ImportPath, Directory: directory}, Module: r.placeOfModule(tested.Module), OutOfWorkspace: tested.OutOfWorkspace,
	}
}

// takeFiles gives a directory the changed packages that its test files import, and says whether it is a candidate. Of some with one
// path, each that the import may name is one.
func (r *reviewer) takeFiles(candidate *review.Candidate, tested discovery.Tested, changed map[string][]review.Neighbour) bool {
	isBuilt, isImportBuilt := false, false
	for _, file := range tested.Files {
		isBuilt = isBuilt || file.Builds
		for _, importPath := range file.Imports {
			places := r.now.found.PlacesOf(tested.Module, importPath)
			for _, neighbour := range changed[importPath] {
				isNamed := len(places) == 0 || slices.Contains(places, r.now.pathOf(neighbour.Directory))
				if neighbour.Directory == candidate.Directory || !isNamed {
					continue
				}
				isImportBuilt = isImportBuilt || file.Builds
				if !slices.Contains(candidate.Imports, neighbour) {
					candidate.Imports = append(candidate.Imports, neighbour)
				}
			}
		}
	}
	slices.SortFunc(candidate.Imports, byPlace)
	isForItsCode := candidate.Changed || len(candidate.Uses) > 0
	candidate.NotBuilt = !isImportBuilt && (!isForItsCode || !isBuilt)
	return isForItsCode || len(candidate.Imports) > 0
}

// findUntested finds the changed packages with no test file, and those of which it is not known.
func (r *reviewer) findUntested(tests map[string]discovery.Tested, unread map[string]bool) {
	for _, directory := range slices.Sorted(maps.Keys(r.touched)) {
		pkg, isPackage := r.now.packages[directory]
		if _, isTested := tests[directory]; isTested || !isPackage || !r.touched[directory].isHere {
			continue
		}
		neighbour := review.Neighbour{ImportPath: pkg.ImportPath, Directory: directory}
		if unread[directory] {
			r.review.Tests.Unread = append(r.review.Tests.Unread, neighbour)
		} else {
			r.review.Tests.Without = append(r.review.Tests.Without, neighbour)
		}
	}
}

func byPlace(a, b review.Neighbour) int { return cmp.Compare(a.Directory, b.Directory) }

// testsByDirectory are the test files that were read, and the directories with some that were not: the checkout does not have
// them, or the configuration leaves them out.
func (r *reviewer) testsByDirectory(settings rules) (tests map[string]discovery.Tested, unread map[string]bool) {
	tests, unread = map[string]discovery.Tested{}, maps.Clone(r.now.lacksTests)
	for _, each := range r.now.found.Tests() {
		directory := pathFrom(r.now.root, each.Dir)
		each.Files = slices.DeleteFunc(each.Files, func(file discovery.TestedFile) bool {
			isExcluded := settings.Excludes(file.Path)
			unread[directory] = unread[directory] || isExcluded
			return isExcluded
		})
		if len(each.Files) > 0 {
			tests[directory] = each
		}
	}
	return tests, unread
}

// usesByDirectory are the names that were removed or changed by the directory of each package that uses them.
func (r *reviewer) usesByDirectory() map[string][]review.Used {
	uses := map[string][]review.Used{}
	for _, pkg := range r.review.Packages {
		of := review.Neighbour{ImportPath: pkg.ImportPath, Directory: pkg.Directory}
		names := map[string][]string{}
		for _, each := range pkg.Declarations {
			if each.Uses == nil {
				continue
			}
			for _, user := range slices.Concat(each.Uses.Found, each.Uses.Left) {
				if user.Directory != of.Directory && !slices.Contains(names[user.Directory], each.Name) {
					names[user.Directory] = append(names[user.Directory], each.Name)
				}
			}
		}
		for directory, each := range names {
			slices.Sort(each)
			uses[directory] = append(uses[directory], review.Used{Neighbour: of, Names: each})
		}
	}
	return uses
}

// changedForTests are the packages in which something that they declare is otherwise, or may be, by the import paths that
// files name them, now and before.
func (r *reviewer) changedForTests() map[string][]review.Neighbour {
	differs := map[string]bool{}
	for directory, each := range r.touched {
		differs[directory] = each.isUncompared
	}
	for directory, files := range r.packages {
		at := slices.IndexFunc(r.review.Packages, func(pkg review.Package) bool { return pkg.Directory == directory })
		if at < 0 || len(r.review.Packages[at].Declarations) > 0 || len(r.review.Packages[at].Files) < len(files) {
			differs[directory] = true
		}
	}
	changed := map[string][]review.Neighbour{}
	for directory, is := range differs {
		for _, side := range []whole{r.before, r.now} {
			for _, packages := range []map[string]discovery.Package{side.packages, side.support} {
				if pkg, isThere := packages[directory]; is && isThere {
					changed[pkg.Written()] = append(changed[pkg.Written()], review.Neighbour{ImportPath: pkg.ImportPath, Directory: directory})
				}
			}
		}
	}
	return changed
}

// placeOfModule is the directory of a module from the analyzed one, or that one itself when the module starts above it.
func (r *reviewer) placeOfModule(module discovery.Module) string {
	if inside, err := filepath.Rel(r.now.root, module.Dir); err == nil && filepath.IsLocal(inside) {
		return filepath.ToSlash(inside)
	}
	return "."
}
