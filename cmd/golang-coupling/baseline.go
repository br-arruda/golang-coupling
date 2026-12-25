package main

import (
	"cmp"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/output"
)

// analyzed makes the current analysis, and the comparison with the revision when one was asked for. The revision is looked
// for first, as the analysis may take long.
func analyzed(asked *request) (*analysis.Analysis, *output.Baseline, error) {
	if asked.baseline == "" {
		current, err := analysis.Run(asked.analysis)
		return current, nil, err
	}
	revision, err := analysis.RevisionOf(asked.analysis, asked.baseline)
	if err != nil {
		return nil, nil, err
	}
	current, err := analysis.Run(asked.analysis)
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
		Revision:   name,
		Commit:     revision.Commit(),
		Project:    then.Project,
		Manifest:   then.Manifest,
		CoChanges:  then.CoChanges,
		Comparison: balance.Compare(then.Report, current.Report).SetAside(then.Unsure, current.Project),
	}
}

// inTemporaryDirectory calls the function with a new empty directory, which it removes afterward, and also when the person or
// the system ends the command meanwhile.
func inTemporaryDirectory(use func(directory string) error) error {
	interrupted := hearEnding() // before there is a directory to leave behind
	defer signal.Stop(interrupted)
	directory, err := os.MkdirTemp("", name+"-")
	if err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case received := <-interrupted:
			removeInUse(directory)
			os.Exit(exitCodeOf(received))
		case <-done:
		}
	}()
	err = use(directory)
	return cmp.Or(err, os.RemoveAll(directory))
}

// hearEnding gives the signals with which the person or the system ends the command, which from then on do not end it by
// themselves.
func hearEnding() chan os.Signal {
	ended := make(chan os.Signal, 1)
	for _, each := range endingSignals {
		// One that the command was started to pass over, as nohup does with that of a closed terminal, does not end it.
		if !signal.Ignored(each) {
			signal.Notify(ended, each)
		}
	}
	return ended
}

// removeInUse removes a directory to which files are still being written: each new one makes a removal fail, until the
// directory that they go to is gone.
func removeInUse(directory string) {
	for range 100 {
		if os.RemoveAll(directory) == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// exitCodeOf is the one that a shell gives to a program that the signal ended.
func exitCodeOf(received os.Signal) int {
	number, _ := received.(syscall.Signal)
	return 128 + int(number)
}
