package analysis

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// Series is a directory to analyze as it was at commits of the branch, to see how it moved.
type Series struct {
	// Moments are at least one, from the oldest.
	Moments []Moment
	// All are of every commit of the window that changed what is analyzed, among which the moments are.
	All []Moment
	// Months is the window that they are of, and Commits the number of commits of the branch in it that changed what is
	// analyzed, among which they are.
	Months, Commits int
	// Behind is how many commits of the branch came after the newest of those.
	Behind int
	// Oldest is the first commit of the branch in the window, and IsCut says that it is one only because the history of a
	// shallow clone starts there.
	Oldest churn.Commit
	IsCut  bool
	// IsOldestAssumed says that the first of the commits is that one where the clone starts, so that nothing says whether it
	// changed what it has.
	IsOldestAssumed bool
	// Uncommitted are the files that are not as the last commit has them, by their paths from the directory, with "/". No
	// moment has what they are now.
	Uncommitted []string
}

// Moment is the directory at one commit.
type Moment struct {
	churn.Commit
	revision *Revision
	// now is what there is to read in the directory now, nil when nothing can be.
	now *discovery.Discovery
}

// SeriesOf takes that number of the commits of the window that changed what is analyzed, or all when they are fewer: the
// oldest, the newest and others with as many commits between each two of them; one is the newest. Each is analyzed with the
// configuration of now, which is read here, once, as are the names of the files of now. No package is read whole, so that
// what is wrong is told at once.
func SeriesOf(options Options, points int) (*Series, error) {
	opened, err := options.open()
	if err != nil {
		return nil, err
	}
	analyzed, settings := opened.place, opened.settings
	root := analyzed.Directory
	branch, err := analyzed.BranchOf(options.Months, options.Present)
	if err != nil {
		return nil, err
	}
	inside, err := filepath.Rel(branch.Root, root)
	if err != nil {
		return nil, err
	}
	directory := filepath.ToSlash(inside)
	isNeverRead := neverReadNow(rules{settings, root, root})
	shownOf := func(files []string) []string { return shown(settings, branch.Root, root, files, "", isNeverRead) }
	uncommitted, err := churn.Uncommitted(branch.Root, directory)
	if err != nil {
		return nil, err
	}
	changed, err := branch.Changed(directory)
	if err != nil {
		return nil, err
	}
	var commits []churn.Commit
	last, isOldestAssumed := 0, false
	for i, files := range changed {
		if len(shownOf(files)) > 0 {
			commits, last = append(commits, branch.Commits[i]), i
			isOldestAssumed = isOldestAssumed || i == 0 && branch.IsCut
		}
	}
	if len(commits) == 0 {
		return nil, fmt.Errorf("%w in the last %s that changed a Go file or a go.mod in %s, tests aside",
			churn.ErrNoCommit, churn.Span(options.months()), legible.Name(options.typed()))
	}
	series := &Series{
		Months: options.months(), Commits: len(commits), Behind: len(changed) - 1 - last, Oldest: branch.Commits[0], IsCut: branch.IsCut,
		IsOldestAssumed: isOldestAssumed, Uncommitted: shownOf(uncommitted),
	}
	// Where the directory of now is no project any more, there is nothing to take from it.
	now, err := discovery.Find(root, rules{settings, root, root}.Excludes)
	if err != nil {
		now = nil
	} else {
		leaveOut(now, notCheckedOutOf(analyzed)(now), rules{settings, root, root})
	}
	for _, commit := range commits {
		// The window of the history ends at the date of the commit, as on the day when it was made.
		options.Present, options.NotCompared = commit.Date, true
		series.All = append(series.All, Moment{commit, &Revision{
			options: options, name: commit.Name, place: analyzed, root: root, settings: settings,
			at: churn.Revision{Root: branch.Root, Commit: commit.Name},
		}, now})
	}
	for _, place := range spread(len(commits), points) {
		series.Moments = append(series.Moments, series.All[place])
	}
	return series, nil
}

// neverReadNow is isNeverRead but for the files of a package that is read now because an import names it, where the search passes
// over. The code is read for that the first time that there may be one, which in most projects is never.
func neverReadNow(settings rules) func(inside string) bool {
	packages := sync.OnceValue(func() map[string]bool {
		found, err := discovery.Find(settings.read, settings.Excludes)
		if err != nil {
			return nil
		}
		read(found, source.Options{}, settings)
		all := map[string]bool{}
		for _, each := range found.Packages {
			all[each.Dir] = true
		}
		return all
	})
	return func(inside string) bool {
		directory := filepath.Dir(filepath.Join(settings.read, filepath.FromSlash(inside)))
		return isNeverRead(inside) &&
			(strings.HasSuffix(inside, "_test.go") || discovery.IsNeverImported(settings.read, directory) || !packages()[directory])
	}
}

// spread gives so many places, from the first to the last of a list of this length, with the others evenly between them.
func spread(length, points int) []int {
	if points == 1 {
		return []int{length - 1}
	}
	points = min(points, length)
	places := make([]int, points)
	for i := range places {
		places[i] = i * (length - 1) / max(points-1, 1)
	}
	return places
}

// Run analyzes the directory as it was, as Revision.Run does for a comparison with now: what no revision can have is there as
// it is now, so that the newest moment of a tree with no change is the analysis of now. Its error does not name the commit, for a list that does.
func (m Moment) Run(directory string) (*Analysis, error) {
	found, err := m.revision.run(directory, m.now, newPast(), taken.atMoment)
	if at, ok := errors.AsType[atRevision](err); ok {
		at.revision = ""
		return nil, at
	}
	if err != nil {
		return nil, err
	}
	for at, each := range found.Manifest.Notes {
		found.Manifest.Notes[at] = each.AtCommit()
	}
	return found, nil
}
