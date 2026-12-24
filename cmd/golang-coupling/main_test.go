package main

import (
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
