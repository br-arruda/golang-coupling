package analysis

import (
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// asNow gives the analysis of now as the one of the revision, where all that an analysis of its tree would read is the same: the files,
// byte by byte, and the commits. To read and to describe the same code again is most of the time that a review takes. It is nil where
// something is otherwise, and also where that cannot be told: a wrong answer would hide an issue, and another analysis is only time.
func (r *Revision) asNow(there tree, now *Analysis, parted *review.Parted, changed []churn.Difference) *Analysis {
	if parted != nil || !now.History.Read || r.at.IsShallow() || r.lacksSomething(there, now) || slices.ContainsFunc(changed, isRead) ||
		!r.hasConfiguration(now) || !now.found.IsWholeIn(there.root, there.analyzed) || !r.hasHistoryOf(now) {
		return nil
	}
	then := *now
	then.Unsure = unsureOf(nil)
	return &then
}

// lacksSomething says whether the copy has something that git does not have at the revision, which nobody knows to be as it was, or either
// side is known to lack something, but for a submodule that is not checked out: nothing of it is read on either side.
func (r *Revision) lacksSomething(there tree, now *Analysis) bool {
	taken, passedOver := there.taken, there.passedOver
	return len(taken.files)+len(taken.apart)+len(taken.unsure)+len(taken.prepared) > 0 ||
		len(passedOver.Links)+len(passedOver.NotCheckedOut) > 0 || there.without.isMoreThanSubmodules() || now.absent.isMoreThanSubmodules()
}

// isRead says whether what changed is of what an analysis reads, by its name, or is a submodule.
func isRead(file churn.Difference) bool {
	return file.Special == churn.Submodule || filepath.Ext(file.Path) == ".go" || slices.Contains([]string{"go.mod", "go.work", ".coupling.toml", ".gitmodules"}, path.Base(file.Path))
}

// hasConfiguration says whether the revision has the configuration of now, by its text. That one judges both sides, so another one makes
// no issue, but then something did change. Git tells no change of a file that it ignores, or that it was told to take as unchanged.
func (r *Revision) hasConfiguration(now *Analysis) bool {
	if r.settings.File() == "" {
		return true
	}
	inside, err := filepath.Rel(r.at.Root, r.settings.File())
	if err != nil || !filepath.IsLocal(inside) {
		return false
	}
	is, err := os.ReadFile(r.settings.File())
	if err != nil {
		return false
	}
	past := now.past.history.Past()
	defer past.Close()
	files, err := past.Files(churn.After(r.at.Commit), path.Dir(filepath.ToSlash(inside)))
	if err != nil {
		return false
	}
	was, err := past.Text(files[filepath.Base(inside)])
	return err == nil && was == string(is)
}

// hasHistoryOf says whether the history of the revision has the commits that the one of now has.
func (r *Revision) hasHistoryOf(now *Analysis) bool {
	then, err := r.at.Read(now.History.Months, r.options.Present, now.past.history, partsOf(now.Project, now.found.TestSupport, now.settings))
	return err == nil && then.IsOfSameChanges(now.past.history)
}
