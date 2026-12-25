package analysis_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
)

func TestEveryDetectorFindsItsIssueInOneProject(t *testing.T) {
	got := run(t, withEveryIssue(t))

	wantIssues(t, got,
		"High High Afferent Coupling: 1 dependents -> example.com/shop/internal/rates",
		"High Cascading Change Risk: example.com/shop/internal/web -> example.com/shop/internal/rates",
		"Medium Hidden Coupling: example.com/shop/internal/billing -> example.com/shop/internal/web",
		"Medium Accidental Volatility: example.com/shop/internal/legacy -> example.com/shop/internal/legacy",
		"Low High Efferent Coupling: example.com/shop/internal/web -> 1 dependencies",
		"Low God Package: example.com/shop/internal/legacy -> 121 functions, 0 types",
	)
}

// withEveryIssue makes a repository and gives the options with which its analysis finds an issue of each detector.
func withEveryIssue(t *testing.T) analysis.Options {
	t.Helper()
	files := maps.Clone(writesAVariable)
	files["internal/billing/sum.go"] = "package billing\n"
	files["internal/legacy/large.go"] = "package legacy\n\n" + functions(121)
	files[".coupling.toml"] = "[subdomains]\ncore = ['internal/rates']\ngeneric = ['internal/legacy']\n"
	repository := repositoryOf(t, files)
	in := func(file string) string { return filepath.Join(repository, "internal", filepath.FromSlash(file)) }
	for range 2 {
		commitChange(t, repository, in("web/web.go"), in("billing/sum.go"))
	}
	for day := range 6 {
		commitChangeAt(t, repository, present.AddDate(0, 0, -day), in("legacy/large.go"))
	}
	none := uint(0)
	return analysis.Options{Path: repository, AllIssues: true, MaxDependencies: &none, MaxDependents: &none}
}

func functions(count int) string {
	var text strings.Builder
	for i := range count {
		_, _ = fmt.Fprintf(&text, "func F%d() {}\n", i)
	}
	return text.String()
}

func TestAFunctionWithNoNameToBeCalledByCountsOnlyForTheSizeOfItsPackage(t *testing.T) {
	const blank = "type T int\n\nfunc _(a, b, c int) {}\nfunc _(a, b, c, d int) {}\nfunc (T) _(a, b, c int) {}\n"
	directory := directoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "assert.go": "package shop\n\n" + blank + functions(119),
	})

	got := run(t, analysis.Options{Path: directory, AllIssues: true})

	wantIssues(t, got, "Medium God Package: example.com/shop -> 121 functions, 1 types")
}

func TestTheSameAnalysisGivesTheSameAnswer(t *testing.T) {
	t.Parallel()
	options := withEveryIssue(t)
	first := run(t, options)

	for range 5 {
		if again := run(t, options); !reflect.DeepEqual(again, first) {
			t.Fatalf("one run gives\n%+v\nand another\n%+v", first, again)
		}
	}
}
