package balance

import "fmt"

// Gate is what a project has to reach to pass. The zero Gate asks for the defaults.
type Gate struct{}

// What a gate asks for when nothing else is asked.
const (
	DefaultMinGrade    = GradeC
	DefaultMaxCritical = 0
)

// Verdict is what a gate says of a project.
type Verdict struct {
	// Blocking are the reasons for which the project does not pass, none when it passes.
	Blocking []string
}

// Passed says whether nothing blocks the project.
func (v Verdict) Passed() bool { return len(v.Blocking) == 0 }

// Judge says whether a project passes, from the report on it.
func (g Gate) Judge(report Report) Verdict {
	var verdict Verdict
	if report.Grade < DefaultMinGrade {
		verdict.Blocking = append(verdict.Blocking, fmt.Sprintf("Grade %v is below minimum %v", report.Grade, DefaultMinGrade))
	}
	if critical := report.Count(Critical); critical > DefaultMaxCritical {
		verdict.Blocking = append(verdict.Blocking, fmt.Sprintf("%s (max: %d)", counted(critical, "critical issue"), DefaultMaxCritical))
	}
	return verdict
}

// counted is a number with what it counts, in the plural unless it is one.
func counted(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}
