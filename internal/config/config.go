// Package config reads what a project declares about itself in .coupling.toml: its subdomains, its overrides of
// volatility, its thresholds and what to leave out.
package config

import "path/filepath"

// Config is the configuration of one analysis.
type Config struct {
	Thresholds Thresholds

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

// Subdomain is the one of the package in this directory, given as an absolute path; false when no pattern selects it.
func (c *Config) Subdomain(directory string) (Subdomain, bool) {
	key, ok := c.declared.Subdomains.first(known["subdomains"], c.nameOf(directory))
	return Subdomain(key), ok
}

// nameOf is what the patterns see of an absolute path: with "/", the path from the directory of the configuration file
// or, outside that directory, the whole path.
func (c *Config) nameOf(path string) string {
	if relative, err := filepath.Rel(filepath.Dir(c.file), path); err == nil && filepath.IsLocal(relative) {
		path = relative
	}
	return filepath.ToSlash(path)
}
