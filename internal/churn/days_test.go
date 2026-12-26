package churn_test

import (
	"maps"
	"slices"
	"testing"
	"time"
)

func TestEachDirectoryGetsTheNumberOfDaysInUTCOfTheCommitsThatCountForIt(t *testing.T) {
	west, east := time.FixedZone("west", -3*60*60), time.FixedZone("east", 9*60*60)
	at := func(day, hour, minute int, zone *time.Location) time.Time {
		return time.Date(2026, time.August, day, hour, minute, 0, 0, zone)
	}
	cases := map[string]struct {
		commits []made
		days    int
	}{
		"the first and the last minute of a day":             {[]made{on(at(10, 0, 0, time.UTC), "store/a.go", "store/b.go"), on(at(10, 23, 59, time.UTC), "store/a.go")}, 1},
		"the last minute of a day and the first of the next": {[]made{on(at(10, 23, 59, time.UTC), "store/a.go"), on(at(11, 0, 0, time.UTC), "store/b.go")}, 2},
		"one day where the commits were made, two in UTC":    {[]made{on(at(10, 20, 59, west), "store/a.go"), on(at(10, 21, 0, west), "store/a.go")}, 2},
		"two days where the commits were made, one in UTC":   {[]made{on(at(10, 23, 0, east), "store/a.go"), on(at(11, 1, 0, east), "store/a.go")}, 1},
		"a day between two commits of another":               {[]made{on(at(10, 1, 0, time.UTC), "store/a.go"), on(at(12, 1, 0, time.UTC), "store/a.go"), on(at(10, 2, 0, time.UTC), "store/a.go")}, 2},
		"a removal":                                          {[]made{on(at(10, 1, 0, time.UTC), "store/a.go", "store/b.go"), on(at(11, 1, 0, time.UTC)).without("store/b.go")}, 2},
		"commits that do not count for it": {[]made{
			on(at(10, 1, 0, time.UTC), "store/a.go"), on(at(11, 1, 0, time.UTC), "store/a_test.go", "store/notes.md"), on(at(12, 1, 0, time.UTC), "store/sql/a.go"),
			on(at(13, 1, 0, time.UTC), append(inDirectories(8, "a.go"), "store/a.go")...),
		}, 1},
	}
	in := caseDirectories(cases) // each case has one of its own in one repository, and its own commits
	// The first commit of the repository counts too, which shows where the days of a case would be less without its first.
	const first = "the last minute of a day and the first of the next"
	names := append([]string{first}, slices.DeleteFunc(slices.Sorted(maps.Keys(cases)), func(name string) bool { return name == first })...)
	var commits []made
	for _, name := range names {
		for _, each := range cases[name].commits {
			commits = append(commits, on(each.at, in[name](each.changed...)...).without(in[name](each.removed...)...))
		}
	}

	days := read(t, historyOf(t, commits...).dir, 6).DirectoryDays

	for name, test := range cases {
		if got := days[in[name]("store")[0]]; got != test.days {
			t.Errorf("%s: the directory changed on %d days, want %d", name, got, test.days)
		}
	}
}

func TestTheDaysOfAShallowCloneLeaveOutItsEdge(t *testing.T) {
	history := read(t, newRepositoryOfFiveCommits(t).clone("--depth", "3").dir, 6)

	if want := map[string]int{"internal/a": 2}; !maps.Equal(history.DirectoryDays, want) {
		t.Errorf("days of each directory = %v, want %v", history.DirectoryDays, want)
	}
}
