package config_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/config"
)

const oneRule = `version = 1

[[rules]]
id = "money-in-cents"
packages = ["a/**", "./store"]
description = "Every price is a whole number of cents"
verification = ["go test ./store", "the review of the invoices"]
`

const oneDecision = `version = 1

[[decisions]]
id = "price-in-two-places"
packages = ["store", "web/**"]
reason = "Both trust boundaries must validate the price"
review_on = ["changed", "new-issue", "changed", "worsened-issue", "cross-team"]
evidence = ["docs/incidents/price.md"]
rejected_options = ["Remove the check of web: it would trust its caller"]
`

func TestTheNearestContextFromTheAnalyzedPathUpwardAppliesUnlessOneIsNamed(t *testing.T) {
	root := project(t, map[string]string{
		".coupling-context.toml": oneRule, "a/.coupling-context.toml": strings.Replace(oneRule, "money", "time", 1),
		"mine.toml": strings.Replace(oneRule, "money", "named", 1), "none/file": "", "a/b/.coupling.toml": "",
	})
	for name, test := range map[string]struct{ analyzed, file, want, id string }{
		"the nearest":        {"a/b", "", "a/.coupling-context.toml", "time-in-cents"},
		"in a parent":        {"none", "", ".coupling-context.toml", "money-in-cents"},
		"the one that names": {"a/b", filepath.Join(root, "mine.toml"), "mine.toml", "named-in-cents"},
	} {
		t.Run(name, func(t *testing.T) {
			context, err := config.LoadContext(filepath.Join(root, filepath.FromSlash(test.analyzed)), test.file)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(root, filepath.FromSlash(test.want)); context.File() != want || len(context.Rules) != 1 || context.Rules[0].ID != test.id {
				t.Errorf("read %q with %+v, want %q with the rule %s", context.File(), context.Rules, want, test.id)
			}
		})
	}
}

func TestARuleHasWhatTheFileDeclaresOfIt(t *testing.T) {
	context := contextOf(t, oneRule+"\n[[rules]]\nid = \"second\"\npackages = [\"b\"]\ndescription = \"Another\"\n")

	want := []config.Rule{
		{ID: "money-in-cents", Packages: []string{"a/**", "./store"}, Description: "Every price is a whole number of cents",
			Verification: []string{"go test ./store", "the review of the invoices"}},
		{ID: "second", Packages: []string{"b"}, Description: "Another"},
	}
	if !reflect.DeepEqual(context.Rules, want) {
		t.Errorf("the rules are\n%+v\nwant\n%+v", context.Rules, want)
	}
}

func TestADecisionHasWhatTheFileDeclaresOfIt(t *testing.T) {
	context := contextOf(t, oneDecision+"\n[[decisions]]\nid = \"second\"\npackages = [\"b\"]\nreason = \"Another\"\nreview_on = [\"new-issue\"]\n"+
		"[[rules]]\nid = \"second\"\npackages = [\"b\"]\ndescription = \"A rule may have the id of a decision\"\n")

	want := []config.Decision{
		{
			ID: "price-in-two-places", Packages: []string{"store", "web/**"}, Reason: "Both trust boundaries must validate the price",
			ReviewOn: []config.Trigger{config.Changed, config.NewIssue, config.WorsenedIssue, config.CrossTeam}, // each once
			Evidence: []string{"docs/incidents/price.md"}, Rejected: []string{"Remove the check of web: it would trust its caller"},
		},
		{ID: "second", Packages: []string{"b"}, Reason: "Another", ReviewOn: []config.Trigger{config.NewIssue}},
	}
	if !reflect.DeepEqual(context.Decisions, want) || len(context.Rules) != 1 {
		t.Errorf("the decisions are\n%+v\nwant\n%+v\nand one rule beside them, not %+v", context.Decisions, want, context.Rules)
	}
}

const oneComponent = `version = 1

[[components]]
name = "orders"
packages = ["store", "web/**"]
owners = ["@shop/orders", "ana@example.com"]
`

