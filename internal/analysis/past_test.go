package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

func TestTheAnalysisOfARevisionAsksGitForNothingOfThePastThatTheOneOfNowRead(t *testing.T) {
	// Others write a variable that a commit changed, and there are files that commits changed together: all that is read of the past.
	repository := shopThatChanged(t)
	rates := filepath.Join(repository, "services", "shop", "internal", "rates", "now.go")
	write(t, rates, "package rates\n\nvar Current int64\n")
	commitChange(t, repository, rates)
	options := analysis.Options{Path: filepath.Join(repository, "services", "shop"), Present: present}
	now := run(t, options)
	revision, err := analysis.RevisionOf(options, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	want := runAt(t, options, "HEAD")
	if len(want.Report.Issues) != 1 || want.Report.Issues[0].Kind != balance.HiddenCoupling || !strings.Contains(learnedOf(want), "Altered:[Current]") {
		t.Fatalf("the analysis is\n%s\nwant a hidden coupling, and a change of a variable that others write", learnedOf(want))
	}
	for name, analyze := range map[string]func(directory string) (*analysis.Analysis, error){
		"for a comparison": func(directory string) (*analysis.Analysis, error) { return revision.Run(directory, now) },
		"for a review": func(directory string) (*analysis.Analysis, error) {
			_, then, err := revision.Review(directory, now)
			return then, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			trace := filepath.Join(t.TempDir(), "trace")
			t.Setenv("GIT_TRACE", trace)

			then, err := analyze(realDirectory(t))

			if err != nil {
				t.Fatal(err)
			}
			told, err := os.ReadFile(trace)
			if err != nil {
				t.Fatal(err)
			}
			_, ofHistory, _ := strings.Cut(string(told), "git rev-list")
			// The commit with no parent is looked at, for the edge of a shallow clone.
			if strings.Count(ofHistory, "\n") != 2 || strings.Count(ofHistory, "git cat-file --batch\n") != 1 {
				t.Errorf("git was asked\n%s", told)
			}
			if got, want := learnedOf(then), learnedOf(want); got != want {
				t.Errorf("the analysis is\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// learnedOf tells the issues, and what the history says of each package.
func learnedOf(of *analysis.Analysis) string {
	var all strings.Builder
	for _, each := range of.Report.Issues {
		all.WriteString(each.Description + "\n")
	}
	for _, each := range of.Project.Packages() {
		traits, _ := of.Project.Traits(each)
		_, _ = fmt.Fprintf(&all, "%s: %+v, %+v\n", each.ImportPath, traits.Volatility, traits.Used)
	}
	return all.String()
}
