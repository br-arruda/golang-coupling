package output

import (
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// reviewWithIssues has the issues of changed, in a change of these directories.
func reviewWithIssues(directories ...string) Review {
	of, compared := reviewWith(review.Package{}), changed()
	of.Changed, of.Issues, of.Path, of.Directory = directories, &compared, "../my shop", "../my shop"
	return of
}

func TestTheIssuesOfAReviewComeFirstThoseWithAChangedPackageBeforeTheOthers(t *testing.T) {
	expect(t, reviewWithIssues("internal/old"), `
A command here with single quotes is for a POSIX shell, as bash, and for PowerShell. cmd.exe takes them for a part of the words, and may run what is between them: use one of the others.

Issues Compared with v1:
  New: 4, worsened: 1, resolved: 1, no worse than they were: 12
  Grade: B -> C, Balance Score delta (mean of the couplings): -0.012
  Resolved, with a package that changed:
    - [High] Global Complexity: ./internal/order → ./internal/old
  New, with no package that changed as its source or its target:
    - [High] Cascading Change Risk: ./internal/order → ./internal/store
      What was compared does not tell why.
    - [Medium] Global Complexity: ./internal/order → ./internal/store
      What was compared does not tell why.
    ⚪ Low: 2 not listed — see --all
  Worsened, with no package that changed as its source or its target:
    ⚪ Low: 1 not listed — see --all
  A review fails no pipeline. For a gate on what is new or rose in severity:
    golang-coupling --check --baseline v1 '../my shop'

Found in the Code:
`)
	expect(t, reviewWithIssues("internal/order"), "\n  New, with a package that changed:\n    - [High] Cascading Change Risk: ./internal/order → ./internal/store\n"+
		"    - [Medium] Global Complexity: ./internal/order → ./internal/store\n    ⚪ Low: 2 not listed — see --all\n"+
		"  Worsened, with a package that changed:\n    ⚪ Low: 1 not listed — see --all\n"+
		"  Resolved, with a package that changed:\n    - [High] Global Complexity: ./internal/order → ./internal/old\n  A review fails")
	all := reviewWithIssues("internal/order")
	all.All = true
	expect(t, all, "\n    - [Low] God Package: ./internal/order → 31 functions, 9 types (was 30 functions, 9 types)\n")
}

func TestAReviewTellsWhatHasNoIssueToTellAndWhatWasNotCompared(t *testing.T) {
	of := reviewWithIssues()
	of.Issues.Baseline.Comparison = balance.Comparison{Unchanged: 3, Before: balance.GradeA, After: balance.GradeA}
	of.Issues.Report = balance.Report{Grade: balance.GradeA, Reason: balance.Reason{WorstCaseNote: "2 of 2 at worst case."}}
	expect(t, of, "\nIssues Compared with v1:\n  New: 0, worsened: 0, resolved: 0, no worse than they were: 3\n"+
		"  Grade: A -> A, Balance Score delta (mean of the couplings): 0.000\n  2 of 2 at worst case.\n  A review fails no pipeline.")

	of.Issues = nil
	expect(t, of, "\nIssues Compared with v1:\n  Not compared: the analyzed directory had no Go package to analyze at v1, so every issue of now would read as new.\n\nFound in")
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, `"issues":null`) {
		t.Errorf("the document is\n%s\nwant null in the place of the issues", got)
	}
}

func TestEachListOfIssuesOfAReviewIsCutAndMarksItsDiagnostics(t *testing.T) {
	of := reviewWithIssues("internal/order")
	order := in("internal/order").ImportPath
	of.Issues.Baseline.Comparison.New = nil
	for i := range 7 {
		of.Issues.Baseline.Comparison.New = append(of.Issues.Baseline.Comparison.New, balance.Issue{
			Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: order, Target: "example.com/p" + strconv.Itoa(i),
		})
	}

	expect(t, of, "\n    - [Medium] Hidden Coupling (diagnostic): ./internal/order → example.com/p4\n    and 2 more — see --all\n"+
		"    Of these, 7 are diagnostics: places to look into, and no verdict.\n  Worsened")
	of.All = true
	expect(t, of, " → example.com/p6\n    Of these, 7 are diagnostics: places to look into, and no verdict.\n  Worsened")
}

