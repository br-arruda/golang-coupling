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
		if strings.HasPrefix(test.says, `"`) && !strings.HasSuffix(said, ": it takes a whole number from 1 to 2147483647") {
			t.Errorf("golang-coupling %v says %q, want it to say what the flag takes", test.args, said)
		}
	}
}
