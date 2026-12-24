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
	// resolved: resolve those of a file too before taking its path from here.
	Root string
	// Edges is the number of commits of the window at the edge of a shallow clone, which holds only the last commits of
	// each branch. What an edge changed is not known, so it counts for nothing, and commits before it may be missing.
	Edges int
	// Commits is the number of commits that changed each file, under its path from the root of the repository, with "/".
	Commits map[string]int
	// DirectoryCommits is the number of distinct commits that changed at least one file of each directory, those of the
	// directories below it left out. The root is ".". It is not the sum of Commits, which counts a commit once per file.
	DirectoryCommits map[string]int
	// Pairs are the files that changed together, the most often first.
	Pairs []Pair
}

// IsCut tells whether the counts may be lower than those of the whole history.
func (h History) IsCut() bool { return h.Edges > 0 }

// DefaultMonths is the window when none is given.
const DefaultMonths = 6

// Read reads the commits of the whole repository that holds the path, from that number of calendar months before the
// present. Zero months stand for none given, and a negative number is an error. A history that cannot be read whole is
// an error, ErrNoRepository, ErrNoGit or ErrGitFailed when git is why.
func Read(path string, months int, present time.Time) (History, error) {
	if months < 0 {
		return History{}, fmt.Errorf("a history of %d months: the number cannot be negative", months)
	}
	root, err := rootOf(path)
	if err != nil {
		return History{}, err
	}
	commits, edges, err := commitsSince(root, present.AddDate(0, -cmp.Or(months, DefaultMonths), 0))
	if err != nil {
		return History{}, err
	}
	changes, err := goFilesOf(root, commits)
	if err != nil {
		return History{}, err
	}
	history := History{Root: root, Edges: edges, Commits: map[string]int{}, DirectoryCommits: map[string]int{}}
	together := map[[2]string]int{}
	for _, goFiles := range changes {
		isSweep := len(goFiles) > maxGoFilesOfPairs
		files := slices.DeleteFunc(goFiles, isTest)
		history.count(files)
		if !isSweep {
			countPairs(together, files)
		}
	}
	history.Pairs = pairsOf(together, history.Commits)
	return history, nil
}

// count adds one commit to each file that it changed and to each directory that holds one of them.
func (h *History) count(files []string) {
	directories := map[string]bool{}
	for _, file := range files {
		h.Commits[file]++
		directories[path.Dir(file)] = true
	}
	for directory := range directories {
		h.DirectoryCommits[directory]++
	}
}
