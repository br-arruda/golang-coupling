package churn

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrNoCommit is why there is nothing to read of a branch.
var ErrNoCommit = errors.New("the repository has no commit")

// Commit is one of a branch.
type Commit struct {
	// Name is the whole one.
	Name string
	// Date is the one that git orders it by, the committer's, in UTC.
	Date time.Time
}

// Branch is what is checked out of a repository, as it moved in a window.
type Branch struct {
	// Root is the one of the repository, in the form of History.Root.
	Root string
	// Commits are those of the window, from the oldest, and there is at least one. Of a merge there is the commit that made it
	// and not those of the other branch, whose dates are those of a work that was not here yet.
	Commits []Commit
	// IsCut says that commits of the window may be missing before the first, for this is a shallow clone.
	IsCut bool
}

// BranchOf reads the branch that is checked out in the repository that holds the path, with the window of Read. Its errors
// are those of Read and ErrNoCommit.
func BranchOf(path string, months int, present time.Time) (Branch, error) {
	last, err := RevisionOf(path, "HEAD")
	if errors.Is(err, ErrNoRevision) {
		return Branch{}, ErrNoCommit
	}
	if err != nil {
		return Branch{}, err
	}
	list, err := git(last.Root, "", "rev-list", "--first-parent", "--timestamp", last.Commit, "--")
	if err != nil {
		return Branch{}, err
	}
	var all []Commit
	for line := range strings.Lines(list) {
		date, name, _ := strings.Cut(strings.TrimSpace(line), " ")
		seconds, _ := strconv.ParseInt(date, 10, 64) // git always writes a number
		all = append(all, Commit{Name: name, Date: time.Unix(seconds, 0).UTC()})
	}
	months = cmp.Or(months, DefaultMonths)
	start := present.AddDate(0, -months, 0)
	isBefore := func(each Commit) bool { return each.Date.Before(start) }
	newest, oldest := all[0], all[len(all)-1]
	commits := slices.DeleteFunc(all, isBefore)
	if len(commits) == 0 {
		window := fmt.Sprintf("%d months", months)
		if months == 1 {
			window = "month"
		}
		return Branch{}, fmt.Errorf("%w in the last %s; the last one is of %s", ErrNoCommit, window, newest.Date.Format(time.DateOnly))
	}
	slices.Reverse(commits)
	branch := Branch{Root: last.Root, Commits: commits}
	if !isBefore(oldest) {
		edges, err := edgesAmong(last.Root, []string{oldest.Name})
		if err != nil {
			return Branch{}, err
		}
		branch.IsCut = len(edges) > 0
	}
	return branch, nil
}

// Uncommitted lists the files of a directory of the repository, given with "/", that are not as the last commit has them,
// among those that an analysis of it reads: changed, new or removed. They are given by their paths from the root. Git writes
// nothing in the repository, not even what it learned of the files.
func Uncommitted(root, directory string) ([]string, error) {
	list, err := git(filepath.Join(root, filepath.FromSlash(directory)), "", "--no-optional-locks", "-c", "core.fsmonitor=false",
		"status", "--porcelain", "-z", "--no-renames", "--untracked-files=all", "--ignore-submodules=all", "--", ".")
	if err != nil {
		return nil, err
	}
	var files []string
	for record := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		// A record is what was done to the file, in two letters, a space and its path.
		if len(record) > 3 && isRead(record[3:], directory, true) {
			files = append(files, record[3:])
		}
	}
	slices.Sort(files)
	return files, nil
}
