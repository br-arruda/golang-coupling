package review_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

const shop = "example.com/shop/"

// groundsOf are those of a shop with the packages store, store/gen and web, in which nothing was left out, with a decision about store that has
// these triggers.
func groundsOf(triggers ...config.Trigger) review.Grounds {
	return review.Grounds{
		Decisions:  []config.Decision{{ID: "one", Packages: []string{"store"}, ReviewOn: triggers}},
		Selects:    func(of config.Decision, directory string) bool { return slices.Contains(of.Packages, directory) },
		Unseen:     func(config.Decision) []review.Missing { return nil },
		Packages:   []review.Neighbour{{ImportPath: shop + "store", Directory: "store"}, {ImportPath: shop + "store/gen", Directory: "store/gen"}, {ImportPath: shop + "web", Directory: "web"}},
		Comparison: &balance.Comparison{},
		Crossed:    func(func(string) bool) ([]review.Crossed, []string) { return nil, nil },
		Reach:      func(string) ([]string, bool) { return nil, false },
		Imports:    func(string) ([]string, bool) { return nil, true },
		Within:     func(manifest.Note, bool) *review.Within { return nil },
	}
}

func changedPackages(directories ...string) *review.Review {
	of := &review.Review{}
	for _, each := range directories {
		of.Packages = append(of.Packages, review.Package{
			ImportPath: shop + each, Directory: each, Declarations: []review.Declaration{{Name: "Load", Change: review.Inside}},
		})
	}
	return of
}

func decidedBy(of *review.Review, on review.Grounds) *review.Decided {
	of.Decided = &review.Decided{}
	of.Decide(on)
	return of.Decided
}

func issueOf(kind balance.Kind, source, target string) balance.Issue {
	return balance.Issue{Kind: kind, Severity: balance.Low, Source: shop + source, Target: shop + target}
}

// answered writes the answers in short, one for each decision and then what of the others is told.
func answered(of *review.Decided) string {
	var lines []string
	for _, each := range of.Told {
		line := each.ID + " " + string(each.Answer)
		for _, fired := range each.Fired {
			line += fmt.Sprintf("; %s by %d", fired.Trigger, len(fired.Packages)+len(fired.Issues)+len(fired.Crossed))
		}
		for _, missing := range each.Missing {
			line += fmt.Sprintf("; %v not for %s", missing.Triggers, missing.Why)
			if missing.Reason != "" {
				line += " " + string(missing.Reason)
			}
			for _, name := range missing.Names {
				line += " " + name
			}
		}
		if len(each.Checked) > 0 {
			line += fmt.Sprintf("; checked %v", each.Checked)
		}
		lines = append(lines, line)
	}
	if of.Others > 0 {
		lines = append(lines, fmt.Sprintf("%d others, %d not known", of.Others, of.OthersNotKnown))
	}
	return strings.Join(lines, "\n")
}

func expectTold(t *testing.T, of *review.Decided, want string) {
	t.Helper()
	if got := answered(of); got != want {
		t.Errorf("the answers are\n%s\nwant\n%s", got, want)
	}
}

func TestADecisionComesBackWhenATriggerOfItsFired(t *testing.T) {
	issues := &balance.Comparison{
		New:      []balance.Issue{issueOf(balance.GlobalComplexity, "web", "store"), issueOf(balance.GlobalComplexity, "web", "api")},
		Worsened: []balance.Change{{Issue: issueOf(balance.GodPackage, "store", "")}},
	}
	for name, test := range map[string]struct {
		of         *review.Review
		comparison *balance.Comparison
		triggers   []config.Trigger
		want       string
	}{
		"by a package that changed":                           {changedPackages("store", "web"), &balance.Comparison{}, config.Triggers[:3], "one to-review; changed by 1; checked [new-issue worsened-issue]"},
		"by an issue at either end, also with no change":      {&review.Review{}, issues, config.Triggers[:3], "one to-review; new-issue by 1; worsened-issue by 1; checked [changed]"},
		"and not by a trigger that it does not have":          {changedPackages("store"), issues, []config.Trigger{config.WorsenedIssue}, "one to-review; worsened-issue by 1"},
		"kept, as its trigger was checked and nothing did it": {changedPackages("store"), &balance.Comparison{}, []config.Trigger{config.NewIssue}, "one kept; checked [new-issue]"},
		"one that the change does not touch is only counted":  {changedPackages("web"), &balance.Comparison{}, config.Triggers[:3], "1 others, 0 not known"},
	} {
		t.Run(name, func(t *testing.T) {
			on := groundsOf(test.triggers...)
			on.Comparison = test.comparison

			expectTold(t, decidedBy(test.of, on), test.want)
		})
	}
}

