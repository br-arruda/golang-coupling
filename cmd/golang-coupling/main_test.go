package main

import (
	"errors"
	"strings"
	"testing"
)

func TestTheHelpShowsTheUsageAndEachFlagOnStandardOutput(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		var stdout, stderr strings.Builder

		status := run([]string{flag}, &stdout, &stderr)

		if status != 0 || stderr.Len() != 0 {
			t.Errorf("golang-coupling %s exited %d, error output %q; want 0 and nothing", flag, status, stderr.String())
		}
		for _, want := range []string{"\n  golang-coupling [flags] [path]\n", "\n  -h, --help", "\n  -V, --version"} {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("golang-coupling %s printed %q, want it to contain %q", flag, stdout.String(), want)
			}
		}
	}
}

func TestAFlagTheCommandDoesNotHaveIsAWrongUse(t *testing.T) {
	for _, args := range [][]string{{"--bogus"}, {"-z"}, {"--version", "--bogus"}} {
		var stdout, stderr strings.Builder

		status := run(args, &stdout, &stderr)

		if status != 2 || stdout.Len() != 0 {
			t.Errorf("golang-coupling %v exited %d, printed %q; want 2 and nothing", args, status, stdout.String())
		}
		for _, want := range []string{"golang-coupling: unknown ", args[len(args)-1][1:], "\n  golang-coupling [flags] [path]\n", "\n  -h, --help"} {
			if !strings.Contains(stderr.String(), want) {
				t.Errorf("golang-coupling %v: error output %q, want it to contain %q", args, stderr.String(), want)
			}
		}
	}
}

func TestWithNoFlagTheCommandSaysThatTheAnalysisIsNotAvailableYet(t *testing.T) {
	for _, args := range [][]string{nil, {"some-project"}} {
		var stdout, stderr strings.Builder

		status := run(args, &stdout, &stderr)

		if want := "golang-coupling: the analysis is not available in this build yet\n"; status != 1 || stdout.Len() != 0 || stderr.String() != want {
			t.Errorf("golang-coupling %v exited %d, printed %q, error output %q; want 1, nothing and %q",
				args, status, stdout.String(), stderr.String(), want)
		}
	}
}

func TestAnAnswerThatCannotBeWrittenIsAnError(t *testing.T) {
	for _, flag := range []string{"--help", "--version"} {
		var stderr strings.Builder

		status := run([]string{flag}, brokenWriter{}, &stderr)

		if want := "golang-coupling: the disk is full\n"; status != 1 || stderr.String() != want {
			t.Errorf("golang-coupling %s exited %d, error output %q; want 1 and %q", flag, status, stderr.String(), want)
		}
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("the disk is full") }
