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

// inTemporaryDirectory calls the function with a new empty directory, which it removes afterward, and also when the person or
// the system ends the command meanwhile.
func inTemporaryDirectory(use func(directory string) error) error {
	interrupted := make(chan os.Signal, 1) // before there is a directory to leave behind
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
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
