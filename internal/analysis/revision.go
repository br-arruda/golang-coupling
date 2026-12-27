package analysis

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/regular"
)

// rules are what the configuration declares, for a tree that is read in one place and stands for the directory of another:
// for a copy of the analyzed directory, or for this one itself.
type rules struct {
	*config.Config
	// read is the absolute path of the tree, and analyzed the one of the directory that it stands for.
	read, analyzed string
}

// placeOf is where the file or the directory of the tree would be in the analyzed directory.
func (r rules) placeOf(path string) string {
	inside, err := filepath.Rel(r.read, path)
	if err != nil {
		return path
	}
	return filepath.Join(r.analyzed, inside)
}

// Excludes is the one of the configuration, as are the others below.
func (r rules) Excludes(file string) bool { return r.Config.Excludes(r.placeOf(file)) }

func (r rules) IsPrelude(directory string) bool { return r.Config.IsPrelude(r.placeOf(directory)) }

func (r rules) Subdomain(directory string) (coupling.Subdomain, bool) {
	return r.Config.Subdomain(r.placeOf(directory))
}

func (r rules) VolatilityOverride(directory string) (coupling.Volatility, bool) {
	return r.Config.VolatilityOverride(r.placeOf(directory))
}

// Unmatched is empty for a copy: the configuration is about the files of now, and not about those of a revision.
func (r rules) Unmatched(directories, excluded []string) []config.Pattern {
	if r.read != r.analyzed {
		return nil
	}
	return r.Config.Unmatched(directories, excluded)
}

// Revision is a directory to analyze as it was at a revision of its repository.
type Revision struct {
	options Options
	// name is as the person gave it.
	name string
	// opened is the analyzed directory of now, and root its path.
	opened
	root string
	at   churn.Revision
	// prepared is where the project prepared the revision, nil where it did not.
	prepared *prepared
}

// RevisionOf finds the revision, which is a commit, a branch or a tag, for an analysis of the same directory and with the
// same configuration as Run. It reads no code and no history, so that a wrong name is told at once.
func RevisionOf(options Options, name string) (*Revision, error) {
	opened, err := options.open()
	if err != nil {
		return nil, err
	}
	options.NotCompared = false
	at, err := opened.place.RevisionOf(name)
	if err != nil {
		return nil, err
	}
	return &Revision{options: options, name: name, opened: opened, root: opened.place.Directory, at: at}, nil
}

// Now is Run for the options with which the revision was looked for. Neither the configuration nor the repository is looked for
// again.
func (r *Revision) Now() (*Analysis, error) { return r.options.runAt(r.opened) }

// NowToReview is Now with what only Review asks for: what each declaration uses of its own package and, for the decisions
// that a person recorded, the names that nothing declares.
func (r *Revision) NowToReview() (*Analysis, error) {
	options := r.options
	options.followsInside = true
	options.tellsUndeclared = r.context != nil && len(r.context.Decisions) > 0
	return options.runAt(r.opened)
}

// Commit is the whole name of the one that the revision is.
func (r *Revision) Commit() string { return r.at.Commit }

// Run analyzes the directory as it was, with a window of the history that ends at the same moment as that of now. The files
// of the revision are copied below another directory, which has to be there and empty: the caller makes it and removes it.
// To compare it with the analysis of now, that one is given: the files of the revision are then as this checkout writes them,
// and what the analysis read that no revision can have counts as unchanged. Without it, they are as they were committed.
func (r *Revision) Run(directory string, now *Analysis) (*Analysis, error) {
	if now == nil {
		return r.run(directory, nil, newPast(), taken.compared)
	}
	then, err := r.askedAs(now).run(directory, now.found, now.past, taken.compared)
	if err != nil {
		return nil, err
	}
	unknown := then.findUnknown(now)
	then.tellNotRead(now.notRead, unknown.all())
	then.Manifest.Notes = inWordsForOne(then.withUnknown(then.Manifest.Notes, unknown, r.prepared != nil), now.Manifest.Notes)
	return then, nil
}

// askedAs is the revision with the names that nothing declares, where the analysis of now has them: a review compares the two.
func (r *Revision) askedAs(now *Analysis) *Revision {
	asked := *r
	asked.options.tellsUndeclared = now.asked.TellsUndeclared
	return &asked
}

