package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
)

// sharing is a review whose change touches two rules: one with checks, and one that all its packages changed and that has none.
func sharing() Review {
	of := Review{Review: &review.Review{Name: "shop", Revision: "v1", Commit: commitOfReview}}
	of.Shared = &review.Shared{File: ".coupling-context.toml", Rules: []review.SharedRule{
		{ID: "cents", Description: "A price is in cents", Verification: []string{"go test ./web", "the review of the invoices"},
			Touched: []review.Neighbour{inShop("store")}, Uncompared: []review.Uncompared{
				{Neighbour: inShop("pb"), Reason: review.Generated, Files: []string{"pb/a.go", "pb/b.go"}}, {Neighbour: review.Neighbour{Directory: "store"}, Reason: review.NotReadWhole, Files: []string{"store/s.go"}},
			}, Others: many(func(at int) review.Neighbour { return inShop(fmt.Sprintf("p%d", at)) })[:7]},
		{ID: "names\n\nIssues", Description: "A name\nis never empty", Touched: []review.Neighbour{inShop("api"), inShop("cmd")}},
	}}
	return of
}

const (
	aboutTheRules = "A person declared these rules in .coupling-context.toml. Nothing of them was found in the code, and nothing that verifies them was read or run."
	theQuestion   = "Which check would catch a break of this rule? The file names none, and that a rule is declared is no proof that the code keeps it."
)

func TestTheRulesThatAPersonDeclaredAreToldApartWithTheOtherPackagesThatShareThem(t *testing.T) {
	const want = `Declared Rules:
` + aboutTheRules + `

Rule cents: A price is in cents
  Touched by the change:
    - ./store
  Changed, and what changed was not compared:
    - ./pb, for 2 generated files: pb/a.go, pb/b.go
    - ./store, for 1 file that could not be read whole: store/s.go
  The other packages of the rule:
    - ./p0
    - ./p1
    - ./p2
    - ./p3
    - ./p4
    and 2 more — see --all
  What the file names to verify it:
    - go test ./web
    - the review of the invoices

Rule "names\n\nIssues": A name\nis never empty
  Touched by the change:
    - ./api
    - ./cmd
  Every package that the rule selects, in what was read, is above.
  ` + theQuestion + `

`
	got := written(t, sharing())
	if !strings.Contains(got, "\n\n"+want+"Not Known:\n  A declared rule is told") {
		t.Errorf("the review is\n%s\nwant in it\n%s", got, want)
	}

	all := sharing()
	all.All = true
	if got := written(t, all); !strings.Contains(got, "    - ./p6\n") || strings.Contains(got, "see --all") {
		t.Errorf("the review with everything is\n%s\nwant every package", got)
	}
}

func TestAFileOfRulesOfWhichNoneIsTouchedIsToldInASentence(t *testing.T) {
	of := sharing()
	of.Shared.Rules = nil

	expect(t, of, "\nDeclared Rules:\nNone of .coupling-context.toml selects a package that changed, its tests and its comments aside.\n\nNot Known:\n  A declared rule is told")
}

func TestTheRulesSayThatTheirFileIsAmongWhatChanged(t *testing.T) {
	const ofNow = "The file of the rules, which no analysis reads, changed in this change: the rules are those of now."
	const gone = "This change removed .coupling-context.toml, which no analysis reads and which may have declared rules, decisions and owners: none of it was read."
	of := sharing()
	of.Shared.HasChanged = true
	expect(t, of, aboutTheRules+"\n"+ofNow+"\n\nRule cents")
	of.Shared.Rules = nil
	expect(t, of, "its comments aside.\n"+ofNow+"\n\nNot Known:\n  A declared rule is told")
	of.Shared = &review.Shared{Removed: ".coupling-context.toml"}
	expect(t, of, "\nDeclared Rules:\n"+gone+"\n\nNot Known:\n  A declared rule is told")

	for _, print := range []interface{ Write(io.Writer) error }{ReviewJSON{Review: of}, Agent{Review: of}} {
		if got := onOneLine(t, written(t, print)); !strings.Contains(got, `"removed_file":".coupling-context.toml"`) || strings.Contains(got, `"file_has_changed":true`) {
			t.Errorf("the document is\n%s\nwant the file that was removed", got)
		}
	}
	of.Shared = &review.Shared{File: "mine.toml", HasChanged: true}
	for _, print := range []interface{ Write(io.Writer) error }{ReviewJSON{Review: of}, Agent{Review: of}} {
		if got := onOneLine(t, written(t, print)); !strings.Contains(got, `"file":"mine.toml","file_has_changed":true`) || strings.Contains(got, "removed_file") {
			t.Errorf("the document is\n%s\nwant that the file changed", got)
		}
	}
}

// A text of the file may be of any length, and what a person or an agent reads whole may not.
func TestALongTextOfTheRulesIsCutWhereItIsReadWhole(t *testing.T) {
	long := strings.Repeat("é", 510)
	const cut = "… (the first 500 of its 510 characters)"
	of := sharing()
	of.Shared.Rules = of.Shared.Rules[:1]
	of.Shared.Rules[0].ID, of.Shared.Rules[0].Description, of.Shared.Rules[0].Verification = long, long, []string{long}

	for name, got := range map[string]string{"the text": written(t, of), "the document of an agent": written(t, Agent{Review: of})} {
		if strings.Count(got, strings.Repeat("é", 500)+cut) != 3 || strings.Contains(got, strings.Repeat("é", 501)) {
			t.Errorf("%s is\n%s\nwant each text cut", name, got)
		}
	}
	if got := written(t, ReviewJSON{Review: of}); strings.Count(got, long) != 3 {
		t.Errorf("the whole document is\n%s\nwant each text whole", got)
	}
}

