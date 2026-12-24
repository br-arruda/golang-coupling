package analysis_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

func TestWithoutTheHistoryNoFindingIsMilder(t *testing.T) {
	files := maps.Clone(writesAVariable)
	files["internal/legacy/large.go"] = "package legacy\n\n" + functions(241)
	files["internal/legacy/user.go"] = "package legacy\n\nimport \"example.com/shop/internal/rates\"\n\nvar Rate = rates.Current\n"
	repository, commits := repositoryOf(t, files), 1
	for _, test := range []struct {
		commits        int
		strong, sizeOf balance.Severity
	}{
		{1, balance.Low, balance.Low},
		{6, balance.Medium, balance.Medium},
		{26, balance.High, balance.High},
	} {
		for ; commits < test.commits; commits++ {
			commitChange(t, repository, filepath.Join(repository, "internal", "rates", "now.go"), filepath.Join(repository, "internal", "legacy", "large.go"))
		}
		none := uint(0)
		options := analysis.Options{Path: repository, AllIssues: true, MaxDependencies: &none, MaxDependents: &none}
		with := weighedByVolatility(run(t, options))
		options.WithoutHistory = true
		without := weighedByVolatility(run(t, options))

		if strong, size := with["web -> rates"], with["legacy -> 241 functions, 0 types"]; strong != test.strong || size != test.sizeOf {
			t.Fatalf("with %d commits, the strong coupling is %s and the large package %s, want %s and %s",
				test.commits, strong, size, test.strong, test.sizeOf)
		}
		if len(with) != 5 {
			t.Fatalf("with %d commits, the findings are %v, want 5", test.commits, with)
		}
		for finding, severity := range with {
			if without[finding] < severity {
				t.Errorf("with %d commits, %s is %s with the history and %q without it", test.commits, finding, severity, without[finding])
			}
		}
	}
}

// weighedByVolatility gives the severity of the findings about one package and of the strong couplings, by what each is
// about. The kind is left out, as that of a strong coupling says whether its volatility is known to be High.
func weighedByVolatility(got *analysis.Analysis) map[string]balance.Severity {
	severities := map[string]balance.Severity{}
	for _, issue := range got.Report.Issues {
		if issue.Kind != balance.HiddenCoupling && issue.Kind != balance.AccidentalVolatility {
			about := strings.ReplaceAll(issue.Source+" -> "+issue.Target, "example.com/shop/internal/", "")
			severities[about] = issue.Severity
		}
	}
	return severities
}

func TestWithoutTheHistoryNoProjectIsAnA(t *testing.T) {
	files := map[string]string{"go.mod": "module example.com/shop\n"}
	for i := range 12 {
		files[fmt.Sprintf("p%d/p.go", i)] = fmt.Sprintf("package p%d\n\nfunc Do() {}\n", i)
		files[fmt.Sprintf("hub/use%d.go", i)] = fmt.Sprintf("package hub\n\nimport \"example.com/shop/p%d\"\n\nfunc use%d() { p%d.Do() }\n", i, i, i)
	}
	repository := repositoryOf(t, files)
	commitChange(t, repository, filepath.Join(repository, "hub", "use0.go")) // the first is wide, and alone it is no evidence

	with := run(t, analysis.Options{Path: repository})
	without := run(t, analysis.Options{Path: repository, WithoutHistory: true})

	if with.Report.Grade != balance.GradeA || without.Report.Grade != balance.GradeB {
		t.Errorf("the grade is %s with the history and %s without it, want A and B", with.Report.Grade, without.Report.Grade)
	}
	if want := "The volatility of 12 of 12 internal coupling(s) is not known"; !strings.HasPrefix(without.Report.Reason.Summary, want) {
		t.Errorf("the reason is %q, want it to say %q", without.Report.Reason.Summary, want)
	}
}
