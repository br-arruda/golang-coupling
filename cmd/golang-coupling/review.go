package main

import (
	"errors"
	"io"
	"strconv"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/output"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// addReview declares the flag of the review of a change.
func (r *request) addReview(flags *pflag.FlagSet) {
	flags.Func("changed-since", "print what changed from `REF`: the issues, as --baseline does, what each package\n"+
		"declares, and which other packages use it: REF is as for --baseline (default: the\nreport)", func(revision string) error {
		if revision == "" {
			return errors.New("it takes a revision of git: a commit, a branch or a tag")
		}
		r.changedSince = revision
		return nil
	})
	flags.Func("context", "with --changed-since or --focus, read the rules, decisions and components that\n`FILE` declares "+
		"(default: the nearest .coupling-context.toml, from the path upward)", func(file string) error {
		if file == "" {
			return errors.New("it takes the name of a file")
		}
		r.analysis.ContextFile = file
		return nil
	})
}

// judgingFlags are the ones that were given and that change what is judged, with their values, for a command that judges the same.
func judgingFlags(given analysis.Options) []string {
	var flags []string
	if given.ConfigurationFile != "" {
		flags = append(flags, "--config", output.NotAFlag(given.ConfigurationFile))
	}
	if given.Months != 0 {
		flags = append(flags, "--git-months", strconv.Itoa(given.Months))
	}
	if given.MaxDependencies != nil {
		flags = append(flags, "--max-deps", strconv.FormatUint(uint64(*given.MaxDependencies), 10))
	}
	if given.MaxDependents != nil {
		flags = append(flags, "--max-dependents", strconv.FormatUint(uint64(*given.MaxDependents), 10))
	}
	return flags
}

// reviewOf is what writes the review of a change, as a text or as a document.
func reviewOf(asked *request) (func(io.Writer) error, error) {
	asked.analysis.TellsContext = true
	revision, err := analysis.RevisionOf(asked.analysis, asked.changedSince)
	if err != nil {
		return nil, err
	}
	current, err := revision.NowToReview()
	if err != nil {
		return nil, err
	}
	var found *review.Review
	var then *analysis.Analysis
	err = inTemporaryDirectory(func(directory string) (err error) {
		found, then, err = revision.Review(directory, current)
		return err
	})
	if err != nil {
		return nil, err
	}
	review := output.Review{Review: found, CoChanges: current.CoChanges, Path: asked.path, Directory: directoryOf(asked.path), Flags: judgingFlags(asked.analysis), All: asked.all, BlindSpots: asked.blindSpots}
	if file := asked.analysis.ContextFile; file != "" {
		review.ContextFlags = []string{"--context", output.NotAFlag(file)}
	}
	var comparison *balance.Comparison
	if then != nil {
		review.Issues = &output.Comparison{
			Summary:  output.Summary{Name: current.Name, Project: current.Project, Report: current.Report, Manifest: found.Unknown.Manifest},
			Baseline: *comparedWith(asked.changedSince, revision, then, current),
		}
		comparison = &review.Issues.Baseline.Comparison
	}
	review.Owners = current.Owners(found)
	current.Decide(found, then, comparison, review.Owners)
	if asked.agent {
		return output.Agent{Review: review, Settings: settingsOf(current), Version: ownVersion()}.Write, nil
	}
	if asked.json {
		return output.ReviewJSON{Review: review, Version: ownVersion()}.Write, nil
	}
	return review.Write, nil
}
