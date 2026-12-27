package analysis

import (
	"path"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/regular"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// asNow gives the analysis of now as the one of the revision, where all that an analysis of its tree would read is the same: the texts
// of the files, and the commits. To read and to describe the same code again is most of the time that a review takes. It is nil where
// something is otherwise, and also where that cannot be told, as of what git does not have, which the copy has as it is now: a wrong answer
// would hide an issue, and another analysis is only time.
func (r *Revision) asNow(there tree, now *Analysis, parted *review.Parted, changed []churn.Difference) *Analysis {
	if parted != nil || !now.History.Read || r.at.IsShallow() || len(there.taken.files) > 0 || slices.ContainsFunc(changed, isRead) ||
		!r.hasConfiguration(now) || !now.found.IsWholeIn(there.root, there.analyzed) || !r.hasHistoryOf(now) {
		return nil
	}
	then := *now
	then.Unsure = unsureOf(nil)
	return &then
}

// isRead says whether what changed is of what an analysis reads, by its name, or is a submodule. It is told before any file is read.
func isRead(file churn.Difference) bool {
	name := path.Base(file.Path)
	return file.Special == churn.Submodule || path.Ext(name) == ".go" || slices.Contains([]string{"go.mod", "go.work", ".gitmodules"}, name) || slices.Contains(config.Names, name)
}

// hasConfiguration says whether the revision has the configuration of now, by its text but for how its lines end, which a checkout may
// convert. That one judges both sides, so another one makes no issue, but then something did change. Git tells no change of a file that it
// ignores, or that it was told to take as unchanged.
func (r *Revision) hasConfiguration(now *Analysis) bool {
	if r.settings.File() == "" {
		return true
	}
	inside, err := filepath.Rel(r.at.Root, r.settings.File())
	if err != nil || !filepath.IsLocal(inside) {
		return false
	}
	is, err := regular.Read(r.settings.File()) // what was read already may be a pipe that the person named, and gives nothing twice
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
	return err == nil && discovery.IsSameText([]byte(was), is)
}

// hasHistoryOf says whether the history of the revision has the commits that the one of now has.
func (r *Revision) hasHistoryOf(now *Analysis) bool {
	then, err := r.at.Read(now.History.Months, r.options.Present, now.past.history, partsOf(now.Project, now.found.TestSupport, now.settings))
	return err == nil && then.IsOfSameChanges(now.past.history)
}