// inWordsForOne gives the notes of a revision the words for one, but for those that the analysis of now has too.
func inWordsForOne(notes, now []manifest.Note) []manifest.Note {
	var all []manifest.Note
	for _, each := range notes {
		if !slices.Contains(now, each) {
			each = each.AtRevision()
		}
		all = append(all, each)
	}
	return all
}

// tellNotRead puts, in place of the notes of the packages and the modules that the revision lacks, one of those that now does not lack: with
// code that was ignored and is of the repository now, the couplings of that code would look as if they came with the change. The unknown
// ones are told in another note.
func (a *Analysis) tellNotRead(now, unknown []string) {
	if slices.Equal(a.notRead, now) {
		return // the note is that of now
	}
	a.Manifest.Notes = slices.DeleteFunc(a.Manifest.Notes, func(each manifest.Note) bool {
		return slices.Contains([]string{"packages-not-read", "packages-behind-a-go-mod", "directories-not-searched", "modules-not-found"}, each.Name)
	})
	only := slices.DeleteFunc(slices.Clone(a.notRead), func(each string) bool { return slices.Contains(now, each) || slices.Contains(unknown, each) })
	if len(only) > 0 {
		a.Manifest.Notes = append(a.Manifest.Notes, manifest.NoteOf("packages-not-read", func(in manifest.Naming) string {
			return fmt.Sprintf(
				"%s with which the project is built (%s) had nothing to read at the revision, so what couples it with others now is told as new.",
				counted(len(only), "package or module", "packages or modules"), discovery.FirstNames(in.All(only)))
		}))
	}
}

// run is Run with what there is to read now, with what is known of the past, and with the words for what was taken of now.
func (r *Revision) run(directory string, now *discovery.Discovery, past *past, told func(taken, manifest.Naming) string) (*Analysis, error) {
	made, err := r.copied(directory, now != nil)
	if err != nil {
		return nil, err
	}
	there, err := r.treeOf(made, now)
	if err != nil {
		return nil, err
	}
	got, err := r.analyzeIn(there, now, past)
	if err != nil {
		return nil, err
	}
	got.Manifest.Notes = append(got.Manifest.Notes, r.notesOf(there, got.found, told)...)
	got.Manifest.NameAll(ofNoRevision, there.taken.withoutUnused(got.found).prepared)
	return got, nil
}

// tree is the copy of the revision with what was taken of now, and what it is known to lack.
type tree struct {
	revisionCopy
	taken   taken
	without absent
}

// copied makes the copy of the revision below a directory, as it was committed or as this checkout writes it.
func (r *Revision) copied(directory string, asCheckedOut bool) (revisionCopy, error) {
	copies := r.at.Copy
	if asCheckedOut {
		copies = r.at.CopyAsCheckedOut
	}
	made, err := copyWith(copies, r.at, r.root, directory)
	if err != nil {
		return revisionCopy{}, made.explain(err, r.options, r.name)
	}
	return made, nil
}

// treeOf adds to a copy what no revision has: that of the directory where the project prepared this one, or what there is to take of now.
func (r *Revision) treeOf(made revisionCopy, now *discovery.Discovery) (tree, error) {
	take := r.take
	if r.prepared != nil && now != nil {
		take = r.takePrepared
	}
	what, err := take(now, made)
	if err != nil {
		return tree{}, made.explain(err, r.options, r.name)
	}
	return tree{made, what, r.notRead(now, made, what)}, nil
}

// analyzeIn analyzes the tree, for a comparison with what was found now when that is given.
func (r *Revision) analyzeIn(there tree, now *discovery.Discovery, past *past) (*Analysis, error) {
	options := r.options
	options.now = now
	got, err := options.analyze(rules{r.settings, there.analyzed, r.root}, there.without.told, past, func(months int, present time.Time, partOf func(string) churn.Part) (churn.History, error) {
		history, err := r.at.Read(months, present, past.history, partOf)
		history.Root = there.root // where the packages that were read are
		return history, err
	})
	if err != nil {
		return nil, there.explain(err, r.options, r.name)
	}
	if now != nil {
		got.foundSince(now)
		got.findMoves(there.root, r.at.Root, now)
		read := there.taken.withoutUnused(got.found)
		got.Unsure = unsureOf(r.packagesOf(read.unsure, now, anyFile))
		ofNone := slices.Concat(slices.Concat(slices.Collect(maps.Values(read.files))...), read.apart, read.unsure)
		got.countedOfNone = r.packagesOf(ofNone, now, func(file discovery.File) bool { return !file.Generated })
	}
	return got, nil
}

