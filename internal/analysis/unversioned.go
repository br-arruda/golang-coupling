package analysis

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/regular"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// origin is why no revision can have a file.
type origin int

const (
	ignored origin = iota
	ofSubmodule
	behindLink
	outsideRepository
)

// originWords follow the number of the files, in the order of the constants.
var originWords = []string{"that git ignores", "of submodules", "behind links", "outside the repository"}

// taken are the files that the analysis of now read and that no revision can have, which the copy of one has as they are
// now.
type taken struct {
	// files are their paths from the analyzed directory, with "/", by origin.
	files map[origin][]string
	// places are the links and the submodules of the revision for which there was something to take, by their paths from the
	// root of the repository.
	places map[string]bool
	// apart are, as in files, those with a module that the revision did not have: their own, and then they were not taken, or one
	// that they import. The unsure ones are those with a module that nobody knows which one of the revision it was.
	apart, unsure []string
	// prepared are the files that no revision has of the directory where the project prepared this one, which the person named so, and
	// behindLinks are those of them that links of the revision lead to, by the links.
	prepared, behindLinks []string
	preparedIn            string
	// byHand are those of prepared that do not say that a tool wrote them. They may be of the change itself, and the revision then has what
	// came with it.
	byHand []string
	// through are those of behindLinks to which the way goes by a link that no revision has, which may have led elsewhere, by the links.
	through []throughLink
}

// throughLink is a file, and the first link on the way to it that no revision has.
type throughLink struct{ file, by string }

// withoutUnused leaves out the files of the modules with which the revision is not built, as nothing of them was read there.
func (t taken) withoutUnused(there *discovery.Discovery) taken {
	isUnused := func(file string) bool {
		return slices.ContainsFunc(there.Unused, func(each discovery.UnusedModule) bool {
			return strings.HasPrefix(file, pathFrom(there.Root, each.Dir)+"/")
		})
	}
	read := taken{
		files: map[origin][]string{}, places: t.places,
		apart: slices.DeleteFunc(slices.Clone(t.apart), isUnused), unsure: slices.DeleteFunc(slices.Clone(t.unsure), isUnused),
		prepared: slices.DeleteFunc(slices.Clone(t.prepared), isUnused), preparedIn: t.preparedIn,
		behindLinks: slices.DeleteFunc(slices.Clone(t.behindLinks), isUnused), byHand: slices.DeleteFunc(slices.Clone(t.byHand), isUnused),
		through: slices.DeleteFunc(slices.Clone(t.through), func(each throughLink) bool { return isUnused(each.file) }),
	}
	for why, files := range t.files {
		read.files[why] = slices.DeleteFunc(slices.Clone(files), isUnused)
	}
	return read
}

// takenWords are how the files are told: how they were taken, and what of one that is apart, or of many, is so, and what is so
// of one that is unsure.
type takenWords struct{ how, ofOne, ofMany, so, soUnsure string }

const (
	asUnchanged = "as unchanged, with what the checkout has now, so what changed in such a file is not told"
	couplings   = "couplings there are"
	usesAnd     = "uses of other packages are not told of the revision, and "
)

// compared tells what was taken for a comparison with now, and what could not be, empty when there was nothing.
func (t taken) compared(in manifest.Naming) string {
	return t.told(in, takenWords{asUnchanged, "its " + couplings, "their " + couplings, "told as new", "not compared: an issue about them is told apart, and fails no gate"})
}

// reviewed is compared for a review of what changed, which tells the uses of a name too.
func (t taken) reviewed(in manifest.Naming) string {
	return t.told(in, takenWords{asUnchanged, "its " + usesAnd + "its " + couplings, "their " + usesAnd + "their " + couplings, "told as new", "not compared: an issue about them is told apart"})
}

// atMoment is compared for a moment of a series.
func (t taken) atMoment(in manifest.Naming) string {
	const how = "with what the checkout has now, so what changed in such a file, and whether it was there at the time, is not told"
	return t.told(in, takenWords{how, "its " + couplings, "their " + couplings, "not at this point", "not at this point"})
}

func (t taken) told(in manifest.Naming, words takenWords) string {
	return strings.Join(slices.DeleteFunc([]string{
		t.toldPrepared(in),
		t.toldFiles(in, words.how),
		words.toldApart(in, t.apart, false),
		words.toldApart(in, t.unsure, true),
	}, func(each string) bool { return each == "" }), " ")
}