func TestADecisionIsNeverKeptForAFileThatWasNotCompared(t *testing.T) {
	notCompared := func(reason review.Reason, file string) review.Unknown {
		return review.Unknown{NotCompared: []review.NotCompared{{Reason: reason, Files: []string{file, "web/other.go"}}}}
	}
	const checkedIssues = "; checked [new-issue worsened-issue]"
	for name, test := range map[string]struct {
		unknown review.Unknown
		want    string
	}{
		"a generated one":             {notCompared(review.Generated, "store/gen.go"), "one not-known; [changed] not for files-not-compared generated store/gen.go" + checkedIssues},
		"one that is not Go":          {notCompared(review.NotGo, "store/schema.sql"), "one not-known; [changed] not for files-not-compared not-go store/schema.sql" + checkedIssues},
		"one for another platform":    {notCompared(review.NotBuilt, "store/w_windows.go"), "one not-known; [changed new-issue worsened-issue] not for files-not-compared other-platform store/w_windows.go"},
		"a submodule with a package":  {notCompared(review.Submodules, "store"), "one not-known; [changed new-issue worsened-issue] not for files-not-compared submodule store"},
		"one that does not parse":     {review.Unknown{Broken: []review.Broken{{File: "store/a.go"}, {File: "store/a.go", AtRevision: true}}}, "one not-known; [changed] not for files-not-read-whole store/a.go" + checkedIssues},
		"one with no earlier version": {review.Unknown{Unversioned: []review.NotCompared{{Reason: review.Ignored, Files: []string{"store/g.go"}}}}, "one not-known; [changed new-issue worsened-issue] not for files-with-no-earlier-version ignored store/g.go"},
		"nor is a test with none":     {review.Unknown{Unversioned: []review.NotCompared{{Reason: review.Ignored, Files: []string{"store/g_test.go"}}}}, "1 others, 0 not known"},
		"a test is no such file":      {notCompared(review.Tests, "store/a_test.go"), "1 others, 0 not known"},
		"nor what a test reads":       {notCompared(review.NotGo, "store/testdata/a.json"), "1 others, 0 not known"},
		"nor one of another place":    {notCompared(review.NotGo, "store/docs/a.md"), "1 others, 0 not known"},
	} {
		t.Run(name, func(t *testing.T) {
			on := groundsOf(config.Triggers[:3]...)
			if name == "nor what a test reads" {
				on.Selects = func(_ config.Decision, directory string) bool { return strings.HasPrefix(directory, "store") }
			}

			expectTold(t, decidedBy(&review.Review{Unknown: test.unknown}, on), test.want)
		})
	}
}

