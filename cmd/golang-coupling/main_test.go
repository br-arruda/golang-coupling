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