func (t taken) toldFiles(in manifest.Naming, how string) string {
	all := 0
	var what []string
	for why, words := range originWords {
		if files := t.files[origin(why)]; len(files) > 0 {
			all += len(files)
			what = append(what, fmt.Sprintf("%d %s (%s)", len(files), words, discovery.FirstNames(in.All(files))))
		}
	}
	if all == 0 {
		return ""
	}
	return counted(all, "file that no revision has was", "files that no revision has were") + " taken " + how + ": " + strings.Join(what, ", ") + "."
}

// toldApart tells the files that are apart, or those that are unsure, and what is so of them, empty when there is none.
func (w takenWords) toldApart(in manifest.Naming, files []string, isUnsure bool) string {
	if len(files) == 0 {
		return ""
	}
	module, so := "that the revision did not have", w.so
	if isUnsure {
		module, so = "that may have been more than one of the revision, or in the place of another one", w.soUnsure
	}
	words, what := "files that no revision has (%s) are of a module, or import one,", w.ofMany
	if len(files) == 1 {
		words, what = "file that no revision has (%s) is of a module, or imports one,", w.ofOne
	}
	return fmt.Sprintf("%d "+words+" %s, so %s %s.", len(files), discovery.FirstNames(in.All(files)), module, what, so)
}

// missing is a file of now that the revision does not have.
type missing struct {
	// path is the absolute one, and inside the one from the root of the repository.
	path, inside string
	// nested is the repository in this one that holds it, by its path from the root, and empty for none.
	nested string
	why    origin
	// isStray says that it is in the directory of a submodule that is not checked out: git passes over it, and does not say so.
	isStray bool
	// to is where it goes in the copy, by the path from the root, and content what it has there.
	to      string
	content []byte
}

// asked is what git is asked about for the file: git sees only the directory of another repository.
func (m missing) asked() string { return filepath.ToSlash(cmp.Or(m.nested, m.inside)) }

// take writes in the copy the files that the analysis of now read and that no revision can have: those that git ignores,
// those of a submodule of the revision, and what a link of the revision leads to, unless that is in the revision too. Any
// other one that the revision does not have came with what changed since: one that git does not have yet but would add, and
// what is behind a submodule or a link that is new or leads elsewhere.
func (r *Revision) take(now *discovery.Discovery, made revisionCopy) (taken, error) {
	found := taken{files: map[origin][]string{}, places: map[string]bool{}}
	if now == nil {
		return found, nil
	}
	for _, place := range made.passedOver.Submodules {
		found.places[place] = nestedRepository(r.at.Root, filepath.FromSlash(place)) != ""
	}
	var all, there []missing
	for _, file := range inputsOf(now) {
		inside, err := filepath.Rel(r.at.Root, file)
		if err != nil || !filepath.IsLocal(inside) { // the go.mod above the repository, which the copy has as its barrier
			found.files[outsideRepository] = append(found.files[outsideRepository], pathFrom(r.root, file))
			continue
		}
		each := missing{path: file, inside: inside, nested: nestedRepository(r.at.Root, filepath.Dir(inside))}
		if _, err := os.Lstat(filepath.Join(made.root, inside)); err == nil {
			if each.nested == "" && filepath.Ext(inside) == ".go" {
				there = append(there, each)
			}
			continue
		}
		switch {
		case found.places[filepath.ToSlash(each.nested)]:
			each.why = ofSubmodule
		case leadsWhereItDid(file, filepath.ToSlash(inside), made.passedOver.Links):
			each.why = behindLink
			found.places[filepath.ToSlash(inside)] = true
		default:
			each.isStray = inNotCheckedOut(now, file)
		}
		all = append(all, each)
	}
	all, err := r.withoutNew(all)
	if err != nil {
		return taken{}, err
	}
	// The files that say of which modules the project is go first, as the others are tied to those modules.
	isGo := func(each missing) bool { return filepath.Ext(each.inside) == ".go" }
	if err := made.add(slices.DeleteFunc(slices.Clone(all), isGo)); err != nil {
		return taken{}, err
	}
	// Git ignores also a file with the path of one of the revision, which is of another module when the one of now was elsewhere.
	there, err = r.withoutNew(r.ofMoved(there, now, made))
	if err != nil || len(all)+len(there) == 0 {
		return found, err
	}
	ofNoRevision := map[string]bool{}
	for _, each := range slices.Concat(all, there) {
		ofNoRevision[each.path] = true
	}
	ties, err := newTies(r.at.Root, now, ofNoRevision, made)
	if err != nil {
		return taken{}, err
	}
	for _, each := range there {
		if place, _ := ties.place(each.path); place != each.inside {
			all = append(all, each)
		}
	}
	var code []missing
	for _, each := range all {
		name := pathFrom(r.root, each.path)
		if isGo(each) {
			tie, err := each.tieWith(ties)
			if err != nil {
				return taken{}, err
			}
			switch tie {
			case apart:
				found.apart = append(found.apart, name)
			case unsure:
				found.unsure = append(found.unsure, name)
			}
			if _, err := os.Lstat(filepath.Join(made.root, each.to)); each.to == "" || err == nil {
				continue // it has no place, or the revision has a file there
			}
			code = append(code, each)
		}
		found.files[each.why] = append(found.files[each.why], name)
	}
	return found, made.add(code)
}

