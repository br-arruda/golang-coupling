package analysis_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/gittest"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// partialCloneOf is a clone of the repository without the objects that this filter leaves out.
func partialCloneOf(t *testing.T, repository, filter string) string {
	t.Helper()
	clone := filepath.Join(realDirectory(t), "partial")
	git(t, repository, "config", "uploadpack.allowFilter", "true")
	git(t, repository, "clone", "--quiet", "--no-local", "--filter="+filter, repository, clone)
	return clone
}

// The commits change the package whose variable the other writes, and never the variable, which only the earlier versions of
// its file tell. Without them the finding is as severe as the commits alone make it.
func TestWhatAPartialCloneLacksLowersNoSeverity(t *testing.T) {
	t.Parallel()
	repository := directoryOf(t, writesAVariable)
	gittest.Init(t, repository)
	git(t, repository, "add", "--all")
	gitAt(t, repository, present.AddDate(-1, 0, 0), "commit", "--quiet", "--message", "before the window")
	commitChanges(t, repository, 26, filepath.Join(repository, "internal", "rates", "now.go"))
	for path, want := range map[string]struct {
		severity   balance.Severity
		volatility coupling.Volatility
		read       bool
	}{
		repository: {balance.Low, coupling.HighVolatility, true},
		partialCloneOf(t, repository, "blob:none"): {balance.High, coupling.HighVolatility, true},
		partialCloneOf(t, repository, "tree:0"):    {balance.High, coupling.UnknownVolatility, false},
	} {
		got := run(t, analysis.Options{Path: path, AllIssues: true})

		at := slices.IndexFunc(got.Report.Issues, func(issue balance.Issue) bool { return issue.Target != "" })
		if at < 0 {
			t.Fatalf("found %+v, want the write of the variable", got.Report.Issues)
		}
		traits, _ := got.Project.Traits(packageOf("internal/rates"))
		if severity := got.Report.Issues[at].Severity; severity != want.severity || traits.Volatility.Volatility() != want.volatility || got.History.Read != want.read {
			t.Errorf("in %s the finding is %s, the volatility %s and the history read %t, want %+v",
				path, severity, traits.Volatility.Volatility(), got.History.Read, want)
		}
	}
}

func TestAPartialCloneWithoutTheListsOfFilesHasNoHistory(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writesAVariable)
	commitChanges(t, repository, 3, filepath.Join(repository, "internal", "rates", "now.go"))

	got := run(t, analysis.Options{Path: partialCloneOf(t, repository, "tree:0")})

	wantFacts(t, got, manifest.Facts{
		NoHistory: manifest.PartialClone, LackingHistory: "lists of the files in directories (at least 3)",
		UnknownVolatility: []string{"./internal/rates", "./internal/web"},
	})
}

// The error of a revision and the note of a history say the same of what the person has to do.
func TestAPartialCloneWithoutTheRevisionGivesTheRemedyOfTheNoteOfItsHistory(t *testing.T) {
	t.Parallel()
	repository := shopThatChanged(t)
	for filter, lacks := range map[string]string{"blob:none": "files to read (3 of 5)", "tree:0": "lists of the files in directories (at least 1)"} {
		clone := filepath.Join(partialCloneOf(t, repository, filter), "services", "shop")

		_, err := runIn(analysis.Options{Path: clone, Present: present}, "HEAD~1", t.TempDir())

		want := "at the revision HEAD~1, the repository is a partial clone that lacks " + lacks + "; " + churn.Remedy
		if _, isPartial := errors.AsType[churn.Partial](err); !isPartial || err.Error() != want {
			t.Errorf("with the filter %s the error is %v, want %s", filter, err, want)
		}
		if notes := run(t, analysis.Options{Path: clone}).Manifest.Notes; !slices.ContainsFunc(notes, func(note manifest.Note) bool {
			return strings.Contains(note.Text, " is a partial clone that lacks ") && strings.HasSuffix(note.Text, "; "+churn.Remedy+".")
		}) {
			t.Errorf("with the filter %s the notes are %+v, want one that ends as the error", filter, notes)
		}
	}
}