func TestEveryCauseOfAnIssueToldApartHasItsWords(t *testing.T) {
	for cause, want := range map[balance.Cause]string{
		balance.OtherDependents: "No Go file of it changed: the packages that depend on it are not those of v1.",
		balance.OtherUses:       "No Go file of it changed: what it uses of others is not read as at v1, which other packages, a go.mod or a go.work decide.",
		balance.OtherTie:        "No Go file of it changed, tests aside: whether the code explains that the two change together, as the import of a test does, is not as at v1.",
		balance.OtherCommits:    "No Go file of it changed: the commits that count for it are not those that counted at v1.",
		balance.OtherRank:       "No Go file of it changed: how often other packages changed counts too, and is not as at v1.",
		balance.NotFound:        "What was compared does not tell why.",
	} {
		if got := reviewWithIssues().whyApart([]balance.Cause{cause}); got != want {
			t.Errorf("of %s the review says\n%s\nwant\n%s", cause, got, want)
		}
	}
	both := reviewWithIssues().whyApart([]balance.Cause{balance.OtherDependents, balance.OtherCommits})
	if want := "No Go file of it changed: the packages that depend on it are not those of v1, and the commits that count for it are not those that counted at v1."; both != want {
		t.Errorf("of two causes the review says\n%s\nwant\n%s", both, want)
	}
}

func TestTheNotesOfTheComparisonComeWithTheReviewOnce(t *testing.T) {
	of := reviewWithIssues("internal/order")
	of.Issues.Report.NotCheckedOut = 2
	of.Unknown.AtRevision = []manifest.Note{{Name: "b", Text: "Only then."}}
	of.Issues.Baseline.Project = coupling.NewProject("example.com/old")
	const resolved = "1 issue of v1 is told as resolved, and may be in the Go files that are not in this checkout, which is sparse."

	expect(t, of, "\nNotes of v1:\n  - "+resolved+"\n  - Only then.\n")
	got := onOneLine(t, written(t, ReviewJSON{Review: of}))
	if want := `"notes_of_revision":[{"area":"resolved-issues","description":"` + resolved + `"},{"area":"b","description":"Only then."}]`; !strings.Contains(got, want) {
		t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
	}
}

func TestTheDocumentOfAReviewHasItsIssuesAsThatOfAComparison(t *testing.T) {
	got := onOneLine(t, written(t, ReviewJSON{Review: reviewWithIssues("internal/old")}))
	for _, want := range []string{
		`"issues":{"new_issues":[{"id":"`, `"source_name":"./internal/order","target_name":"./internal/store","has_changed_package":false,"causes":["not-found"]}`,
		`"source_name":"./internal/order","target_name":"./internal/old","has_changed_package":true,"causes":[]}],"unchanged":12,"score_delta":-0.0124,` +
			`"grade_change":{"baseline":"B","current":"C"},"gate_command":{"arguments":["golang-coupling","--check","--baseline","v1","../my shop"]}}`,
		`"count":"30 functions, 9 types"},"has_changed_package":false,"causes":["not-found"]}],"resolved_issues":[`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
		}
	}
}

// Nobody knows whether the change made these, so they are neither new nor silent.
func TestAReviewTellsTheIssuesThatAreNotCompared(t *testing.T) {
	of := reviewWithIssues("internal/order")
	compared := &of.Issues.Baseline.Comparison
	compared.NotCompared, compared.New = compared.New, nil

	expect(t, of, "\n  New: 0, worsened: 1, resolved: 1, no worse than they were: 12, not compared: 4\n")
	expect(t, of, "\n  Not compared, as nobody knows what they were at v1:\n    - [High] Cascading Change Risk: ./internal/order → ./internal/store\n"+
		"    - [Medium] Global Complexity: ./internal/order → ./internal/store\n    ⚪ Low: 2 not listed — see --all\n  A review fails")
	var document strings.Builder
	if err := (ReviewJSON{Review: of}).Write(&document); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(document.String(), `"not_compared_issues": [`) || strings.Contains(writtenOf(t, reviewWithIssues("internal/order")), "ot compared:") {
		t.Errorf("the document is\n%s\nwant the issues that are not compared, and nothing of them where there is none", document.String())
	}
}

func writtenOf(t *testing.T, of Review) string {
	t.Helper()
	var text strings.Builder
	if err := of.Write(&text); err != nil {
		t.Fatal(err)
	}
	return text.String()
}
