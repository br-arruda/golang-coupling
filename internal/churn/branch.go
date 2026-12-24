package churn

import (
	"cmp"
	"errors"
	"fmt"
	"path"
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
	// before is the name of the one before it on the branch, empty for the first.
	before string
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
	list, err := git(last.Root, "", "rev-list", "--first-parent", "--parents", "--timestamp", last.Commit, "--")
	if err != nil {
		return Branch{}, err
	}
	var all []Commit
	for line := range strings.Lines(list) {
		fields := append(strings.Fields(line), "")        // the date, the commit and those before it, of which the first is of the branch
		seconds, _ := strconv.ParseInt(fields[0], 10, 64) // git always writes a number
		all = append(all, Commit{Name: fields[1], Date: time.Unix(seconds, 0).UTC(), before: fields[2]})
	}
	months = cmp.Or(months, DefaultMonths)
	start := present.AddDate(0, -months, 0)
	isBefore := func(each Commit) bool { return each.Date.Before(start) }
	newest, oldest := all[0], all[len(all)-1]
	commits := slices.DeleteFunc(all, isBefore)
	if len(commits) == 0 {
		return Branch{}, fmt.Errorf("%w in the last %s; the last one is of %s", ErrNoCommit, Span(months), newest.Date.Format(time.DateOnly))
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

// Span is a number of months in words that follow "the last".
func Span(months int) string {
	if months == 1 {
		return "month"
	}
	return fmt.Sprintf("%d months", months)
}

// Changed gives, for each of the commits of the branch, the Go files and the go.mod files at or below a directory of the
// repository, given with "/", that are not in it as in the one before it on the branch: of a merge, all that it brought. They
// are given by their paths from the root.
func (b Branch) Changed(directory string) ([][]string, error) {
	var pairs strings.Builder
	var compared []string
	places := map[string]int{}
	for i, each := range b.Commits {
		pair := strings.Fields(each.Name + " " + each.before)
		compared = append(compared, pair...)
		pairs.WriteString(strings.Join(pair, " ") + "\n")
		places[each.Name] = i
	}
	arguments := []string{"diff-tree", "--stdin", "-r", "--root", "--name-only", "-z"}
	if directory != "." {
		arguments = append(arguments, "--", ":(literal)"+directory)
	}
	output, err := git(b.Root, pairs.String(), arguments...)
	if err != nil {
		return nil, ofLists(b.Root, err, compared...)
	}
	changed := make([][]string, len(b.Commits))
	at := 0
	for record := range strings.SplitSeq(output, "\x00") {
		if place, isCommit := places[record]; isCommit { // git writes the name of a commit before its files
			at = place
		} else if strings.HasSuffix(record, ".go") || path.Base(record) == "go.mod" {
			changed[at] = append(changed[at], record)
		}
	}
	return changed, nil
}

// Uncommitted lists the files of a directory of the repository, given with "/", that are not as the last commit has them,
// among those that an analysis of it reads: changed, new or removed. They are given by their paths from the root. A file that goes through a filter of git is
// among them when it does not have the text that was committed.
func Uncommitted(root, directory string) ([]string, error) {
	list, err := gitOnFiles(filepath.Join(root, filepath.FromSlash(directory)), "",
		"status", "--porcelain", "-z", "--no-renames", "--untracked-files=all", "--ignore-submodules=all", "--", ".")
	if err != nil {
		return nil, ofLists(root, err, "HEAD")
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
