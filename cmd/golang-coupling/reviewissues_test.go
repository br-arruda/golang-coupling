package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// toldIssues are the lists of issues that a document has for a comparison with a revision, each issue by its identifier.
type toldIssues struct {
	New, Worsened, Resolved map[string]map[string]any
	Others                  []any
}

func toldIn(t *testing.T, document, key string) (toldIssues, []any) {
	t.Helper()
	var whole map[string]any
	if err := json.Unmarshal([]byte(document), &whole); err != nil {
		t.Fatal(err)
	}
	issues, isThere := whole[key].(map[string]any)
	if !isThere {
		t.Fatalf("the document has no %s:\n%s", key, document)
	}
	var attributed []any
	list := func(name string) map[string]map[string]any {
		all := map[string]map[string]any{}
		for _, each := range issues[name].([]any) {
			issue := each.(map[string]any)
			attributed = append(attributed, issue["has_changed_package"])
			delete(issue, "has_changed_package")
			delete(issue, "causes")
			all[issue["id"].(string)] = issue
		}
		return all
	}
	return toldIssues{list("new_issues"), list("worsened_issues"), list("resolved_issues"),
		[]any{issues["unchanged"], issues["score_delta"], issues["grade_change"]}}, attributed
}

// shopWithAHistory has, since v1, an issue of each list, and since v2 one that only the commits made: the package that writes the
// variable and the one that has it are as they were.
func shopWithAHistory(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	gittest.Init(t, root)
	commits := []gittest.Commit{{At: present.AddDate(0, -3, 0), Files: shop}}
	change := func(rates string) {
		commits = append(commits, gittest.Commit{At: present.AddDate(0, -3, 0), Files: map[string]string{"internal/rates/now.go": rates}})
	}
	for i := range 24 {
		change(strings.Repeat("\n", i%2) + fmt.Sprintf("package rates\n\nvar Current = %d\n", i%2))
	}
	change(shop["internal/rates/now.go"])
	names := gittest.Import(t, root, commits...)
	gittest.CheckOut(t, root)
	git(t, root, "tag", "v2", names[0])
	return root
}

// sparseOfAMove is a sparse checkout that does not have the package that the last commit moved.
func sparseOfAMove(t *testing.T) string {
	t.Helper()
	repository := changingShop(t)
	git(t, repository, "mv", "internal/web", "site")
	git(t, repository, "commit", "--quiet", "--message", "a move")
	clone := checkoutOf(t, repository)
	git(t, clone, "config", "core.sparseCheckoutCone", "true")
	git(t, clone, "sparse-checkout", "set", "internal")
	return clone
}

func TestAReviewTellsTheIssuesThatTheComparisonTells(t *testing.T) {
	t.Parallel()
	changed, history := changedShop(t), shopWithAHistory(t)
	sparse := sparseOfAMove(t)
	for name, test := range map[string]struct {
		root, revision string
		flags          []string
		isEmpty        bool
	}{
		"with a change":               {changed, "v1", nil, false},
		"with other limits":           {changed, "v1", []string{"--max-dependents", "2", "--max-deps", "1", "--git-months", "2"}, false},
		"with only commits":           {history, "v2", nil, false},
		"with no change":              {history, "HEAD", nil, true},
		"in a sparse checkout":        {sparse, "HEAD~1", nil, false},
		"from a revision that parted": {reviewedShop(t), "main", nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			args := append(slices.Clone(test.flags), test.root)
			want, _ := toldIn(t, succeed(t, append([]string{"--json", "--baseline", test.revision}, args...)...), "diff")
			got, _ := toldIn(t, succeed(t, append([]string{"--json", "--changed-since", test.revision}, args...)...), "issues")

			if !reflect.DeepEqual(got, want) {
				t.Errorf("the review tells\n%v\nand the comparison\n%v", got, want)
			}
			if isEmpty := len(want.New)+len(want.Worsened)+len(want.Resolved) == 0; isEmpty != test.isEmpty {
				t.Errorf("the comparison tells %v, want no issue in it: %v", want, test.isEmpty)
			}
			review := succeed(t, append([]string{"--all", "--changed-since", test.revision}, args...)...)
			for line := range strings.Lines(succeed(t, append([]string{"--all", "--baseline", test.revision}, args...)...)) {
				if strings.HasPrefix(line, "  - [") && strings.Count(review, "\n  "+line) != 1 {
					t.Errorf("the review does not have once the line %q:\n%s", line, review)
				}
			}
		})
	}
}

