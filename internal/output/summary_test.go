package output

import (
	"errors"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const module = "example.com/shop"

func TestTheSummaryStartsWithTheGradeAndTheReasonForIt(t *testing.T) {
	project := coupling.NewProject(module)
	project.AddPackage(in("internal/order"))
	project.AddPackage(in("internal/store"))
	report := balance.Report{Grade: balance.GradeB, Score: 0.816, Reason: balance.Reason{Summary: "Because of that."}}

	got := written(t, Summary{Name: "shop", Project: project, Report: report})

	want := "Balanced Coupling Analysis: shop\n" +
		"━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n" +
		"\n" +
		"Grade: B | Score: 0.82/1.00 | Packages: 2\n" +
		"Why this grade: Because of that.\n"
	if !strings.HasPrefix(got, want) {
		t.Errorf("the summary is\n%s\nwant it to start with\n%s", got, want)
	}
}

func TestAFailureToWriteIsReturned(t *testing.T) {
	full := errors.New("no space left")

	err := Summary{Name: "shop", Project: coupling.NewProject(module)}.Write(brokenWriter{full})

	if !errors.Is(err, full) {
		t.Errorf("the error is %v, want %v", err, full)
	}
}

type brokenWriter struct{ err error }

func (w brokenWriter) Write([]byte) (int, error) { return 0, w.err }

func written(t *testing.T, summary Summary) string {
	t.Helper()
	var text strings.Builder
	if err := summary.Write(&text); err != nil {
		t.Fatal(err)
	}
	return text.String()
}

func in(directory string) coupling.Package {
	return coupling.Package{ImportPath: module + "/" + directory, ModulePath: module}
}
