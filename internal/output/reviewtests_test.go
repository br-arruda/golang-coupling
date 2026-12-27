package output

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
)

func inShop(directory string) review.Neighbour {
	return review.Neighbour{ImportPath: "example.com/shop/" + directory, Directory: directory}
}

// reviewWithTests has a candidate of each reason and one thing in each list.
func reviewWithTests() Review {
	of := reviewWith(review.Package{})
	of.Tests = review.TestCandidates{
		Packages: []review.Candidate{
			{Neighbour: inShop("store"), Module: ".", Changed: true, Imports: []review.Neighbour{inShop("tax")}},
			{Neighbour: inShop("web"), Module: ".", Uses: []review.Used{{Neighbour: inShop("store"), Names: []string{"Open", "Store"}}, {Neighbour: inShop("tax"), Names: []string{"Rate"}}}},
			{Neighbour: inShop("e2e"), Module: ".", Imports: []review.Neighbour{inShop("store"), inShop("tax")}},
			{Neighbour: inShop("slow"), Module: ".", Imports: []review.Neighbour{inShop("store")}, NotBuilt: true},
			{Neighbour: inShop("tools/x y"), Module: "tools", Imports: []review.Neighbour{inShop("store")}, OutOfWorkspace: true},
		},
		Without: []review.Neighbour{inShop("tax")}, Unread: []review.Neighbour{inShop("lib")},
		Files: []review.TestFile{{Path: "store/a_test.go"}, {Path: "store/b_test.go", Change: review.Added}, {Path: "tax/tax_test.go", Change: review.Removed}},
	}
	return of
}

func TestTheCandidatesComeByTheirReasonWithTheCommandsThatRunThem(t *testing.T) {
	expect(t, reviewWithTests(), `
Tests to Run, as Candidates:
No test was run. A candidate is a package whose tests may cover the change, and is no proof that they do.
  Changed:
    - ./store
  Use a name that was removed or changed:
    - ./web (2 names of ./store, 1 name of ./tax)
  Their tests import a package that changed:
    - ./e2e (./store, ./tax)
    - ./slow (./store), whose test files need a tag or another platform, so no command below runs them
    - ./tools/x y (./store)
  To run all of them:
    go test ./store ./web ./e2e
    GOWORK=off go test -C tools './x y'
  Changed, with no test file in the directory, though tests elsewhere may cover them:
    - ./tax
  Changed, with test files that the checkout does not have or that the configuration leaves out:
    - ./lib
  Test files that changed:
    - store/a_test.go, changed
    - store/b_test.go, added
    - tax/tax_test.go, removed

Not Known:
`)
	got := onOneLine(t, written(t, ReviewJSON{Review: reviewWithTests()}))
	for _, want := range []string{
		`"test_candidates":{"note":"No test was run. A candidate is a package whose tests may cover the change, and is no proof that they do.","packages":[
			{"package":{"import_path":"example.com/shop/store","directory":"store"},"is_changed":true,"uses_changed_names":[],
				"tests_import_changed_packages":[{"import_path":"example.com/shop/tax","directory":"tax"}],"is_in_commands":true},
			{"package":{"import_path":"example.com/shop/web","directory":"web"},"is_changed":false,"uses_changed_names":[
				{"package":{"import_path":"example.com/shop/store","directory":"store"},"names":["Open","Store"]},
				{"package":{"import_path":"example.com/shop/tax","directory":"tax"},"names":["Rate"]}],"tests_import_changed_packages":[],"is_in_commands":true}`,
		`"commands":[{"arguments":["go","test","./store","./web","./e2e"]},{"environment":["GOWORK=off"],"arguments":["go","test","-C","tools","./x y"]}],
			"changed_with_no_test_file":[{"import_path":"example.com/shop/tax","directory":"tax"}],
			"changed_with_test_files_not_read":[{"import_path":"example.com/shop/lib","directory":"lib"}],
			"changed_test_files":[{"file":"store/a_test.go","change":"changed"},{"file":"store/b_test.go","change":"added"},{"file":"tax/tax_test.go","change":"removed"}]}`,
	} {
		if want = strings.NewReplacer("\n", "", "\t", "").Replace(want); !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
		}
	}
}

