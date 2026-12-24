package manifest

import (
	"slices"
	"strings"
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
		{Facts{NoHistory: PartialClone, LackingHistory: "lists of files (at least 5)"},
			"The history was not read because the repository is a partial clone that lacks lists of files (at least 5), " + follows +
				"; fetch what is missing with `git fetch --refetch --no-filter`, or leave out `filter` and `sparse-checkout` in the checkout " +
				"of a GitHub workflow."},
		{Facts{NoHistory: GitFailed, GitWords: "exit status 1: "},
			"The history was not read because git failed (exit status 1), " + follows + "."},
		{Facts{NoHistory: GitFailed}, "The history was not read because git failed, " + follows + "."},
	} {
		expectNotes(t, test.facts, Note{"history-not-read", test.want})
	}
}

func TestAHistoryCutByAShallowCloneIsToldWithWhatFollowsAndHowToFetchTheRest(t *testing.T) {
	const follows = ": the commits of a package are a lower bound, a volatility that the missing ones would decide is told " +
		"as not known, and the findings that it weighs are at their worst case; the whole history can only make such a " +
		"volatility known, and those findings the same or milder"
	const remedy = "; fetch the whole history with `git fetch --unshallow`, or with `fetch-depth: 0` in the checkout of a " +
		"GitHub workflow."
	expectNotes(t, Facts{Edges: 1}, Note{"shallow-history", "1 commit of the window is at the edge of a shallow clone, so " +
		"what it changed is not known and commits before it may be missing" + follows + remedy})
	expectNotes(t, Facts{Edges: 12}, Note{"shallow-history", "12 commits of the window are at the edge of a shallow clone, so " +
		"what they changed is not known and commits before them may be missing" + follows + remedy})
}

func TestTheCommitsThatWereTooWideAreToldWithHowManyOfHowManyAndWhy(t *testing.T) {
	const (
		why = "left out by design: a commit that wide, such as a sweep of a linter or a change across the project, says " +
			"nothing of one package nor of a tie between two."
		still = " For one thing they still count: what they changed of the declarations that other packages use, in a package " +
			"that many others depend on or whose variables others write."
	)
	for _, test := range []struct {
		wide, counted int
		want, count   string
	}{
		{8, 63, "8 of 71 commits of the window that changed Go files, tests aside, did so in more than 8 packages, so they were ",
			"they still count: what they"},
		{1, 70, "1 of 71 commits of the window that changed Go files, tests aside, did so in more than 8 packages, so it was ",
			"it still counts: what it"},
		{1, 0, "1 of 1 commit of the window that changed Go files, tests aside, did so in more than 8 packages, so it was ",
			"it still counts: what it"},
	} {
		facts := Facts{WideCommits: test.wide, CountedCommits: test.counted, MaxPackages: 8}
		expectNotes(t, facts, Note{"wide-commits", test.want + why + strings.Replace(still, "they still count: what they", test.count, 1)})
		facts.ExportsNotRead = true
		if got := New(facts).Notes[0]; got.Text != test.want+why {
			t.Errorf("where the earlier versions of the files could not be read, the note is %q, want it to say no more than %q", got.Text, test.want+why)
		}
	}

	expectNotes(t, Facts{CountedCommits: 71, MaxPackages: 8})
}

