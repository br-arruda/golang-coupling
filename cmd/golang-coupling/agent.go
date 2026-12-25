package main

import (
	"errors"
	"io"
	"path/filepath"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/output"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// addAgent declares the flags of the document for a coding agent.
func (r *request) addAgent(flags *pflag.FlagSet) {
	flags.BoolVar(&r.agent, "agent", false, "print one JSON document for a coding agent, in which each list has a limit: the review\n"+
		"of --changed-since, or the package of --focus (default: the report)")
	flags.Func("focus", "with --agent, tell the issues of this `PACKAGE`, which is about to change, who uses each\n"+
		"of its names and the packages whose tests may cover it (default: none); it is named as\nfor --impact", func(name string) error {
		if name == "" {
			return errors.New("it takes the name of a package")
		}
		r.focus = name
		return nil
	})
}

// focusOf is what writes the document about the package in focus.
func focusOf(asked *request) (func(io.Writer) error, error) {
	found, err := analysis.Run(asked.analysis)
	if err != nil {
		return nil, err
	}
	pkg, err := output.PackageNamed(found.Project, asked.focus)
	if err != nil {
		return nil, err
	}
	focus, settings := found.Focus(pkg), settingsOf(found)
	if asked.analysis.WithoutHistory {
		settings.Months = 0
	}
	return output.Agent{
		Focus: focus, Project: found.Project, Report: found.Report,
		Review:   output.Review{Review: &review.Review{Name: focus.Name, Tests: focus.Tests}, CoChanges: found.CoChanges},
		Settings: settings, Version: ownVersion(),
	}.Write, nil
}

// settingsOf are what the document says that it rests on. A file that is not in the analyzed directory is told by its name
// alone, as where it is belongs to the machine.
func settingsOf(found *analysis.Analysis) output.Settings {
	settings := output.Settings{Platform: found.Platform, Months: found.History.Months, Limits: found.Limits}
	if found.ConfigurationFile == "" {
		return settings
	}
	inside, err := filepath.Rel(found.Root, found.ConfigurationFile)
	if err != nil || !filepath.IsLocal(inside) {
		inside = filepath.Base(found.ConfigurationFile)
	}
	settings.Configuration = filepath.ToSlash(inside)
	return settings
}
