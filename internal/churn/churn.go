// Package churn reads from the history of git how often each Go file changed and which files changed together.
package churn

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"
)

// History is what the commits of a window say about the Go files of a repository, tests left out.
type History struct {
	// Root is the absolute path of the root of the repository, in the form of this system and with its symbolic links
	// resolved: resolve those of a file too before taking its path from here.
	Root string
	// Commits is the number of commits that changed each file, under its path from the root of the repository, with "/".
	Commits map[string]int
	// DirectoryCommits is the number of distinct commits that changed at least one file of each directory, those of the
	// directories below it left out. The root is ".". It is not the sum of Commits, which counts a commit once per file.
	DirectoryCommits map[string]int
	// Pairs are the files that changed together, the most often first.
	Pairs []Pair
}

// commitMark is what git writes before the files of each commit. No path is mistaken for it: only Go files are read.
const commitMark = "COMMIT"

// DefaultMonths is the window when none is given.
const DefaultMonths = 6

// Read reads the commits of the last months of the whole repository that holds the path. Zero months stand for none
// given, and a negative number is an error. A history that cannot be read whole is an error, ErrNoRepository, ErrNoGit
// or ErrGitFailed when git is why.
func Read(path string, months int) (History, error) {
	if months < 0 {
		return History{}, fmt.Errorf("a history of %d months: the number cannot be negative", months)
	}
	root, err := rootOf(path)
	if err != nil {
		return History{}, err
	}
	log, err := git(root, "-c", "log.showRoot=true", "log", "--pretty=tformat:"+commitMark, "--name-only", "-z",
		"--no-show-signature",
		// Without it, git leaves out a branch that was merged with no difference left.
		"--full-history",
		// A renamed or copied file is an added one here: the same paths, without the cost of comparing contents.
		"--no-renames", "--diff-filter=AM",
		// Unlike --since, it does not stop at the first commit with an older date. It takes git 2.37 or later.
		fmt.Sprintf("--since-as-filter=%d months ago", cmp.Or(months, DefaultMonths)), "--", "*.go")
	if err != nil {
		return History{}, err
	}
	history := History{Root: root, Commits: map[string]int{}, DirectoryCommits: map[string]int{}}
	together := map[[2]string]int{}
	for _, goFiles := range changesOf(log) {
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

// changesOf gives the Go files, tests included, that each commit of the log changed.
func changesOf(log string) [][]string {
	var changes [][]string
	for record := range strings.SplitSeq(log, "\x00") {
		if record == commitMark {
			changes = append(changes, nil)
			continue
		}
		// Git separates the mark of a commit and its first path with a line break.
		if file := strings.TrimPrefix(record, "\n"); strings.HasSuffix(file, ".go") {
			last := len(changes) - 1
			changes[last] = append(changes[last], file)
		}
	}
	return changes
}

func isTest(file string) bool { return strings.HasSuffix(file, "_test.go") }