// An issue has two ends, and the file has the one that refers to the other.
func TestADecisionIsNeverKeptForAFileThatImportsItsPackageAndWasNotRead(t *testing.T) {
	const kept, both = "one kept; checked [new-issue worsened-issue]", "one not-known; [new-issue worsened-issue] not for "
	for name, test := range map[string]struct {
		file    string
		reason  review.Reason
		imports []string
		isRead  bool
		want    string
	}{
		"for another platform":           {"web/w_windows.go", review.NotBuilt, []string{"web", "store"}, true, both + "importers-not-compared other-platform web/w_windows.go"},
		"with no earlier version":        {"web/g.go", review.Ignored, []string{"store"}, true, both + "importers-with-no-earlier-version ignored web/g.go"},
		"of other packages":              {"web/w_windows.go", review.NotBuilt, []string{"store/gen"}, true, kept},
		"with imports that nobody knows": {"web/w_windows.go", review.NotBuilt, nil, false, both + "issues-not-compared-whole"},
		"that was read":                  {"web/g.go", review.Generated, []string{"store"}, true, kept},
		"of the tests":                   {"web/w_test.go", review.NotBuilt, []string{"store"}, true, kept},
		"that is told as its own":        {"store/w_windows.go", review.NotBuilt, []string{"store"}, true, both + "files-not-compared other-platform store/w_windows.go"},
	} {
		on := groundsOf(config.NewIssue, config.WorsenedIssue)
		on.Imports = func(file string) ([]string, bool) {
			if file != test.file {
				t.Errorf("the imports of %s were asked for, want those of %s", file, test.file)
			}
			return test.imports, test.isRead
		}
		of := changedPackages("store")
		if left := []review.NotCompared{{Reason: test.reason, Files: []string{test.file}}}; test.reason == review.Ignored {
			of.Unknown.Unversioned = left
		} else {
			of.Unknown.NotCompared = left
		}

		if got := answered(decidedBy(of, on)); got != test.want {
			t.Errorf("with a file %s the answer is %q, want %q", name, got, test.want)
		}

		// Nothing of the package changed, and its decision is only counted.
		of.Packages = nil
		want := map[bool]string{true: "1 others, 0 not known", false: "1 others, 1 not known"}[test.want == kept]
		if got := answered(decidedBy(of, on)); test.want != both+"files-not-compared other-platform store/w_windows.go" && got != want {
			t.Errorf("with a file %s and no change of the package it is told %q, want %q", name, got, want)
		}
	}
}

// The submodule is in the directory of a package of the decision, and is no file of it.
func TestASubmoduleBesideAPackageOfTheDecisionIsAnImporterAsAnyOther(t *testing.T) {
	on := groundsOf(config.NewIssue)
	on.Decisions[0].Packages = []string{"store", "web"}
	on.Imports = func(string) ([]string, bool) { return []string{"web"}, true }
	of := changedPackages("web")
	of.Unknown.NotCompared = []review.NotCompared{{Reason: review.Submodules, Files: []string{"store/sub"}}}

	expectTold(t, decidedBy(of, on), "one not-known; [new-issue] not for importers-not-compared submodule store/sub")
}

// A person sees why a decision that is kept is there at all.
func TestADecisionTellsTheChangedFilesThatDoNotBringItBack(t *testing.T) {
	of := &review.Review{Unknown: review.Unknown{NotCompared: []review.NotCompared{{Reason: review.Generated, Files: []string{"store/gen.go"}}, {Reason: review.NotGo, Files: []string{"store/rates.csv"}}}}}

	for _, triggers := range [][]config.Trigger{{config.NewIssue}, {config.Changed}} {
		told := decidedBy(of, groundsOf(triggers...)).Told[0]
		var files []string
		for _, each := range told.Uncompared {
			files = append(files, string(each.Reason)+" "+strings.Join(each.Names, " "))
		}
		want := []string{"generated store/gen.go", "not-go store/rates.csv"}
		if triggers[0] == config.Changed { // it is not known for them
			want = nil
		}
		if !slices.Equal(files, want) {
			t.Errorf("a decision with %v tells of the files %q, want %q", triggers, files, want)
		}
	}
}