// unsureOf has these packages, and a place for what findUnknown finds.
func unsureOf(packages map[string]bool) balance.Unsure {
	return balance.Unsure{Packages: packages, Couplings: map[balance.Ends]bool{}, OnlyRead: map[balance.Ends]bool{}, Lacking: map[balance.Ends]bool{}, Hidden: map[balance.Ends]bool{}}
}

// foundSince leaves out of what the configuration excludes and the revision lacks, in its note, what is there now: the files that no
// revision has are as they were, and nothing is taken of those that are excluded.
func (a *Analysis) foundSince(now *discovery.Discovery) {
	isThere := map[string]bool{}
	for _, file := range leftOut(now, discovery.Excluded) {
		isThere[coupling.DirectoryName(path.Dir(file))] = true
	}
	kept := slices.DeleteFunc(slices.Clone(a.facts.ExcludedNotFound), func(name string) bool { return isThere[name] })
	if len(kept) < len(a.facts.ExcludedNotFound) {
		a.facts.ExcludedNotFound = kept
		a.Manifest = manifest.New(a.facts)
	}
}

func anyFile(discovery.File) bool { return true }

// packagesOf are the import paths of the packages of now with one of these files that is so, given by their paths from the analyzed
// directory.
func (r *Revision) packagesOf(files []string, now *discovery.Discovery, is func(discovery.File) bool) map[string]bool {
	if len(files) == 0 {
		return nil
	}
	isOne, packages := map[string]bool{}, map[string]bool{}
	for _, each := range files {
		isOne[each] = true
	}
	for _, pkg := range now.Packages {
		for _, file := range pkg.Files {
			if isOne[pathFrom(r.root, file.Path)] && is(file) {
				packages[pkg.ImportPath] = true
			}
		}
	}
	return packages
}

// ofNoRevision is the name of the note of the files that no revision has.
const ofNoRevision = "files-of-no-revision"

// notesOf tell what the tree has that the revision had not, in these words, and what it does not have of the revision.
func (r *Revision) notesOf(there tree, found *discovery.Discovery, told func(taken, manifest.Naming) string) []manifest.Note {
	what := there.taken.withoutUnused(found)
	return slices.DeleteFunc([]manifest.Note{
		manifest.NoteOf(ofNoRevision, func(in manifest.Naming) string { return told(what, in) }),
		manifest.NoteOf("prepared-not-known", r.mayDiffer),
		manifest.NoteOf("links-and-submodules", func(in manifest.Naming) string {
			return r.notReadOf(there.passedOver.Links, there.without.gone, what, in)
		}),
	}, func(each manifest.Note) bool { return each.Text == "" })
}

// notRead is what the copy does not have. A submodule that is not checked out now, or that is below one that is, is told as
// now, and any other of which nothing was taken is one that the checkout has no more.
func (r *Revision) notRead(now *discovery.Discovery, made revisionCopy, taken taken) absent {
	found := absent{files: append(fromAnalyzed(r.at.Root, r.root, made.passedOver.NotCheckedOut), r.notInNested(now, taken)...)}
	isOfNow := map[string]bool{}
	if now != nil {
		found.refused = r.refusedNow(now, taken)
		for _, each := range now.Submodules {
			place := pathFrom(r.at.Root, each.Dir)
			outermost := func(submodule string) bool {
				return place == submodule || taken.places[submodule] && strings.HasPrefix(place, submodule+"/")
			}
			if slices.ContainsFunc(made.passedOver.Submodules, outermost) {
				isOfNow[place] = true
				found.submodules = append(found.submodules, pathFrom(r.root, each.Dir))
			}
		}
	}
	gone := slices.DeleteFunc(slices.Clone(made.passedOver.Submodules), func(place string) bool { return taken.places[place] || isOfNow[place] })
	found.gone = shown(r.settings, r.at.Root, r.root, gone, "any.go", isNeverRead)
	return found
}