func TestTheOwnersOfAPackageAreThoseOfTheFirstComponentThatSelectsIt(t *testing.T) {
	context := contextOf(t, oneComponent+"[[components]]\nname = \"all\"\npackages = [\"web/api\", \"tax\"]\nowners = [\"@shop/tax\"]\n")
	for directory, want := range map[string]string{"store": "@shop/orders ana@example.com", "web/api": "@shop/orders ana@example.com", "tax": "@shop/tax", "api": ""} {
		owners, isDeclared := context.OwnersOf(filepath.Join(filepath.Dir(context.File()), filepath.FromSlash(directory)))
		if got := strings.Join(owners, " "); got != want || isDeclared != (want != "") {
			t.Errorf("%s is of %q (%t), want %q", directory, got, isDeclared, want)
		}
	}
}

func TestWithNoContextThereIsNoRuleAndNoFileIsSaid(t *testing.T) {
	context, err := config.LoadContext(project(t, nil), "")

	if err != nil || context.File() != "" || len(context.Rules) != 0 {
		t.Errorf("got %+v and the error %v, want no file and no rule", context, err)
	}
}

func TestAContextFileThatIsNamedAndIsNotThereIsAnError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.toml")

	_, err := config.LoadContext(t.TempDir(), missing)

	if want := "the context file " + missing + " does not exist"; !errors.Is(err, fs.ErrNotExist) || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
}

