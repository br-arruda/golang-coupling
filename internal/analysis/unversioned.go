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
}

// told says what was taken, empty when nothing was.
func (t taken) told() string {
	all := 0
	var what []string
	for why, words := range originWords {
		if files := t.files[origin(why)]; len(files) > 0 {
			all += len(files)
			what = append(what, fmt.Sprintf("%d %s (%s)", len(files), words, source.FirstNames(files)))
		}
	}
	if all == 0 {
		return ""
	}
	return counted(all, "file that no revision has was", "files that no revision has were") +
		" taken as unchanged, with what the checkout has now, so what changed in such a file is not told: " + strings.Join(what, ", ") + "."
}

// missing is a file of now that the revision does not have.
type missing struct {
	// path is the absolute one, and inside the one from the root of the repository.
	path, inside string
	// nested is the repository in this one that holds it, by its path from the root, and empty for none.
	nested string
	why    origin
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
	var all []missing
	for _, file := range now.Inputs {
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
		}
		all = append(all, each)
	}
	all, err := r.withoutNew(all)
	if err != nil {
		return taken{}, err
	}
	for _, each := range all {
		found.files[each.why] = append(found.files[each.why], pathFrom(r.root, each.path))
	}
	return found, made.add(all)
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
		if each.why == ignored {
			asked = append(asked, each.asked())
		}
	}
	slices.Sort(asked)
	answer, err := churn.Ignored(r.at.Root, slices.Compact(asked))
	isIgnored := map[string]bool{}
	for _, each := range answer {
		isIgnored[each] = true
	}
	return slices.DeleteFunc(all, func(each missing) bool { return each.why == ignored && !isIgnored[each.asked()] }), err
}

// add writes these files in the copy, with what they have now, and a mark of each other repository that holds one: the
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
		var content []byte
		if content, err = os.ReadFile(each.path); err == nil {
			err = root.MkdirAll(filepath.Dir(each.inside), 0o700)
		}
		if err == nil {
			err = root.WriteFile(each.inside, content, 0o600)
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