// notInNested are the files that a sparse checkout of a repository inside this one leaves out now, where the revision has that
// repository as it is now: a submodule of it, or a clone that git ignores.
func (r *Revision) notInNested(now *discovery.Discovery, taken taken) []string {
	if now == nil {
		return nil
	}
	var files []string
	isAsNow := r.isAsNow(taken)
	for _, each := range now.LeftOut {
		if each.Reason == discovery.NotCheckedOut && isAsNow(filepath.Dir(each.Path)) {
			files = append(files, pathFrom(r.root, each.Path))
		}
	}
	return files
}

// refusedNow are the repositories inside this one that git refuses now, where the revision has them as they are now.
func (r *Revision) refusedNow(now *discovery.Discovery, taken taken) []refused {
	var all []refused
	isAsNow := r.isAsNow(taken)
	for _, each := range now.Refused {
		if isAsNow(each.Dir) {
			all = append(all, refused{pathFrom(r.root, each.Dir), churn.Refusal{IsOfAnotherOwner: each.IsOfAnotherOwner, Words: each.Words, IsSparse: each.IsSparse, Unasked: churn.Unasked(each.Unasked)}})
		}
	}
	return all
}

// isAsNow gives what says whether a directory, by its absolute path, is in a repository inside this one that the revision has as
// it is now.
func (r *Revision) isAsNow(taken taken) func(directory string) bool {
	isThere := map[string]bool{} // by the repository
	return func(directory string) bool {
		inside, err := filepath.Rel(r.at.Root, directory)
		if err != nil || !filepath.IsLocal(inside) {
			return false
		}
		nested := filepath.ToSlash(nestedRepository(r.at.Root, inside))
		if nested == "" {
			return false
		}
		if _, isKnown := isThere[nested]; !isKnown {
			ignored, err := churn.Ignored(r.at.Root, []string{nested})
			isThere[nested] = taken.places[nested] || err == nil && len(ignored) > 0
		}
		return isThere[nested]
	}
}

// notReadOf tells the links of which nothing was taken and that an analysis of now would read, and these submodules, empty
// when there is none.
func (r *Revision) notReadOf(ofLinks []churn.SymbolicLink, submodules []string, taken taken, in manifest.Naming) string {
	var paths []string
	for _, each := range ofLinks {
		if !taken.places[each.Path] {
			paths = append(paths, each.Path)
		}
	}
	var what []string
	if links := shown(r.settings, r.at.Root, r.root, paths, "", isNeverRead); len(links) > 0 {
		what = append(what, fmt.Sprintf("%s (%s)", counted(len(links), "link to a file", "links to files"), discovery.FirstNames(in.All(links))))
	}
	if len(submodules) > 0 {
		what = append(what, fmt.Sprintf("%s (%s)", counted(len(submodules), "submodule", "submodules"), discovery.FirstNames(in.All(submodules))))
	}
	if len(what) == 0 {
		return ""
	}
	return "Not read of the revision: " + strings.Join(what, " and ") + ", so the couplings in the code there are unknown."
}

// shown gives the paths from the analyzed directory, with "/", of those from the root of the repository that an analysis of
// now does not leave out: for a directory, that is asked of a file in it. What is never read is told from the analyzed directory.
func shown(settings *config.Config, repository, analyzed string, paths []string, file string, isNeverRead func(inside string) bool) []string {
	var all []string
	for _, each := range paths {
		full := filepath.Join(repository, filepath.FromSlash(each))
		inside, err := filepath.Rel(analyzed, full)
		inside = filepath.ToSlash(inside)
		if err != nil || isNeverRead(inside) || settings.Excludes(filepath.Join(full, file)) {
			continue
		}
		all = append(all, inside)
	}
	return all
}

// isNeverRead tells a test file, and what is in a directory that the discovery leaves out.
func isNeverRead(inside string) bool {
	return strings.HasSuffix(inside, "_test.go") || discovery.IsPassedOver(inside)
}

// revisionCopy is where the files of a revision are.
type revisionCopy struct {
	// root stands for the one of the repository, and analyzed for the analyzed directory, which is in it.
	root, analyzed string
	// barrier is the go.mod above the root: that of the module which holds the whole repository, or an empty one, which
	// declares no module. It keeps one that is by chance above the temporary directories from being taken for either.
	barrier string
	// passedOver is what the copy does not have.
	passedOver churn.PassedOver
}

