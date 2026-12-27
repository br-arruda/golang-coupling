package analysis

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/regular"
)

// prepared is a directory where the project prepared the revision: its files, with what git does not have of it, as the code that its own
// tools generate.
type prepared struct {
	// given is as the person wrote it, and directory its absolute path.
	given, directory string
	churn.Prepared
}

// ReadFrom takes what no revision has from this directory, which stands for the root of the repository, in place of the checkout. The
// directory has to be the revision: one that lacks a file of it, or has it otherwise, is an error that names the files. Nothing is run
// there, nor written.
func (r *Revision) ReadFrom(given string) error {
	refused := func(why string, values ...any) error {
		return fmt.Errorf("the directory %s "+why, append([]any{legible.Name(given)}, values...)...)
	}
	directory, err := churn.WithoutLinks(given)
	if err != nil {
		return refused("cannot be read: %w", causeOf(err))
	}
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		return refused("is a file, and not where the revision %s was prepared", legible.Name(r.name))
	}
	if isSame(directory, r.at.Root) || isSame(directory, r.root) {
		return refused("is the checkout that is compared with the revision %s: prepare that one in another directory", legible.Name(r.name))
	}
	if inside, err := filepath.Rel(r.root, directory); err == nil && filepath.IsLocal(inside) &&
		!discovery.IsPassedOver(filepath.ToSlash(inside)) && !r.settings.Excludes(filepath.Join(directory, "any.go")) {
		return refused("is in the analyzed one, where its packages are read as those of now: prepare the revision outside it")
	}
	commit, err := churn.CheckedOutIn(directory)
	if err != nil {
		return err
	}
	if commit != "" && commit != r.at.Commit {
		return refused("has the commit %.12s checked out, and the revision %s is %.12s", commit, legible.Name(r.name), r.at.Commit)
	}
	found, err := r.at.PreparedIn(directory)
	if err != nil {
		return refused("cannot be compared with the revision %s: %w", legible.Name(r.name), err)
	}
	var not []string
	if len(found.Missing) > 0 {
		not = append(not, counted(len(found.Missing), "file is missing", "files are missing")+" ("+discovery.FirstNames(found.Missing)+")")
	}
	if len(found.Changed) > 0 {
		not = append(not, counted(len(found.Changed), "file is not as git has it", "files are not as git has them")+" ("+discovery.FirstNames(found.Changed)+")")
	}
	if len(not) > 0 {
		remedy := ""
		if found.LacksBySparse {
			remedy = ". The checkout there is sparse: `git sparse-checkout disable`, run in it, writes every file."
		}
		return refused("is not the revision %s: %s there. It may have other files, as the code that is generated, and none of the revision may differ%s",
			legible.Name(r.name), strings.Join(not, " and "), remedy)
	}
	r.prepared = &prepared{given, directory, found}
	return nil
}

// causeOf leaves out of an error the name of the system call and its path.
func causeOf(err error) error {
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return failed.Err
	}
	return err
}

