// Package config reads what a project declares about itself in .coupling.toml: its subdomains, its overrides of
// volatility, its thresholds and what to leave out.
package config

import (
	"path/filepath"
	"slices"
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

// Subdomain is the part of the business a package belongs to.
type Subdomain string

// The subdomains, in the order in which their patterns are tried.
const (
	Core       Subdomain = "core"
	Supporting Subdomain = "supporting"
	Generic    Subdomain = "generic"
)

// Level is how volatile a project says that a package is, in place of what its history tells.
type Level string

// The levels, in the order in which their patterns are tried.
const (
	High   Level = "high"
	Medium Level = "medium"
	Low    Level = "low"
)

// Subdomain is the one of the package in this directory, given as an absolute path; false when no pattern selects it.
func (c *Config) Subdomain(directory string) (Subdomain, bool) {
	key, ok := c.declared.Subdomains.first(known["subdomains"], c.nameOf(directory))
	return Subdomain(key), ok
}

// VolatilityOverride is the level declared for the package in this directory, given as an absolute path; false when no
// pattern selects it.
func (c *Config) VolatilityOverride(directory string) (Level, bool) {
	key, ok := c.declared.Volatility.first(known["volatility"], c.nameOf(directory))
	return Level(key), ok
}

// IsPrelude says whether the package in this directory, given as an absolute path, is expected to be used everywhere.
func (c *Config) IsPrelude(directory string) bool {
	return c.declared.Analysis["prelude_packages"].selects(c.nameOf(directory))
}

// Excludes says whether this file, given as an absolute path, is left out of the analysis.
func (c *Config) Excludes(file string) bool {
	return c.declared.Analysis["exclude"].selects(c.nameOf(file))
}

// Unmatched are the patterns of subdomains and of volatility that select none of the packages in these directories,
// given as absolute paths: all those the analysis found, also the ones it could not read. A pattern that starts outside
// the analyzed path is not among them, because the analysis did not look there.
func (c *Config) Unmatched(directories []string) []Pattern {
	names := make([]string, len(directories))
	for i, directory := range directories {
		names[i] = c.nameOf(directory)
	}
	declared := slices.Concat(c.declared.Subdomains.patterns("subdomains"), c.declared.Volatility.patterns("volatility"))
	return slices.DeleteFunc(declared, func(each Pattern) bool {
		return !c.startsInside(each.Pattern) || slices.ContainsFunc(names, patterns{each.Pattern}.selects)
	})
}

// startsInside says whether what comes before the first wildcard of a pattern is in the analyzed path.
func (c *Config) startsInside(pattern string) bool {
	start := filepath.FromSlash(fixedStart(pattern))
	if !filepath.IsAbs(start) {
		start = filepath.Join(filepath.Dir(c.file), start)
	}
	_, ok := within(c.analyzed, start)
	return ok
}

// nameOf is what the patterns see of an absolute path: with "/", the path from the directory of the configuration file
// or, outside that directory, the whole path.
func (c *Config) nameOf(path string) string {
	if relative, ok := within(filepath.Dir(c.file), path); ok {
		path = relative
	}
	return filepath.ToSlash(path)
}

// within is a path as seen from a directory; false when it is not that directory nor below it.
func within(directory, path string) (string, bool) {
	relative, err := filepath.Rel(directory, path)
	return relative, err == nil && filepath.IsLocal(relative)
}
