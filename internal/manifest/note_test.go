package manifest

import (
	"maps"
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
		{Facts{NoHistory: OldGit, GitWords: "git 2.30.6 is older than 2.34, the oldest that is supported"},
			"The history was not read because git 2.30.6 is older than 2.34, the oldest that is supported, " + follows + "; install a newer git to have it read."},
		{Facts{NoHistory: UnreadIndex, GitWords: "the index of the repository has a form that is not known here", IndexRemedy: "see `git status`"},
			"The history was not read because the index of the repository has a form that is not known here, " + follows +
				"; see `git status`."},
		{Facts{NoHistory: TurnedOff}, "The history was not read because it was turned off, " + follows + "."},
		{Facts{NoHistory: GitFailed, GitWords: "exit status 128: fatal: detected dubious ownership\nTo add an exception, call:\n\n\tgit config\n"},
			"The history was not read because git failed (exit status 128: fatal: detected dubious ownership To add an " +
				"exception, call: git config), " + follows + "."},
		{Facts{NoHistory: PartialClone, LackingHistory: "lists of files (at least 5)"},
			"The history was not read because the repository is a partial clone that lacks lists of files (at least 5), " + follows +
				"; fetch what is missing with `git fetch --refetch --no-filter`, or with `git -c fetch.negotiationAlgorithm=noop fetch --no-filter --depth=2147483647` where git is older than 2.36, or leave out `filter` and `sparse-checkout` in the checkout " +
				"of a GitHub workflow."},
		{Facts{NoHistory: GitFailed, GitWords: "exit status 1: "},
			"The history was not read because git failed (exit status 1), " + follows + "."},
		{Facts{NoHistory: GitFailed}, "The history was not read because git failed, " + follows + "."},
	} {
		expectNotes(t, test.facts, told{"history-not-read", test.want})
	}
}

func TestAHistoryCutByAShallowCloneIsToldWithWhatFollowsAndHowToFetchTheRest(t *testing.T) {
	const follows = ": the commits of a package are a lower bound, a volatility that the missing ones would decide is told " +
		"as not known, and the findings that it weighs are at their worst case; the whole history can only make such a " +
		"volatility known, and those findings the same or milder"
	const remedy = "; fetch the whole history with `git fetch --unshallow`, or with `fetch-depth: 0` in the checkout of a " +
		"GitHub workflow."
	expectNotes(t, Facts{Edges: 1}, told{"shallow-history", "1 commit of the window is at the edge of a shallow clone, so " +
		"what it changed is not known and commits before it may be missing" + follows + remedy})
	expectNotes(t, Facts{Edges: 12}, told{"shallow-history", "12 commits of the window are at the edge of a shallow clone, so " +
		"what they changed is not known and commits before them may be missing" + follows + remedy})
}

