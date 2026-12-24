package manifest

import (
	"slices"
	"testing"
)

func TestAHistoryThatWasNotReadIsToldWithItsReason(t *testing.T) {
	const follows = "so churn and co-change are unknown: the volatility is known only where the project declared it, " +
		"and elsewhere a finding keeps its base severity"
	for _, test := range []struct {
		facts Facts
		want  string
	}{
		{Facts{NoHistory: NoRepository},
			"The history was not read because the directory is not in a git repository, " + follows + "."},
		{Facts{NoHistory: NoGit},
			"The history was not read because git is not installed, " + follows + "; install git to have it read."},
		{Facts{NoHistory: TurnedOff}, "The history was not read because it was turned off, " + follows + "."},
		{Facts{NoHistory: GitFailed, GitWords: "exit status 128: fatal: detected dubious ownership\nTo add an exception, call:\n\n\tgit config\n"},
			"The history was not read because git failed (exit status 128: fatal: detected dubious ownership To add an " +
				"exception, call: git config), " + follows + "."},
		{Facts{NoHistory: GitFailed, GitWords: "exit status 1: "},
			"The history was not read because git failed (exit status 1), " + follows + "."},
		{Facts{NoHistory: GitFailed}, "The history was not read because git failed, " + follows + "."},
	} {
		expectNotes(t, test.facts, Note{"history-not-read", test.want})
	}
}

func expectNotes(t *testing.T, facts Facts, want ...Note) {
	t.Helper()
	facts.Platform = platform
	if got := New(facts).Notes; !slices.Equal(got, want) {
		t.Errorf("the notes of %+v are\n%q, want\n%q", facts, got, want)
	}
}
