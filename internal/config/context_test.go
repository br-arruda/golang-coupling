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
	without := func(line string) string {
		var kept []string
		for each := range strings.SplitSeq(oneRule, "\n") {
			if !strings.HasPrefix(each, line) {
				kept = append(kept, each)
			}
		}
		return strings.Join(kept, "\n")
	}
	for name, test := range map[string]struct{ content, says string }{
		"nothing":              {"", "has no version: write version = 1, the one that this command reads"},
		"no version":           {without("version"), "has no version: write version = 1, the one that this command reads"},
		"a later version":      {strings.Replace(oneRule, "version = 1", "version = 2\nowners = 3", 1), "has version = 2, and this command reads only version = 1"},
		"a version as a text":  {strings.Replace(oneRule, "version = 1", `version = "1"`, 1), "has a version that is no whole number, and this command reads only version = 1"},
		"a section of another": {oneRule + "[[components]]\nname = \"x\"\n", "has [[components]], and this command reads only [[rules]]"},
		"some sections": {
			oneRule + "[[decisions]]\nid = \"x\"\n[[relationships]]\nid = \"x\"\n[[scenarios]]\nname = \"x\"\n",
			"has [[decisions]], [[relationships]] and [[scenarios]], and this command reads only [[rules]]",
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
		if got := context.Selects(context.Rules[0], filepath.Join(root, filepath.FromSlash(directory))); got != want {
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
`)
	root := filepath.Dir(context.File())

	got := context.Unmatched([]string{filepath.Join(root, "a"), filepath.Join(root, "b")})

	if want := []config.Pattern{{Key: "one", Pattern: "gone/**"}, {Key: "two", Pattern: "gone/**"}}; !reflect.DeepEqual(got, want) {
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
