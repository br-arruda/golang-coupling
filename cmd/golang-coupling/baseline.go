package main

import (
	"cmp"
	"os"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/output"
)

// baselineOf analyzes the revision that was asked for as the current analysis was made, and compares the two.
func baselineOf(asked *request, current *analysis.Analysis) (*output.Baseline, error) {
	var then *analysis.Analysis
	err := inTemporaryDirectory(func(directory string) (err error) {
		then, err = analysis.RunAt(asked.analysis, asked.baseline, directory)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &output.Baseline{
		Revision:   asked.baseline,
		Project:    then.Project,
		Manifest:   then.Manifest,
		CoChanges:  then.CoChanges,
		Comparison: balance.Compare(then.Report, current.Report),
	}, nil
}

// inTemporaryDirectory calls the function with a new empty directory, which it removes afterward.
func inTemporaryDirectory(use func(directory string) error) error {
	directory, err := os.MkdirTemp("", name+"-")
	if err != nil {
		return err
	}
	err = use(directory)
	return cmp.Or(err, os.RemoveAll(directory))
}
