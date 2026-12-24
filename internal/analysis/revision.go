package analysis

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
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
	name     string
	root     string
	settings *config.Config
	at       churn.Revision
	// unread ends the sentence about the links and the submodules, which are not read: what follows for the reader.
	unread string
}

// RevisionOf finds the revision, which is a commit, a branch or a tag, for an analysis of the same directory and with the
// same configuration as Run. It reads no code and no history, so that a wrong name is told at once.
func RevisionOf(options Options, name string) (*Revision, error) {
	root, settings, err := options.open()
	if err != nil {
		return nil, err
	}
	at, err := churn.RevisionOf(root, name)
	if err != nil {
		return nil, err
	}
	return &Revision{
		options: options, name: name, root: root, settings: settings, at: at,
		unread: "; the code there is compared with nothing, so an issue of it reads as new.",
	}, nil
}

// Run analyzes the directory as it was, with a window of the history that ends at the same moment as that of now. The files
// of the revision are copied below another directory, which has to be there and empty: the caller makes it and removes it.
func (r *Revision) Run(directory string) (*Analysis, error) {
	made, err := copyOf(r.at, r.root, directory)
	if err != nil {
		return nil, made.explain(err, r.options.typed(), r.name)
	}
	got, err := r.options.analyze(rules{r.settings, made.analyzed, r.root}, func(months int, present time.Time) (churn.History, error) {
		history, err := r.at.Read(months, present)
		history.Root = made.root // where the packages that were read are
		return history, err
	})
	if err != nil {
		return nil, made.explain(err, r.root, r.name)
	}
	if text := r.notRead(made.passedOver); text != "" {
		got.Manifest.Notes = append(got.Manifest.Notes, manifest.Note{Name: "links-and-submodules", Text: text})
	}
	return got, nil
}

// notRead tells the links and the submodules that an analysis of the directory of now does read, empty when there is none.
func (r *Revision) notRead(passedOver churn.PassedOver) string {
	var what []string
	if links := r.shown(passedOver.Links, ""); len(links) > 0 {
		what = append(what, fmt.Sprintf("%s (%s)", counted(len(links), "link to a file", "links to files"), source.FirstNames(links)))
	}
	if submodules := r.shown(passedOver.Submodules, "any.go"); len(submodules) > 0 {
		what = append(what, fmt.Sprintf("%s (%s)", counted(len(submodules), "submodule", "submodules"), source.FirstNames(submodules)))
	}
	if len(what) == 0 {
		return ""
	}
	return "Not read of the revision: " + strings.Join(what, " and ") + r.unread
}

// shown gives the paths from the analyzed directory, with "/", of those that an analysis of now does not leave out: for a
// directory, that is asked of a file in it.
func (r *Revision) shown(paths []string, file string) []string {
	var all []string
	for _, each := range paths {
		full := filepath.Join(r.at.Root, filepath.FromSlash(each))
		inside, err := filepath.Rel(r.root, full)
		if err != nil || isNeverRead(filepath.ToSlash(inside)) || r.settings.Excludes(filepath.Join(full, file)) {
			continue
		}
		all = append(all, filepath.ToSlash(inside))
	}
	return all
}

// isNeverRead tells a test file, and what is in a directory that the discovery leaves out.
func isNeverRead(inside string) bool {
	return strings.HasSuffix(inside, "_test.go") || slices.ContainsFunc(strings.Split(inside, "/"), source.IsNoPartOfAProject)
}

// revisionCopy is where the files of a revision are.
type revisionCopy struct {
	// root stands for the one of the repository, and analyzed for the analyzed directory, which is in it.
	root, analyzed string
	// barrier is a go.mod that declares no module, above the root. It keeps one that is by chance above the temporary
	// directories from being taken for that of a revision that has none.
	barrier string
	// passedOver is what the copy does not have.
	passedOver churn.PassedOver
}

func copyOf(at churn.Revision, analyzed, directory string) (revisionCopy, error) {
	directory, err := resolve(directory)
	if err != nil {
		return revisionCopy{}, err
	}
	inside, err := filepath.Rel(at.Root, analyzed)
	if err != nil {
		return revisionCopy{}, err
	}
	// The name of the root is that of a project that has no module at its root.
	root := filepath.Join(directory, "revision", filepath.Base(at.Root))
	made := revisionCopy{root: root, analyzed: filepath.Join(root, inside), barrier: filepath.Join(directory, "revision", "go.mod")}
	if err := made.prepareIn(directory); err != nil {
		return made, err
	}
	made.passedOver, err = at.Copy(filepath.ToSlash(inside), root)
	return made, err
}

// prepareIn makes the directories of the copy and the barrier. Once the caller has removed the directory, as when it is
// interrupted, this and the copy fail, and never make it again.
func (c revisionCopy) prepareIn(directory string) error {
	within, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	inside, err := filepath.Rel(directory, c.analyzed)
	if err == nil {
		err = within.MkdirAll(inside, 0o700)
	}
	if err == nil {
		err = within.WriteFile(filepath.Join("revision", "go.mod"), nil, 0o600)
	}
	return errors.Join(err, within.Close())
}

// explain says that an error is about a revision, of the directory with this path and not of its copy.
func (c revisionCopy) explain(err error, path, revision string) error {
	switch {
	case errors.Is(err, churn.ErrNoDirectory):
		return atRevision{revision, fmt.Sprintf("the directory %s did not exist", path), err}
	case strings.Contains(err.Error(), c.barrier):
		err = fmt.Errorf("%s is %w", path, source.ErrNoModule)
	}
	return atRevision{revision, strings.ReplaceAll(err.Error(), c.analyzed, path), err}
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
	return fmt.Sprintf("at the revision %s, %s", e.revision, e.says)
}

func (e atRevision) Unwrap() error { return e.err }
