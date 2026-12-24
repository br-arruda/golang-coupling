package config

import (
	"path"
	"slices"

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

func (p patterns) selects(name string) bool {
	return slices.ContainsFunc(p, func(pattern string) bool { return doublestar.MatchUnvalidated(pattern, name) })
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
