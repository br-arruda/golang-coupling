// Package config reads what a project declares about itself in .coupling.toml: its subdomains, its overrides of
// volatility, its thresholds and what to leave out.
package config

// Config is the configuration of one analysis.
type Config struct {
	Thresholds Thresholds

	file string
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