// reviewWithReached has besides those a package at each distance, of which the last cannot be run by a command of another module.
func reviewWithReached() Review {
	of := reviewWithTests()
	of.IsFollowed, of.Tests.Tested = true, 16
	of.Tests.Reached = []review.ReachedCandidate{
		{Candidate: review.Candidate{Neighbour: inShop("api"), Module: "."}, Steps: 1, MayUse: []review.Used{
			{Neighbour: inShop("store"), Names: []string{"Close", "Open"}}, {Neighbour: inShop("tax"), Names: []string{"Rate"}},
		}},
		{Candidate: review.Candidate{Neighbour: inShop("cmd"), Module: ".", NotBuilt: true}, Steps: 2, MayUse: []review.Used{{Neighbour: inShop("api"), Names: []string{"Run"}}}},
		{Candidate: review.Candidate{Neighbour: inShop("tools/y"), Module: "tools"}, Steps: 3, MayUse: []review.Used{{Neighbour: inShop("cmd"), Names: []string{"A", "B", "C", "D", "E", "F", "G"}}}},
	}
	return of
}

func TestWhatMayBehaveOtherwiseIsToldApartAndAfterTheOtherCandidates(t *testing.T) {
	const (
		title = "\n  Use a name that may behave otherwise, though it is as it was. They were reached by following the references from what changed in a package, " +
			"and no declaration that they use was found to have changed, so this is weaker evidence than that of the other candidates:\n"
		most = "With these the candidates are 8 of the 15 packages with tests, which is most of the project. The other candidates alone are a narrower list, " +
			"then come the nearest of these, and a change of fewer declarations may reach fewer packages."
	)
	of := reviewWithReached()

	expect(t, of, "\n  To run all of them:\n    go test ./store ./web ./e2e\n    GOWORK=off go test -C tools './x y'"+title+`    - ./api, 1 package away (Close, Open of ./store, Rate of ./tax)
    - ./cmd, 2 packages away (Run of ./api), whose test files need a tag or another platform, so no command below runs them
    - ./tools/y, 3 packages away (A, B, C, D, E and 2 more — see --all of ./cmd)
  To run these too:
    go test ./api
    go test -C tools ./y
  Changed, with no test file in the directory, though tests elsewhere may cover them:
`)
	if got := written(t, of); strings.Contains(got, "most of the project") {
		t.Errorf("the review is\n%s\nwant no word of most of the project, as half of it is not", got)
	}
	of.Tests.Tested = 15
	expect(t, of, "— see --all of ./cmd)\n  "+most+"\n  To run these too:\n")

	got := onOneLine(t, written(t, ReviewJSON{Review: of}))
	for _, want := range []string{
		`"may_behave_otherwise":{"notes":["They were reached by following the references from what changed in a package, and no declaration that they use was found to have changed,
			 so this is weaker evidence than that of the other candidates.","` + most + `"],"packages":[
			{"package":{"import_path":"example.com/shop/api","directory":"api"},"uses_a_name_that_may_behave_otherwise":[
				{"package":{"import_path":"example.com/shop/store","directory":"store"},"names":["Close","Open"]},
				{"package":{"import_path":"example.com/shop/tax","directory":"tax"},"names":["Rate"]}],"steps":1,"is_in_commands":true},
			{"package":{"import_path":"example.com/shop/cmd","directory":"cmd"},"uses_a_name_that_may_behave_otherwise":[
				{"package":{"import_path":"example.com/shop/api","directory":"api"},"names":["Run"]}],"steps":2,"is_in_commands":false},`,
		`"commands":[{"arguments":["go","test","./api"]},{"arguments":["go","test","-C","tools","./y"]}]}`,
	} {
		if want = strings.NewReplacer("\n", "", "\t", "").Replace(want); !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
		}
	}
}

