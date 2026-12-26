// Package churn reads from the history of git how often each Go file changed and which files changed together.
package churn

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"time"
)

// History is what the commits of a window say about the Go files of a repository, tests left out.
type History struct {
	// Root is the absolute path of the root of the repository, in the form of this system and with its symbolic links
	// resolved: resolve those of a file too before taking its path from here. A caller that has the files of the repository in
	// another place, as a copy of a revision, may put that place here.
	Root string
	// Edges is the number of commits of the window at the edge of a shallow clone, which holds only the last commits of
	// each branch. What an edge changed is not known, so it counts for nothing, and commits before it may be missing.
	Edges int
	// Counted is the number of commits of the window that changed a Go file and are not wide.
	Counted int
	// Wide is the number of commits of the window that changed Go files in more than MaxDirectories directories. They are
	// no evidence of any of those, so they count for nothing below but in WideDirectoryCommits; ChangesIn still gives what
	// they changed.
	Wide int
	// Commits is the number of commits that added or modified each file, under its path from the root of the repository,
	// with "/".
	Commits map[string]int
	// DirectoryCommits is the number of distinct commits that changed at least one file of each directory, those of the
	// directories below it left out. A removal is a change too, so a directory that is gone may be here. The root is ".".
	// It is not the sum of Commits, which counts a commit once per file.
	DirectoryCommits map[string]int
	// WideDirectoryCommits is the same number of the wide commits, which DirectoryCommits does not count.
	WideDirectoryCommits map[string]int
	// DirectoryDays is the number of distinct days, in UTC, on which the commits of DirectoryCommits were made.
	DirectoryDays map[string]int
	// Arrivals are, by the directory where they are now, what the files did that came from another one within the window. Nothing above
	// counts it.
	Arrivals map[string]Arrival
	// ArrivalsLack is why what is not committed was not looked at for these, nil when it was.
	ArrivalsLack error
	// ArrivalsDoubted is why some files with the name of one that another directory lost were not compared with it, so that nothing is told of
	// them, nil when each was.
	ArrivalsDoubted error
	// Pairs are the files that changed together, the most often first.
	Pairs []Pair

	// repository is the root of the one that was read, which has the texts of the files wherever Root is.
	repository string
	// changes are those of the counted commits and of the wide ones, the last commit first.
	changes []Change
	// byCommit is what git told of each commit of the window, whole: with the tests, and with what is no part of the project, as
	// another history may be of a moment at which it was.
	byCommit map[string]change
}

// IsCut tells whether the counts may be lower than those of the whole history.
func (h History) IsCut() bool { return h.Edges > 0 }

// IsOfSameChanges says whether two histories of a repository, with the same window, have the same commits among those that changed a Go
// file, in the same order. All that a history of a whole repository tells comes from these.
func (h History) IsOfSameChanges(other History) bool {
	return slices.Equal(h.changing(), other.changing())
}

// changing are the commits that changed a Go file, whatever it is to the project.
func (h History) changing() []string {
	var commits []string
	for _, each := range h.changes {
		if len(h.byCommit[each.commit].touched) > 0 {
			commits = append(commits, each.commit)
		}
	}
	return commits
}

// MaxDirectories is the number of directories with changed Go files, tests left out, above which a commit is wide and
// says nothing of any of them. A removed file is a changed one. A wide commit is a sweep, of a linter or of a version of
// Go, or one change made across the project, and neither shows that one package is volatile or that two are tied. ADR-005
// decides the number from spike 22, which read the commits of four projects: nearly all are of 8 directories or fewer,
// all those of Helm above it are sweeps, and a limit of 5 loses true ties while one of 15 brings the sweeps back.
const MaxDirectories = 8

// DefaultMonths is the window when none is given.
const DefaultMonths = 6

// Part is what the files of a directory are to the project whose history is read.
type Part int

// The parts of a project. What a commit did to the files of NoPart is as if it were not there, and to those OfTests as what it did
// to a test file.
const (
	OfProduct Part = iota
	OfTests
	NoPart
)

