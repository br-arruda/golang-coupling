package churn

import (
	"cmp"
	"slices"
	"strings"
)

const (
	// maxGoFilesOfPairs is the size above which a commit says nothing about its files: it renames or formats everything.
	// Test files count for it, because they are part of such a sweep.
	maxGoFilesOfPairs = 50
	// minCommitsOfPair is how many commits together it takes for two files not to be there by chance.
	minCommitsOfPair = 3
	strongRatio      = 0.5
)

// Pair is two files that the same commits changed.
type Pair struct {
	// First comes before Second in the order of the paths.
	First, Second string
	// Commits is the number of commits that changed both, the wide ones and those of more than 50 Go files, tests included,
	// left out.
	Commits int
	// Ratio is Commits over the commits of the file that changed less: 1 when it never changed without the other.
	Ratio float64
}

// IsStrong tells whether the file that changed less did so with the other at least half of the times.
func (p Pair) IsStrong() bool { return p.Ratio >= strongRatio }

func countPairs(together map[[2]string]int, files []string) {
	for i, one := range files {
		for _, other := range files[i+1:] {
			together[[2]string{min(one, other), max(one, other)}]++
		}
	}
}

// pairsOf keeps the pairs with enough commits, in an order that depends on nothing but them.
func pairsOf(together map[[2]string]int, commits map[string]int) []Pair {
	var pairs []Pair
	for files, count := range together {
		if count >= minCommitsOfPair {
			ratio := float64(count) / float64(min(commits[files[0]], commits[files[1]]))
			pairs = append(pairs, Pair{First: files[0], Second: files[1], Commits: count, Ratio: ratio})
		}
	}
	slices.SortFunc(pairs, func(a, b Pair) int {
		return cmp.Or(
			cmp.Compare(b.Commits, a.Commits),
			cmp.Compare(b.Ratio, a.Ratio),
			strings.Compare(a.First, b.First),
			strings.Compare(a.Second, b.Second),
		)
	})
	return pairs
}