func TestAHistoryMadeMostlyOfWideCommitsIsToldInPlaceOfItsWideCommits(t *testing.T) {
	const follows = "of the window that changed Go files, tests aside, did so in more than 8 packages, which is more than " +
		"half, so neither the volatility nor the ties between packages were read from the history: the volatility is known " +
		"only where the project declared it, and elsewhere a finding keeps its base severity."
	for _, test := range []struct {
		wide, counted int
		want          string
	}{{6, 4, "6 of 10 commits "}, {1, 0, "1 of 1 commit "}} {
		facts := Facts{WideCommits: test.wide, CountedCommits: test.counted, MaxPackages: 8, MostlyWide: true}
		expectNotes(t, facts, Note{"mostly-wide-history", test.want + follows})
	}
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
			"1 file (a) does not build for linux/amd64 with cgo, so the couplings in it are unknown.",
			"2 files (a and b) do not build for linux/amd64 with cgo, so the couplings in them are unknown."},
		{"files-excluded", Facts{Excluded: one}, Facts{Excluded: two},
			"1 file (a) was left out by the configuration, so the couplings in it are unknown.",
			"2 files (a and b) were left out by the configuration, so the couplings in them are unknown."},
		{"files-unreadable", Facts{Unreadable: one}, Facts{Unreadable: two},
			"1 file (a) could not be read or parsed, so the couplings in it are unknown.",
			"2 files (a and b) could not be read or parsed, so the couplings in them are unknown."},
		{"directories-unreadable", Facts{Closed: one}, Facts{Closed: two},
			"1 directory or go.mod (a) could not be read, so the packages there, if any, were not analyzed.",
			"2 directories or go.mod files (a and b) could not be read, so the packages there, if any, were not analyzed."},
		{"directories-of-many-packages", Facts{Mixed: one}, Facts{Mixed: two},
			"1 directory (a) has files of more than one package, which Go does not allow, so it was not read.",
			"2 directories (a and b) have files of more than one package, which Go does not allow, so they were not read."},
		{"submodules-not-checked-out", Facts{Submodules: one}, Facts{Submodules: two},
			"1 submodule (a) with which the project is built is not checked out, so the couplings of the code there are unknown; " +
				"have it with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow.",
			"2 submodules (a and b) with which the project is built are not checked out, so the couplings of the code there are unknown; " +
				"have them with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow."},
		{"submodules-unused", Facts{SubmodulesUnused: one}, Facts{SubmodulesUnused: two},
			"1 submodule (a) is not checked out, and nothing that was read says that the project is built with what is there: a module in it would " +
				"not be read as one of the project, and the couplings of the code there are unknown if any of it is Go with no go.mod of its own; " +
				"have it with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow.",
			"2 submodules (a and b) are not checked out, and nothing that was read says that the project is built with what is there: a module in them would " +
				"not be read as one of the project, and the couplings of the code there are unknown if any of it is Go with no go.mod of its own; " +
				"have them with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow."},
		{"modules-unused", Facts{ModulesUnused: one}, Facts{ModulesUnused: two},
			"1 module (a) of another repository, as a submodule is, was not read as one of the project, because nothing that was read says that the project is built " +
				"with what is there: no local `replace` of a go.mod, no `use` of a go.work and no import of a directory in it.",
			"2 modules (a and b) of other repositories, as a submodule is, were not read as those of the project, because nothing that was read says that the project is " +
				"built with what is there: no local `replace` of a go.mod, no `use` of a go.work and no import of a directory in them."},
		{"files-in-no-module", Facts{OutsideModules: one}, Facts{OutsideModules: two},
			"1 Go file (a) is in no module that a go.mod defines, so it was not read.",
			"2 Go files (a and b) are in no module that a go.mod defines, so they were not read."},
		{"type-errors", Facts{TypeErrors: one}, Facts{TypeErrors: two},
			"1 package (a) has errors of types, so some of its references may be missing.",
			"2 packages (a and b) have errors of types, so some of their references may be missing."},
		{"import-cycles", Facts{ImportCycles: one}, Facts{ImportCycles: two},
			"1 cycle of imports (a) was found, which Go does not compile, so references between and through its packages may be missing.",
			"2 cycles of imports (a and b) were found, which Go does not compile, so references between and through their packages may be missing."},
		{"package-names-untied", Facts{Untied: one, UntiedNames: 1}, Facts{Untied: two, UntiedNames: 3},
			"1 name of a package in 1 file (a) could not be tied to one of its imports, so the references through it are missing.",
			"3 names of packages in 2 files (a and b) could not be tied to one of their imports, so the references through them are missing."},
		{"patterns-unmatched", Facts{Unmatched: one}, Facts{Unmatched: two},
			"1 pattern of the configuration (a) selected nothing, so what it declares is not in effect; correct it or remove it.",
			"2 patterns of the configuration (a and b) selected nothing, so what they declare is not in effect; correct them or remove them."},
		{"volatility-unknown", Facts{UnknownVolatility: one}, Facts{UnknownVolatility: two},
			"The volatility of 1 package (a) is not known, so the findings that it weighs are at their worst case, and, of the " +
				"couplings that it weighs, only a strong one to a distant package scores as if it were High; declare its subdomain in " +
				"the configuration to have it known.",
			"The volatility of 2 packages (a and b) is not known, so the findings that it weighs are at their worst case, and, of the " +
				"couplings that it weighs, only a strong one to a distant package scores as if it were High; declare their subdomains in " +
				"the configuration to have it known."},
	} {
		expectNotes(t, test.one, Note{test.name, test.wantOne})
		expectNotes(t, test.many, Note{test.name, test.wantMany})
	}
}

