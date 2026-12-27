package analysis

import (
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/ownership"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// Owners tells who owns what a review has as changed and what uses it, by the files of now. The analysis is the one of now.
func (a *Analysis) Owners(of *review.Review) *ownership.Told {
	in := func(name string) string { return filepath.Join(a.Root, filepath.FromSlash(name)) }
	from := ownership.Sources{Context: a.context, DirectoryOf: in}
	if a.context != nil {
		from.ContextFile = NameInside(a.Root, a.context.File())
	}
	if root := a.repository; root != "" {
		from.CodeOwners, from.Err = config.LoadCodeOwners(root)
		from.LeftOut = a.leftOutOwners(from.CodeOwners.File)
		from.PlaceOf = placesIn(root, in)
	}
	return ownership.Of(of, from)
}

// OwnersInFocus tells who owns a package that is about to change and what uses it. Whoever owns a file with one of its names is not among those
// that are to be told.
func (a *Analysis) OwnersInFocus(focus *review.Focus) *ownership.Told {
	pkg := focus.Package
	for _, each := range pkg.Declarations {
		pkg.Files = append(pkg.Files, each.File)
	}
	return a.Owners(&review.Review{Packages: []review.Package{pkg}})
}

// leftOutOwners is the file of the owners that a sparse checkout leaves out and that GitHub would take in the place of this one. When git
// does not tell, there is none: the history has its error.
func (a *Analysis) leftOutOwners(found string) string {
	var before []string
	for _, each := range config.CodeOwnersFiles {
		if each == found {
			break
		}
		before = append(before, each)
	}
	if len(before) == 0 {
		return ""
	}
	file, _ := churn.LeftOut(a.repository, before...)
	return file
}

// placesIn gives a file by its path from the root of a repository, false for one that is out of it or in another repository inside it.
func placesIn(root string, in func(string) string) func(string) (string, bool) {
	isOfAnother := map[string]bool{}
	return func(file string) (string, bool) {
		inside, err := filepath.Rel(root, in(file))
		if err != nil || !filepath.IsLocal(inside) {
			return "", false
		}
		directory := filepath.Dir(inside)
		if _, isKnown := isOfAnother[directory]; !isKnown {
			isOfAnother[directory] = nestedRepository(root, directory) != ""
		}
		return filepath.ToSlash(inside), !isOfAnother[directory]
	}
}
