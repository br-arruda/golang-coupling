package churn_test

import (
	"maps"
	"testing"
	"time"
)

func TestEachDirectoryGetsTheNumberOfDaysInUTCOfTheCommitsThatCountForIt(t *testing.T) {
	west, east := time.FixedZone("west", -3*60*60), time.FixedZone("east", 9*60*60)
	at := func(day, hour, minute int, zone *time.Location) time.Time {
		return time.Date(2026, time.August, day, hour, minute, 0, 0, zone)
	}
	for name, test := range map[string]struct {
		change func(repository)
		days   int
	}{
		"the first and the last minute of a day": {func(r repository) {
			r.commitChange(at(10, 0, 0, time.UTC), "store/a.go", "store/b.go")
			r.commitChange(at(10, 23, 59, time.UTC), "store/a.go")
		}, 1},
		"the last minute of a day and the first of the next": {func(r repository) {
			r.commitChange(at(10, 23, 59, time.UTC), "store/a.go")
			r.commitChange(at(11, 0, 0, time.UTC), "store/b.go")
		}, 2},
		"one day where the commits were made, two in UTC": {func(r repository) {
			r.commitChange(at(10, 20, 59, west), "store/a.go")
			r.commitChange(at(10, 21, 0, west), "store/a.go")
		}, 2},
		"two days where the commits were made, one in UTC": {func(r repository) {
			r.commitChange(at(10, 23, 0, east), "store/a.go")
			r.commitChange(at(11, 1, 0, east), "store/a.go")
		}, 1},
		"a day between two commits of another": {func(r repository) {
			r.commitChange(at(10, 1, 0, time.UTC), "store/a.go")
			r.commitChange(at(12, 1, 0, time.UTC), "store/a.go")
			r.commitChange(at(10, 2, 0, time.UTC), "store/a.go")
		}, 2},
		"a removal": {func(r repository) {
			r.commitChange(at(10, 1, 0, time.UTC), "store/a.go", "store/b.go")
			r.git("rm", "--quiet", "store/b.go")
			r.commit(at(11, 1, 0, time.UTC))
		}, 2},
		"commits that do not count for it": {func(r repository) {
			r.commitChange(at(10, 1, 0, time.UTC), "store/a.go")
			r.commitChange(at(11, 1, 0, time.UTC), "store/a_test.go", "store/notes.md")
			r.commitChange(at(12, 1, 0, time.UTC), "store/sql/a.go")
			r.commitChange(at(13, 1, 0, time.UTC), append(inDirectories(8, "a.go"), "store/a.go")...)
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepository(t)
			test.change(r)

			if got := read(t, r.dir, 6).DirectoryDays["store"]; got != test.days {
				t.Errorf("the directory changed on %d days, want %d", got, test.days)
			}
		})
	}
}

func TestTheDaysOfAShallowCloneLeaveOutItsEdge(t *testing.T) {
	history := read(t, newRepositoryOfFiveCommits(t).clone("--depth", "3").dir, 6)

	if want := map[string]int{"internal/a": 2}; !maps.Equal(history.DirectoryDays, want) {
		t.Errorf("days of each directory = %v, want %v", history.DirectoryDays, want)
	}
}
