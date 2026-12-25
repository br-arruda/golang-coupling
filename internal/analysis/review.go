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
	now, err := sideOf(rules{r.settings, r.root, r.root}, notCheckedOut)
	if err != nil {
		return nil, err
	}
	if len(now.found.Packages) == 0 {
		return nil, nothingIn(r.options.typed(), now.found)
	}
	made := &review.Review{Name: nameOf(now.found), Revision: r.name, Commit: r.at.Commit}
	facts := factsOfFiles(rules{r.settings, r.root, r.root}, now.found)
	made.Unknown.Manifest, made.Unknown.OtherPlatform = manifest.OfChange(facts), len(facts.NotBuilt)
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
		return nil, copied.explain(err, r.options, r.name)
	}
	made.Unknown.Unversioned = r.unversioned(now, copied, changed)
	taken, err := r.take(now.found, copied)
	if err != nil {
		return nil, copied.explain(err, r.options, r.name)
	}
	without := r.notRead(now.found, copied, taken)
	before, err := sideOf(rules{r.settings, copied.analyzed, r.root}, without.told)
	if err != nil {
		return nil, copied.explain(err, r.options, r.name)
	}
	reviewer := reviewer{review: made, before: before, now: now, packages: map[string][]churn.Difference{}, touched: map[string]touched{}}
	for _, each := range changed {
		inside, err := filepath.Rel(r.root, filepath.Join(r.at.Root, filepath.FromSlash(each.Path)))
		if err != nil || !filepath.IsLocal(inside) {
			if each.MayBeSame && err == nil { // it is not among those that changed, which are only counted
				reviewer.leaveOut(filepath.ToSlash(inside), review.Filtered)
			} else {
				made.Unknown.Elsewhere++
			}
			continue
		}
		each.Path = filepath.ToSlash(inside)
		reviewer.take(each)
	}
	reviewer.compare()
	if reviewer.lookForUses(r.settings, r.root) {
		read := taken.withoutUnused(before.found)
		made.Unknown.AtRevision = slices.DeleteFunc(append(made.Unknown.AtRevision, r.notesOf(copied, without, read, read.reviewed())...), func(each manifest.Note) bool {
			return slices.Contains(made.Unknown.Manifest.Notes, each)
		})
	}
	reviewer.findTests(rules{r.settings, r.root, r.root})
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
		} else if nestedRepository(r.at.Root, filepath.Dir(place)) != "" {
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
	// lacksTests are the directories with a test file that the checkout does not have.
	lacksTests map[string]bool
}

// reasonsOf are the ones for which the discovery leaves a file out. One whose package clause cannot be read is not among
// them: it is told with its error.
var reasonsOf = map[source.Reason]review.Reason{
	source.OutsideModules: review.InNoModule,
	source.TestFile:       review.Tests,
	source.Excluded:       review.Excluded,
	source.NotCheckedOut:  review.NotCheckedOut,
	source.NotBuilt:       review.NotBuilt,
}

