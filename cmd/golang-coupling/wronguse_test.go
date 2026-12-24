package main

import (
	"strings"
	"testing"
)

func TestAWrongUseIsToldInALineWithHowToSeeTheFlags(t *testing.T) {
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"--version", "--bogus"}, "unknown flag: --bogus"},
		{[]string{"-z"}, "unknown shorthand flag: 'z' in -z"},
		{[]string{"--git-months", "six"}, `"six" for "--git-months"`},
		{[]string{"--git-months", "0"}, `"0" for "--git-months"`},
		{[]string{"--git-months", "-1", "--no-git"}, `"-1" for "--git-months"`},
		{[]string{"--git-months=1.5"}, `"1.5" for "--git-months"`},
		{[]string{"--git-months=9000000000"}, `"9000000000" for "--git-months"`},
		{[]string{"--max-deps", "many"}, `"many" for "--max-deps"`},
		{[]string{"--max-deps", "0"}, `"0" for "--max-deps"`},
		{[]string{"--max-dependents", "0"}, `"0" for "--max-dependents"`},
		{[]string{"--max-dependents", "-3"}, `"-3" for "--max-dependents"`},
		{[]string{"--max-deps"}, "--max-deps"},

		{[]string{"--check", "--min-grade", "E"}, `"E" for "--min-grade" flag: it takes a grade: A, B, C, D or F`},
		{[]string{"--check", "--min-grade="}, `"" for "--min-grade" flag: it takes a grade: A, B, C, D or F`},
		{[]string{"--check", "--fail-on", "severe"}, `"severe" for "--fail-on" flag: it takes a severity: critical, high, medium or low`},
		{[]string{"--check", "--max-critical", "-1"}, `"-1" for "--max-critical" flag: it takes a whole number from 0 to 2147483647`},
		{[]string{"--check", "--max-critical", "none"}, `"none" for "--max-critical" flag: it takes a whole number from 0 to 2147483647`},
		{[]string{"--min-grade", "C"}, "--min-grade goes only with --check"},
		{[]string{"--max-critical", "0"}, "--max-critical goes only with --check"},
		{[]string{"--fail-on", "high", "--check=false"}, "--fail-on goes only with --check"},
		{[]string{"--check", "--no-git"}, "--check does not go with --no-git: a gate does not pass on what it was asked not to look at"},
		{[]string{"--check", "--summary"}, "--check does not go with --summary: it prints the gate alone"},
		{[]string{"-s", "--check"}, "--check does not go with --summary: it prints the gate alone"},
		{[]string{"--check", "--json"}, "--check does not go with --json: it prints the gate alone"},
		{[]string{"--json", "--check", "--all"}, "--check does not go with --json: it prints the gate alone"},
		{[]string{"--check", "--all"}, "--check does not go with --all: it prints the gate alone"},

		{[]string{"--trace"}, "--trace"},
		{[]string{"--trace", ""}, `"" for "--trace" flag: it takes the name of a declaration`},
		{[]string{"--trace", "New", "--summary"}, "--trace does not go with --summary: it prints the trace alone"},
		{[]string{"--json", "--trace", "New"}, "--trace does not go with --json: it prints the trace alone"},
		{[]string{"--trace", "New", "--all"}, "--trace does not go with --all: it lists every place"},
		{[]string{"--trace", "New", "--max-deps", "3"}, "--trace does not go with --max-deps: it lists no issue"},
		{[]string{"--trace", "New", "--max-dependents", "3"}, "--trace does not go with --max-dependents: it lists no issue"},
		{[]string{"--trace", "New", "--check"}, "--check does not go with --trace: it prints the gate alone"},

		{[]string{"--json", "--summary"}, "--json does not go with --summary"},
		{[]string{"-s", "--json", "--all"}, "--json does not go with --summary"},
		{[]string{"one", "two"}, "one path at most, and it got 2: one two"},
	} {
		var stdout, stderr strings.Builder

		status := run(test.args, present, &stdout, &stderr)

		if status != 2 || stdout.Len() != 0 {
			t.Errorf("golang-coupling %v exited %d and printed %q, want 2 and nothing", test.args, status, stdout.String())
		}
		said, isFollowed := strings.CutSuffix(stderr.String(), "\nRun 'golang-coupling --help' for the flags.\n")
		if !isFollowed || !strings.HasPrefix(said, "golang-coupling: ") || !strings.Contains(said, test.says) || strings.Contains(said, "\n") {
			t.Errorf("golang-coupling %v says %q, want one line with %q and then how to see the flags", test.args, stderr.String(), test.says)
		}
		if strings.HasSuffix(test.says, `"`) && !strings.HasSuffix(said, ": it takes a whole number from 1 to 2147483647") {
			t.Errorf("golang-coupling %v says %q, want it to say what the flag takes", test.args, said)
		}
	}
}
