package balance

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// version is the form of one in a go.mod: its three numbers, what tells a pre-release and what changes no order.
var version = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)

// compareVersions puts a version before the later ones, by the rules of Semantic Versioning, and what is no version after
// them all. The text decides between those that the rules do not tell apart.
func compareVersions(a, b string) int {
	ofA, ofB := version.FindStringSubmatch(a), version.FindStringSubmatch(b)
	if ofA == nil || ofB == nil {
		return cmp.Or(falseFirst(ofA == nil, ofB == nil), cmp.Compare(a, b))
	}
	preA, preB := ofA[4], ofB[4]
	return cmp.Or(
		slices.CompareFunc(ofA[1:4], ofB[1:4], compareNumbers),
		falseFirst(preA == "", preB == ""),
		slices.CompareFunc(strings.Split(preA, "."), strings.Split(preB, "."), comparePreReleases),
		cmp.Compare(a, b),
	)
}

// compareNumbers compares two numbers of any size, written with no zero before them.
func compareNumbers(a, b string) int {
	return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
}

// comparePreReleases compares one part of two pre-releases: a number comes before a word.
func comparePreReleases(a, b string) int {
	wordA, wordB := isWord(a), isWord(b)
	if wordA || wordB {
		return cmp.Or(falseFirst(wordA, wordB), cmp.Compare(a, b))
	}
	return compareNumbers(a, b)
}

func isWord(part string) bool {
	return strings.Trim(part, "0123456789") != ""
}
