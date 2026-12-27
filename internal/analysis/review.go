package analysis

import (
	"cmp"
	"errors"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/regular"
	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// Review compares what the changed files of the directory declare in the working tree, of which this is the analysis, with what
// they declared at the revision. What changed inside a package is followed when the analysis is one of NowToReview. It gives the analysis of the revision too, made as Run makes it and from the same reading, so
// that the issues of the two can be compared. That one is nil when the directory had no package to analyze there.
func (r *Revision) Review(directory string, now *Analysis) (*review.Review, *Analysis, error) {
	made := &review.Review{Name: now.Name, Revision: r.name, Commit: r.at.Commit}
	ancestry, err := r.at.Ancestry()
	if err != nil {
		return nil, nil, err
	}
	if !ancestry.IsAncestor {
		made.Parted = &review.Parted{At: ancestry.Base, IsCut: ancestry.IsCut}
	}
	changed, err := r.at.Differences()
	if err != nil {
		return nil, nil, atRevision{r.name, err.Error(), err}
	}
	copied, err := r.copied(directory, true)
	if err != nil {
		return nil, nil, err
	}
	is := wholeOf(now.found, now.absent, now.reading)
	made.Unknown.Unversioned = r.unversioned(is.side, copied, changed) // before the copy gets files of now
	there, err := r.treeOf(copied, now.found)
	if err != nil {
		return nil, nil, err
	}
	then := r.asNow(there, now, made.Parted, changed)
	if made.IssuesOfRevision = then != nil; then == nil {
		then, err = r.askedAs(now).analyzeIn(there, now.found, now.past)
	}
	if err != nil && !errors.Is(err, ErrNoPackage) {
		return nil, nil, err
	}
	was, err := r.wholeOf(there, then)
	if err != nil {
		return nil, nil, err
	}
	was.knowPackages()
	is.knowPackages()
	reviewer := reviewer{review: made, before: was, now: is, followsInside: now.asked.FollowsInside, packages: map[string][]churn.Difference{}, touched: map[string]touched{}, insides: map[string]inside{}}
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
	for _, directory := range slices.Sorted(maps.Keys(reviewer.touched)) {
		if reviewer.touched[directory].code {
			made.Changed = append(made.Changed, directory)
		}
	}
	reviewer.compare()
	reviewer.lookForUses()
	reviewer.follow()
	reviewer.findTests(rules{r.settings, r.root, r.root})
	r.share(made, was.found, now, changed)
	facts := now.facts
	if now.context != nil {
		facts.RulesUnmatched = now.unmatchedOf(now.context, slices.Sorted(maps.Keys(was.reached))...)
		facts.RulesRemoved = slices.DeleteFunc(slices.Clone(now.facts.RulesUnmatched), func(each string) bool { return slices.Contains(facts.RulesUnmatched, each) })
	}
	facts.PackagesNotRead = slices.DeleteFunc(slices.Clone(facts.PackagesNotRead), reviewer.isRemoved)
	made.Unknown.Manifest = manifest.OfChange(facts)
	made.Unknown.OtherPlatform, made.Unknown.BehindTags = len(facts.NotBuilt), len(facts.BehindTags)
	notes := inWordsForOne(r.notesOfReview(there, was, then, now), made.Unknown.Manifest.Notes)
	made.Unknown.AtRevision = slices.DeleteFunc(notes, func(each manifest.Note) bool {
		return slices.Contains(made.Unknown.Manifest.Notes, each)
	})
	return made, then, nil
}

// wholeOf is the tree of the revision with what the analysis read of it. Without one, it has no package.
func (r *Revision) wholeOf(there tree, then *Analysis) (whole, error) {
	if then != nil {
		return wholeOf(then.found, there.without, then.reading), nil
	}
	settings := rules{r.settings, there.analyzed, r.root}
	found, err := discovery.Find(settings.read, settings.Excludes)
	if err != nil {
		return whole{}, there.explain(err, r.options, r.name)
	}
	leaveOut(found, there.without, settings)
	reading := read(found, source.Options{}, settings) // it sets apart what is test support, which the side has to know
	return wholeOf(found, there.without, reading), nil
}

// notesOfReview are those of the analysis of the revision, in the words of a review, and those of the tree. It finds what of the
// two cannot be compared.
func (r *Revision) notesOfReview(there tree, was whole, then, now *Analysis) []manifest.Note {
	ofTree := r.notesOf(there, was.found, taken.reviewed)
	if then == nil {
		return ofTree
	}
	told := &Analysis{Manifest: manifest.OfChange(then.facts), notRead: then.notRead}
	unknown := then.findUnknown(now)
	told.tellNotRead(now.notRead, unknown.all())
	return append(told.Manifest.Notes, then.withUnknown(ofTree, unknown, r.prepared != nil)...)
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
		} else if err == nil && !info.Mode().IsRegular() {
			continue // git tells nothing of a pipe, and a note says that it could not be read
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
	found *discovery.Discovery
	// packages are those that were found, by directory, and reasons those of the files that are not compared: empty for the
	// others. The directories and the files are named by their paths from the root, with "/".
	packages map[string]discovery.Package
	reasons  map[string]review.Reason
	// support are the packages that are test support, by directory too.
	support map[string]discovery.Package
	mixed   map[string]bool
	// reached are the directories where a Go file was found, to be read or not, and those of the packages that an
	// import names and that a sparse checkout leaves out.
	reached map[string]bool
	// lacksTests are the directories with a test file that the checkout does not have.
	lacksTests map[string]bool
}

// reasonsOf are the ones for which the discovery leaves a file out. One whose package clause cannot be read is not among
// them: it is told with its error.
var reasonsOf = map[discovery.Reason]review.Reason{
	discovery.OutsideModules: review.InNoModule,
	discovery.TestFile:       review.Tests,
	discovery.Excluded:       review.Excluded,
	discovery.NotCheckedOut:  review.NotCheckedOut,
	discovery.NotBuilt:       review.NotBuilt,
	discovery.BehindTag:      review.BehindTag,
}

// sideOf sorts what was found and read in the directory, which does not have what is absent.
func sideOf(found *discovery.Discovery, absent absent) *side {
	of := &side{found.Root, found, map[string]discovery.Package{}, map[string]review.Reason{}, map[string]discovery.Package{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for _, pkg := range found.Packages {
		of.packages[pathFrom(of.root, pkg.Dir)] = pkg
		of.reached[pathFrom(of.root, pkg.Dir)] = true
		for _, file := range pkg.Files {
			of.reasons[pathFrom(of.root, file.Path)] = ""
			if file.Generated {
				of.reasons[pathFrom(of.root, file.Path)] = review.Generated
			}
		}
	}
	for _, pkg := range found.TestSupport {
		of.support[pathFrom(of.root, pkg.Dir)] = pkg
		for _, file := range pkg.Files {
			of.reasons[pathFrom(of.root, file.Path)] = review.TestSupport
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
		of.reached[pathFrom(of.root, filepath.Dir(file.Path))] = true
	}
	for _, directory := range found.Mixed {
		of.mixed[pathFrom(of.root, directory.Dir)] = true
		of.reached[pathFrom(of.root, directory.Dir)] = true
	}
	return of
}

// isOfProduct says whether there is a package in this directory that is no test support.
func (s *side) isOfProduct(directory string) bool {
	_, isPackage := s.packages[directory]
	return isPackage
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

// passesOver says whether a file of this side is in a directory that Go leaves out, and that no import made the reading go to.
func (s *side) passesOver(file string) bool {
	directory := path.Dir(file)
	return discovery.IsPassedOver(directory) && !s.reached[directory]
}

// leavesOutOf says whether a sparse checkout leaves out a file that the package in this directory has on this side.
func (s *side) leavesOutOf(directory string) bool {
	return slices.ContainsFunc(s.found.LeftOut, func(file discovery.LeftOut) bool {
		return file.Reason == discovery.NotCheckedOut && pathFrom(s.root, filepath.Dir(file.Path)) == directory
	})
}

// reviewer sorts the changed files into those to compare, by package, and the others.
type reviewer struct {
	review      *review.Review
	before, now whole
	// followsInside says that the reading of now has what is used inside each package.
	followsInside bool
	// packages are the changed files to compare, by directory.
	packages map[string][]churn.Difference
	// touched are the directories with a changed Go file.
	touched map[string]touched
	// reached are the directories to which references lead from what changed inside a package, nil until that is followed.
	reached map[string]*reached
	// insides are what is needed to follow what changed in a package, by directory.
	insides map[string]inside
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
	case file.After && r.now.passesOver(file.Path), file.Before && r.before.passesOver(file.Path):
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
func (r *reviewer) around(of whole, directory string) source.Around {
	var read, unread []string
	for _, file := range of.packages[directory].Files {
		read = append(read, textOf(file.Path))
	}
	if of.side == r.before.side {
		for _, file := range r.unversionedIn(directory) {
			read = append(read, textOf(r.now.pathOf(file)))
		}
	}
	for _, file := range of.found.LeftOut {
		isUnread := file.Reason == discovery.NotBuilt || file.Reason == discovery.BehindTag || file.Reason == discovery.Excluded
		if isUnread && pathFrom(of.root, filepath.Dir(file.Path)) == directory {
			unread = append(unread, textOf(file.Path))
		}
	}
	pkg := of.packages[directory]
	absent := func(importPath string) string { return of.found.AbsentAsNow(pkg.Module, importPath) }
	return source.AroundOf(read, unread).Tied(of.tiedIn(of.packageIn(directory))).Knowing(source.Known{Own: pkg.Written(), Packages: of.knownIn(pkg), Absent: absent})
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
	text, _ := regular.Read(file)
	return string(text)
}

// read gives what the file declares on this side, nothing when it is not there. Its error is told in the review.
func (r *reviewer) read(from whole, around source.Around, file string, isThere bool) (review.File, bool) {
	if !isThere {
		return review.File{Path: file}, true
	}
	declared, text, err := from.declaredIn(around, file)
	if err != nil {
		line, says := source.FirstError(text, err)
		r.review.Unknown.Broken = append(r.review.Unknown.Broken, review.Broken{File: file, AtRevision: from.side == r.before.side, Line: line, Error: says})
		return review.File{}, false
	}
	return declared, true
}

// declaredIn gives what a file of this side declares, with its text.
func (w whole) declaredIn(around source.Around, file string) (declared review.File, text string, err error) {
	read, err := regular.Read(w.pathOf(file))
	if err != nil {
		return review.File{}, "", err
	}
	all, err := around.WithLengths(w.Lengths[file], w.Numbers[file]).DeclaredIn(string(read))
	if err != nil {
		return review.File{}, string(read), err
	}
	pkg := w.packageIn(path.Dir(file))
	for i, each := range all {
		name := source.TypeName{Package: pkg, Name: each.Name}
		switch each.Kind {
		case coupling.VariableDeclaration:
			all[i].Type = w.Variables[name]
			if each.IsUntold {
				all[i].RestsOn = w.Formulas[name]
			}
		case coupling.ConstantDeclaration:
			if known, isKnown := w.Constants[name]; isKnown {
				all[i].Type = known.String()
			}
			all[i].RestsOn = w.Formulas[name]
		}
	}
	return review.File{Path: file, Declared: all}, string(read), nil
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
	if isBefore && isNow {
		had, has := r.untouchedIn(directory, aroundBefore.With(aroundNow), aroundNow.With(aroundBefore))
		before, now = append(before, had...), append(now, has...)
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
	rearranged, tagged := review.Unshown(before, now, !made.Command)
	unknown := &r.review.Unknown
	unknown.Rearranged = append(unknown.Rearranged, namedIn(directory, rearranged)...)
	unknown.Tagged = append(unknown.Tagged, namedIn(directory, tagged)...)
	unknown.Promoted = append(unknown.Promoted, namedIn(directory, r.promoted(made))...)
	if r.followsInside {
		r.insides[directory] = inside{seen: review.SeenIn(now), parts: review.PartsIn(before, now), constraints: r.now.constraintsOf(r.now.packageIn(directory))}
	}
	made.Audience = audienceOf(shown, made.Command, r.now.found)
	return made
}

// untouchedIn reads on both sides the files of a package that did not change: what they declare may rest on what changed in another,
// as the length of an array does on a constant. One that does not parse is told with the notes of the analysis.
func (r *reviewer) untouchedIn(directory string, aroundBefore, aroundNow source.Around) (before, now []review.File) {
	for _, each := range r.now.packages[directory].Files {
		file := pathFrom(r.now.root, each.Path)
		isChanged := slices.ContainsFunc(r.packages[directory], func(changed churn.Difference) bool { return changed.Path == file })
		if isChanged || r.now.reasonOf(file) != "" || r.before.reasonOf(file) != "" {
			continue
		}
		had, _, errBefore := r.before.declaredIn(aroundBefore, file)
		has, _, errNow := r.now.declaredIn(aroundNow, file)
		if errBefore == nil && errNow == nil {
			before, now = append(before, had), append(now, has)
		}
	}
	return before, now
}

func namedIn(directory string, names []string) []review.Named {
	var all []review.Named
	for _, name := range names {
		all = append(all, review.Named{Directory: directory, Name: name})
	}
	return all
}

// promoted are the new fields and methods of a type that another embeds, or that embedded one before too: a struct has the names
// of what it embeds, so the same name may now come from two places.
func (r *reviewer) promoted(pkg review.Package) []string {
	was, is := r.before.packageIn(pkg.Directory), r.now.packageIn(pkg.Directory)
	added := map[string]bool{}
	for _, each := range pkg.Declarations {
		added[each.Name] = each.Change == review.Added
	}
	var found []string
	for _, each := range pkg.Declarations {
		owner, member, isMember := strings.Cut(each.Name, ".")
		if !isMember || !added[each.Name] || added[owner] || !token.IsExported(member) {
			continue
		}
		before, now := source.TypeName{Package: was, Name: owner}, source.TypeName{Package: is, Name: owner}
		if r.now.Embedded[now] || r.before.Embedding[before] && r.now.Embedding[now] {
			found = append(found, each.Name)
		}
	}
	return found
}