func TestAnIssueThatOnlyCommitsMadeIsToldApartWithTheReason(t *testing.T) {
	t.Parallel()
	printed := succeed(t, "--changed-since", "v2", "--all", shopWithAHistory(t))

	wantSaidOnce(t, printed, "\nNothing changed: no file is otherwise than at v2.\n", ", with no package that changed as its source or its target:\n",
		"\n      No Go file of it changed: the commits that count for it are not those that counted at v2.\n")
}

func TestAReviewSaysThatTheIssuesAreThoseOfTheRevisionWhereNothingThatIsReadChanged(t *testing.T) {
	t.Parallel()
	root := shopWithAHistory(t)
	write(t, filepath.Join(root, "guide.md"), "A shop.\n")
	const says, field = "\n  They are those of %s: nothing that the analysis reads changed since, in the files or in the commits, so one analysis told both.\n", `"are_those_of_revision": true`

	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", root), "\nIssues Compared with HEAD:"+fmt.Sprintf(says, "HEAD")+"  New: 0, worsened: 0, resolved: 0, ")
	for _, document := range []string{"--json", "--agent"} {
		wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", document, root), field)
		if printed := succeed(t, "--changed-since", "v2", document, root); strings.Contains(printed, field) {
			t.Errorf("since v2, after which commits changed a Go file and put it back, %s has %s:\n%s", document, field, printed)
		}
	}
	if printed := succeed(t, "--changed-since", "v2", root); strings.Contains(printed, fmt.Sprintf(says, "v2")) {
		t.Errorf("the review since v2, after which commits changed a Go file and put it back, says that nothing did:\n%s", printed)
	}
}

func TestAReviewWithNewIssuesFailsNoPipelineAndNamesTheGateThatDoes(t *testing.T) {
	root := changedShop(t)
	t.Chdir(root)

	printed := succeed(t, "--changed-since", "v1")

	const gate = "golang-coupling --check --baseline v1"
	wantSaidOnce(t, printed, "\n  New, with a package that changed:\n    - [High] ", "\n  A review fails no pipeline. For a gate on what is new or rose in severity:\n    "+gate+"\n")
	if judged := exits(t, 1, strings.Fields(gate)[1:]...); !strings.Contains(judged, "FAILED") {
		t.Errorf("the gate that the review names prints\n%s\nwant it to fail", judged)
	}
}

func TestARevisionWithNoPackageHasItsIssuesNotCompared(t *testing.T) {
	root := projectOf(t, map[string]string{"go.mod": "module example.com/shop\n"})
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a module")
	write(t, filepath.Join(root, "shop.go"), "package shop\n\nfunc Open() {}\n")

	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", root),
		"\n  Not compared: the analyzed directory had no Go package to analyze at HEAD, so every issue of now would read as new.\n", "\n    - Open (function) - shop.go:3\n")
	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", "--json", root), `"issues": null`)
}

// The review reads the revision for the declarations, for the uses and for the issues, and says once what it lacks.
func TestAReviewSaysOnceWhatTheComparisonAndItLack(t *testing.T) {
	t.Parallel()
	sparse, renamed := sparseOfAMove(t), changedShop(t)
	write(t, filepath.Join(renamed, "go.mod"), "module example.com/store\n\ngo 1.27\n")
	generates := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", ".gitignore": "gen/\n", "web/web.go": "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Set() { gen.X = 1 }\n",
	})
	gittest.Init(t, generates)
	git(t, generates, "add", "--all")
	git(t, generates, "commit", "--quiet", "--message", "a shop")
	write(t, filepath.Join(generates, "gen", "g.go"), "package gen\n\nvar X int\n")
	write(t, filepath.Join(generates, "web", "web.go"), "package web\n")
	for _, test := range []struct {
		root, revision string
		notes          []string
	}{
		{sparse, "HEAD~1", []string{"1 issue of HEAD~1 is told as resolved, and may be in the Go files that are not in this checkout, which is sparse.",
			" is not in this checkout, which is sparse, so what "}},
		{renamed, "v1", []string{"The module path of 2 packages is not the one of v1: example.com/store where it was example.com/shop. An issue is looked for at v1 by "}},
		{generates, "HEAD", []string{" was taken as unchanged, with what the checkout has now, so what changed in such a file is not told: 1 that git ignores (gen/g.go)."}},
	} {
		wantSaidOnce(t, succeed(t, "--changed-since", test.revision, test.root), test.notes...)
		wantSaidOnce(t, succeed(t, "--changed-since", test.revision, "--json", test.root), test.notes...)
	}
}
