package analysis

import (
	"errors"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// Series is a directory to analyze as it was at commits of the branch, to see how it moved.
type Series struct {
	// Moments are at least one, from the oldest.
	Moments []Moment
	// Months is the window that they are of, and Commits the number of commits of the branch in it.
	Months, Commits int
	// Oldest is the first of those commits, and IsCut says that it is one only because the history of a shallow clone starts
	// there.
	Oldest churn.Commit
	IsCut  bool
	// Uncommitted are the files that are not as the last commit has them, by their paths from the directory, with "/". No
	// moment has what they are now.
	Uncommitted []string
}

// Moment is the directory at one commit.
type Moment struct {
	churn.Commit
	revision *Revision
}

// SeriesOf takes that number of the commits of the window, or all when they are fewer: the oldest, the newest and others
// with as many commits between each two of them; one is the newest. Each is analyzed with the configuration of now, which
// is read here, once. It reads no code, so that what is wrong is told at once.
func SeriesOf(options Options, points int) (*Series, error) {
	root, settings, err := options.open()
	if err != nil {
		return nil, err
	}
	branch, err := churn.BranchOf(root, options.Months, options.Present)
	if err != nil {
		return nil, err
	}
	inside, err := filepath.Rel(branch.Root, root)
	if err != nil {
		return nil, err
	}
	uncommitted, err := churn.Uncommitted(branch.Root, filepath.ToSlash(inside))
	if err != nil {
		return nil, err
	}
	series := &Series{Months: options.months(), Commits: len(branch.Commits), Oldest: branch.Commits[0], IsCut: branch.IsCut}
	for _, place := range spread(len(branch.Commits), points) {
		commit := branch.Commits[place]
		// The window of the history ends at the date of the commit, as on the day when it was made.
		options.Present = commit.Date
		series.Moments = append(series.Moments, Moment{commit, &Revision{
			options: options, name: commit.Name, root: root, settings: settings,
			at:     churn.Revision{Root: branch.Root, Commit: commit.Name},
			unread: ", so the couplings in the code there are unknown.",
		}})
	}
	series.Uncommitted = series.Moments[0].revision.shown(uncommitted, "")
	return series, nil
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

// Run analyzes the directory as it was, as Revision.Run does. Its error does not name the commit, for a list that does.
func (m Moment) Run(directory string) (*Analysis, error) {
	found, err := m.revision.Run(directory)
	if at, ok := errors.AsType[atRevision](err); ok {
		at.revision = ""
		return nil, at
	}
	return found, err
}