// ofMoved are those of these files whose module is not where the revision had one with its path.
func (r *Revision) ofMoved(files []missing, now *discovery.Discovery, made revisionCopy) []missing {
	stayed := map[discovery.Module]bool{}
	for _, each := range now.Modules {
		inside, err := filepath.Rel(r.at.Root, each.Dir) // the go.mod may be above the repository
		if err != nil {
			continue
		}
		there := filepath.Join(made.root, inside)
		was, err := discovery.NearestModule(there)
		stayed[each] = err == nil && was.Dir == there && was.Path == each.Declared()
	}
	return slices.DeleteFunc(files, func(each missing) bool {
		module, isOfOne := now.ModuleAt(each.path)
		return !isOfOne || stayed[module]
	})
}

// inNotCheckedOut says whether a file, by its absolute path, is in the directory of a submodule of these that the checkout does not have.
func inNotCheckedOut(found *discovery.Discovery, file string) bool {
	return slices.ContainsFunc(found.Submodules, func(submodule discovery.Submodule) bool {
		inside, err := filepath.Rel(submodule.Dir, file)
		return !submodule.IsGone && err == nil && filepath.IsLocal(inside)
	})
}

// tieWith gives the file its place in the copy, none when its module has none, and the imports that it has there. It says what is
// known of the modules that the file is about: the least that is known of one of them.
func (m *missing) tieWith(ties *ties) (tie tie, err error) {
	if m.to, tie = ties.place(m.path); tie != tied {
		return tie, nil
	}
	if m.nested != "" {
		m.to = m.inside // it is with the go.mod files and the mark of its repository
	}
	if m.content, err = regular.Read(m.path); err != nil {
		return tie, err
	}
	m.content = source.WithImports(m.content, func(path string) string {
		was, of := ties.importPath(m.path, path)
		tie = max(tie, of)
		return was
	})
	return tie, nil
}

// leadsWhereItDid says whether a file is one of the links of the revision, and leads to the same place as it did.
func leadsWhereItDid(file, place string, links []churn.SymbolicLink) bool {
	to, err := os.Readlink(file)
	return err == nil && slices.Contains(links, churn.SymbolicLink{Path: place, To: filepath.ToSlash(to)})
}

// withoutNew leaves out the files with no reason but that git may ignore them, when it does not.
func (r *Revision) withoutNew(all []missing) ([]missing, error) {
	var asked []string
	for _, each := range all {
		if each.why == ignored && !each.isStray {
			asked = append(asked, each.asked())
		}
	}
	slices.Sort(asked)
	answer, err := churn.Ignored(r.at.Root, slices.Compact(asked))
	isIgnored := map[string]bool{}
	for _, each := range answer {
		isIgnored[each] = true
	}
	return slices.DeleteFunc(all, func(each missing) bool { return each.why == ignored && !each.isStray && !isIgnored[each.asked()] }), err
}

// add writes these files in the copy, and a mark of each other repository that holds one: the
// history says nothing of what is there.
func (c revisionCopy) add(files []missing) error {
	if len(files) == 0 {
		return nil
	}
	root, err := os.OpenRoot(c.root)
	if err != nil {
		return err
	}
	for _, each := range files {
		if each.to == "" { // as a go.mod, which is not tied to anything
			each.to = each.inside
			each.content, err = regular.Read(each.path)
		}
		if err == nil {
			err = root.MkdirAll(filepath.Dir(each.to), 0o700)
		}
		if err == nil {
			err = root.WriteFile(each.to, each.content, 0o600)
		}
		if err == nil && each.nested != "" {
			err = root.WriteFile(filepath.Join(each.nested, ".git"), nil, 0o600)
		}
		if err != nil {
			break
		}
	}
	return errors.Join(err, root.Close())
}
