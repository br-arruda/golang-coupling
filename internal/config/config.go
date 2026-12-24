// Package config reads what a project declares about itself in .coupling.toml: its subdomains, its overrides of
// volatility, its thresholds and what to leave out.
package config

import (
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Config is the configuration of one analysis.
type Config struct {
	Thresholds Thresholds

	analyzed string
	file     string
	declared settings
}

// Thresholds are the limits above which a package has too many couplings.
type Thresholds struct {
	MaxDependencies uint `toml:"max_dependencies"`
	MaxDependents   uint `toml:"max_dependents"`
}

// File is the absolute path of the file that was read, or empty when none was found and the defaults apply.
func (c *Config) File() string {
	return c.file
}

// The terms of the model that the keys of the file stand for.
var (
	subdomains = map[string]coupling.Subdomain{
		"core": coupling.Core, "supporting": coupling.Supporting, "generic": coupling.Generic,
	}
	volatilities = map[string]coupling.Volatility{
		"high": coupling.HighVolatility, "medium": coupling.MediumVolatility, "low": coupling.LowVolatility,
	}
)

// Subdomain is the one of the package in this directory, given as an absolute path; false when no pattern selects it.
func (c *Config) Subdomain(directory string) (coupling.Subdomain, bool) {
	key, ok := c.declared.Subdomains.first(known["subdomains"], c.nameOf(directory))
	return subdomains[key], ok
}

// VolatilityOverride is the volatility declared for the package in this directory, given as an absolute path; false
// when no pattern selects it.
func (c *Config) VolatilityOverride(directory string) (coupling.Volatility, bool) {
	key, ok := c.declared.Volatility.first(known["volatility"], c.nameOf(directory))
	return volatilities[key], ok
}

// IsPrelude says whether the package in this directory, given as an absolute path, is expected to be used everywhere.
func (c *Config) IsPrelude(directory string) bool {
	return c.declared.Analysis["prelude_packages"].selects(c.nameOf(directory))
}

// Excludes says whether this file, given as an absolute path, is left out of the analysis.
func (c *Config) Excludes(file string) bool {
	return c.declared.Analysis["exclude"].selects(c.nameOf(file))
}

// Unmatched are the patterns that select nothing, in the order of the keys in ADR-004: those of exclude that select none
// of the files that were left out for it, and the others that select none of the packages in these directories: all those
// the analysis found, also the ones it could not read. Both are given as absolute paths. A pattern that starts outside
// the analyzed path is not among them, because the analysis did not look there.
func (c *Config) Unmatched(directories, excluded []string) []Pattern {
	packages, files := c.namesOf(directories), c.namesOf(excluded)
	var unmatched []Pattern
	for _, each := range c.declared.patterns() {
		names := packages
		switch each.Key {
		case "analysis.exclude":
			names = files
		case "analysis.prelude_packages":
			each.Key = "prelude_packages" // as the reports show it
		}
		if c.startsInside(each.Pattern) && !slices.ContainsFunc(names, patterns{each.Pattern}.selects) {
			unmatched = append(unmatched, each)
		}
	}
	return unmatched
}

func (c *Config) namesOf(paths []string) []string {
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = c.nameOf(path)
	}
	return names
}

// startsInside says whether what comes before the first wildcard of a pattern is in the analyzed path.
func (c *Config) startsInside(pattern string) bool {
	start := filepath.FromSlash(fixedStart(pattern))
	if !filepath.IsAbs(start) {
		start = filepath.Join(filepath.Dir(c.file), start)
	}
	relative, err := filepath.Rel(c.analyzed, start)
	return err == nil && filepath.IsLocal(relative)
}

// nameOf is what the patterns see of an absolute path: with "/", the path from the directory of the configuration file,
// which starts with ".." outside that directory. It is empty for what cannot be reached from there, as another volume
// of Windows. Outside the directory it has the names of the directories on the way, so patterns.selects keeps the
// wildcards from standing for them.
func (c *Config) nameOf(path string) string {
	relative, err := filepath.Rel(filepath.Dir(c.file), path)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(relative)
}
