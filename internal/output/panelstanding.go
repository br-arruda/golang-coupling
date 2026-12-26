package output

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

func isDiagnostic(issue balance.Issue) bool { return issue.Kind.Diagnostic() }

func isLow(issue balance.Issue) bool { return issue.Severity == balance.Low }

// onlyThose gives the issues of which this is true, in the same order.
func onlyThose(issues []balance.Issue, is func(balance.Issue) bool) []balance.Issue {
	return slices.DeleteFunc(slices.Clone(issues), func(issue balance.Issue) bool { return !is(issue) })
}

// standings says of all the issues, and of those of each severity that has some, how many count for the grade.
func standings(issues []balance.Issue) map[string]string {
	told := map[string]string{}
	if len(issues) > 0 {
		told["all"] = standingOfAll(issues)
	}
	for _, severity := range []balance.Severity{balance.Critical, balance.High, balance.Medium, balance.Low} {
		if these := onlyThose(issues, func(issue balance.Issue) bool { return issue.Severity == severity }); len(these) > 0 {
			told[strings.ToLower(severity.String())] = standingOfAll(these)
		}
	}
	return told
}

// standingOfAll says how many of these issues, which are listed from the worst, count for the grade, and which do not.
func standingOfAll(issues []balance.Issue) string {
	total, graded := len(issues), len(onlyThose(issues, balance.Issue.Graded))
	if total == 1 && graded == 1 {
		return standingOf(issues[0])
	}
	order := ""
	if issues[0].Severity != issues[total-1].Severity {
		order = "The worst first. "
	}
	if graded == total {
		return fmt.Sprintf("%sAll %d count for the grade.", order, total)
	}
	left, what := "Low issues do not.", ""
	if slices.ContainsFunc(issues, isDiagnostic) {
		left, what = "Diagnostics do not.", " A diagnostic is a place to look into, and no verdict."
		if slices.ContainsFunc(issues, isLow) {
			left = "Low issues and diagnostics do not."
		}
	}
	verb := "count"
	if graded == 1 {
		verb = "counts"
	}
	return fmt.Sprintf("%s%d of %d %s for the grade. %s%s", order, graded, total, verb, left, what)
}

// standingOf says whether an issue counts for the grade, and why it does not.
func standingOf(issue balance.Issue) string {
	switch {
	case issue.Graded():
		return "It counts for the grade."
	case isDiagnostic(issue):
		return "A diagnostic. It does not count for the grade."
	default:
		return "A Low issue does not count for the grade."
	}
}
