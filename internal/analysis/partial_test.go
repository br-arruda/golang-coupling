package analysis_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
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
	repository := directoryOf(t, writesAVariable)
	git(t, repository, "init", "--quiet", "--initial-branch=main")
	git(t, repository, "add", "--all")
	gitAt(t, repository, present.AddDate(-1, 0, 0), "commit", "--quiet", "--message", "before the window")
	for range 26 {
		commitChange(t, repository, filepath.Join(repository, "internal", "rates", "now.go"))
	}
	for path, want := range map[string]struct {
		severity   balance.Severity
		volatility coupling.Volatility
		read       bool
	}{
		repository: {balance.Medium, coupling.HighVolatility, true},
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
	repository := repositoryOf(t, writesAVariable)
	for range 3 {
		commitChange(t, repository, filepath.Join(repository, "internal", "rates", "now.go"))
	}

	got := run(t, analysis.Options{Path: partialCloneOf(t, repository, "tree:0")})

	wantFacts(t, got, manifest.Facts{
		NoHistory: manifest.PartialClone, LackingHistory: "lists of the files in directories (at least 3)",
		UnknownVolatility: []string{"./internal/rates", "./internal/web"},
	})
}

// The error of a revision and the note of a history say the same of what the person has to do.
func TestAPartialCloneWithoutTheRevisionGivesTheRemedyOfTheNoteOfItsHistory(t *testing.T) {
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
