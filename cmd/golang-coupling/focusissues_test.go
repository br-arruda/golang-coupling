package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// issuesInFocus are those of both lists of the document, which has to have cut none.
func issuesInFocus(t *testing.T, document map[string]any) []string {
	t.Helper()
	var all []string
	for _, list := range []string{"about_itself", "with_others"} {
		if cut := at(t, document, "issues", list, "cut"); cut != 0.0 {
			t.Fatalf("%v issues %s were cut, want none", cut, list)
		}
		for _, each := range at(t, document, "issues", list, "entries").([]any) {
			all = append(all, toldIssue(t, each))
		}
	}
	slices.Sort(all)
	return all
}

func toldIssue(t *testing.T, issue any) string {
	t.Helper()
	return fmt.Sprint(at(t, issue, "id"), " ", at(t, issue, "severity"), " ", at(t, issue, "issue_type"))
}

// The rules that a person declared are read by a review alone, so their notes are in no other output: this shop has none.
func TestAPackageInFocusHasTheIssuesThatEveryOtherOutputTellsOfIt(t *testing.T) {
	root := reviewedShop(t)
	if err := os.Remove(filepath.Join(root, ".coupling-context.toml")); err != nil {
		t.Fatal(err)
	}
	for _, options := range [][]string{{}, {"--no-git"}, {"--git-months", "1"}, {"--max-dependents", "1", "--max-deps", "1"}} {
		whole := fieldsOf(t, succeed(t, slices.Concat([]string{"--json"}, options, []string{root})...))
		found := 0
		for _, pkg := range at(t, whole, "packages").([]any) {
			name := at(t, pkg, "import_path")
			var want []string
			for _, each := range at(t, whole, "issues").([]any) {
				if at(t, each, "source") == name || at(t, each, "target") == name {
					want = append(want, toldIssue(t, each))
				}
			}
			slices.Sort(want)

			document := agentOf(t, slices.Concat([]string{"--focus", name.(string)}, options, []string{root})...)

			if got := issuesInFocus(t, document); !slices.Equal(got, want) {
				t.Errorf("with %q the issues of %v are\n%s\nwant\n%s", options, name, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			if got, want := areasOf(t, at(t, document, "not_analyzed", "notes")), areasOf(t, at(t, whole, "analysis_manifest", "notes")); got != want {
				t.Errorf("with %q the notes are %s, want %s", options, got, want)
			}
			if _, hasMonths := at(t, document, "settings").(map[string]any)["git_months"]; hasMonths == slices.Contains(options, "--no-git") {
				t.Errorf("with %q the settings are %v", options, at(t, document, "settings"))
			}
			found += len(want)
		}
		if found == 0 {
			t.Errorf("with %q there is no issue to look at", options)
		}
	}
}

func areasOf(t *testing.T, notes any) string {
	t.Helper()
	var areas []string
	for _, each := range notes.([]any) {
		areas = append(areas, fmt.Sprint(at(t, each, "area")))
	}
	return strings.Join(areas, " ")
}

// What is said of the package comes in a list of its own: the couplings of a hub would leave no place for it.
func TestAnAgentIsToldThatThePackageInFocusIsAHubHoweverManyIssuesItHas(t *testing.T) {
	files := map[string]string{"go.mod": "module example.com/many\n", "core/core.go": "package core\n\nvar Limit int\n\nfunc F(a, b, c, d int) {}\n"}
	for at := range 13 {
		directory := fmt.Sprintf("user%02d", at)
		files[directory+"/u.go"] = "package " + directory + "\n\nimport \"example.com/many/core\"\n\nfunc Set() { core.Limit = 1 }\n"
	}
	root := projectOf(t, files)

	document := agentOf(t, "--focus", "core", "--max-dependents", "12", root)

	if cut, count := at(t, document, "issues", "with_others", "cut"), len(at(t, document, "issues", "with_others", "entries").([]any)); cut != 3.0 || count != 10 {
		t.Errorf("of the issues with others there are %d and %v were cut, want 10 and 3", count, cut)
	}
	var kinds []string
	for _, each := range at(t, document, "issues", "about_itself", "entries").([]any) {
		kinds = append(kinds, fmt.Sprint(at(t, each, "issue_type")))
	}
	if want := []string{"High Afferent Coupling", "Primitive Obsession"}; !slices.Equal(kinds, want) {
		t.Errorf("about itself there is %q, want %q", kinds, want)
	}
	printed := string(marshalled(t, at(t, document, "issues")))
	if strings.Contains(printed, "description") || strings.Contains(printed, "has_changed_package") {
		t.Errorf("the issues are\n%s\nwant no sentence with names in it, and nothing told as changed", printed)
	}
	want := `{"git_months":6,"max_dependencies":30,"max_dependents":12,"platform":"`
	if settings := string(marshalled(t, at(t, document, "settings"))); !strings.HasPrefix(settings, want) {
		t.Errorf("the settings are %s, want them to start with %s", settings, want)
	}
}