// copyWith copies what was committed for the analyzed directory below another, with this function of the revision.
func copyWith(copies func(directory, to string) (churn.PassedOver, error), at churn.Revision, analyzed, directory string) (revisionCopy, error) {
	directory, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return revisionCopy{}, err
	}
	inside, err := filepath.Rel(at.Root, analyzed)
	if err != nil {
		return revisionCopy{}, err
	}
	// The name of the root is that of a project that has no module at its root, and with those above it a part of the import
	// paths when the module is above it.
	above, goMod := moduleAbove(at.Root)
	place, err := filepath.Rel(above, at.Root)
	if err != nil {
		return revisionCopy{}, err
	}
	root := filepath.Join(directory, "revision", place)
	made := revisionCopy{root: root, analyzed: filepath.Join(root, inside), barrier: filepath.Join(directory, "revision", "go.mod")}
	if err := made.prepareIn(directory, goMod); err != nil {
		return made, err
	}
	made.passedOver, err = copies(filepath.ToSlash(inside), root)
	return made, err
}

// moduleAbove is the nearest directory above the repository with a go.mod that can be read, which no revision has, and its
// text. When there is none, it is the parent of the repository, and no text.
func moduleAbove(repository string) (directory string, goMod []byte) {
	for at := filepath.Dir(repository); ; at = filepath.Dir(at) {
		if text, err := regular.Read(filepath.Join(at, "go.mod")); err == nil {
			return at, text
		}
		if at == filepath.Dir(at) {
			return filepath.Dir(repository), nil
		}
	}
}

// prepareIn makes the directories of the copy and the barrier, with this text. Once the caller has removed the directory, as when it is
// interrupted, this and the copy fail, and never make it again.
func (c revisionCopy) prepareIn(directory string, goMod []byte) error {
	within, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	inside, err := filepath.Rel(directory, c.analyzed)
	if err == nil {
		err = within.MkdirAll(inside, 0o700)
	}
	if err == nil {
		err = within.WriteFile(filepath.Join("revision", "go.mod"), goMod, 0o600)
	}
	if inside, failed := filepath.Rel(directory, c.root); err == nil && failed == nil {
		// The mark of the repository, from which the others in it are told apart as in the checkout.
		err = within.WriteFile(filepath.Join(inside, ".git"), nil, 0o600)
	}
	return errors.Join(err, within.Close())
}

// explain says that an error is about a revision, and names its directories as the person gave the analyzed one: neither by
// those of the copy, which are gone, nor by where the person has them.
func (c revisionCopy) explain(err error, asked Options, revision string) error {
	if errors.Is(err, churn.ErrNoDirectory) {
		_, why, _ := strings.Cut(err.Error(), churn.ErrNoDirectory.Error())
		return atRevision{revision, fmt.Sprintf("the directory %s did not exist%s", legible.Name(asked.typed()), why), err}
	}
	if strings.Contains(err.Error(), c.barrier) {
		err = fmt.Errorf("the directory %s is %w", legible.Name(asked.typed()), discovery.ErrNoModule)
	}
	says := moved(err.Error(), c.analyzed, nameFrom(asked.Path, "."))
	if up, failed := filepath.Rel(c.analyzed, c.root); failed == nil {
		says = moved(says, c.root, nameFrom(asked.Path, up))
	}
	return atRevision{revision, says, err}
}

// nameFrom is a short name for a directory that is told by its way from the one that the person gave: its text or, where a link on
// the way makes that lead to another, its absolute path.
func nameFrom(given, way string) string {
	short := filepath.Join(given, way)
	resolved, err := churn.WithoutLinks(given)
	if err != nil {
		return short
	}
	whole := filepath.Join(resolved, way)
	if leads, err := churn.WithoutLinks(short); err != nil || leads != whole {
		return whole
	}
	return short
}

// moved is a text with another path in place of this one, also where it is quoted as legible.Name does.
func moved(text, from, to string) string {
	text = strings.ReplaceAll(text, from, legible.Words(to))
	return strings.ReplaceAll(text, strings.Trim(legible.Quoted(from), `"`), strings.Trim(legible.Quoted(to), `"`))
}

// atRevision is an error about a revision, in the words of the command. With no name of it, the error says only what is
// wrong, for a list that names the revision.
type atRevision struct {
	revision, says string
	err            error
}

func (e atRevision) Error() string {
	if e.revision == "" {
		return e.says
	}
	return fmt.Sprintf("at the revision %s, %s", legible.Name(e.revision), e.says)
}

func (e atRevision) Unwrap() error { return e.err }