// What a person sees first is why the decision came back, and what else could not be checked is there too.
func TestWhatWasNotCheckedIsToldBesideWhatFired(t *testing.T) {
	of := changedPackages("store")
	of.Unknown.NotCompared = []review.NotCompared{{Reason: review.NotBuilt, Files: []string{"store/w_windows.go"}}}

	expectTold(t, decidedBy(of, groundsOf(config.Triggers[:3]...)), "one to-review; changed by 1; [new-issue worsened-issue] not for files-not-compared other-platform store/w_windows.go")
}

func TestADecisionIsNeverKeptForIssuesThatCouldNotBeCompared(t *testing.T) {
	none := []manifest.Note{}
	note := func(name string) []manifest.Note { return []manifest.Note{{Name: name, Text: "A sentence."}} }
	const both, worse = "one not-known; [new-issue worsened-issue] not for issues-not-compared-whole; checked [changed]",
		"one not-known; [worsened-issue] not for issues-not-compared-whole; checked [changed new-issue]"
	const kept = "one kept; checked [changed new-issue worsened-issue]"
	for name, test := range map[string]struct {
		now, then []manifest.Note
		want      string
		gaps      int
	}{
		"nothing is missing":                          {none, none, kept, 0},
		"the history of now is cut":                   {note("shallow-history"), note("shallow-history"), both, 1},
		"the one of the revision is":                  {none, note("shallow-history"), both, 1},
		"there is no history":                         {note("history-not-read"), none, both, 1},
		"the history says nothing of the packages":    {note("mostly-wide-history"), none, both, 1},
		"code of now does not parse":                  {note("files-unreadable"), none, both, 1},
		"code of the revision does not":               {none, note("files-unreadable"), worse, 1},
		"a package was not read":                      {note("packages-not-read"), none, both, 1},
		"a note that nobody has seen yet":             {note("something-new"), none, both, 1},
		"what is not built is told by the review":     {note("files-not-built"), note("files-behind-tags"), kept, 0},
		"two things at once are told once, and whole": {note("files-unreadable"), note("type-errors"), both, 2},
	} {
		t.Run(name, func(t *testing.T) {
			on := groundsOf(config.Triggers[:3]...)
			on.Now, on.Then = test.now, test.then
			of := changedPackages("web")
			got := decidedBy(of, on)
			if len(got.Gaps) != test.gaps {
				t.Errorf("the gaps are %+v, want %d", got.Gaps, test.gaps)
			}
			if want := map[bool]string{true: "1 others, 0 not known", false: "1 others, 1 not known"}[test.want == kept]; answered(got) != want {
				t.Errorf("of a decision that is not touched it is told %q, want %q", answered(got), want)
			}

			// The same with a package that changed, of a decision that no change of a package brings back.
			on.Decisions[0].ReviewOn = []config.Trigger{config.NewIssue, config.WorsenedIssue}
			want := strings.ReplaceAll(strings.ReplaceAll(test.want, "; checked [changed]", ""), "checked [changed ", "checked [")
			expectTold(t, decidedBy(changedPackages("store"), on), want)
		})
	}
}