// takePrepared is take for a revision that the project prepared: what git does not have of it is where the project put it, so nothing of
// the checkout is added. What the analysis of now does not read, as a submodule that is not checked out, is on neither side.
func (r *Revision) takePrepared(now *discovery.Discovery, made revisionCopy) (taken, error) {
	found := taken{files: map[origin][]string{}, places: map[string]bool{}, preparedIn: r.prepared.given}
	lacksNow := map[string]bool{}
	for _, each := range now.LeftOut {
		lacksNow[pathFrom(r.at.Root, each.Path)] = each.Reason == discovery.NotCheckedOut
	}
	for _, each := range now.Submodules {
		lacksNow[pathFrom(r.at.Root, each.Dir)] = !each.IsGone
	}
	readsIn := map[string]bool{".": true} // the directories with something that now reads, and those above them
	for _, place := range made.passedOver.Submodules {
		found.places[place] = slices.Contains(r.prepared.Submodules, place)
	}
	isLackingThere := map[string]bool{} // the submodules of the revision, also those in another, that the checkout has
	for _, place := range r.prepared.Lacking {
		_, err := os.Lstat(filepath.Join(r.at.Root, filepath.FromSlash(place), ".git"))
		isLackingThere[place] = err == nil
	}
	lacking := map[string]bool{}
	for _, file := range inputsOf(now) {
		inside, err := filepath.Rel(r.at.Root, file)
		if err != nil || !filepath.IsLocal(inside) { // the go.mod above the repository, which the copy has as its barrier
			found.files[outsideRepository] = append(found.files[outsideRepository], pathFrom(r.root, file))
			continue
		}
		for at := filepath.Dir(inside); !readsIn[at]; at = filepath.Dir(at) {
			readsIn[at] = true
			lacking[filepath.ToSlash(at)] = isLackingThere[filepath.ToSlash(at)]
		}
	}
	if places := sortedWhere(lacking); len(places) > 0 {
		return taken{}, fmt.Errorf("the directory %s does not have what the checkout has of %s (%s): check out the same there, as with `git submodule update --init --recursive`",
			legible.Name(r.prepared.given), counted(len(places), "submodule", "submodules"), discovery.FirstNames(places))
	}
	besides, err := r.besides(made, func(inside string, isDirectory bool) bool {
		place := filepath.ToSlash(inside)
		if isDirectory {
			return lacksNow[place] || discovery.IsNoPartOfAProject(filepath.Base(inside)) && !readsIn[inside]
		}
		return lacksNow[place]
	})
	if err != nil {
		return taken{}, err
	}
	contents := make([]string, len(besides)) // of each, the file of the revision that it is, or that a link of the revision leads to
	isThrough := map[string]bool{}
	for i, each := range besides {
		place := filepath.ToSlash(each.inside)
		if r.prepared.Files[place] {
			found.places[place] = true // a link, or a file of a submodule
			by := ""
			if contents[i], by, err = r.prepared.leadsTo(each.path); err != nil {
				return taken{}, err
			}
			if by != "" {
				isThrough[each.inside] = true
				if filepath.IsLocal(by) {
					by = pathFrom(r.root, filepath.Join(r.at.Root, by))
				}
				found.through = append(found.through, throughLink{pathFrom(r.root, filepath.Join(r.at.Root, each.inside)), by})
			}
		}
		if contents[i] == "" {
			name := pathFrom(r.root, filepath.Join(r.at.Root, each.inside))
			found.prepared = append(found.prepared, name)
			if found.places[place] {
				found.behindLinks = append(found.behindLinks, name)
			}
		}
	}
	committed, err := r.prepared.Committed(contents)
	if err != nil {
		return taken{}, err
	}
	for i := range besides {
		if content, isOtherwise := committed[contents[i]]; isOtherwise {
			besides[i].to, besides[i].content = besides[i].inside, content
		}
	}
	if err := made.add(besides); err != nil {
		return taken{}, err
	}
	for i, each := range besides {
		if contents[i] != "" || isThrough[each.inside] {
			continue
		}
		isMarked, err := discovery.SaysGenerated(filepath.Join(made.root, each.inside))
		if err != nil {
			return taken{}, err
		}
		if !isMarked {
			found.byHand = append(found.byHand, pathFrom(r.root, filepath.Join(r.at.Root, each.inside)))
		}
	}
	return found, nil
}

// leadsTo gives the file of the revision that is read at a path of the directory, which may be a link, and empty for one that the revision
// does not have. That is also one to which the way goes by a link that the revision does not have, and then it gives the first such link:
// what the project prepared decides what is read, though the revision has the file at the end.
func (p *prepared) leadsTo(path string) (file, by string, err error) {
	end, err := filepath.EvalSymlinks(path) // which also ends at a way with no end
	if err != nil {
		return "", "", err
	}
	if by, err = p.firstLinkBesides(path); err != nil || by != "" {
		return "", by, err
	}
	place, _ := p.placeOf(end)
	if !p.Files[place] {
		return "", "", nil
	}
	return place, "", nil
}

// placeOf is a path from the directory, with "/", and false for one outside it, also on another drive of Windows.
func (p *prepared) placeOf(path string) (string, bool) {
	inside, err := filepath.Rel(p.directory, path)
	if err != nil || !filepath.IsLocal(inside) {
		return filepath.ToSlash(path), false
	}
	return filepath.ToSlash(inside), true
}

// firstLinkBesides goes the way that the system goes to a path of the directory, and gives the first link on it that the revision does not
// have, by its place, or empty for none.
func (p *prepared) firstLinkBesides(path string) (string, error) {
	inside, err := filepath.Rel(p.directory, path)
	if err != nil {
		return "", err
	}
	at, steps := p.directory, strings.Split(inside, string(filepath.Separator))
	for len(steps) > 0 {
		at, steps = filepath.Join(at, steps[0]), steps[1:] // the way to at has no link, so a ".." is the directory above it
		info, err := os.Lstat(at)
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			continue
		}
		if place, _ := p.placeOf(at); !p.Files[place] {
			return place, nil
		}
		to, err := os.Readlink(at)
		if err != nil {
			return "", err
		}
		at = filepath.Dir(at)
		if to = filepath.FromSlash(to); os.IsPathSeparator(to[0]) || filepath.IsAbs(to) {
			root := filepath.VolumeName(to)
			at, to = cmp.Or(root, filepath.VolumeName(at))+string(filepath.Separator), to[len(root):]
		}
		steps = append(strings.Split(to, string(filepath.Separator)), steps...)
	}
	return "", nil
}

