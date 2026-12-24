package output

import "github.com/br-arruda/golang-coupling/internal/balance"

// diagnostics is how many of the listed issues above Low only ask to be looked into.
func (s Summary) diagnostics() int {
	count := 0
	for _, issue := range s.Report.Issues {
		if issue.Kind.Diagnostic() && issue.Severity > balance.Low {
			count++
		}
	}
	return count
}

// placesToLookInto says how many of the issues that are listed or counted just above are diagnostics, empty when none is.
func (s Summary) placesToLookInto() string { return amongThese(s.diagnostics()) }

// amongThese says that so many of the issues that are told just above are diagnostics, empty when none is.
func amongThese(count int) string {
	if count == 0 {
		return ""
	}
	return numbered(count, "Of these, %d is a diagnostic: a place to look into, and no verdict.",
		"Of these, %d are diagnostics: places to look into, and no verdict.")
}

// whyOf says why the issues of a kind matter, and of a diagnostic that it is one.
func whyOf(kind balance.Kind) string {
	if !kind.Diagnostic() {
		return kind.Why()
	}
	return kind.Why() + " This is a diagnostic: a place to look into, and no verdict. It does not count for the grade."
}

// asksForAction says whether an issue that counts for the grade is High or worse. The first issue tells it, as the
// diagnostics come after the other issues of their severity.
func (s Summary) asksForAction() bool {
	issues := s.Report.Issues
	return len(issues) > 0 && issues[0].Severity >= balance.High && issues[0].Graded()
}