// Read reads the commits of the whole repository that holds the place, from that number of calendar months before the
// present. Zero months stand for none given, and a negative number is an error. A history that cannot be read whole is
// an error, ErrNoRepository, ErrNoGit, OldGit, UnreadIndex or ErrGitFailed when git is why.
// The function says what part of the project a directory is, by its absolute path.
func (p *Place) Read(months int, present time.Time, partOf func(directory string) Part) (History, error) {
	root, err := p.repository()
	if err != nil {
		return History{}, err
	}
	return readFrom(root, "HEAD", months, present, nil, Revision{Root: root, Commit: "HEAD"}.notCommitted, partOf)
}

// readFrom reads the commits of the window among this one and all those before it, and does not ask git for what is known of them. The
// function gives what was done to the files since the last one and is in no commit, which only tells where they were, and is nil for a last
// one that is not checked out.
func readFrom(root, last string, months int, present time.Time, known map[string]change, notCommitted func() ([]FileChange, error), partOf func(directory string) Part) (History, error) {
	if months < 0 {
		return History{}, fmt.Errorf("a history of %d months: the number cannot be negative", months)
	}
	commits, edges, err := commitsSince(root, last, present.AddDate(0, -cmp.Or(months, DefaultMonths), 0))
	if err != nil {
		return History{}, err
	}
	changes, err := changesOf(root, commits, known)
	if err != nil {
		return History{}, err
	}
	history := History{
		Root: root, Edges: edges, Commits: map[string]int{}, DirectoryCommits: map[string]int{}, DirectoryDays: map[string]int{},
		WideDirectoryCommits: map[string]int{}, repository: root, byCommit: map[string]change{},
	}
	together, seen := map[[2]string]int{}, map[directoryOnDay]bool{}
	partWith := partsIn(root, partOf)
	for _, whole := range changes {
		history.byCommit[whole.commit] = whole
		each := whole.of(partWith)
		directories := directoriesOf(each.touched)
		isWide := len(directories) > MaxDirectories
		history.changes = append(history.changes, Change{Files: each.versions, commit: each.commit, isWide: isWide})
		if isWide {
			history.Wide++
			for _, directory := range directories {
				history.WideDirectoryCommits[directory]++
			}
			continue
		}
		history.count(each.written, directories)
		history.countDays(seen, directories, each.day)
		if len(each.written)+each.writtenTests <= maxGoFilesOfPairs {
			countPairs(together, each.written)
			history.changes[len(history.changes)-1].paired = each.written
		}
	}
	history.Pairs = pairsOf(together, history.Commits)
	var since []FileChange
	if notCommitted != nil && len(changes) > 0 {
		if since, err = notCommitted(); err != nil {
			since, history.ArrivalsLack = nil, err
		}
	}
	history.ArrivalsDoubted = history.findArrivals(since, partWith)
	return history, nil
}

// ChangedWith gives how many of the commits that DirectoryCommits counts for a directory changed each other one too.
func (h History) ChangedWith(directory string) map[string]int {
	with := map[string]int{}
	for _, each := range h.changes {
		changed := map[string]bool{}
		for _, file := range each.Files {
			changed[path.Dir(file.Path)] = true
		}
		if each.isWide || !changed[directory] {
			continue
		}
		delete(changed, directory)
		for other := range changed {
			with[other]++
		}
	}
	return with
}

// count adds one commit to the history, to each file that it wrote and to each directory that it changed. One that changed
// no directory, as a commit of only tests, adds nothing.
func (h *History) count(files, directories []string) {
	if len(directories) > 0 {
		h.Counted++
	}
	for _, file := range files {
		h.Commits[file]++
	}
	for _, directory := range directories {
		h.DirectoryCommits[directory]++
	}
}

// directoriesOf gives each directory that holds one of the files, once.
func directoriesOf(files []string) []string {
	var directories []string
	for _, file := range files {
		directories = append(directories, path.Dir(file))
	}
	slices.Sort(directories)
	return slices.Compact(directories)
}