func TestTheFilesOfASparseCheckoutAreToldWithTheirNumberAndTheirDirectories(t *testing.T) {
	const remedy = "; have the whole of it with `git sparse-checkout disable`, or leave out `sparse-checkout` in the checkout of a GitHub workflow."
	expectNotes(t, Facts{NotCheckedOut: []string{"a/a.go"}}, Note{"files-not-checked-out",
		"1 Go file in 1 directory (a) is not in this checkout, which is sparse, so the couplings of the code there are unknown" + remedy})
	expectNotes(t, Facts{NotCheckedOut: []string{"a/b.go", "a/a.go"}}, Note{"files-not-checked-out",
		"2 Go files in 1 directory (a) are not in this checkout, which is sparse, so the couplings of the code there are unknown" + remedy})
	expectNotes(t, Facts{NotCheckedOut: []string{"b/deep/a.go", "b/b.go", "b/a.go", "root.go"}}, Note{"files-not-checked-out",
		"4 Go files in 3 directories (., b and b/deep) are not in this checkout, which is sparse, so the couplings of the code there are unknown" + remedy})
}

func TestTheNamesThatAreTiedToNoImportAreCountedApartFromTheirFiles(t *testing.T) {
	expectNotes(t, Facts{Untied: []string{"a"}, UntiedNames: 2}, Note{"package-names-untied",
		"2 names of packages in 1 file (a) could not be tied to one of its imports, so the references through them are missing."})
}

func TestANoteNamesTheFirstFiveAndSaysHowManyMoreThereAre(t *testing.T) {
	const ends = " were left out by the configuration, so the couplings in them are unknown."
	names := []string{"g", "c", "a", "b", "f", "e", "d"}
	given := slices.Clone(names)

	expectNotes(t, Facts{Excluded: []string{"c", "e", "a", "d", "b"}}, Note{"files-excluded", "5 files (a, b, c, d and e)" + ends})
	expectNotes(t, Facts{Excluded: names[1:]}, Note{"files-excluded", "6 files (a, b, c, d, e and 1 more)" + ends})
	expectNotes(t, Facts{Excluded: names}, Note{"files-excluded", "7 files (a, b, c, d, e and 2 more)" + ends})

	if !slices.Equal(names, given) {
		t.Errorf("the names of the caller became %v, want them as they were given, %v", names, given)
	}
}

func TestTheRootOfTheProjectIsNotReadAsItsParentInANote(t *testing.T) {
	for _, names := range [][]string{{"."}, {".", "-old"}} {
		for _, facts := range []Facts{{Mixed: names}, {TypeErrors: names}, {UnknownVolatility: names}, {ImportCycles: []string{". -> ./a -> ."}}} {
			facts.Platform = platform
			for _, note := range New(facts).Notes {
				if !strings.Contains(note.Text, ".) ") || strings.Contains(note.Text, "..") {
					t.Errorf("the root is not told apart in %q", note.Text)
				}
			}
		}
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
		"history-not-read", "shallow-history", "wide-commits", "exports-not-read", "files-not-checked-out", "submodules-not-checked-out", "submodules-unused", "modules-unused", "files-not-built", "files-excluded", "files-unreadable",
		"directories-unreadable", "directories-of-many-packages", "files-in-no-module", "module-partly-read", "type-errors", "import-cycles",
		"package-names-untied", "patterns-unmatched", "configuration-outside", "volatility-unknown", "outside-packages-not-read",
	}
	facts := everything()
	facts.NotCheckedOut, facts.Submodules, facts.SubmodulesUnused, facts.ModulesUnused = []string{"m/m.go"}, []string{"n"}, []string{"o"}, []string{"p"}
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
	facts.MostlyWide = true
	if in := slices.IndexFunc(New(facts).Notes, func(note Note) bool { return note.Name == "mostly-wide-history" }); in != 2 {
		t.Errorf("the note of a history made mostly of wide commits is at %d, want 2, the place of the one of the wide commits", in)
	}
	if !slices.Equal(again, first) {
		t.Errorf("with the names in another order the notes are\n%q, want\n%q", again, first)
	}
}

func TestTheNotesOfTheHistoryAndOfTheVolatilityAreToldApartFromThoseOfWhatWasRead(t *testing.T) {
	facts := everything()
	facts.MostlyWide = true
	for _, each := range []Facts{everything(), facts} {
		all := New(each)

		got := all.OfReading()

		var want []Note
		for _, note := range all.Notes {
			isOfHistory := strings.Contains(note.Name, "history") || note.Name == "wide-commits" || note.Name == "exports-not-read"
			if !isOfHistory && note.Name != "volatility-unknown" {
				want = append(want, note)
			}
		}
		if len(want) != 13 || !slices.Equal(got.Notes, want) || !slices.Equal(got.BlindSpots, all.BlindSpots) {
			t.Errorf("the notes of what was read are\n%q, want\n%q and all the blind spots", got.Notes, want)
		}
		if again := New(each); !slices.Equal(all.Notes, again.Notes) {
			t.Errorf("the whole manifest has become\n%q, want\n%q", all.Notes, again.Notes)
		}
	}
}