// inputsOf are the files that the reading depends on, with those of the modules that are not part of the project, as the revision may be.
func inputsOf(now *discovery.Discovery) []string {
	inputs := slices.Clone(now.Inputs)
	for _, each := range now.Unused {
		inputs = append(inputs, each.Inputs...)
	}
	return inputs
}

func sortedWhere(is map[string]bool) []string {
	var all []string
	for each, isOne := range is {
		if isOne {
			all = append(all, each)
		}
	}
	slices.Sort(all)
	return all
}

// besides are the files of the directory that an analysis may read and that the copy does not have, but for those that this function
// passes over by their paths, with a directory as a whole. What a sparse checkout leaves out of the copy is none.
func (r *Revision) besides(made revisionCopy, isPassedOver func(inside string, isDirectory bool) bool) ([]missing, error) {
	root := r.prepared.directory
	isLeftOut := map[string]bool{}
	for _, each := range made.passedOver.NotCheckedOut {
		isLeftOut[each] = true
	}
	var all []missing
	var opaque []string // those that are no regular files
	add := func(path, inside string) {
		if info, err := os.Stat(path); err != nil || info.IsDir() || isLeftOut[filepath.ToSlash(inside)] || isPassedOver(inside, false) {
			return
		}
		if regular.Check(path) != nil {
			opaque = append(opaque, filepath.ToSlash(inside))
			return
		}
		if _, err := os.Lstat(filepath.Join(made.root, inside)); err != nil {
			as := missing{path: path, inside: inside, nested: nestedRepository(root, filepath.Dir(inside))}
			all = append(all, as)
		}
	}
	analyzed, err := filepath.Rel(r.at.Root, r.root)
	if err != nil {
		return nil, err
	}
	for at := analyzed; at != "."; {
		at = filepath.Dir(at)
		for _, name := range []string{"go.mod", "go.work"} {
			add(filepath.Join(root, at, name), filepath.Join(at, name))
		}
	}
	err = filepath.WalkDir(filepath.Join(root, analyzed), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		inside, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if inside != analyzed && isPassedOver(inside, true) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) == ".go" || entry.Name() == "go.mod" || entry.Name() == "go.work" {
			add(path, inside)
		}
		return nil
	})
	if err == nil && len(opaque) > 0 {
		err = fmt.Errorf("the directory %s has what is not a regular file in the place of %s (%s)",
			legible.Name(r.prepared.given), counted(len(opaque), "file", "files"), discovery.FirstNames(opaque))
	}
	return all, err
}

// toldPrepared tells the files that the directory has besides those of the revision, empty when there is none.
func (t taken) toldPrepared(in manifest.Naming) string {
	if len(t.prepared) == 0 {
		return ""
	}
	told := fmt.Sprintf("%s read as part of it from %s, which the project prepared: %s.",
		counted(len(t.prepared), "file that the revision does not have was", "files that the revision does not have were"), in.Name(t.preparedIn), discovery.FirstNames(in.All(t.prepared)))
	if len(t.behindLinks) > 0 {
		told += fmt.Sprintf(" %s (%s).",
			counted(len(t.behindLinks), "of these is where a link of the revision leads", "of these are where links of the revision lead"), discovery.FirstNames(in.All(t.behindLinks)))
	}
	if len(t.through) > 0 {
		links := make([]string, len(t.through))
		for i, each := range t.through {
			links[i] = in.Name(each.file) + " by " + in.Name(each.by)
		}
		told += fmt.Sprintf(" %s (%s), and an issue that rests on %s is taken for one that the revision had.",
			counted(len(links), "of these is read through a link that git does not have", "of these are read through links that git does not have"), strings.Join(links, ", "),
			map[bool]string{true: "it", false: "them"}[len(links) == 1])
	}
	if len(t.byHand) > 0 {
		told += fmt.Sprintf(" %s (%s), and an issue that rests on %s is taken for one that the revision had.",
			counted(len(t.byHand), "of these does not say that a tool wrote it", "of these do not say that a tool wrote them"), strings.Join(in.All(t.byHand), ", "),
			map[bool]string{true: "it", false: "them"}[len(t.byHand) == 1])
	}
	return told
}

// mayDiffer tells the files of the prepared directory of which nobody knows whether they are those of the revision, empty when there is none.
func (r *Revision) mayDiffer(in manifest.Naming) string {
	if r.prepared == nil || len(r.prepared.MayDiffer) == 0 {
		return ""
	}
	files := r.prepared.MayDiffer
	return fmt.Sprintf("Whether %s of the revision (%s) in %s as git has %s is not known, as only a filter of git, which is not started, would tell: what was committed was read.",
		counted(len(files), "file", "files"), discovery.FirstNames(in.All(files)), in.Name(r.prepared.given)+map[bool]string{true: " is", false: " are"}[len(files) == 1],
		map[bool]string{true: "it", false: "them"}[len(files) == 1])
}