// Who asserts an interface uses something that did change, so the words of the others are not said of it.
func TestWhoAssertsAnInterfaceWithOtherMethodsIsToldByThatReason(t *testing.T) {
	of := reviewWithReached()
	of.Tests.Tested = 16
	asserts := []review.Asserted{{Used: review.Used{Neighbour: inShop("store"), Names: []string{"Reader", "Writer"}}, By: []string{"Is"}}}
	of.Tests.Reached[0].Asserts, of.Tests.Reached[1].Asserts, of.Tests.Reached[1].MayUse = asserts, asserts, nil

	expect(t, of, `
  Assert an interface, or switch on one, whose methods are not as they were, so the same value may give another answer:
    - ./api, 1 package away (Is asserts Reader, Writer of ./store, Close, Open of ./store, Rate of ./tax)
    - ./cmd, 2 packages away (Is asserts Reader, Writer of ./store), whose test files need a tag or another platform, so no command below runs them
  Use a name that may behave otherwise, though it is as it was. They were reached`)
	const note = `"That is not so of an entry with asserts_an_interface_with_other_methods: it asserts an interface, or switches on one, whose methods are not as they were, so the same value may give another answer."]`
	for name, test := range map[string]struct{ got, want string }{
		"the document": {written(t, ReviewJSON{Review: of}), `"uses_a_name_that_may_behave_otherwise":[],"asserts_an_interface_with_other_methods":[
			{"package":{"import_path":"example.com/shop/store","directory":"store"},"names":["Reader","Writer"],"by":["Is"]}],"steps":2`},
		"the document for an agent": {written(t, Agent{Review: of}), `"asserts_an_interface_with_other_methods":{"cut":0,"entries":[
			{"directory":"store","names":{"cut":0,"entries":["Reader","Writer"]},"by":{"cut":0,"entries":["Is"]}}]},"steps":2`},
	} {
		got := onOneLine(t, test.got)
		for _, want := range []string{note, strings.NewReplacer("\n", "", "\t", "").Replace(test.want)} {
			if !strings.Contains(got, want) {
				t.Errorf("%s is\n%s\nwant in it\n%s", name, got, want)
			}
		}
		if count := strings.Count(got, `"asserts_an_interface_with_other_methods":`); count != 2 {
			t.Errorf("%s has the reason %d times, want it on the two that have it alone", name, count)
		}
	}
}

// What the review says of the packages of what changed is the same, byte by byte, with what was reached and without it.
func TestWhatMayBehaveOtherwiseChangesNothingOfTheOtherCandidates(t *testing.T) {
	without, with := reviewWithTests(), reviewWithReached()
	without.IsFollowed = true
	for name, write := range map[string]func(Review) string{
		"the text": func(of Review) string {
			text := written(t, of)
			before, after, _ := strings.Cut(text, "  Use a name that may behave otherwise")
			if _, rest, isThere := strings.Cut(after, "  Changed, with no test file"); isThere {
				return before + "  Changed, with no test file" + rest
			}
			return text
		},
		"the document":              func(of Review) string { return withoutReached(t, written(t, ReviewJSON{Review: of})) },
		"the document for an agent": func(of Review) string { return withoutReached(t, written(t, Agent{Review: of})) },
	} {
		if got, want := write(with), write(without); got != want {
			t.Errorf("%s has without what was reached\n%s\nwant\n%s", name, got, want)
		}
	}
}

