package output

import (
	"cmp"
	"io"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// HotspotsJSON is the ranking of the packages for a program. It has every issue of each, whatever the text asks for.
type HotspotsJSON struct {
	Hotspots
	// Version is the one of the tool.
	Version string
}

type hotspotsDocument struct {
	SchemaVersion   int               `json:"schema_version"`
	AnalyzerVersion string            `json:"analyzer_version"`
	ScoringVersion  string            `json:"scoring_version"`
	Hotspots        []hotspotDocument `json:"hotspots"`
	Manifest        manifestDocument  `json:"analysis_manifest"`
}

// hotspotDocument is a package that is ranked. Its place in the list is its rank.
type hotspotDocument struct {
	Package namedDocument `json:"package"`
	// Weight is that of the issues that count for the grade.
	Weight int `json:"issues_weight"`
	// Affected is how many packages a change may reach, as in the document of an impact.
	Affected int                    `json:"total_affected"`
	Issues   []hotspotIssueDocument `json:"issues"`
}

// hotspotIssueDocument is a part of the issueDocument of the same issue, which has the same identifier.
type hotspotIssueDocument struct {
	ID             string       `json:"id"`
	Kind           balance.Kind `json:"issue_type"`
	Severity       string       `json:"severity"`
	Source         string       `json:"source"`
	Target         string       `json:"target"`
	Description    string       `json:"description"`
	CountsForGrade bool         `json:"counts_for_grade"`
}

// Write writes the document at once, indented and with a line break at the end.
func (h HotspotsJSON) Write(w io.Writer) error {
	return writeIndented(w, hotspotsDocument{
		SchemaVersion:   schemaVersion,
		AnalyzerVersion: h.Version,
		ScoringVersion:  coupling.ScoringVersion,
		Hotspots:        h.hotspots(cmp.Or(h.Count, maxHotspotsDocument)),
		Manifest:        manifestOf(h.Manifest),
	})
}

// hotspots are the documents of the first ones, up to this number.
func (s Summary) hotspots(count int) []hotspotDocument {
	return listOf(s.ranked(count), func(each balance.Hotspot) hotspotDocument {
		return hotspotDocument{
			Package: s.named(each.Package), Weight: each.Weight, Affected: each.Reach, Issues: listOf(each.Issues, hotspotIssueOf),
		}
	})
}

func hotspotIssueOf(issue balance.Issue) hotspotIssueDocument {
	return hotspotIssueDocument{
		ID:             identifierOf(issue.Key()),
		Kind:           issue.Kind,
		Severity:       issue.Severity.String(),
		Source:         issue.Source,
		Target:         issue.Target,
		Description:    issue.Description,
		CountsForGrade: issue.Graded(),
	}
}