// A note that names packages says nothing of the decisions on others.
func TestANoteOfSomePackagesBearsOnlyOnTheDecisionsThatTheyMayReach(t *testing.T) {
	const both, worse = "[new-issue worsened-issue cross-team] not for references-not-found-whole type-errors", "[worsened-issue cross-team] not for references-not-found-whole type-errors"
	const kept = "one kept; checked [new-issue worsened-issue cross-team]"
	for name, test := range map[string]struct {
		about     string
		now, then []string // the packages of the note on each side
		want      string
	}{
		"the package itself":                      {"store", []string{"store"}, nil, "one not-known; " + both + " store"},
		"one that it reaches":                     {"store/gen", []string{"store"}, nil, "one not-known; " + both + " store"},
		"another":                                 {"web", []string{"store"}, nil, kept},
		"at the revision alone":                   {"store", nil, []string{"store"}, "one not-known; " + worse + " store; checked [new-issue]"},
		"on both sides, told once":                {"store", []string{"store"}, []string{"store"}, "one not-known; " + both + " store"},
		"another package at the revision":         {"store", []string{"web"}, []string{"store"}, "one not-known; " + worse + " store; checked [new-issue]"},
		"another package at the revision, of web": {"web", []string{"web"}, []string{"store"}, "one not-known; " + both + " web"},
	} {
		t.Run(name, func(t *testing.T) {
			on := groundsOf(config.NewIssue, config.WorsenedIssue, config.CrossTeam)
			on.Decisions[0].Packages = []string{test.about}
			on.Crossed = func(func(string) bool) ([]review.Crossed, []string) { return nil, nil }
			if test.now != nil {
				on.Now = []manifest.Note{{Name: "type-errors"}}
			}
			if test.then != nil {
				on.Then = []manifest.Note{{Name: "type-errors"}}
			}
			on.Within = func(note manifest.Note, atRevision bool) *review.Within {
				of := map[bool][]string{false: test.now, true: test.then}[atRevision]
				return &review.Within{Packages: of, Reach: append(slices.Clone(of), map[string][]string{"store": {"store/gen"}}[of[0]]...)}
			}
			got := decidedBy(changedPackages(test.about), on)

			expectTold(t, got, test.want)
			if len(got.Gaps) != 0 {
				t.Errorf("%+v is told for every decision", got.Gaps)
			}
		})
	}
}

// Of a decision that the change does not touch it is told what was missing for it, and not what was missing for every one.
func TestWhatWasMissingForTheDecisionsThatAreOnlyCountedIsTold(t *testing.T) {
	on := groundsOf()
	both, worse := []config.Trigger{config.NewIssue, config.WorsenedIssue}, []config.Trigger{config.WorsenedIssue}
	on.Decisions = []config.Decision{
		{ID: "store", Packages: []string{"store"}, ReviewOn: both}, {ID: "far", Packages: []string{"far"}, ReviewOn: both},
		{ID: "gen", Packages: []string{"store/gen"}, ReviewOn: both}, {ID: "worse", Packages: []string{"store"}, ReviewOn: worse},
		{ID: "touched", Packages: []string{"web", "store"}, ReviewOn: both},
	}
	on.Now = []manifest.Note{{Name: "type-errors"}}
	on.Within = func(note manifest.Note, _ bool) *review.Within {
		if note.Name != "type-errors" {
			return nil
		}
		return &review.Within{Packages: []string{"tools"}, Reach: []string{"tools", "store", "store/gen"}}
	}
	missing := func(triggers []config.Trigger) review.Missing {
		return review.Missing{Triggers: triggers, Why: review.ReferencesNotWhole, Reason: "type-errors", Names: []string{"tools"}}
	}
	want := []review.MissingOfOthers{{Missing: missing(both), Decisions: []string{"store", "gen"}}, {Missing: missing(worse), Decisions: []string{"worse"}}}

	got := decidedBy(changedPackages("web"), on)
	if !reflect.DeepEqual(got.OthersMissing, want) || got.Others != 4 || got.OthersNotKnown != 3 {
		t.Errorf("of %d others, %d not known, it is told %+v, want 4, 3 and %+v", got.Others, got.OthersNotKnown, got.OthersMissing, want)
	}

	on.Now = append(on.Now, manifest.Note{Name: "files-unreadable"})
	if got = decidedBy(changedPackages("web"), on); !reflect.DeepEqual(got.OthersMissing, want) || got.OthersNotKnown != 4 {
		t.Errorf("with a note for every decision %d are not known, and it is told %+v, want 4 and %+v", got.OthersNotKnown, got.OthersMissing, want)
	}
}