// withoutReached is a document without the part of what was reached, which has to be there or not as a whole.
func withoutReached(t *testing.T, document string) string {
	t.Helper()
	var all map[string]any
	if err := json.Unmarshal([]byte(document), &all); err != nil {
		t.Fatal(err)
	}
	delete(all["test_candidates"].(map[string]any), "may_behave_otherwise")
	text, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestTheListOfWhatWasReachedIsCutAndItsCommandIsWhole(t *testing.T) {
	of := reviewWith(review.Package{})
	command := "go test"
	for i := range 7 {
		directory := "p" + strconv.Itoa(i)
		of.Tests.Reached = append(of.Tests.Reached, review.ReachedCandidate{
			Candidate: review.Candidate{Neighbour: inShop(directory), Module: "."}, Steps: 1, MayUse: []review.Used{{Neighbour: inShop("store"), Names: []string{"Open"}}},
		})
		command += " ./" + directory
	}
	of.Tests.Reached = append(of.Tests.Reached, review.ReachedCandidate{Candidate: review.Candidate{Neighbour: inShop("m\r/a"), Module: "."}, Steps: 2})
	of.Tests.Tested = 100

	expect(t, of, "Tests to Run, as Candidates:\nNo test was run.")
	expect(t, of, "    - ./p4, 1 package away (Open of ./store)\n    and 3 more — see --all\n  To run these too:\n    "+command+
		"\n  In neither command, as the name of the directory has a character that cannot be written in one:\n    - ")
	of.All = true
	expect(t, of, "    - ./p6, 1 package away (Open of ./store)\n    - ")
}

func TestAReviewSaysWhatIsNotFollowedOnlyWhereSomethingWasFollowed(t *testing.T) {
	of := reviewWithTests()
	if got := written(t, of); strings.Contains(got, limitOfFollowing) || !strings.Contains(got, "A package whose tests reach the change through other packages") {
		t.Errorf("the review is\n%s\nwant nothing of what was followed", got)
	}
	of.IsFollowed = true
	expect(t, of, "\n  "+limitOfFollowing+"\n  Of a test file only the imports were read, and whether git tells it as changed. A package whose tests alone reach the change through other packages")
}

func TestAReviewSaysThatNothingWasFollowedFromAFileThatWasNotCompared(t *testing.T) {
	const sentence = "\n  Nothing was followed from a changed file that was not compared, as a generated one, or that was not read whole: who uses what it declares is not told.\n"
	of := func(change func(*Review)) string {
		of := Review{Review: &review.Review{}}
		change(&of)
		return written(t, of)
	}
	left := func(reason review.Reason, file string) func(*Review) {
		return func(r *Review) { r.Unknown.NotCompared = []review.NotCompared{{Reason: reason, Files: []string{file}}} }
	}
	for name, test := range map[string]struct {
		change func(*Review)
		want   bool
	}{
		"a generated file":          {left(review.Generated, "store/gen.go"), true},
		"a file behind a tag":       {left(review.BehindTag, "store/slow.go"), true},
		"a file that was not whole": {func(r *Review) { r.Unknown.Broken = []review.Broken{{File: "store/b.go"}} }, true},
		"a document":                {left(review.NotGo, "README.md"), false},
		"a test":                    {left(review.Tests, "store/a_test.go"), false},
		"no file":                   {func(*Review) {}, false},
		"one beside what was compared": {func(r *Review) {
			left(review.Generated, "store/gen.go")(r)
			r.Packages = []review.Package{{Directory: "store"}}
		}, true},
	} {
		if got := of(test.change); strings.Count(got, sentence) != map[bool]int{true: 1}[test.want] {
			t.Errorf("with %s, the review is\n%s\nwant the sentence once: %t", name, got, test.want)
		}
	}
}

func TestTheListsOfTestsAreCutAndTheCommandIsWhole(t *testing.T) {
	of := reviewWith(review.Package{})
	of.Path, of.Directory = "../my shop/...", "../my shop/"
	command := "go test -C '../my shop'"
	for i := range 7 {
		directory := "p" + strconv.Itoa(i)
		of.Tests.Packages = append(of.Tests.Packages, review.Candidate{Neighbour: inShop(directory), Module: ".", Changed: true})
		command += " ./" + directory
	}

	of.Tests.Packages = append(of.Tests.Packages, review.Candidate{Neighbour: inShop("tools/x"), Module: "tools", Changed: true})

	expect(t, of, "    - ./p4\n    and 3 more — see --all\n  To run all of them:\n    "+command+"\n    go test -C '../my shop/tools' ./x\n")
	of.All = true
	expect(t, of, "    - ./p6\n    - ./tools/x\n  To run all of them:\n")
}

func TestAReviewSaysWhenNoCandidateWasFoundAndNothingWhenNoCodeChanged(t *testing.T) {
	of := reviewWith(review.Package{})
	if got := written(t, of); strings.Contains(got, "Tests to Run") || strings.Contains(got, limitOfTests) {
		t.Errorf("the review is\n%s\nwant nothing of tests", got)
	}
	of.Tests.Without = []review.Neighbour{inShop("tax")}
	expect(t, of, "\nTests to Run, as Candidates:\nNone in what was read.\n  Changed, with no test file in the directory, though")
	expect(t, of, "\n  "+limitOfTests+"\n")
}

func TestADirectoryOfTheProjectIsWrittenFromWhereTheCommandWasStarted(t *testing.T) {
	for _, test := range []struct{ analyzed, directory, want string }{
		{"", ".", "."}, {".", "store", "./store"}, {"./", ".", "."}, {"./", "store", "./store"},
		{"shop", ".", "shop"}, {"shop/", "store", "shop/store"}, {"../shop", "a/b", "../shop/a/b"},
		{"/", ".", "/"}, {"/", "store", "/store"},
	} {
		if got := (Review{Directory: test.analyzed}).fromHere(test.directory); got != test.want {
			t.Errorf("%s of the project at %q is written %q, want %q", test.directory, test.analyzed, got, test.want)
		}
	}
	if got := (Review{Directory: "."}).moduleFromHere("tools"); got != "tools" {
		t.Errorf("the module of tools is written %q, want it as it is", got)
	}
}
