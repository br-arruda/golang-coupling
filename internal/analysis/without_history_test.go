package analysis_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

func TestWithoutTheHistoryNoFindingIsMilder(t *testing.T) {
	t.Parallel()
	files := maps.Clone(writesAVariable)
	files["internal/legacy/large.go"] = "package legacy\n\n" + functions(241)
	files["internal/legacy/user.go"] = "package legacy\n\nimport \"example.com/shop/internal/rates\"\n\nvar Rate = rates.Current\n"
	repository := repositoryOf(t, files)
	// With a commit that changed the variable, the coupling of the one that writes it can be High.
	commitFiles(t, repository, map[string]string{
		"internal/rates/now.go": "package rates\n\nvar Current int = 1\n", "internal/legacy/large.go": files["internal/legacy/large.go"] + "\n",
	})
	commits := 2
	for _, test := range []struct {
		commits        int
		strong, sizeOf balance.Severity
	}{
		{2, balance.Low, balance.Low},
		{6, balance.Medium, balance.Medium},
		{26, balance.High, balance.High},
	} {
		commitChanges(t, repository, test.commits-commits, filepath.Join(repository, "internal", "rates", "now.go"), filepath.Join(repository, "internal", "legacy", "large.go"))
		commits = test.commits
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

// balancedProject has a package that calls a function of twelve others, which is enough to certify that it is balanced.
func balancedProject() map[string]string {
	files := map[string]string{"go.mod": "module example.com/shop\n"}
	for i := range 12 {
		files[fmt.Sprintf("p%d/p.go", i)] = fmt.Sprintf("package p%d\n\nfunc Do() {}\n", i)
		files[fmt.Sprintf("hub/use%d.go", i)] = fmt.Sprintf("package hub\n\nimport \"example.com/shop/p%d\"\n\nfunc use%d() { p%d.Do() }\n", i, i, i)
	}
	return files
}

func TestWithoutTheHistoryNoProjectIsAnA(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, balancedProject())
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

func TestAProjectWithAHiddenCouplingIsNotBetterWithoutItsHistory(t *testing.T) {
	t.Parallel()
	const large = "example.com/shop/p2 -> 241 functions, 0 types"
	for _, test := range []struct {
		name          string
		files         map[string]string
		counted       []string
		with, without balance.Grade
	}{
		{"no other issue", nil, nil, balance.GradeA, balance.GradeB},
		{"a large package of a Core subdomain", map[string]string{
			"p2/large.go": "package p2\n\n" + functions(240), ".coupling.toml": "[subdomains]\ncore = ['p2']\n",
		}, []string{large}, balance.GradeD, balance.GradeD},
	} {
		files := balancedProject()
		maps.Copy(files, test.files)
		repository := repositoryOf(t, files)
		commitChanges(t, repository, 8, filepath.Join(repository, "p0", "p.go"), filepath.Join(repository, "p1", "p.go"))

		with := run(t, analysis.Options{Path: repository})
		without := run(t, analysis.Options{Path: repository, WithoutHistory: true})

		if hidden := with.Report.Issues[len(with.Report.Issues)-1]; hidden.Kind != balance.HiddenCoupling || hidden.Severity != balance.High {
			t.Fatalf("with %s, the last issue is a %s %s, want a High Hidden Coupling", test.name, hidden.Severity, hidden.Kind)
		}
		if with.Report.Grade != test.with || without.Report.Grade != test.without {
			t.Errorf("with %s, the grade is %s with the history and %s without it, want %s and %s",
				test.name, with.Report.Grade, without.Report.Grade, test.with, test.without)
		}
		for name, got := range map[string]*analysis.Analysis{"with": with, "without": without} {
			if counted := countedFor(got); !slices.Equal(counted, test.counted) {
				t.Errorf("with %s, the issues that count %s the history are %q, want %q", test.name, name, counted, test.counted)
			}
		}
	}
}

// countedFor gives what the issues that count for the grade are about.
func countedFor(got *analysis.Analysis) []string {
	var counted []string
	for _, issue := range got.Report.Issues {
		if issue.Graded() {
			counted = append(counted, issue.Source+" -> "+issue.Target)
		}
	}
	return counted
}