// sideOf reads the directory, which lacks what the function tells.
func sideOf(settings rules, lacks lacks) (*side, error) {
	found, err := source.Find(settings.read, settings.Excludes)
	if err != nil {
		return nil, err
	}
	absent := lacks(found)
	leaveOut(found, absent, settings)
	of := &side{found.Root, found, map[string]source.Package{}, map[string]review.Reason{}, map[string]bool{}, map[string]bool{}}
	for _, pkg := range found.Packages {
		of.packages[pathFrom(of.root, pkg.Dir)] = pkg
		for _, file := range pkg.Files {
			of.reasons[pathFrom(of.root, file.Path)] = ""
			if file.Generated {
				of.reasons[pathFrom(of.root, file.Path)] = review.Generated
			}
		}
	}
	for _, file := range absent.files {
		of.reasons[file] = review.NotCheckedOut
		if strings.HasSuffix(file, "_test.go") {
			of.reasons[file] = review.Tests
			of.lacksTests[path.Dir(file)] = true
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

// pathOf is the absolute path of a file of this side.
func (s *side) pathOf(file string) string { return filepath.Join(s.root, filepath.FromSlash(file)) }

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

// leavesOutOf says whether a sparse checkout leaves out a file that the package in this directory has on this side.
func (s *side) leavesOutOf(directory string) bool {
	return slices.ContainsFunc(s.found.LeftOut, func(file source.LeftOut) bool {
		return file.Reason == source.NotCheckedOut && pathFrom(s.root, filepath.Dir(file.Path)) == directory
	})
}

// reviewer sorts the changed files into those to compare, by package, and the others.
type reviewer struct {
	review      *review.Review
	before, now *side
	// packages are the changed files to compare, by directory.
	packages map[string][]churn.Difference
	// touched are the directories with a changed Go file.
	touched map[string]touched
}

func (r *reviewer) take(file churn.Difference) {
	reason := r.reasonOf(file)
	if reason != "" && file.MayBeSame {
		reason = review.Filtered
	}
	r.touch(file, reason)
	if reason != "" {
		r.leaveOut(file.Path, reason)
		return
	}
	directory := path.Dir(file.Path)
	r.packages[directory] = append(r.packages[directory], file)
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

// around reads all the files of a package on this side, as what one declares may be told by another. The files with no
// earlier version count as if they had been as they are.
func (r *reviewer) around(of *side, directory string) source.Around {
	var read, unread []string
	for _, file := range of.packages[directory].Files {
		read = append(read, textOf(file.Path))
	}
	if of == r.before {
		for _, file := range r.unversionedIn(directory) {
			read = append(read, textOf(r.now.pathOf(file)))
		}
	}
	for _, file := range of.found.LeftOut {
		if (file.Reason == source.NotBuilt || file.Reason == source.Excluded) && pathFrom(of.root, filepath.Dir(file.Path)) == directory {
			unread = append(unread, textOf(file.Path))
		}
	}
	return source.AroundOf(read, unread)
}

// unversionedIn are the files of a package that have no earlier version.
func (r *reviewer) unversionedIn(directory string) []string {
	var files []string
	for _, each := range r.review.Unknown.Unversioned {
		for _, file := range each.Files {
			if path.Dir(file) == directory {
				files = append(files, file)
			}
		}
	}
	return files
}

// textOf is empty for a file that cannot be opened, which is then one that does not parse.
func textOf(file string) string {
	text, _ := os.ReadFile(file)
	return string(text)
}

// read gives what the file declares on this side, nothing when it is not there. Its error is told in the review.
func (r *reviewer) read(from *side, around source.Around, file string, isThere bool) (review.File, bool) {
	if !isThere {
		return review.File{Path: file}, true
	}
	text, err := os.ReadFile(from.pathOf(file))
	var declared []source.Declared
	if err == nil {
		declared, err = around.DeclaredIn(string(text))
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
		if made := r.packageAt(directory); len(made.Files) > 0 {
			r.review.Packages = append(r.review.Packages, made)
		}
	}
	slices.SortStableFunc(r.review.Unknown.Broken, func(a, b review.Broken) int { return cmp.Compare(a.File, b.File) })
}

func (r *reviewer) packageAt(directory string) review.Package {
	was, isBefore := r.before.packages[directory]
	is, isNow := r.now.packages[directory]
	shown := is
	if !isNow {
		shown = was
	}
	made := review.Package{
		Directory: directory, ImportPath: shown.ImportPath, Name: shown.Name,
		Command: (!isBefore || was.Name == "main") && (!isNow || is.Name == "main"),
	}
	var before, now []review.File
	aroundBefore, aroundNow := r.around(r.before, directory), r.around(r.now, directory)
	for _, file := range r.packages[directory] {
		had, isBeforeRead := r.read(r.before, aroundBefore.With(aroundNow), file.Path, file.Before)
		has, isNowRead := r.read(r.now, aroundNow.With(aroundBefore), file.Path, file.After)
		if isBeforeRead && isNowRead {
			made.Files = append(made.Files, file.Path)
			before, now = append(before, had), append(now, has)
		}
	}
	switch {
	case isBefore && isNow && was.Name != is.Name:
		made.Was = was.Name
	case len(made.Files) < len(r.packages[directory]): // a file that could not be read may have it
	case !isBefore && (len(r.unversionedIn(directory)) > 0 || r.before.leavesOutOf(directory)): // since when it is there is not known
	case !isBefore:
		made.Is = review.Added
	case !isNow && !r.now.leavesOutOf(directory):
		made.Is = review.Removed
	}
	made.Declarations = review.Compare(before, now, !made.Command)
	made.Audience = audienceOf(shown, made.Command, r.now.found)
	return made
}
