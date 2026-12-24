package analysis

import (
	"cmp"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// Review compares what the changed files of the directory declare in the working tree with what they declared at the
// revision. The copy of the revision is made as Run makes it, below a directory that the caller makes and removes.
func (r *Revision) Review(directory string) (*review.Review, error) {
	now, err := sideOf(rules{r.settings, r.root, r.root})
	if err != nil {
		return nil, err
	}
	if len(now.found.Packages) == 0 {
		return nil, nothingIn(r.options.typed(), now.found)
	}
	made := &review.Review{Name: nameOf(now.found), Revision: r.name, Commit: r.at.Commit}
	made.Unknown.Manifest = manifest.OfChange(factsOfFiles(rules{r.settings, r.root, r.root}, now.found))
	ancestry, err := r.at.Ancestry()
	if err != nil {
		return nil, err
	}
	if !ancestry.IsAncestor {
		made.Parted = &review.Parted{At: ancestry.Base, IsCut: ancestry.IsCut}
	}
	changed, err := r.at.Differences()
	if err != nil {
		return nil, atRevision{r.name, err.Error(), err}
	}
	copied, err := copyOf(r.at, r.root, directory)
	if err != nil {
		return nil, copied.explain(err, r.options.typed(), r.name)
	}
	before, err := sideOf(rules{r.settings, copied.analyzed, r.root})
	if err != nil {
		return nil, copied.explain(err, r.root, r.name)
	}
	made.Unknown.Unversioned = r.unversioned(now, copied, changed)
	reviewer := reviewer{review: made, before: before, now: now, packages: map[string]*changedFiles{}}
	for _, each := range changed {
		inside, err := filepath.Rel(r.root, filepath.Join(r.at.Root, filepath.FromSlash(each.Path)))
		if err != nil || !filepath.IsLocal(inside) {
			made.Unknown.Elsewhere++
			continue
		}
		each.Path = filepath.ToSlash(inside)
		reviewer.take(each)
	}
	reviewer.compare()
	return made, nil
}

// unversioned are the files of the packages of now that neither the revision has nor git tells as new, and those behind a link
// that git tells as it was.
func (r *Revision) unversioned(now *side, copied revisionCopy, changed []churn.Difference) []review.NotCompared {
	isTold := map[string]bool{}
	for _, each := range changed {
		isTold[each.Path] = true
	}
	files := map[review.Reason][]string{}
	for _, file := range slices.Sorted(maps.Keys(now.reasons)) {
		full := filepath.Join(r.root, filepath.FromSlash(file))
		place, err := filepath.Rel(r.at.Root, full)
		if reason := now.reasons[file]; err != nil || reason != "" && reason != review.Generated || isTold[filepath.ToSlash(place)] {
			continue
		}
		reason := review.Ignored
		if info, err := os.Lstat(full); err == nil && info.Mode()&os.ModeSymlink != 0 {
			reason = review.Links
		} else if _, err := os.Lstat(filepath.Join(copied.root, place)); err == nil {
			continue
		} else if inNestedRepository(r.at.Root, filepath.Dir(place)) {
			reason = review.Submodules
		}
		files[reason] = append(files[reason], file)
	}
	var all []review.NotCompared
	for _, reason := range slices.Sorted(maps.Keys(files)) {
		all = append(all, review.NotCompared{Reason: reason, Files: files[reason]})
	}
	return all
}

// side is the directory as it is in the working tree, or as it was at the revision.
type side struct {
	root  string
	found *source.Discovery
	// packages are those that were found, by directory, and reasons those of the files that are not compared: empty for the
	// others. The directories and the files are named by their paths from the root, with "/".
	packages map[string]source.Package
	reasons  map[string]review.Reason
	mixed    map[string]bool
}

// reasonsOf are the ones for which the discovery leaves a file out. One whose package clause cannot be read is not among
// them: it is told with its error.
var reasonsOf = map[source.Reason]review.Reason{
	source.OutsideModules: review.InNoModule,
	source.TestFile:       review.Tests,
	source.Excluded:       review.Excluded,
	source.NotBuilt:       review.NotBuilt,
}

func sideOf(settings rules) (*side, error) {
	found, err := source.Find(settings.read, settings.Excludes)
	if err != nil {
		return nil, err
	}
	of := &side{found.Root, found, map[string]source.Package{}, map[string]review.Reason{}, map[string]bool{}}
	for _, pkg := range found.Packages {
		of.packages[pathFrom(of.root, pkg.Dir)] = pkg
		for _, file := range pkg.Files {
			of.reasons[pathFrom(of.root, file.Path)] = ""
			if file.Generated {
				of.reasons[pathFrom(of.root, file.Path)] = review.Generated
			}
		}
	}
	for _, file := range found.LeftOut {
		of.reasons[pathFrom(of.root, file.Path)] = reasonsOf[file.Reason]
	}
	for _, directory := range found.Mixed {
		of.mixed[pathFrom(of.root, directory.Dir)] = true
	}
	return of, nil
}

// reasonOf is why a Go file of this side is not compared, empty when it can be.
func (s *side) reasonOf(file string) review.Reason {
	reason, isKnown := s.reasons[file]
	switch {
	case isKnown:
		return reason
	case s.mixed[path.Dir(file)]:
		return review.InMixedPlace
	default:
		return review.InClosedPlace
	}
}

// reviewer sorts the changed files into those to compare, by package, and the others.
type reviewer struct {
	review      *review.Review
	before, now *side
	packages    map[string]*changedFiles
}

// changedFiles are those of a package that are compared, as they were and as they are.
type changedFiles struct {
	before, now []review.File
	names       []string
	// isBroken says that another file of the package could not be read.
	isBroken bool
}

func (r *reviewer) take(file churn.Difference) {
	if reason := r.reasonOf(file); reason != "" {
		r.leaveOut(file.Path, reason)
		return
	}
	directory := path.Dir(file.Path)
	if r.packages[directory] == nil {
		r.packages[directory] = &changedFiles{}
	}
	of := r.packages[directory]
	before, isBeforeRead := r.read(r.before, file.Path, file.Before)
	now, isNowRead := r.read(r.now, file.Path, file.After)
	if !isBeforeRead || !isNowRead {
		of.isBroken = true
		return
	}
	of.names = append(of.names, file.Path)
	of.before = append(of.before, before)
	of.now = append(of.now, now)
}

// reasonOf is why a changed file is not compared, empty when it is. A file that is left out on one side is compared on
// none, as what it declares would read as if it were all new or all gone.
func (r *reviewer) reasonOf(file churn.Difference) review.Reason {
	switch {
	case file.Special == churn.Submodule:
		return review.Submodules
	case !strings.HasSuffix(file.Path, ".go"):
		return review.NotGo
	case slices.ContainsFunc(strings.Split(path.Dir(file.Path), "/"), func(name string) bool {
		return name != "." && source.IsNoPartOfAProject(name)
	}):
		return review.NeverRead
	case file.Special == churn.Link:
		return review.Links
	}
	var reason review.Reason
	if file.After {
		reason = r.now.reasonOf(file.Path)
	}
	if reason == "" && file.Before {
		reason = r.before.reasonOf(file.Path)
	}
	return reason
}

func (r *reviewer) leaveOut(file string, reason review.Reason) {
	all := &r.review.Unknown.NotCompared
	at := slices.IndexFunc(*all, func(each review.NotCompared) bool { return each.Reason == reason })
	if at < 0 {
		at = len(*all)
		*all = append(*all, review.NotCompared{Reason: reason})
	}
	(*all)[at].Files = append((*all)[at].Files, file)
}

// read gives what the file declares on this side, nothing when it is not there. Its error is told in the review.
func (r *reviewer) read(from *side, file string, isThere bool) (review.File, bool) {
	if !isThere {
		return review.File{Path: file}, true
	}
	text, err := os.ReadFile(filepath.Join(from.root, filepath.FromSlash(file)))
	var declared []source.Declared
	if err == nil {
		declared, err = source.DeclaredIn(string(text))
	}
	if err != nil {
		line, says := source.FirstError(string(text), err)
		r.review.Unknown.Broken = append(r.review.Unknown.Broken, review.Broken{File: file, AtRevision: from == r.before, Line: line, Error: says})
		return review.File{}, false
	}
	return review.File{Path: file, Declared: declared}, true
}

// compare fills the review with the packages, and puts what was not compared in order.
func (r *reviewer) compare() {
	slices.SortFunc(r.review.Unknown.NotCompared, func(a, b review.NotCompared) int {
		return cmp.Compare(slices.Index(review.Reasons, a.Reason), slices.Index(review.Reasons, b.Reason))
	})
	for _, directory := range slices.Sorted(maps.Keys(r.packages)) {
		if files := r.packages[directory]; len(files.names) > 0 {
			r.review.Packages = append(r.review.Packages, r.packageAt(directory, *files))
		}
	}
}

func (r *reviewer) packageAt(directory string, files changedFiles) review.Package {
	was, isBefore := r.before.packages[directory]
	is, isNow := r.now.packages[directory]
	shown := is
	if !isNow {
		shown = was
	}
	made := review.Package{
		Directory: directory, ImportPath: shown.ImportPath, Name: shown.Name, Files: files.names,
		Command: (!isBefore || was.Name == "main") && (!isNow || is.Name == "main"),
	}
	switch {
	case isBefore && isNow && was.Name != is.Name:
		made.Was = was.Name
	case files.isBroken:
	case !isBefore:
		made.Is = review.Added
	case !isNow:
		made.Is = review.Removed
	}
	made.Declarations = review.Compare(files.before, files.now, !made.Command)
	return made
}