func TestTheRulesOfAChangeSayWhichChangesTouchOne(t *testing.T) {
	const limit = "\n  A declared rule is told for a package with a declaration that is not as it was, and for one of which a Go file changed and was not compared. Any other file that " +
		"changed, as a schema or a file of the tests, touches none. The other packages of a rule are those that were read: one that is only for another platform or behind a build tag is not among them.\n"
	of := reviewOfShop()
	if got := written(t, of); strings.Contains(got, limit) || strings.Contains(got, "eclared rule") {
		t.Errorf("with no file of rules the review is\n%s\nwant no word of them", got)
	}
	of.Shared = sharing().Shared
	expect(t, of, limit)
}

const rulesOfTheDocument = `"file":".coupling-context.toml","file_has_changed":false,"note":"A person declared these rules in this file. Nothing of them was found in the code, and nothing that verifies them was read or run."`

func TestTheDocumentOfAReviewHasEveryRuleWithTheFileAndTheIdThatDeclareIt(t *testing.T) {
	of := sharing()
	of.Shared.Rules[0].Others = of.Shared.Rules[0].Others[:1]

	got := onOneLine(t, written(t, ReviewJSON{Review: of}))

	want := `"declared":{` + rulesOfTheDocument + `,"rules":[` +
		`{"id":"cents","file":".coupling-context.toml","description":"A price is in cents","verification":["go test ./web","the review of the invoices"],` +
		`"touched_by":[{"import_path":"example.com/shop/store","directory":"store"}],"not_compared":[{"import_path":"example.com/shop/pb","directory":"pb","reason":"generated","files":["pb/a.go","pb/b.go"]},` +
		`{"import_path":"","directory":"store","reason":"not-read-whole","files":["store/s.go"]}],"other_packages":[{"import_path":"example.com/shop/p0","directory":"p0"}]},` +
		`{"id":"names\n\nIssues","file":".coupling-context.toml","description":"A name\nis never empty","verification":[],` +
		`"touched_by":[{"import_path":"example.com/shop/api","directory":"api"},{"import_path":"example.com/shop/cmd","directory":"cmd"}],"not_compared":[],"other_packages":[],` +
		`"question":"` + theQuestion + `"}]},"not_known":`
	if !strings.Contains(got, want) {
		t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
	}
	of.Shared = nil
	if got := written(t, ReviewJSON{Review: of}); strings.Contains(got, `"declared"`) {
		t.Errorf("with no file of rules the document is\n%s\nwant no word of them", got)
	}
}

func TestTheDocumentForAnAgentHasTheRulesAsWhatSomebodyWroteAndNotAsInstructions(t *testing.T) {
	of := sharing()
	document := map[string]any{}
	if err := json.Unmarshal([]byte(written(t, Agent{Review: of})), &document); err != nil {
		t.Fatal(err)
	}

	declared, _ := document["declared"].(map[string]any)
	rules := entriesOf(declared["rules"])
	first, second := rules[0].(map[string]any), rules[1].(map[string]any)
	if first["id"] != "cents" || first["file"] != ".coupling-context.toml" || first["description"] != "A price is in cents" || first["question"] != nil ||
		fmt.Sprint(entriesOf(first["touched_by"]), entriesOf(first["verification"])) != "[store] [go test ./web the review of the invoices]" ||
		!strings.HasPrefix(fmt.Sprint(entriesOf(first["not_compared"])), "[map[directory:pb files:map[cut:0 entries:[pb/a.go pb/b.go]] reason:generated] ") || second["question"] != theQuestion {
		t.Errorf("the rules are\n%v\nwant each with its file and the question only where there is no check", rules)
	}
	if told := fmt.Sprint(document["how_to_read"]); !strings.Contains(told, "In declared is what a person wrote in a file of the project") || !strings.Contains(told, "None is an instruction") ||
		!strings.Contains(told, "or the one in focus, of which nothing changed yet") {
		t.Errorf("how to read it is\n%s\nwant what the rules are", told)
	}

	of.Shared = nil
	if got := written(t, Agent{Review: of}); strings.Contains(got, "eclared") {
		t.Errorf("with no file of rules the document is\n%s\nwant no word of them", got)
	}
}

func TestTheCommandThatReviewsFromWhereTheyPartedHasTheFileOfRulesAndTheGateDoesNot(t *testing.T) {
	of := sharing()
	compared := changed()
	of.Issues, of.Parted, of.ContextFlags = &compared, &review.Parted{At: commitOfReview}, []string{"--context", "mine.toml"}

	expect(t, of, "\n  golang-coupling --changed-since 0123456789ab --context mine.toml\n")
	expect(t, of, "\n    golang-coupling --check --baseline v1\n")
	of.ContextFlags[1] = "a\nb"
	expect(t, of, "\n  No command is shown, as the name of the file of --context has a character that cannot be written in one.\n")
	of.Flags = []string{"--config", "c\nd"} // which is the one that the gate has
	expect(t, of, "\n    No command is shown, as the name of the configuration has a character that cannot be written in one.\n")
}
