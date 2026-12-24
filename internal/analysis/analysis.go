package analysis

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// Options is what the caller asks of an analysis.
type Options struct {
	// Path is the directory to analyze.
	Path string
	// ConfigurationFile is the one to read; when it is empty, it is the nearest from the analyzed directory upward.
	ConfigurationFile string
	// Months is the window of the history before Present; 0 stands for churn.DefaultMonths.
	Months int
	// WithoutHistory turns the history off.
	WithoutHistory bool
	// AllIssues lists the Low issues too.
	AllIssues bool
	// MaxDependencies and MaxDependents win over the limits of the configuration, unless they are nil.
	MaxDependencies, MaxDependents *uint
	// Present is the moment at which the window ends. It is given so that the same analysis can be repeated.
	Present time.Time
}

// Analysis is all that an output needs to know of a directory.
type Analysis struct {
	// Name is the path of the module of the project, or the name of the analyzed directory when it has not exactly one.
	Name    string
	Project *coupling.Project
	Report  balance.Report
	// Manifest is what was not looked at.
	Manifest manifest.Manifest
	// ConfigurationFile is the absolute path of the one that was read, empty when there was none.
	ConfigurationFile string
	// Months is the window of the history, also when it was not read.
	Months int
}

// Run analyzes a directory. A path that is no directory of a Go module and a configuration that cannot be read are errors.
func Run(options Options) (*Analysis, error) {
	if options.Months < 0 {
		return nil, fmt.Errorf("a history of %d months: the number cannot be negative", options.Months)
	}
	root, err := resolve(options.Path)
	if err != nil {
		return nil, err
	}
	settings, err := config.Load(root, options.ConfigurationFile)
	if err != nil {
		return nil, err
	}
	found, err := source.Find(root, settings.Excludes)
	if err != nil {
		return nil, err
	}
	project := source.Read(found)
	return &Analysis{
		Name:    nameOf(found),
		Project: project,
		Report:  balance.NewReport(project, issuesOf(project), options.AllIssues),
	}, nil
}

// resolve is the one form of the analyzed path that the configuration, the reading and the history get: absolute and with
// no symbolic link, so that a path of one is found in another.
func resolve(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

func nameOf(found *source.Discovery) string {
	if len(found.Modules) == 1 {
		return found.Modules[0].Path
	}
	return filepath.Base(found.Root)
}

func issuesOf(project *coupling.Project) []balance.Issue {
	return balance.StrongCouplings(project)
}
