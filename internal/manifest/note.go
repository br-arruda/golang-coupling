package manifest

import (
	"slices"
	"strconv"
	"strings"
)

// Note is something that one run did not look at.
type Note struct {
	// Name is short, in kebab-case, and never changes.
	Name string
	// Text is one sentence for a person.
	Text string
}

// NoHistory is why the history of git was not read, in words that follow "because".
type NoHistory string

// The reasons why there is no history.
const (
	NoRepository NoHistory = "the directory is not in a git repository"
	NoGit        NoHistory = "git is not installed"
	GitFailed    NoHistory = "git failed"
	TurnedOff    NoHistory = "it was turned off"
)

// notes are what these facts have to tell, in the order of a report.
func notes(facts Facts) []Note {
	all := []Note{
		{"history-not-read", historyNotRead(facts)},
		{"shallow-history", shallowHistory(facts.Edges)},
	}
	return slices.DeleteFunc(all, func(each Note) bool { return each.Text == "" })
}

func historyNotRead(facts Facts) string {
	if facts.NoHistory == "" {
		return ""
	}
	reason, remedy := string(facts.NoHistory), ""
	if words := onOneLine(facts.GitWords); words != "" {
		reason += " (" + words + ")"
	}
	if facts.NoHistory == NoGit {
		remedy = "; install git to have it read"
	}
	return "The history was not read because " + reason + ", so churn and co-change are unknown: the volatility is known " +
		"only where the project declared it, and elsewhere a finding keeps its base severity" + remedy + "."
}

func shallowHistory(edges int) string {
	if edges == 0 {
		return ""
	}
	return counted(edges,
		"commit of the window is at the edge of a shallow clone, so what it changed is not known, commits before it",
		"commits of the window are at the edge of a shallow clone, so what they changed is not known, commits before them",
	) + " may be missing and the churn may be higher than counted; fetch the whole history with `git fetch --unshallow`, " +
		"or with `fetch-depth: 0` in the checkout of a GitHub workflow."
}

// counted starts a sentence with a number, in the form that goes with it.
func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return strconv.Itoa(count) + " " + many
}

// onOneLine makes the words of git fit in a sentence. They end with a colon when git said nothing but its status.
func onOneLine(words string) string {
	return strings.TrimSuffix(strings.Join(strings.Fields(words), " "), ":")
}
