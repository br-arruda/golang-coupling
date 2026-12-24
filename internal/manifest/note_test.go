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

func TestAHistoryCutByAShallowCloneIsToldWithHowToFetchTheRest(t *testing.T) {
	const remedy = "; fetch the whole history with `git fetch --unshallow`, or with `fetch-depth: 0` in the checkout of a " +
		"GitHub workflow."
	expectNotes(t, Facts{Edges: 1}, Note{"shallow-history", "1 commit of the window is at the edge of a shallow clone, so " +
		"what it changed is not known, commits before it may be missing and the churn may be higher than counted" + remedy})
	expectNotes(t, Facts{Edges: 12}, Note{"shallow-history", "12 commits of the window are at the edge of a shallow clone, so " +
		"what they changed is not known, commits before them may be missing and the churn may be higher than counted" + remedy})
}

func TestWhatARunLeftOutIsToldWithItsNumberAndItsNames(t *testing.T) {
	one, two := []string{"a"}, []string{"b", "a"}
	for _, test := range []struct {
		name      string
		one, many Facts
		wantOne   string
		wantMany  string
	}{
		{"files-not-built", Facts{NotBuilt: one}, Facts{NotBuilt: two},
			"1 file does not build for linux/amd64 with cgo, so the couplings in it are unknown: a.",
			"2 files do not build for linux/amd64 with cgo, so the couplings in them are unknown: a and b."},
		{"files-excluded", Facts{Excluded: one}, Facts{Excluded: two},
			"1 file was left out by the configuration, so the couplings in it are unknown: a.",
			"2 files were left out by the configuration, so the couplings in them are unknown: a and b."},
		{"files-unreadable", Facts{Unreadable: one}, Facts{Unreadable: two},
			"1 file could not be read or parsed, so the couplings in it are unknown: a.",
			"2 files could not be read or parsed, so the couplings in them are unknown: a and b."},
		{"directories-of-many-packages", Facts{Mixed: one}, Facts{Mixed: two},
			"1 directory has files of more than one package, which Go does not allow, so it was not read: a.",
			"2 directories have files of more than one package, which Go does not allow, so they were not read: a and b."},
		{"files-in-no-module", Facts{OutsideModules: one}, Facts{OutsideModules: two},
			"1 Go file is in no module that a go.mod defines, so it was not read: a.",
			"2 Go files are in no module that a go.mod defines, so they were not read: a and b."},
		{"type-errors", Facts{TypeErrors: one}, Facts{TypeErrors: two},
			"1 package has errors of types, so some of its references may be missing: a.",
			"2 packages have errors of types, so some of their references may be missing: a and b."},
		{"import-cycles", Facts{ImportCycles: one}, Facts{ImportCycles: two},
			"1 cycle of imports was found, which Go does not compile, so references between its packages may be missing: a.",
			"2 cycles of imports were found, which Go does not compile, so references between their packages may be missing: a and b."},
		{"patterns-unmatched", Facts{Unmatched: one}, Facts{Unmatched: two},
			"1 pattern of the configuration selected nothing, so what it declares is not in effect; correct it or remove it: a.",
			"2 patterns of the configuration selected nothing, so what they declare is not in effect; correct them or remove them: a and b."},
		{"volatility-unknown", Facts{UnknownVolatility: one}, Facts{UnknownVolatility: two},
			"The volatility of 1 package is not known, so its findings keep their base severity and the couplings to it " +
				"score as if it were High; declare its subdomain in the configuration to have it known: a.",
			"The volatility of 2 packages is not known, so their findings keep their base severity and the couplings to them " +
				"score as if it were High; declare their subdomains in the configuration to have it known: a and b."},
	} {
		expectNotes(t, test.one, Note{test.name, test.wantOne})
		expectNotes(t, test.many, Note{test.name, test.wantMany})
	}
}

