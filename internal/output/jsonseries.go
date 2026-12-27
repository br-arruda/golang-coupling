package output

import (
	"io"
	"time"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// SeriesJSON is a series for a program.
type SeriesJSON struct {
	Series
	// Version is the one of the tool.
	Version string
}

// seriesDocument names what it has in common with the document of one analysis as that one does.
type seriesDocument struct {
	SchemaVersion   int    `json:"schema_version"`
	AnalyzerVersion string `json:"analyzer_version"`
	ScoringVersion  string `json:"scoring_version"`
	Months          int    `json:"months"`
	// Commits is the number of those of the branch in the window that changed a Go file or a go.mod, tests aside, of which the
	// points and the skipped ones are some.
	Commits int `json:"commits_in_window"`
	// Behind is how many commits of the branch, with no such change, came after the newest of those.
	Behind int `json:"commits_behind_head"`
	// Points are in the order of the branch, from the oldest.
	Points  []pointDocument   `json:"points"`
	Skipped []skippedDocument `json:"skipped"`
	// Manifest is what holds for the whole series.
	Manifest manifestDocument `json:"analysis_manifest"`
}

type pointDocument struct {
	Commit      string            `json:"commit"`
	Date        time.Time         `json:"date"`
	Summary     totalsDocument    `json:"summary"`
	Unknown     int               `json:"unknown_volatility_couplings"`
	Diagnostics int               `json:"diagnostic_issues"`
	Rationale   rationaleDocument `json:"grade_rationale"`
	// History is what was read of it before the commit.
	History historyDocument `json:"history"`
	// Notes are those of the analysis of the commit that are not in the manifest.
	Notes []unseenDocument `json:"notes"`
}

type skippedDocument struct {
	Commit string    `json:"commit"`
	Date   time.Time `json:"date"`
	Reason string    `json:"reason"`
}

// Write writes the document at once, indented and with a line break at the end.
func (s SeriesJSON) Write(w io.Writer) error { return writeIndented(w, s.document()) }

// document needs a point.
func (s SeriesJSON) document() seriesDocument {
	shared := s.shared()
	return seriesDocument{
		SchemaVersion:   schemaVersion,
		AnalyzerVersion: s.Version,
		ScoringVersion:  coupling.ScoringVersion,
		Months:          s.Months,
		Commits:         s.Commits,
		Behind:          s.Behind,
		Points: listOf(s.Points, func(point Point) pointDocument {
			return pointDocument{
				Commit: point.commit, Date: point.date, Summary: point.totals, Unknown: point.unknown, Diagnostics: point.diagnostics,
				Rationale: point.rationale, History: point.history, Notes: noteDocuments(point.own(shared), point.unseen.Names),
			}
		}),
		Skipped: listOf(s.Skipped, func(each Skipped) skippedDocument {
			return skippedDocument{Commit: each.Commit, Date: each.Date.UTC(), Reason: each.Reason}
		}),
		Manifest: manifestOf(shared),
	}
}