// everything is a run in which all that a note tells happened.
func everything() Facts {
	return Facts{
		Platform: platform, NoHistory: TurnedOff, Edges: 1, WideCommits: 1, PartialModule: "example.com/app",
		ConfigurationOutside: "../.coupling.toml", OutsideNotRead: true, ExportsNotRead: true,
		NotBuilt: []string{"a.go"}, Excluded: []string{"b.go", "c.go"}, Unreadable: []string{"d.go"}, Mixed: []string{"e"},
		Closed: []string{"m"}, Untied: []string{"n.go"}, UntiedNames: 1,
		OutsideModules: []string{"f.go"}, TypeErrors: []string{"./g", "./h"}, ImportCycles: []string{"./i -> ./j -> ./i"},
		Unmatched: []string{"subdomains.core: k"}, UnknownVolatility: []string{"./l"},
	}
}

func TestTheEarlierVersionsOfTheFilesThatCouldNotBeReadAreTold(t *testing.T) {
	const follows = ", so what the commits changed of what a package exports is not known, and every commit of a package that " +
		"many others depend on, or whose variables others write, counts"

	expectNotes(t, Facts{ExportsNotRead: true},
		Note{"exports-not-read", "The earlier versions of the files could not be read from the repository" + follows + "."})
	expectNotes(t, Facts{ExportsNotRead: true, LackingVersions: "versions of the files (5 of 12)"}, Note{"exports-not-read",
		"The repository is a partial clone that lacks versions of the files (5 of 12)" + follows + "; fetch what is missing with " +
			"`git fetch --refetch --no-filter`, or leave out `filter` and `sparse-checkout` in the checkout of a GitHub workflow."})
}

func TestTheNotesOfAChangeTellWhatOfTheDeclarationsIsNotKnownAndNothingOfCouplings(t *testing.T) {
	one, two := []string{"a.go"}, []string{"a.go", "b.go"}

	got := append(OfChange(Facts{Platform: platform, NotBuilt: one, Excluded: one, Unreadable: one, PartialModule: "example.com/all", OutsideModules: one, NotCheckedOut: []string{"a/a.go"},
		Submodules: []string{"lib"}, SubmodulesUnused: []string{"ui"}}).Notes,
		OfChange(Facts{Platform: platform, NotBuilt: two, Excluded: two, Unreadable: two}).Notes...)

	want := []Note{
		{"files-not-checked-out", "1 Go file in 1 directory (a) is not in this checkout, which is sparse, so what changed in what the code there declares is unknown; " +
			"have the whole of it with `git sparse-checkout disable`, or leave out `sparse-checkout` in the checkout of a GitHub workflow."},
		{"submodules-not-checked-out", "1 submodule (lib) with which the project is built is not checked out, so what changed in what the code there declares is unknown; " +
			"have it with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow."},
		{"submodules-unused", "1 submodule (ui) is not checked out, and nothing that was read says that the project is built with what is there: a module in it would " +
			"not be read as one of the project, and what changed in what the code there declares is unknown if any of it is Go with no go.mod of its own; " +
			"have it with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow."},
		{"files-not-built", "1 file (a.go) does not build for linux/amd64 with cgo, so what changed in what it declares is unknown."},
		{"files-excluded", "1 file (a.go) was left out by the configuration, so what changed in what it declares is unknown."},
		{"files-unreadable", "1 file (a.go) could not be read or parsed, so what changed in what it declares is unknown."},
		{"files-in-no-module", "1 Go file (a.go) is in no module that a go.mod defines, so it was not read."},
		{"module-partly-read", "Only a part of the module example.com/all was read, as its go.mod is above the analyzed directory, and what " +
			"changed in its other packages is unknown; analyze the directory of that go.mod to read all of it."},
		{"files-not-built", "2 files (a.go and b.go) do not build for linux/amd64 with cgo, so what changed in what they declare is unknown."},
		{"files-excluded", "2 files (a.go and b.go) were left out by the configuration, so what changed in what they declare is unknown."},
		{"files-unreadable", "2 files (a.go and b.go) could not be read or parsed, so what changed in what they declare is unknown."},
	}
	if !slices.Equal(got, want) {
		t.Errorf("the notes are\n%q, want\n%q", got, want)
	}
	if spots := OfChange(Facts{Platform: platform}).BlindSpots; !slices.Equal(spots, New(Facts{Platform: platform}).BlindSpots) {
		t.Errorf("the blind spots are %q, want those of any analysis", spots)
	}
}

func expectNotes(t *testing.T, facts Facts, want ...Note) {
	t.Helper()
	facts.Platform = platform
	if got := New(facts).Notes; !slices.Equal(got, want) {
		t.Errorf("the notes of %+v are\n%q, want\n%q", facts, got, want)
	}
}
