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
	"github.com/br-arruda/golang-coupling/internal/manifest"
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
	// apart are, as in files, those for which nothing ties a module to one of the revision: their own, and then they were not
	// taken, or one that they import.
	apart []string
}

// withoutUnused leaves out the files of the modules with which the revision is not built, as nothing of them was read there.
func (t taken) withoutUnused(there *source.Discovery) taken {
	isUnused := func(file string) bool {
		return slices.ContainsFunc(there.Unused, func(each source.UnusedModule) bool {
			return strings.HasPrefix(file, pathFrom(there.Root, each.Dir)+"/")
		})
	}
	read := taken{files: map[origin][]string{}, places: t.places, apart: slices.DeleteFunc(slices.Clone(t.apart), isUnused)}
	for why, files := range t.files {
		read.files[why] = slices.DeleteFunc(slices.Clone(files), isUnused)
	}
	return read
}

// takenWords are how the files are told: how they were taken, and what of one that is apart, or of many, is so.
type takenWords struct{ how, ofOne, ofMany, so string }

const (
	asUnchanged = "as unchanged, with what the checkout has now, so what changed in such a file is not told"
	couplings   = "couplings there are"
	usesAnd     = "uses of other packages are not told of the revision, and "
)

// compared tells what was taken for a comparison with now, and what could not be, empty when there was nothing.
func (t taken) compared(in manifest.Naming) string {
	return t.told(in, takenWords{asUnchanged, "its " + couplings, "their " + couplings, "told as new"})
}

// reviewed is compared for a review of what changed, which tells the uses of a name too.
func (t taken) reviewed(in manifest.Naming) string {
	return t.told(in, takenWords{asUnchanged, "its " + usesAnd + "its " + couplings, "their " + usesAnd + "their " + couplings, "told as new"})
}

// atMoment is compared for a moment of a series.
func (t taken) atMoment(in manifest.Naming) string {
	const how = "with what the checkout has now, so what changed in such a file, and whether it was there at the time, is not told"
	return t.told(in, takenWords{how, "its " + couplings, "their " + couplings, "not at this point"})
}

func (t taken) told(in manifest.Naming, words takenWords) string {
	return strings.TrimSpace(t.toldFiles(in, words.how) + " " + t.toldApart(in, words))
}

func (t taken) toldFiles(in manifest.Naming, how string) string {
	all := 0
	var what []string
	for why, words := range originWords {
		if files := t.files[origin(why)]; len(files) > 0 {
			all += len(files)
			what = append(what, fmt.Sprintf("%d %s (%s)", len(files), words, source.FirstNames(in.All(files))))
		}
	}
	if all == 0 {
		return ""
	}
	return counted(all, "file that no revision has was", "files that no revision has were") + " taken " + how + ": " + strings.Join(what, ", ") + "."
}

func (t taken) toldApart(in manifest.Naming, told takenWords) string {
	if len(t.apart) == 0 {
		return ""
	}
	words, what := "files that no revision has (%s) are of a module, or import one,", told.ofMany
	if len(t.apart) == 1 {
		words, what = "file that no revision has (%s) is of a module, or imports one,", told.ofOne
	}
	return fmt.Sprintf("%d "+words+" that the revision has neither in the same directory nor with the same path, so %s %s.",
		len(t.apart), source.FirstNames(in.All(t.apart)), what, told.so)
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
func (r *Revision) take(now *source.Discovery, made revisionCopy) (taken, error) {
	found := taken{files: map[origin][]string{}, places: map[string]bool{}}
	if now == nil {
		return found, nil
	}
	for _, place := range made.passedOver.Submodules {
		found.places[place] = nestedRepository(r.at.Root, filepath.FromSlash(place)) != ""
	}
	inputs := slices.Clone(now.Inputs)
	for _, each := range now.Unused { // the revision may be built with it
		inputs = append(inputs, each.Inputs...)
	}
	var all []missing
	for _, file := range inputs {
		inside, err := filepath.Rel(r.at.Root, file)
		if err != nil || !filepath.IsLocal(inside) { // the go.mod above the repository, which the copy has as its barrier
			found.files[outsideRepository] = append(found.files[outsideRepository], pathFrom(r.root, file))
			continue
		}
		if _, err := os.Lstat(filepath.Join(made.root, inside)); err == nil {
			continue
		}
		each := missing{path: file, inside: inside, nested: nestedRepository(r.at.Root, filepath.Dir(inside))}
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
	if err := made.add(slices.DeleteFunc(slices.Clone(all), isGo)); err != nil || len(all) == 0 {
		return found, err
	}
	ties, err := newTies(r.at.Root, now, made)
	if err != nil {
		return taken{}, err
	}
	var code []missing
	for _, each := range all {
		name := pathFrom(r.root, each.path)
		if isGo(each) {
			isTied, err := each.tieWith(ties)
			if err != nil {
				return taken{}, err
			}
			if !isTied {
				found.apart = append(found.apart, name)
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

// inNotCheckedOut says whether a file, by its absolute path, is in the directory of a submodule of these that the checkout does not have.
func inNotCheckedOut(found *source.Discovery, file string) bool {
	return slices.ContainsFunc(found.Submodules, func(submodule source.Submodule) bool {
		inside, err := filepath.Rel(submodule.Dir, file)
		return !submodule.IsGone && err == nil && filepath.IsLocal(inside)
	})
}

// tieWith gives the file its place in the copy, none when nothing ties its module, and the imports that it has there. It says
// whether every module that the file is about is tied.
func (m *missing) tieWith(ties *ties) (isTied bool, err error) {
	if m.to, isTied = ties.place(m.path); !isTied {
		return false, nil
	}
	if m.nested != "" {
		m.to = m.inside // it is with the go.mod files and the mark of its repository
	}
	if m.content, err = os.ReadFile(m.path); err != nil {
		return false, err
	}
	m.content = source.WithImports(m.content, func(path string) string {
		was, isThere := ties.importPath(path)
		isTied = isTied && isThere
		return was
	})
	return isTied, nil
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
			each.content, err = os.ReadFile(each.path)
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