func TestANoteNamesTheFirstFiveAndSaysHowManyMoreThereAre(t *testing.T) {
	const starts = " files were left out by the configuration, so the couplings in them are unknown: "
	names := []string{"g", "c", "a", "b", "f", "e", "d"}
	given := slices.Clone(names)

	expectNotes(t, Facts{Excluded: []string{"c", "e", "a", "d", "b"}}, Note{"files-excluded", "5" + starts + "a, b, c, d and e."})
	expectNotes(t, Facts{Excluded: names[1:]}, Note{"files-excluded", "6" + starts + "a, b, c, d, e and 1 more."})
	expectNotes(t, Facts{Excluded: names}, Note{"files-excluded", "7" + starts + "a, b, c, d, e and 2 more."})

	if !slices.Equal(names, given) {
		t.Errorf("the names of the caller became %v, want them as they were given, %v", names, given)
	}
}

func TestWhatWasReadInPartIsToldWithWhatFollows(t *testing.T) {
	expectNotes(t, Facts{PartialModule: "example.com/app"}, Note{"module-partly-read",
		"Only a part of the module example.com/app was read, as its go.mod is above the analyzed directory, and the " +
			"couplings of its other packages are unknown; analyze the directory of that go.mod to read all of it."})
	expectNotes(t, Facts{ConfigurationOutside: "../.coupling.toml"}, Note{"configuration-outside",
		"The configuration file ../.coupling.toml is outside the analyzed directory, so its patterns start at the directory " +
			"of that file and those for what was not analyzed are not checked."})
	expectNotes(t, Facts{OutsideNotRead: true}, Note{"outside-packages-not-read",
		"The packages outside the project were not read, so references that pass through their types may be missing."})
}

func TestARunThatLostNothingHasNoNoteAndTheSameBlindSpots(t *testing.T) {
	expectNotes(t, Facts{})

	clean, worst := New(Facts{Platform: platform}), New(everything())
	if !slices.Equal(clean.BlindSpots, worst.BlindSpots) {
		t.Errorf("the blind spots of a run that lost nothing are\n%q, and of another\n%q", clean.BlindSpots, worst.BlindSpots)
	}
}

func TestTheNotesComeInOneOrderWhateverTheOrderOfTheFacts(t *testing.T) {
	want := []string{
		"history-not-read", "shallow-history", "files-not-built", "files-excluded", "files-unreadable",
		"directories-of-many-packages", "files-in-no-module", "module-partly-read", "type-errors", "import-cycles",
		"patterns-unmatched", "configuration-outside", "volatility-unknown", "outside-packages-not-read",
	}
	facts := everything()
	first := New(facts).Notes
	slices.Reverse(facts.Excluded)
	slices.Reverse(facts.TypeErrors)
	again := New(facts).Notes

	var got []string
	for _, note := range first {
		got = append(got, note.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the notes are\n%q, want\n%q", got, want)
	}
	if !slices.Equal(again, first) {
		t.Errorf("with the names in another order the notes are\n%q, want\n%q", again, first)
	}
}

// everything is a run in which all that a note tells happened.
func everything() Facts {
	return Facts{
		Platform: platform, NoHistory: TurnedOff, Edges: 1, PartialModule: "example.com/app",
		ConfigurationOutside: "../.coupling.toml", OutsideNotRead: true,
		NotBuilt: []string{"a.go"}, Excluded: []string{"b.go", "c.go"}, Unreadable: []string{"d.go"}, Mixed: []string{"e"},
		OutsideModules: []string{"f.go"}, TypeErrors: []string{"./g", "./h"}, ImportCycles: []string{"./i -> ./j -> ./i"},
		Unmatched: []string{"subdomains.core: k"}, UnknownVolatility: []string{"./l"},
	}
}

func expectNotes(t *testing.T, facts Facts, want ...Note) {
	t.Helper()
	facts.Platform = platform
	if got := New(facts).Notes; !slices.Equal(got, want) {
		t.Errorf("the notes of %+v are\n%q, want\n%q", facts, got, want)
	}
}
