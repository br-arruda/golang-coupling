// Package output writes what an analysis concludes, in the forms that a person or a program reads.
package output

import (
	"fmt"
	"io"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// Summary is the short text that tells a person the grade of a project and the reason for it.
type Summary struct {
	// Name is the one of the project. It is never empty.
	Name     string
	Project  *coupling.Project
	Report   balance.Report
	Manifest manifest.Manifest
	// AllIssues says that the Low issues were asked for: without it the report leaves them out.
	AllIssues bool
	// BlindSpots asks for the description of each blind spot, in place of their number.
	BlindSpots bool
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (s Summary) Write(w io.Writer) error {
	_, err := io.WriteString(w, s.heading())
	return err
}

func (s Summary) heading() string {
	return fmt.Sprintf("Balanced Coupling Analysis: %s\n"+
		"━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n\n"+
		"Grade: %s | Score: %.2f/1.00 | Packages: %d\nWhy this grade: %s\n",
		s.Name, s.Report.Grade, s.Report.Score, len(s.Project.Packages()), s.Report.Reason.Summary)
}