func TestWithNoComparisonNoIssueTriggerIsChecked(t *testing.T) {
	on := groundsOf(config.NewIssue)
	on.Comparison = nil

	got := decidedBy(changedPackages("store"), on)

	expectTold(t, got, "one not-known; [new-issue] not for issues-not-compared-whole")
	if len(got.Gaps) != 1 || got.Gaps[0].Note.Name != "" {
		t.Errorf("the gaps are %+v, want the one that has no note", got.Gaps)
	}
}

// crossedIn is a use of other owners of a name of store by web, for the decisions about either.
func crossedIn(is func(directory string) bool) ([]review.Crossed, []string) {
	if !is("store") && !is("web") {
		return nil, nil
	}
	return []review.Crossed{{Name: "Load", Directory: "store", Others: []review.Owned{{Owners: []string{"@b"}, Packages: []review.Neighbour{{Directory: "web"}}}}}}, nil
}

func TestADecisionComesBackWhenAChangedNameCrossesToOtherOwners(t *testing.T) {
	none := func(func(string) bool) ([]review.Crossed, []string) { return nil, nil }
	unknown := func(func(string) bool) ([]review.Crossed, []string) { return nil, []string{"store/s.go"} }
	left := func(file string, reason review.Reason) review.Unknown {
		return review.Unknown{NotCompared: []review.NotCompared{{Reason: reason, Files: []string{file}}}}
	}
	const checked = "one kept; checked [cross-team]"
	for name, test := range map[string]struct {
		about   string // the package of the decision
		crossed func(func(string) bool) ([]review.Crossed, []string)
		unknown review.Unknown
		note    string
		want    string
	}{
		"of the package with the name":           {"store", crossedIn, review.Unknown{}, "", "one to-review; cross-team by 1"},
		"of the package that uses it":            {"web", crossedIn, review.Unknown{}, "", "one to-review; cross-team by 1"},
		"of another package":                     {"store/gen", crossedIn, review.Unknown{}, "", "1 others, 0 not known"},
		"no use of others":                       {"store", none, review.Unknown{}, "", checked},
		"owners that are not known":              {"store", unknown, review.Unknown{}, "", "one not-known; [cross-team] not for owners-not-known store/s.go"},
		"code that was not read whole":           {"store", none, review.Unknown{}, "files-unreadable", "one not-known; [cross-team] not for uses-not-found-whole"},
		"a history that is cut has no owner":     {"store", none, review.Unknown{}, "shallow-history", checked},
		"a generated file of the package":        {"store", none, left("store/g.go", review.Generated), "", "one not-known; [cross-team] not for files-not-compared generated store/g.go"},
		"one of another package":                 {"store", none, left("web/g.go", review.Generated), "", "one not-known; [cross-team] not for files-not-compared generated web/g.go"},
		"one that has nothing to do with it":     {"store", none, left("far/g.go", review.Generated), "", checked},
		"one of a user of it":                    {"store/gen", none, left("near/g.go", review.Generated), "", "1 others, 1 not known"},
		"a file that is not Go declares no name": {"store", none, left("store/schema.sql", review.NotGo), "", checked},
		"nor does a test for others":             {"store", none, left("store/a_test.go", review.Tests), "", checked},
	} {
		t.Run(name, func(t *testing.T) {
			on := groundsOf(config.CrossTeam)
			on.Decisions[0].Packages, on.Crossed = []string{test.about}, test.crossed
			if test.note != "" {
				on.Now = []manifest.Note{{Name: test.note}}
			}
			on.Reach = func(file string) ([]string, bool) {
				reach := map[string][]string{"far/g.go": {"far", "api"}, "near/g.go": {"near", "store/gen"}}[file]
				return reach, reach != nil
			}
			of := changedPackages("store")
			of.Unknown = test.unknown

			expectTold(t, decidedBy(of, on), test.want)
		})
	}
}

