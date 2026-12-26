package config

import (
	"path"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// Pattern is one pattern of the configuration file, with the key that has it, as "subdomains.core".
type Pattern struct {
	Key     string
	Pattern string
}

// fixedStart is what comes before the element with the first wildcard, or the whole pattern when it has none.
func fixedStart(pattern string) string {
	start, _ := doublestar.SplitPattern(path.Join(pattern, "*"))
	return start
}

type patterns []string

// selects says whether one of the patterns selects this name, as nameOf gives it. A wildcard never stands for "..", so
// a pattern selects what is outside the directory of the file only when it starts with the same ".." elements.
func (p patterns) selects(name string) bool {
	return name != "" && slices.ContainsFunc(p, func(pattern string) bool {
		pattern = withoutDotSlash(pattern)
		return climbs(pattern) == climbs(name) && doublestar.MatchUnvalidated(pattern, name)
	})
}

// climbs is how many elements ".." a path or a pattern starts with.
func climbs(path string) int {
	count := 0
	for element := range strings.SplitSeq(path, "/") {
		if element != ".." {
			break
		}
		count++
	}
	return count
}

// withoutDotSlash lets a pattern start as the reports show a package, "./internal/store"; "./" alone is the root.
func withoutDotSlash(pattern string) string {
	if pattern == "./" {
		return "."
	}
	return strings.TrimPrefix(pattern, "./")
}

// table is a table of the file whose keys are lists of patterns.
type table map[string]patterns

// first is the first of these keys whose patterns select the name.
func (t table) first(keys []string, name string) (string, bool) {
	for _, key := range keys {
		if t[key].selects(name) {
			return key, true
		}
	}
	return "", false
}

// patterns are those of the table with this name, in the order of its known keys.
func (t table) patterns(name string) []Pattern {
	var all []Pattern
	for _, key := range known[name] {
		for _, pattern := range t[key] {
			all = append(all, Pattern{Key: name + "." + key, Pattern: pattern})
		}
	}
	return all
}
