package main

import (
	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/output"
)

// analyzed makes the current analysis, and the comparison with the revision when one was asked for. The revision is looked
// for first, and the directory where the project prepared it is compared with it, as the analysis may take long.
func analyzed(asked *request) (*analysis.Analysis, *output.Baseline, error) {
	if asked.baseline == "" {
		current, err := analysis.Run(asked.analysis)
		return current, nil, err
	}
	revision, err := analysis.RevisionOf(asked.analysis, asked.baseline)
	if err == nil && asked.baselineTree != "" {
		err = revision.ReadFrom(asked.baselineTree)
	}
	if err != nil {
		return nil, nil, err
	}
	current, err := revision.Now()
	if err != nil {
		return nil, nil, err
	}
	baseline, err := baselineOf(asked.baseline, revision, current)
	return current, baseline, err
}

// baselineOf analyzes the revision, which the person named so, and compares the current analysis with it.
func baselineOf(name string, revision *analysis.Revision, current *analysis.Analysis) (*output.Baseline, error) {
	var then *analysis.Analysis
	err := inTemporaryDirectory(func(directory string) (err error) {
		then, err = revision.Run(directory, current)
		return err
	})
	if err != nil {
		return nil, err
	}
	return comparedWith(name, revision, then, current), nil
}

// comparedWith is the comparison of the current analysis with that of the revision, the same for every output that tells one.
func comparedWith(name string, revision *analysis.Revision, then, current *analysis.Analysis) *output.Baseline {
	return &output.Baseline{
		Revision:  name,
		Commit:    revision.Commit(),
		Project:   then.Project,
		Manifest:  then.Manifest,
		CoChanges: then.CoChanges,
		Moves:     then.Moves,
		Comparison: balance.Compare(then.Report, current.Report, then.Moves.Pairs()...).SetAside(then.Unsure, then.Project, current.Project, current.Limits).
			SetTestSupportAside(then.Project, current.Project, current.Limits),
	}
}