// A use through a type from outside is never found, so a decision for which none was found says so, and no other does.
func TestADecisionWithNoUseOfOthersSaysWhatIsNeverFound(t *testing.T) {
	crossed := func(func(string) bool) ([]review.Crossed, []string) { return []review.Crossed{{Name: "Load"}}, nil }
	for name, test := range map[string]struct {
		triggers []config.Trigger
		crossed  func(func(string) bool) ([]review.Crossed, []string)
		outside  bool
		want     bool
	}{
		"checked":                       {ofOthers, nil, true, true},
		"with no package from outside":  {ofOthers, nil, false, false},
		"a use was found":               {ofOthers, crossed, true, false},
		"a decision on the issues only": {config.Triggers[1:3], nil, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			on := groundsOf(test.triggers...)
			on.ThroughOutside = test.outside
			if test.crossed != nil {
				on.Crossed = test.crossed
			}
			if got := decidedBy(changedPackages("store"), on).Told[0]; got.MissesThroughOutside != test.want {
				t.Errorf("the decision is %+v, want it to say so: %t", got, test.want)
			}
		})
	}
}

var ofOthers = []config.Trigger{config.CrossTeam}

func TestWithNoOwnersTheTriggerOfOthersIsNotCheckedForAnyDecision(t *testing.T) {
	on := groundsOf(config.CrossTeam)
	on.Comparison, on.NoOwners = nil, &manifest.Note{Name: "owners-not-declared", Text: "No file says it."}

	got := decidedBy(changedPackages("store"), on)

	expectTold(t, got, "one not-known; [cross-team] not for uses-not-found-whole")
	if len(got.Gaps) != 1 || got.Gaps[0].Note != *on.NoOwners {
		t.Errorf("the gaps are %+v, want the one of the owners", got.Gaps)
	}
}

func TestAnIssueThatWasSetAsideIsToldOfItsDecisionAlone(t *testing.T) {
	on := groundsOf(config.Triggers[:3]...)
	on.Decisions = append(on.Decisions, config.Decision{ID: "two", Packages: []string{"web"}, ReviewOn: config.Triggers[1:3]})
	on.Comparison.NotCompared = []balance.Issue{issueOf(balance.HiddenCoupling, "store", "api")}

	expectTold(t, decidedBy(changedPackages("store", "web"), on),
		"one to-review; changed by 1; [new-issue worsened-issue] not for issues-not-compared\ntwo kept; checked [new-issue worsened-issue]")
}

// The pattern that selects nothing may be the one of the package that changed under another name.
func TestADecisionWithAPatternThatStandsForNothingIsNeverKept(t *testing.T) {
	on := groundsOf(config.NewIssue)
	on.Unseen = func(config.Decision) []review.Missing {
		return []review.Missing{{Triggers: config.Triggers[:3], Why: review.PatternSelectsNone, Names: []string{"gone"}}}
	}

	expectTold(t, decidedBy(changedPackages("store"), on), "one not-known; [new-issue] not for pattern-selects-no-package gone")
	expectTold(t, decidedBy(changedPackages("web"), on), "1 others, 1 not known")
}

func TestTheDecisionsToReviewComeFirstAndThenTheOrderOfTheFile(t *testing.T) {
	on := groundsOf()
	on.Decisions = nil
	for _, each := range []struct {
		id, directory string
		trigger       config.Trigger
	}{{"kept", "web", config.NewIssue}, {"later", "store", config.Changed}, {"unknown", "api", config.Changed}, {"last", "web", config.Changed}} {
		on.Decisions = append(on.Decisions, config.Decision{ID: each.id, Packages: []string{each.directory}, ReviewOn: []config.Trigger{each.trigger}})
	}
	of := changedPackages("store", "web")
	of.Unknown.NotCompared = []review.NotCompared{{Reason: review.Generated, Files: []string{"api/gen.go"}}}

	var ids []string
	for _, each := range decidedBy(of, on).Told {
		ids = append(ids, each.ID)
	}
	if want := []string{"later", "last", "unknown", "kept"}; !slices.Equal(ids, want) {
		t.Errorf("the order is %q, want %q", ids, want)
	}
}