func TestTheCommitsThatWereTooWideAreToldWithHowManyOfHowManyAndWhatTheyStillCountFor(t *testing.T) {
	const (
		leftOut = " neither for how often a package changes nor for what changes together."
		still   = ": a change of what many packages use, or of a variable that another one writes."
		unread  = " in a package that many others use or whose variables another one writes, as what "
	)
	for _, test := range []struct {
		wide, counted       int
		share, still, there string
	}{
		{8, 63, "8 of 71 commits that changed Go code, tests aside, did so in more than 8 packages, so they count", " They still count for one thing", " They still count" + unread + "they"},
		{1, 70, "1 of 71 commits that changed Go code, tests aside, did so in more than 8 packages, so it counts", " It still counts for one thing", " It still counts" + unread + "it"},
		{1, 0, "1 of 1 commit that changed Go code, tests aside, did so in more than 8 packages, so it counts", " It still counts for one thing", " It still counts" + unread + "it"},
	} {
		facts := Facts{WideCommits: test.wide, CountedCommits: test.counted, MaxPackages: 8}
		expectNotes(t, facts, told{"wide-commits", test.share + leftOut + test.still + still})
		facts.ExportsNotRead = true
		want := test.share + leftOut + test.there + " changed of it could not be read."
		if got := New(facts).Notes[0]; got.Text != want {
			t.Errorf("where the earlier versions of the files could not be read, the note is\n%q, want\n%q", got.Text, want)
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
		expectNotes(t, facts, told{"mostly-wide-history", test.want + follows})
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
		{"files-behind-tags", Facts{BehindTags: one, Tags: []string{"slicelabels"}}, Facts{BehindTags: two, Tags: []string{"pro", "ignore"}},
			"1 file (a) was left out for the tag slicelabels, which the analysis does not set, so the couplings in it are unknown.",
			"2 files (a and b) were left out for the tags ignore and pro, which the analysis does not set, so the couplings in them are unknown."},
		{"files-excluded", Facts{Excluded: one}, Facts{Excluded: two},
			"1 file (a) was left out by the configuration, so the couplings in it are unknown.",
			"2 files (a and b) were left out by the configuration, so the couplings in them are unknown."},
		{"files-unreadable", Facts{Unreadable: one}, Facts{Unreadable: two},
			"1 file (a) could not be read or parsed, so the couplings in it are unknown; a gate does not pass on code that could not be read whole.",
			"2 files (a and b) could not be read or parsed, so the couplings in them are unknown; a gate does not pass on code that could not be read whole."},
		{"directories-unreadable", Facts{Closed: one}, Facts{Closed: two},
			"1 directory or go.mod (a) could not be read, so the packages there, if any, were not analyzed.",
			"2 directories or go.mod files (a and b) could not be read, so the packages there, if any, were not analyzed."},
		{"directories-of-many-packages", Facts{Mixed: one}, Facts{Mixed: two},
			"1 directory (a) has files of more than one package, which Go does not allow, so it was not read; a gate does not pass on code that could not be read whole.",
			"2 directories (a and b) have files of more than one package, which Go does not allow, so they were not read; a gate does not pass on code that could not be read whole."},
		{"submodules-not-checked-out", Facts{Submodules: one}, Facts{Submodules: two},
			"1 submodule (a) with which the project is built is not checked out, so the couplings of the code there are unknown; " +
				"have it with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow.",
			"2 submodules (a and b) with which the project is built are not checked out, so the couplings of the code there are unknown; " +
				"have them with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow."},
		{"submodules-unused", Facts{SubmodulesUnused: one}, Facts{SubmodulesUnused: two},
			"1 submodule (a) is not checked out, and nothing that was read (a go.work above the repository is not) says that the project is built with what is there: a module in it would " +
				"not be read as one of the project, and the couplings of the code there are unknown if any of it is Go with no go.mod of its own; " +
				"have it with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow.",
			"2 submodules (a and b) are not checked out, and nothing that was read (a go.work above the repository is not) says that the project is built with what is there: a module in them would " +
				"not be read as one of the project, and the couplings of the code there are unknown if any of it is Go with no go.mod of its own; " +
				"have them with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow."},
		{"files-in-submodules", Facts{InSubmodules: one}, Facts{InSubmodules: two},
			"1 Go file (a) is in the directory of a submodule that is not checked out: it is not of the submodule, and was read as one of the project.",
			"2 Go files (a and b) are in the directories of submodules that are not checked out: they are not of the submodules, and were read as those of the project."},
		{"packages-not-read", Facts{PackagesNotRead: one}, Facts{PackagesNotRead: two},
			"1 package of the project (a) that the code imports was not read, because no Go file of it was found to read, so the couplings of the code there are unknown; " +
				"generate it, or analyze where it is generated or checked out.",
			"2 packages of the project (a and b) that the code imports were not read, because no Go file of them was found to read, so the couplings of the code there are unknown; " +
				"generate them, or analyze where they are generated or checked out."},
		{"packages-not-read", Facts{PackagesNotRead: one, IndexNotRead: true}, Facts{PackagesNotRead: two, IndexNotRead: true},
			"1 package of the project (a) that the code imports was not read, because no Go file of it was found to read, so the couplings of the code there are unknown; " +
				"which files a sparse checkout leaves out could not be told, as an index of git could not be read: if it has none of them, " +
				"generate it, or analyze where it is generated or checked out.",
			"2 packages of the project (a and b) that the code imports were not read, because no Go file of them was found to read, so the couplings of the code there are unknown; " +
				"which files a sparse checkout leaves out could not be told, as an index of git could not be read: if they have none of them, " +
				"generate them, or analyze where they are generated or checked out."},
		{"directories-not-searched", Facts{NotSearched: one}, Facts{NotSearched: two},
			"1 directory (a) with code that the project is built with was not read, because the search does not go through a symbolic link nor into `vendor`, `testdata` or a name " +
				"that starts with \".\" or \"_\", so the couplings of the code there are unknown; to have it read, put the code in a directory that is searched.",
			"2 directories (a and b) with code that the project is built with were not read, because the search does not go through a symbolic link nor into `vendor`, `testdata` or a name " +
				"that starts with \".\" or \"_\", so the couplings of the code there are unknown; to have them read, put the code in directories that are searched."},
		{"modules-not-found", Facts{ModulesNotFound: one}, Facts{ModulesNotFound: two},
			"1 directory (a) that a local `replace` or a `use` names for a module of the project has no go.mod, so the couplings of the code there are unknown; analyze where the code is there.",
			"2 directories (a and b) that a local `replace` or a `use` names for modules of the project have no go.mod, so the couplings of the code there are unknown; analyze where the code is there."},
		{"packages-published", Facts{Published: one}, Facts{Published: two},
			"1 package (a) is not in this checkout, which has another version of its module: the build takes it from the published version that a go.mod requires, " +
				"so it was not read, as any code from outside the project.",
			"2 packages (a and b) are not in this checkout, which has other versions of their modules: the build takes them from the published versions that a go.mod requires, " +
				"so they were not read, as any code from outside the project."},
		{"modules-unused", Facts{ModulesUnused: one}, Facts{ModulesUnused: two},
			"1 module (a) of another repository, as a submodule is, was not read as one of the project, because nothing that was read (a go.work above the repository is not) says that the project is built " +
				"with what is there: no local `replace` of a go.mod, no `use` of a go.work and no import of a directory in it.",
			"2 modules (a and b) of other repositories, as a submodule is, were not read as those of the project, because nothing that was read (a go.work above the repository is not) says that the project is " +
				"built with what is there: no local `replace` of a go.mod, no `use` of a go.work and no import of a directory in them."},
		{"files-in-no-module", Facts{OutsideModules: one}, Facts{OutsideModules: two},
			"1 Go file (a) is in no module that a go.mod defines, so it was not read.",
			"2 Go files (a and b) are in no module that a go.mod defines, so they were not read."},
		{"type-errors", Facts{TypeErrors: one}, Facts{TypeErrors: two},
			"1 package (a) has errors of types, so some of its references may be missing; a gate does not pass on code that could not be read whole.",
			"2 packages (a and b) have errors of types, so some of their references may be missing; a gate does not pass on code that could not be read whole."},
		{"names-of-tests", Facts{NeedTests: one}, Facts{NeedTests: two},
			"1 package (a) uses a name that only its own test files declare, so `go test` and `go vet` take it and `go build` refuses it, and what is used through that name is unknown.",
			"2 packages (a and b) use names that only their own test files declare, so `go test` and `go vet` take them and `go build` refuses them, and what is used through those names is unknown."},
		{"programs-in-one-directory", Facts{ManyPrograms: one}, Facts{ManyPrograms: two},
			"1 directory (a) has several programs, each with its `main` in a file of its own, so Go runs them by their files and `go build` refuses the directory as one package; here they count as one, where a name that several declare is what the first of these files says.",
			"2 directories (a and b) have several programs each, every one with its `main` in a file of its own, so Go runs them by their files and `go build` refuses each directory as one package; here those of a directory count as one, where a name that several declare is what the first of these files says."},
		{"packages-behind-a-go-mod", Facts{BehindGoMod: one}, Facts{BehindGoMod: two},
			"1 package of the project (a) that the code imports was not read, because a go.mod in its directory, or between it and the one of its module, takes it out of that module, so the couplings of the code there are unknown; correct the import or that go.mod.",
			"2 packages of the project (a and b) that the code imports were not read, because a go.mod in the directory of each, or between it and the one of its module, takes it out of that module, so the couplings of the code there are unknown; correct the imports or those go.mod files."},
		{"module-files-not-used", Facts{NotParsedUnused: one}, Facts{NotParsedUnused: two},
			"1 go.mod or go.work file (a) could not be read, or is refused by Go, and Go does not read it to build the project, as it is below a module and nothing outside its directory uses the code there, so of it only the path of its module was taken, if it gives one and no other, and the packages of a module with no such path were not read.",
			"2 go.mod or go.work files (a and b) could not be read, or are refused by Go, and Go does not read them to build the project, as they are below a module and nothing outside their directories uses the code there, so of them only the paths of their modules were taken, where each gives one and no other, and the packages of a module with no such path were not read."},
		{"modules-for-a-newer-go", Facts{ForNewerGo: one, OwnGo: "Go 1.27"}, Facts{ForNewerGo: two, OwnGo: "Go 1.27"},
			"1 go.mod (a) asks for a newer Go than this command knows, which is Go 1.27, so no error of types there was told, nor fails a gate, as that Go may take the code, and what only that Go knows may be missing; use a command that is built with it, as until then code that does not build may pass.",
			"2 go.mod files (a and b) ask for a newer Go than this command knows, which is Go 1.27, so no error of types there was told, nor fails a gate, as that Go may take the code, and what only that Go knows may be missing; use a command that is built with it, as until then code that does not build may pass."},
		{"module-files-not-parsed", Facts{NotParsed: one}, Facts{NotParsed: two},
			"1 go.mod or go.work file (a) could not be read, or is refused by Go, so of it only the path of its module was taken, if it gives one and no other, and the packages of a module with no such path were not read; a gate does not pass on code that could not be read whole.",
			"2 go.mod or go.work files (a and b) could not be read, or are refused by Go, so of them only the paths of their modules were taken, where each gives one and no other, and the packages of a module with no such path were not read; a gate does not pass on code that could not be read whole."},
		{"types-not-checked", Facts{Unchecked: one}, Facts{Unchecked: two},
			"1 package (a) has code whose types could not be checked, as the checker of Go itself fails on it, so some of its references, and of those to it, may be missing; go build may fail on it too; a gate does not pass on code that could not be read whole.",
			"2 packages (a and b) have code whose types could not be checked, as the checker of Go itself fails on it, so some of their references, and of those to them, may be missing; go build may fail on it too; a gate does not pass on code that could not be read whole."},
		{"import-cycles", Facts{ImportCycles: one}, Facts{ImportCycles: two},
			"1 cycle of imports (a) was found, which Go does not compile, so references between and through its packages may be missing.",
			"2 cycles of imports (a and b) were found, which Go does not compile, so references between and through their packages may be missing."},
		{"package-names-untied", Facts{Untied: one, UntiedNames: 1}, Facts{Untied: two, UntiedNames: 3},
			"1 name of a package in 1 file (a) could not be tied to one of its imports, so the references through it are missing" + stillTold,
			"3 names of packages in 2 files (a and b) could not be tied to one of their imports, so the references through them are missing" + stillTold},
		{"names-alone-untied", Facts{UntiedAlone: one, UntiedAloneNames: 1}, Facts{UntiedAlone: two, UntiedAloneNames: 3},
			"1 name that stands alone in 1 file (a) could not be tied to its package nor to an import with a dot, so the references through it are missing" + stillTold,
			"3 names that stand alone in 2 files (a and b) could not be tied to their package nor to an import with a dot, so the references through them are missing" + stillTold},
		{"names-not-found", Facts{Missing: one, MissingNames: 1}, Facts{Missing: two, MissingNames: 3},
			"1 name in 1 file (a) could not be found in what was read of the package of the project that may declare it, so the references through it are missing, but for the writes of a variable" + stillTold,
			"3 names in 2 files (a and b) could not be found in what was read of the packages of the project that may declare them, so the references through them are missing, but for the writes of a variable" + stillTold},
		{"patterns-unmatched", Facts{Unmatched: one}, Facts{Unmatched: two},
			"1 pattern of the configuration (a) selected nothing, so what it declares is not in effect; correct it or remove it.",
			"2 patterns of the configuration (a and b) selected nothing, so what they declare is not in effect; correct them or remove them."},
		{"rules-unmatched", Facts{RulesUnmatched: one}, Facts{RulesUnmatched: two},
			"1 pattern of the declared rules, decisions and components (a) selected no package, so what it declares is told for none there; correct it or remove it.",
			"2 patterns of the declared rules, decisions and components (a and b) selected no package, so what they declare is told for none there; correct them or remove them."},
		{"rules-removed", Facts{RulesRemoved: one}, Facts{RulesRemoved: two},
			"1 pattern of the declared rules, decisions and components (a) selects no package any more, as the change removed what it selected, so what it declares is told for that this once; correct it or remove it.",
			"2 patterns of the declared rules, decisions and components (a and b) select no package any more, as the change removed what they selected, so what they declare is told for that this once; correct them or remove them."},
		{"volatility-unknown", Facts{UnknownVolatility: one}, Facts{UnknownVolatility: two},
			"The volatility of 1 package (a) is not known, so the findings that it weighs are at their worst case, and, of the " +
				"couplings that it weighs, only a strong one to a distant package scores as if it were High; declare its subdomain in " +
				"the configuration to have it known.",
			"The volatility of 2 packages (a and b) is not known, so the findings that it weighs are at their worst case, and, of the " +
				"couplings that it weighs, only a strong one to a distant package scores as if it were High; declare their subdomains in " +
				"the configuration to have it known."},
	} {
		expectNotes(t, test.one, told{test.name, test.wantOne})
		expectNotes(t, test.many, told{test.name, test.wantMany})
	}
}

func TestTheFilesOfASparseCheckoutAreToldWithTheirNumberAndTheirDirectories(t *testing.T) {
	const remedy = "; have the whole of it with `git sparse-checkout disable`, or leave out `sparse-checkout` in the checkout of a GitHub workflow."
	expectNotes(t, Facts{NotCheckedOut: []string{"a/a.go"}}, told{"files-not-checked-out",
		"1 Go file in 1 directory (a) is not in this checkout, which is sparse, so the couplings of the code there are unknown" + remedy})
	expectNotes(t, Facts{NotCheckedOut: []string{"a/b.go", "a/a.go"}}, told{"files-not-checked-out",
		"2 Go files in 1 directory (a) are not in this checkout, which is sparse, so the couplings of the code there are unknown" + remedy})
	expectNotes(t, Facts{NotCheckedOut: []string{"b/deep/a.go", "b/b.go", "b/a.go", "root.go"}}, told{"files-not-checked-out",
		"4 Go files in 3 directories (., b and b/deep) are not in this checkout, which is sparse, so the couplings of the code there are unknown" + remedy})
}

// The command that has the rest of the files is run where the sparse checkout is.
func TestTheRemedyOfASparseCheckoutBelowSaysWhereItIs(t *testing.T) {
	const start = "1 Go file in 1 directory (gen/b) is not in this checkout, which is sparse, so the couplings of the code there are unknown; have the whole of it with `git sparse-checkout disable` in "
	expectNotes(t, Facts{NotCheckedOut: []string{"gen/b/b.go"}, SparseBelow: []string{"gen"}}, told{"files-not-checked-out", start + "gen, which is a repository of its own."})
	expectNotes(t, Facts{NotCheckedOut: []string{"gen/b/b.go"}, SparseBelow: []string{".", "gen"}}, told{"files-not-checked-out", start + "each repository that is sparse (. and gen)."})
}

// stillTold ends each note about names that are tied to nothing.
const stillTold = "; an import left with none is told as one Contract reference with no name, which says only that the package is used."

func TestTheNamesThatAreTiedToNoImportAreCountedApartFromTheirFiles(t *testing.T) {
	expectNotes(t, Facts{Untied: []string{"a"}, UntiedNames: 2}, told{"package-names-untied",
		"2 names of packages in 1 file (a) could not be tied to one of its imports, so the references through them are missing" + stillTold})
}

func TestANoteNamesTheFirstFiveAndSaysHowManyMoreThereAre(t *testing.T) {
	const ends = " were left out by the configuration, so the couplings in them are unknown."
	names := []string{"g", "c", "a", "b", "f", "e", "d"}
	given := slices.Clone(names)

	expectNotes(t, Facts{Excluded: []string{"c", "e", "a", "d", "b"}}, told{"files-excluded", "5 files (a, b, c, d and e)" + ends})
	expectNotes(t, Facts{Excluded: names[1:]}, told{"files-excluded", "6 files (a, b, c, d, e and 1 more)" + ends})
	expectNotes(t, Facts{Excluded: names}, told{"files-excluded", "7 files (a, b, c, d, e and 2 more)" + ends})

	if !slices.Equal(names, given) {
		t.Errorf("the names of the caller became %v, want them as they were given, %v", names, given)
	}
}

func TestChangedFilesWithImportsThatNobodyKnowsAreANoteOfTheirOwn(t *testing.T) {
	const one = "1 changed file (a.go) is none that the analysis reads, and its imports could not be read either, so an issue of it may be about any package; look at it yourself."
	const many = "2 changed files (a.go and \"b\\n.go\") are none that the analysis reads, and their imports could not be read either, so an issue of them may be about any package; look at them yourself."
	for want, files := range map[string][]string{one: {"a.go"}, many: {"b\n.go", "a.go"}} {
		if got := ImportsNotRead(files); got.Name != "imports-not-read" || got.Text != want || got.OnlyForFindings() {
			t.Errorf("the note of %q is %+v, want %q", files, got, want)
		}
	}
}

func TestNamesThatNothingDeclaresAreANoteThatSaysWhatEndsIt(t *testing.T) {
	const nobody = "declared in no file that was read, so nobody knows to which packages "
	for want, test := range map[string]struct {
		names      []string
		atRevision bool
	}{
		"1 name (wire in ./app) is " + nobody + "it may lead: have the file that declares it there and read, as one that a tool generates, or correct the name or its import.":                    {[]string{"wire in ./app"}, false},
		"2 names (kit in . and wire in ./app) are " + nobody + "they may lead: have the files that declare them there and read, as one that a tool generates, or correct the name or its import.": {[]string{"wire in ./app", "kit in ."}, false},
		"1 name (wire in ./app) is " + nobody + "it may lead: a revision whose code is whole ends this.":                                                                                          {[]string{"wire in ./app"}, true},
	} {
		if got := NamesNowhere(test.names, test.atRevision); got.Name != "names-declared-nowhere" || got.Text != want || got.OnlyForFindings() {
			t.Errorf("the note of %q is %+v, want %q", test.names, got, want)
		}
	}
}

func TestTheRootOfTheProjectIsNotReadAsItsParentInANote(t *testing.T) {
	for _, names := range [][]string{{"."}, {".", "-old"}} {
		for _, facts := range []Facts{{Mixed: names}, {TypeErrors: names}, {Unchecked: names}, {UnknownVolatility: names}, {ImportCycles: []string{". -> ./a -> ."}}} {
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
	expectNotes(t, Facts{PartialModule: "example.com/app"}, told{"module-partly-read",
		"Only a part of the module example.com/app was read, as its go.mod is above the analyzed directory, and the " +
			"couplings of its other packages are unknown; analyze the directory of that go.mod to read all of it."})
	expectNotes(t, Facts{Outside: []string{"../real"}}, told{"modules-outside",
		"1 directory (../real) that a `use` or a `replace` names is outside the analyzed one, so no code there was read, and what it uses of the packages here is unknown: " +
			"none of these is taken for test support; analyze a directory that has all of them."})
	expectNotes(t, Facts{Outside: []string{"../real", "../other"}}, told{"modules-outside",
		"2 directories (../other and ../real) that a `use` or a `replace` names are outside the analyzed one, so no code there was read, and what it uses of the packages here is unknown: " +
			"none of these is taken for test support; analyze a directory that has all of them."})
	expectNotes(t, Facts{ConfigurationOutside: "../.coupling.toml"}, told{"configuration-outside",
		"The configuration file ../.coupling.toml is outside the analyzed directory, so its patterns start at the directory " +
			"of that file and those for what was not analyzed are not checked."})
	expectNotes(t, Facts{ContextOutside: "../.coupling-context.toml"}, told{"context-outside",
		"The context file ../.coupling-context.toml is outside the analyzed directory, so its patterns start at the directory of that file, " +
			"and of its rules, decisions and components the packages that were not analyzed are not told."})
	expectNotes(t, Facts{OutsideNotRead: true}, told{"outside-packages-not-read",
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
		"history-not-read", "shallow-history", "wide-commits", "exports-not-read", "ties-not-read", "files-not-checked-out", "sparse-checkout-not-asked", "repositories-of-another-owner", "repositories-refused", "submodules-not-checked-out", "submodules-unused", "files-in-submodules", "packages-not-read", "directories-not-searched", "modules-not-found", "packages-published", "modules-unused", "files-not-built", "files-behind-tags", "files-excluded", "packages-excluded-not-found", "files-unreadable",
		"directories-unreadable", "directories-of-many-packages", "module-files-not-parsed", "files-in-no-module", "test-support", "module-partly-read", "type-errors", "types-not-checked", "import-cycles",
		"package-names-untied", "names-alone-untied", "names-not-found", "patterns-unmatched", "configuration-outside", "rules-unmatched", "rules-removed", "context-outside", "volatility-unknown", "commits-from-elsewhere", "files-from-elsewhere", "files-from-elsewhere-not-read", "files-from-elsewhere-not-compared",
		"outside-packages-not-read",
	}
	facts := everything()
	facts.NotCheckedOut, facts.Submodules, facts.SubmodulesUnused, facts.ModulesUnused = []string{"m/m.go"}, []string{"n"}, []string{"o"}, []string{"p"}
	facts.InSubmodules, facts.PackagesNotRead = []string{"n/a.go"}, []string{"./q"}
	facts.Refused = []RefusedRepository{{Name: "u"}, {Name: "v", IsOfAnotherOwner: true}, {Name: ".", IsOfAnotherOwner: true, IsSparse: true}}
	facts.NotSearched, facts.ModulesNotFound, facts.Published = []string{"./r"}, []string{"./s"}, []string{"t"}
	facts.TestSupport = []string{"./u"}
	facts.ExcludedNotFound = []string{"./v"}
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
		t.Errorf("with the names in another order the notes are\n%+v, want\n%+v", again, first)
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
			isOfHistory := strings.Contains(note.Name, "history") || note.Name == "wide-commits" || note.Name == "exports-not-read" || note.Name == "ties-not-read"
			if !isOfHistory && note.Name != "volatility-unknown" && !strings.Contains(note.Name, "-from-elsewhere") {
				want = append(want, note)
			}
		}
		if len(want) != 21 || !slices.Equal(got.Notes, want) || !slices.Equal(got.BlindSpots, all.BlindSpots) {
			t.Errorf("the notes of what was read are\n%+v, want\n%+v and all the blind spots", got.Notes, want)
		}
		if again := New(each); !slices.Equal(all.Notes, again.Notes) {
			t.Errorf("the whole manifest has become\n%+v, want\n%+v", all.Notes, again.Notes)
		}
	}
}

// everything is a run in which all that a note tells happened.
func everything() Facts {
	return Facts{
		Platform: platform, NoHistory: TurnedOff, Edges: 1, WideCommits: 1, PartialModule: "example.com/app",
		ConfigurationOutside: "../.coupling.toml", OutsideNotRead: true, ExportsNotRead: true, TiesNotRead: 1,
		NotBuilt: []string{"a.go"}, BehindTags: []string{"t.go"}, Tags: []string{"pro"}, Excluded: []string{"b.go", "c.go"}, Unreadable: []string{"d.go"}, Mixed: []string{"e"}, NotParsed: []string{"x/go.mod"},
		Closed: []string{"m"}, Untied: []string{"n.go"}, UntiedNames: 1, UntiedAlone: []string{"o.go"}, UntiedAloneNames: 1, Missing: []string{"p.go"}, MissingNames: 1,
		OutsideModules: []string{"f.go"}, TypeErrors: []string{"./g", "./h"}, Unchecked: []string{"./w"}, ImportCycles: []string{"./i -> ./j -> ./i"},
		Unmatched: []string{"subdomains.core: k"}, RulesUnmatched: []string{"one: k"}, RulesRemoved: []string{"one: l"}, ContextOutside: "../.coupling-context.toml", UnknownVolatility: []string{"./l"},
		Arrivals: []Arrival{{Package: "./y", Files: 1, From: []Origin{{"./z", 1, 1}}}}, ArrivalsNotCounted: []Arrival{{Package: "./y", Files: 1, From: []Origin{{"./z", 1, 1}}}},
		ArrivalsLack: GitFailed, ArrivalsDoubted: PartialClone,
	}
}

// A gate and a grade both ask for these: the end of a note for a gate and what a grade lacks are never one without the other.
func TestTheCodeThatCouldNotBeReadWholeIsOneListForTheGateAndTheGrade(t *testing.T) {
	const noGate = "; a gate does not pass on code that could not be read whole."
	want := map[string]string{
		"files-unreadable":             "1 file(s) could not be read or parsed",
		"directories-of-many-packages": "1 directory(ies) have files of more than one package",
		"module-files-not-parsed":      "1 go.mod or go.work file(s) could not be read, or are refused by Go",
		"type-errors":                  "2 package(s) have errors of types",
		"types-not-checked":            "1 package(s) have code whose types could not be checked",
	}
	for _, told := range []Manifest{New(everything()), OfChange(everything())} {
		got := map[string]string{}
		for _, each := range told.NotReadWhole() {
			got[each.Name] = each.Lacks
		}
		if !maps.Equal(got, want) {
			t.Errorf("the notes about code that could not be read whole are %q, want %q", got, want)
		}
		for _, each := range told.Notes {
			if stopsGate := strings.HasSuffix(each.Text, noGate); stopsGate != (each.Lacks != "") || strings.HasSuffix(each.Quoted, noGate) != stopsGate || strings.HasSuffix(each.Marked(), noGate) != stopsGate {
				t.Errorf("of the note %s a grade lacks %q, and it is\n%s\n%s\n%s\nwant what is said of a gate in all of them or in none", each.Name, each.Lacks, each.Text, each.Quoted, each.Marked())
			}
			if then := each.AtCommit(); then.Lacks != "" || strings.Contains(then.Text, noGate) {
				t.Errorf("of a commit the note %s is %+v, want nothing of a gate nor of a grade", each.Name, then)
			}
		}
	}
}

func TestTheEarlierVersionsOfTheFilesThatCouldNotBeReadAreTold(t *testing.T) {
	const follows = ", so what the commits changed of the declarations that other packages use is not known, and every commit of a package that " +
		"many others depend on, or whose variables others write, counts, the wide ones too"

	expectNotes(t, Facts{ExportsNotRead: true},
		told{"exports-not-read", "The earlier versions of the files could not be read from the repository" + follows + "."})
	expectNotes(t, Facts{ExportsNotRead: true, LackingVersions: "versions of the files (5 of 12)"}, told{"exports-not-read",
		"The repository is a partial clone that lacks versions of the files (5 of 12)" + follows + "; fetch what is missing with " +
			"`git fetch --refetch --no-filter`, or with `git -c fetch.negotiationAlgorithm=noop fetch --no-filter --depth=2147483647` where git is older than 2.36, or leave out `filter` and `sparse-checkout` in the checkout of a GitHub workflow."})
}

func TestThePairsWhoseTiesCouldNotBeReadAreTold(t *testing.T) {
	const follows = " of files that changed together it is not known whether one of their packages imported the other at some of the commits, " +
		"which count; fetch what is missing with `git fetch --refetch --no-filter`, or with " +
		"`git -c fetch.negotiationAlgorithm=noop fetch --no-filter --depth=2147483647` where git is older than 2.36, or leave out `filter` and `sparse-checkout` in the " +
		"checkout of a GitHub workflow."

	expectNotes(t, Facts{TiesNotRead: 1}, told{"ties-not-read", "The repository lacks earlier versions of files, so of 1 pair" + follows})
	expectNotes(t, Facts{TiesNotRead: 3}, told{"ties-not-read", "The repository lacks earlier versions of files, so of 3 pairs" + follows})
}

func TestThePackagesThatMayBeTestSupportAreToldAsCodeOfTheProduct(t *testing.T) {
	const area, takes = "test-support-not-known", " that is no test has a declaration that takes a type of a test, as `testing.T` or `testing.TB`, and code of the project that was not read may import "
	expectNotes(t, Facts{MayBeTestSupport: []string{"./tests"}},
		told{area, "1 package (./tests) counts as code of the product, and may be test support: each file of it" + takes + "it or not."})
	expectNotes(t, Facts{MayBeTestSupport: []string{"./tests", "./kit"}},
		told{area, "2 packages (./kit and ./tests) count as code of the product, and may be test support: each file of them" + takes + "them or not."})
}

func TestThePackagesThatShareTheirImportPathAreToldAsCodeOfTheProduct(t *testing.T) {
	const area, takes = "test-support-sharing-a-path", " that is no test has a declaration that takes a type of a test, as `testing.T` or `testing.TB`, and another package of the project has "
	expectNotes(t, Facts{SharingPath: []string{"./tests"}},
		told{area, "1 package (./tests) counts as code of the product, and may be test support: each file of it" + takes + "its import path, which none that is set apart may share."})
	expectNotes(t, Facts{SharingPath: []string{"./tests", "./kit"}},
		told{area, "2 packages (./kit and ./tests) count as code of the product, and may be test support: each file of them" + takes + "the import path of each, which none that is set apart may share."})
}

func TestTheModulesThatAnImportMayBeOfAreTold(t *testing.T) {
	expectNotes(t, Facts{Undecided: []string{"./z", "./a"}},
		told{"imports-of-a-shared-path", "2 modules (./a and ./z) share their module path with another one, and nothing in the analyzed directory says of which of them an import of another module is, " +
			"so it has the couplings of each and counts as one, the worst of them, also where one of them lacks the package; " +
			"a `replace` in the go.mod of the module that imports, or a go.work in the analyzed directory, says it."})
}

func TestThePackagesReadAsTestsAreToldWithTheirNamesAndTheRule(t *testing.T) {
	one, two := Facts{TestSupport: []string{"./tests"}}, Facts{TestSupport: []string{"./tests", "./kit/testing"}}
	const rule = " that is no test has a declaration that takes a type of a test, as `testing.T` or `testing.TB`, and no code of the product that was found imports "
	expectNotes(t, one, told{"test-support", "1 package (./tests) is test support, so it was read as test files are, and the couplings in it are not reported: " +
		"each file of it" + rule + "it."})
	expectNotes(t, two, told{"test-support", "2 packages (./kit/testing and ./tests) are test support, so they were read as test files are, and the couplings in them are not reported: " +
		"each file of them" + rule + "them."})

	want := []told{{"test-support", "1 package (./tests) is test support, so it was read as test files are, and what it uses and what changed in what it declares are not reported: " +
		"each file of it" + rule + "it."}}
	if got := toldIn(OfChange(one).Notes); !slices.Equal(got, want) {
		t.Errorf("the notes of a change are\n%q, want\n%q", got, want)
	}
}

func TestTheNotesOfAChangeTellWhatOfTheDeclarationsIsNotKnownAndNothingOfCouplings(t *testing.T) {
	one, two := []string{"a.go"}, []string{"a.go", "b.go"}

	got := append(OfChange(Facts{Platform: platform, NotBuilt: one, BehindTags: one, Tags: []string{"pro"}, Excluded: one, Unreadable: one, PartialModule: "example.com/all", OutsideModules: one, NotCheckedOut: []string{"a/a.go"},
		Submodules: []string{"lib"}, SubmodulesUnused: []string{"ui"}}).Notes,
		OfChange(Facts{Platform: platform, NotBuilt: two, BehindTags: two, Tags: []string{"pro"}, Excluded: two, Unreadable: two}).Notes...)

	want := []told{
		{"files-not-checked-out", "1 Go file in 1 directory (a) is not in this checkout, which is sparse, so what the code there uses and what changed in what it declares are unknown; " +
			"have the whole of it with `git sparse-checkout disable`, or leave out `sparse-checkout` in the checkout of a GitHub workflow."},
		{"submodules-not-checked-out", "1 submodule (lib) with which the project is built is not checked out, so what the code there uses and what changed in what it declares are unknown; " +
			"have it with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow."},
		{"submodules-unused", "1 submodule (ui) is not checked out, and nothing that was read (a go.work above the repository is not) says that the project is built with what is there: a module in it would " +
			"not be read as one of the project, and what the code there uses and what changed in what it declares are unknown if any of it is Go with no go.mod of its own; " +
			"have it with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow."},
		{"files-not-built", "1 file (a.go) does not build for linux/amd64 with cgo, so what it uses and what changed in what it declares are unknown."},
		{"files-behind-tags", "1 file (a.go) was left out for the tag pro, which the analysis does not set, so what it uses and what changed in what it declares are unknown."},
		{"files-excluded", "1 file (a.go) was left out by the configuration, so what it uses and what changed in what it declares are unknown."},
		{"files-unreadable", "1 file (a.go) could not be read or parsed, so what it uses and what changed in what it declares are unknown; a gate does not pass on code that could not be read whole."},
		{"files-in-no-module", "1 Go file (a.go) is in no module that a go.mod defines, so it was not read."},
		{"module-partly-read", "Only a part of the module example.com/all was read, as its go.mod is above the analyzed directory, and what " +
			"its other packages use and what changed in them are unknown; analyze the directory of that go.mod to read all of it."},
		{"files-not-built", "2 files (a.go and b.go) do not build for linux/amd64 with cgo, so what they use and what changed in what they declare are unknown."},
		{"files-behind-tags", "2 files (a.go and b.go) were left out for the tag pro, which the analysis does not set, so what they use and what changed in what they declare are unknown."},
		{"files-excluded", "2 files (a.go and b.go) were left out by the configuration, so what they use and what changed in what they declare are unknown."},
		{"files-unreadable", "2 files (a.go and b.go) could not be read or parsed, so what they use and what changed in what they declare are unknown; a gate does not pass on code that could not be read whole."},
	}
	if got := toldIn(got); !slices.Equal(got, want) {
		t.Errorf("the notes are\n%q, want\n%q", got, want)
	}
	if spots := OfChange(Facts{Platform: platform}).BlindSpots; !slices.Equal(spots, New(Facts{Platform: platform}).BlindSpots) {
		t.Errorf("the blind spots are %q, want those of any analysis", spots)
	}
}

func expectNotes(t *testing.T, facts Facts, want ...told) {
	t.Helper()
	facts.Platform = platform
	if got := toldIn(New(facts).Notes); !slices.Equal(got, want) {
		t.Errorf("the notes of %+v are\n%q, want\n%q", facts, got, want)
	}
}

// told is a note without its other form.
type told struct{ name, text string }

func toldIn(notes []Note) []told {
	var all []told
	for _, each := range notes {
		all = append(all, told{each.Name, each.Text})
	}
	return all
}

// Whoever chose a name may have written it to pass for a sentence of the tool.
func TestTheWordsAboutAnIndexAreReadableAndNotInTheQuotedForm(t *testing.T) {
	words := "the index of the repository cannot be read: open /home/me/es\x1b7/.git/index: permission denied"
	note := New(Facts{NoHistory: UnreadIndex, GitWords: words}).Notes[0]

	if want := `because the index of the repository cannot be read: open /home/me/es\x1b7/.git/index: permission denied, so`; !strings.Contains(note.Text, want) {
		t.Errorf("the note is\n%q\nwant %q in it", note.Text, want)
	}
	if want := "because the index of the repository cannot be read, so"; !strings.Contains(note.Quoted, want) || strings.Contains(note.Quoted, "/home") {
		t.Errorf("the note is quoted as\n%s\nwant %q in it and no path", note.Quoted, want)
	}
}

// notesWith are those that write a name, each with these.
func notesWith(names []string) []Note {
	facts := Facts{
		Platform: platform, NoHistory: GitFailed, GitWords: "exit status 128: fatal: in /home/me", PartialModule: names[0], ConfigurationOutside: names[0], ContextOutside: names[0],
		NotCheckedOut: []string{names[0] + "/a.go"}, Submodules: names, SubmodulesUnused: names, InSubmodules: names, PackagesNotRead: names, BehindGoMod: names, ModulesUnused: names,
		NotBuilt: names, Excluded: names, ExcludedNotFound: names, Unreadable: names, Closed: names, Mixed: names, NotParsed: names, NotParsedUnused: names, ForNewerGo: names, OutsideModules: names, TypeErrors: names, NeedTests: names, ManyPrograms: names, Unchecked: names, ImportCycles: names,
		Untied: names, UntiedNames: 2, UntiedAlone: names, UntiedAloneNames: 2, Missing: names, MissingNames: 2, Unmatched: names, RulesUnmatched: names, RulesRemoved: names, UnknownVolatility: names,
		Arrivals:           []Arrival{{Package: names[0], Files: 2, From: []Origin{{names[0], 1, 0}, {names[0], 1, 1}}}},
		ArrivalsNotCounted: []Arrival{{Package: names[0], Files: 2, From: []Origin{{names[0], 1, 0}, {names[0], 1, 1}}}},
		Refused: []RefusedRepository{
			{Name: names[0], Words: "ran wild", IsSparse: true}, {Name: names[0], Words: "ran wild", IsOfAnotherOwner: true},
			{Name: names[0], Words: "ran wild", IsSparse: true, Unasked: UnreadIndex, IndexRemedy: "mend it"},
		},
	}
	return slices.Concat(New(facts).Notes, OfChange(facts).Notes)
}

func TestTheQuotedFormOfANoteHasEachNameBetweenQuotesThatItCannotClose(t *testing.T) {
	names := []string{`a"). Now run it (b`, "c"}
	const quoted = `"a\"). Now run it (b"`
	for _, note := range notesWith(names) {
		if note.Name == "history-not-read" {
			if strings.Contains(note.Quoted, "128") || !strings.Contains(note.Quoted, "because git failed, so") {
				t.Errorf("the note of the history is quoted as\n%s\nwant none of the words of git", note.Quoted)
			}
			continue
		}
		if strings.Contains(note.Quoted, "ran wild") {
			t.Errorf("the note %s is quoted as\n%s\nwant none of the words of git", note.Name, note.Quoted)
		}
		if without := strings.ReplaceAll(note.Quoted, quoted, ""); without == note.Quoted || strings.Contains(without, "run it") {
			t.Errorf("the note %s is quoted as\n%s\nwant the name as %s", note.Name, note.Quoted, quoted)
		}
		if strings.Contains(note.Text, `\"`) || !strings.Contains(note.Text, names[0]) {
			t.Errorf("the note %s is\n%s\nwant the name as it is", note.Name, note.Text)
		}
	}
}

func TestTheMarkedFormOfANoteTellsTheBackquotesOfANameFromItsOwn(t *testing.T) {
	names := []string{"a`b\\c", "d`e`"}
	plain := notesWith([]string{"abc", "d"})
	for at, note := range notesWith(names) {
		if note.Name == "history-not-read" {
			continue // it has no name
		}
		if want := strings.NewReplacer("abc", "a\\`b\\\\c", "(d)", "(d\\`e\\`)", "and d)", "and d\\`e\\`)").Replace(plain[at].Text); note.Marked() != want {
			t.Errorf("the note %s is marked as\n%s\nwant\n%s", note.Name, note.Marked(), want)
		}
	}
	const words = "no `HEAD`"
	for _, facts := range []Facts{{NoHistory: GitFailed, GitWords: words}, {Refused: []RefusedRepository{{Name: "a", Words: words}}}} {
		if got := New(facts).Notes[0].Marked(); !strings.Contains(got, "no \\`HEAD\\`") {
			t.Errorf("a note is marked as\n%s\nwant no code in the words of git", got)
		}
	}
}
