package output

import (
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