func TestWhatIsWrongInAContextIsAnErrorThatNamesIt(t *testing.T) {
	const second = "\n[[rules]]\nid = \"second\"\npackages = [\"b\"]\ndescription = \"Another\"\n"
	without := func(line string) string { return withoutOf(oneRule, line) }
	for name, test := range map[string]struct{ content, says string }{
		"nothing":              {"", "has no version: write version = 1, the one that this command reads"},
		"no version":           {without("version"), "has no version: write version = 1, the one that this command reads"},
		"a later version":      {strings.Replace(oneRule, "version = 1", "version = 2\nowners = 3", 1), "has version = 2, and this command reads only version = 1"},
		"a version as a text":  {strings.Replace(oneRule, "version = 1", `version = "1"`, 1), "has a version that is no whole number, and this command reads only version = 1"},
		"a section of another": {oneRule + "[[scenarios]]\nname = \"x\"\n", "has [[scenarios]], and this command reads only [[rules]], [[decisions]] and [[components]]"},
		"some sections": {
			oneDecision + "[[relationships]]\nid = \"x\"\n[[scenarios]]\nname = \"x\"\n",
			"has [[relationships]] and [[scenarios]], and this command reads only [[rules]], [[decisions]] and [[components]]",
		},
		"an unknown key":            {"version = 1\nrule = 2\n", "has the unknown key rule"},
		"an unknown key of a rule":  {oneRule + "owner = \"x\"\nID = \"y\"\n", "has the unknown keys ID, owner in the rule money-in-cents"},
		"a key of the original":     {strings.Replace(oneRule, "packages", "modules", 1), "has the key modules in the rule money-in-cents: its packages go in packages"},
		"a repeated id":             {oneRule + second + second, "has more than one rule with the id second"},
		"no id":                     {oneRule + "[[rules]]\npackages = [\"b\"]\ndescription = \"Another\"\n", "has an id that is missing or empty in the rule number 2"},
		"an empty id":               {strings.Replace(oneRule, "money-in-cents", "", 1), "has an id that is missing or empty in the rule number 1"},
		"no description":            {without("description"), "has a description that is missing or empty in the rule money-in-cents"},
		"a blank description":       {strings.Replace(oneRule, "Every price is a whole number of cents", " \\t", 1), "has a description that is missing or empty in the rule money-in-cents"},
		"no packages":               {without("packages"), "has no packages in the rule money-in-cents"},
		"an empty list of packages": {strings.Replace(oneRule, `["a/**", "./store"]`, "[]", 1), "has no packages in the rule money-in-cents"},
		"an empty pattern":          {strings.Replace(oneRule, "./store\"]", "\"]", 1), "has an empty text among the packages in the rule money-in-cents"},
		"an empty verification":     {strings.Replace(oneRule, "the review of the invoices", "", 1), "has an empty text among the checks of verification in the rule money-in-cents"},
		"a wrong pattern":           {strings.Replace(oneRule, "a/**", "a/[b", 1), "has a pattern that is not valid in the rule money-in-cents: a/[b"},
		"a rule that is no table":   {"version = 1\nrules = [1]\n", "has a value that is not valid: rules takes the tables [[rules]]"},
		"rules in one table":        {"version = 1\n[rules]\nid = \"x\"\n", "has a value that is not valid: rules takes the tables [[rules]]"},
		"a text of another kind":    {strings.Replace(oneRule, `"money-in-cents"`, "4", 1), "has a value that is not valid in the rule number 1: id takes a text"},
		"packages as a text":        {strings.Replace(oneRule, `["a/**", "./store"]`, `"a"`, 1), "has a value that is not valid in the rule money-in-cents: packages takes a list of texts"},
		"a check that is no text":   {strings.Replace(oneRule, `"go test ./store"`, "7", 1), "has a value that is not valid in the rule money-in-cents: verification takes a list of texts"},

		"an unknown trigger":            {strings.Replace(oneDecision, `"new-issue"`, `"renamed"`, 1), "has the trigger renamed, which is not known, in the decision price-in-two-places: " + theTriggers},
		"a trigger of the original":     {strings.Replace(oneDecision, `"new-issue"`, `"planned-change"`, 1), "has the trigger planned-change, which is not known, in the decision price-in-two-places: " + theTriggers},
		"an empty trigger":              {strings.Replace(oneDecision, `"new-issue"`, `""`, 1), "has an empty text among the triggers of review_on in the decision price-in-two-places"},
		"no trigger":                    {withoutOf(oneDecision, "review_on"), "has no trigger in the decision price-in-two-places, so nothing would bring it back: " + theTriggers},
		"no reason":                     {withoutOf(oneDecision, "reason"), "has a reason that is missing or empty in the decision price-in-two-places"},
		"no packages of a decision":     {withoutOf(oneDecision, "packages"), "has no packages in the decision price-in-two-places"},
		"no id of a decision":           {withoutOf(oneDecision, "id"), "has an id that is missing or empty in the decision number 1"},
		"an empty evidence":             {strings.Replace(oneDecision, "docs/incidents/price.md", "", 1), "has an empty text among the evidence in the decision price-in-two-places"},
		"an empty option":               {strings.Replace(oneDecision, "Remove the check of web: it would trust its caller", " ", 1), "has an empty text among the options of rejected_options in the decision price-in-two-places"},
		"a repeated id of a decision":   {oneDecision + strings.TrimPrefix(oneDecision, "version = 1"), "has more than one decision with the id price-in-two-places"},
		"modules of a decision":         {strings.Replace(oneDecision, "packages", "modules", 1), "has the key modules in the decision price-in-two-places: its packages go in packages"},
		"the fingerprint of a decision": {oneDecision + "context_fingerprint = \"x\"\n", "has the unknown key context_fingerprint in the decision price-in-two-places"},
		"a trigger that is no text":     {strings.Replace(oneDecision, `"new-issue"`, "3", 1), "has a value that is not valid in the decision price-in-two-places: review_on takes a list of texts"},
		"a wrong pattern of a decision": {strings.Replace(oneDecision, "web/**", "a/[b", 1), "has a pattern that is not valid in the decision price-in-two-places: a/[b"},
		"no owner of a component":       {withoutOf(oneComponent, "owners"), "has no owner in the component orders, and nothing else of a component is read"},
		"an empty owner":                {strings.Replace(oneComponent, "@shop/orders", "", 1), "has an empty text among the owners in the component orders"},
		"no name of a component":        {withoutOf(oneComponent, "name"), "has a name that is missing or empty in the component number 1"},
		"no packages of one":            {withoutOf(oneComponent, "packages"), "has no packages in the component orders"},
		"a repeated name":               {oneComponent + strings.TrimPrefix(oneComponent, "version = 1"), "has more than one component with the name orders"},
		"what is not read of one":       {oneComponent + "business_value = 2\nplanned_changes = \"x\"\n", "has the keys business_value and planned_changes in the component orders, and this command reads only name, packages and owners"},
		"an unknown key of one":         {oneComponent + "team = 2\n", "has the unknown key team in the component orders"},
		"decisions in one table":        {"version = 1\n[decisions]\nid = \"x\"\n", "has a value that is not valid: decisions takes the tables [[decisions]]"},
	} {
		t.Run(name, func(t *testing.T) {
			root := project(t, map[string]string{".coupling-context.toml": test.content})

			context, err := config.LoadContext(root, "")

			if want := "the context file " + filepath.Join(root, ".coupling-context.toml") + " " + test.says; err == nil || err.Error() != want {
				t.Errorf("got %+v and the error\n%v\nwant\n%s", context, err, want)
			}
		})
	}
}