// In each project one commit changes the hub and the wide ones after it, and the other commits something else, so that most
// are not wide. The wide ones are no evidence of the package, and they may have changed what others use of it, which only the
// earlier versions of its files tell.
func TestInAPartialCloneTheWideCommitsCountForWhatOthersUse(t *testing.T) {
	t.Parallel()
	const (
		dependents = "21 other packages of the project depend on this one (threshold: 20). "
		writes     = "unctional coupling to a distant package: writes the variable Now at w/w.go:5 ("
		because    = ", because the earlier versions of the files of the %s could not be read, and neither could what its commits changed of what others use"
	)
	ofHub, ofTarget := fmt.Sprintf(because, "package"), strings.Replace(fmt.Sprintf(because, "package"), "of the package", "of that package", 1)
	use := func(commit int) string { return fmt.Sprintf("package hub\n\nfunc Use() int { return %d }\n", commit) }
	now := func(commit int) string { return use(commit) + "\nvar Now = 0\n" }
	changing := func(commit int) string { return use(commit) + fmt.Sprintf("\nvar Now = %d\n", max(commit, 0)) }
	changed := func(commits string) string {
		return commits + " of the window, the wide ones included, changed the type or the initial value of the variable: its volatility is "
	}
	asksForUse, both := usersOfHub(21, "var X = hub.Use()"), []balance.Severity{balance.Low, balance.Medium}
	for name, test := range map[string]struct {
		users             map[string]string
		hub               func(commit int) string
		wide              int
		kind              balance.Kind
		severities        []balance.Severity // of the whole repository and of the partial clone
		says, partialSays string
	}{
		"a hub": {asksForUse, use, 7, balance.HighAfferentCoupling, both,
			dependents + "The package changed in 8 commits of the window of the history, wide ones included, and none of them changed a declaration that " +
				"another package uses today: the volatility of what they use is Low, so this is acceptable, and only risky if what they use becomes volatile.",
			dependents + "Its volatility is Medium (commits in the window of the history: 8), so the severity is Medium at most. " +
				"Every commit counts, the 7 wide ones too" + ofHub + "."},
		"a variable that wide commits changed": {writerOfHub, changing, 12, balance.GlobalComplexity, []balance.Severity{balance.Medium, balance.Medium},
			"F" + writes + changed("12 commits") + "Medium, so the severity is Medium at most).",
			"F" + writes + "medium volatility; every commit of example.com/shop/hub counts (13), the 12 wide ones too" + ofTarget + ")."},
		"a variable that no commit changed": {writerOfHub, now, 7, balance.GlobalComplexity, both,
			"Acceptable: f" + writes + changed("no commit") + "Low, which neutralizes the distance).",
			"F" + writes + "medium volatility; every commit of example.com/shop/hub counts (8), the 7 wide ones too" + ofTarget + ")."},
		"a variable, with a single wide commit": {writerOfHub, now, 1, balance.GlobalComplexity, []balance.Severity{balance.Low, balance.Low},
			"Acceptable: f" + writes + changed("no commit") + "Low, which neutralizes the distance).",
			"Acceptable: f" + writes + "low volatility neutralizes the distance; every commit of example.com/shop/hub counts (2), the wide one too" + ofTarget + ")."},
	} {
		t.Run(name, func(t *testing.T) {
			repository := repositoryThatChanged(t, together(map[string]string{"hub/hub.go": test.hub(-1)}, test.users), func(commit int) map[string]string {
				files := map[string]string{"other/o.go": fmt.Sprintf("package other\n\nconst O = %d\n", commit)}
				if commit <= test.wide {
					files["hub/hub.go"] = test.hub(commit)
				}
				for i := range 8 {
					if 0 < commit && commit <= test.wide {
						files[fmt.Sprintf("other%d/o.go", i)] = fmt.Sprintf("package other%d\n\nconst O = %d\n", i, commit)
					}
				}
				return files
			})
			for i, path := range []string{repository, partialCloneOf(t, repository, "blob:none")} {
				says := []string{test.says, test.partialSays}[i]

				got := run(t, analysis.Options{Path: path, AllIssues: true})

				at := slices.IndexFunc(got.Report.Issues, func(issue balance.Issue) bool { return issue.Kind == test.kind })
				if at < 0 {
					t.Fatalf("there is no %s among %+v", test.kind, got.Report.Issues)
				}
				if issue := got.Report.Issues[at]; issue.Severity != test.severities[i] || issue.Description != says {
					t.Errorf("in %s the issue is %s and says\n%q, want a %s one that says\n%q", path, issue.Severity, issue.Description, test.severities[i], says)
				}
			}
		})
	}
}