const theTriggers = "review_on takes changed, new-issue, worsened-issue and cross-team"

// withoutOf is a file with no line that starts so.
func withoutOf(content, start string) string {
	var kept []string
	for each := range strings.SplitSeq(content, "\n") {
		if !strings.HasPrefix(each, start) {
			kept = append(kept, each)
		}
	}
	return strings.Join(kept, "\n")
}

func TestAContextThatDoesNotParseIsToldWithThePlace(t *testing.T) {
	root := project(t, map[string]string{".coupling-context.toml": "version = 1\n[[rules\n"})

	_, err := config.LoadContext(root, "")

	if err == nil || !strings.Contains(err.Error(), "does not parse: line 2, column ") {
		t.Errorf("error %v, want the line of what does not parse", err)
	}
}

func TestARuleSelectsPackagesAsThePatternsOfTheConfigurationDo(t *testing.T) {
	root := project(t, map[string]string{".coupling-context.toml": oneRule})
	context, err := config.LoadContext(filepath.Join(root, "a"), "")
	if err != nil {
		t.Fatal(err)
	}

	for directory, want := range map[string]bool{"a": true, "a/b/c": true, "store": true, "store/x": false, "other": false, ".": false} {
		if got := context.Selects(context.Rules[0].Packages, filepath.Join(root, filepath.FromSlash(directory))); got != want {
			t.Errorf("the rule selects %s: %t, want %t", directory, got, want)
		}
	}
}

// Beside them is a pattern that starts outside the analyzed directory, where nobody looked.
func TestThePatternsOfTheRulesThatSelectNoPackageAreToldWithTheIdOfTheRule(t *testing.T) {
	context := contextOf(t, `version = 1
[[rules]]
id = "one"
packages = ["a", "gone/**", "../beside"]
description = "One"
[[rules]]
id = "two"
packages = ["gone/**", "b"]
description = "Two"
[[decisions]]
id = "three"
packages = ["away", "b"]
reason = "Three"
review_on = ["changed"]
[[components]]
name = "four"
packages = ["left", "a"]
owners = ["@four"]
`)
	root := filepath.Dir(context.File())

	got := context.Unmatched([]string{filepath.Join(root, "a"), filepath.Join(root, "b")})

	if want := []config.Pattern{{Key: "one", Pattern: "gone/**"}, {Key: "two", Pattern: "gone/**"}, {Key: "three", Pattern: "away"}, {Key: "four", Pattern: "left"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the patterns with no package are %+v, want %+v", got, want)
	}
}

// contextOf loads the context of a project whose file has this content.
func contextOf(t *testing.T, content string) *config.Context {
	t.Helper()
	context, err := config.LoadContext(project(t, map[string]string{".coupling-context.toml": content}), "")
	if err != nil {
		t.Fatal(err)
	}
	return context
}
