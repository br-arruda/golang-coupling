package output

import (
	"io"
	"slices"
	"time"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// PanelHistory is the history for its page of the web panel, as far as it was analyzed: its points are those that --history gives,
// from the same document.
type PanelHistory struct {
	// Name is what the project is called now, for before there is a point.
	Name string
	// Taken are the commits that the history takes, from the oldest.
	Taken []CommitAt
	// Series may have no point yet.
	SeriesJSON
}

// CommitAt is a commit with its date.
type CommitAt struct {
	Commit string
	Date   time.Time
}

type panelHistoryDocument struct {
	PanelVersion int                  `json:"schema_version"`
	Project      string               `json:"project"`
	Months       int                  `json:"months"`
	Commits      []panelHistoryCommit `json:"commits"`
	// Series is what --history gives as a document with the points that are there, and absent before the first of them.
	Series *seriesDocument `json:"series,omitempty"`
}

// panelHistoryCommit has the place of its point in the series, or why it could not be analyzed, and neither while it was not.
type panelHistoryCommit struct {
	panelCommit
	Point *int   `json:"point,omitempty"`
	Why   string `json:"why,omitempty"`
}

// panelCommit is a commit as the pages name it: Short is what an address has, and every text shows.
type panelCommit struct {
	Commit string `json:"commit"`
	Short  string `json:"short"`
	Day    string `json:"day"`
}

func (c CommitAt) forPanel() panelCommit {
	return panelCommit{c.Commit, ShortCommit(c.Commit), dayOf(c.Date)}
}

// Write writes the document at once, on one line.
func (p PanelHistory) Write(w io.Writer) error {
	told := panelHistoryDocument{PanelVersion: panelVersion, Project: legible.Name(p.Name), Months: p.Months, Commits: []panelHistoryCommit{}}
	for _, each := range p.Taken {
		commit := panelHistoryCommit{panelCommit: each.forPanel()}
		if at := slices.IndexFunc(p.Points, func(point Point) bool { return point.commit == each.Commit }); at >= 0 {
			commit.Point = &at
		}
		if at := slices.IndexFunc(p.Skipped, func(skipped Skipped) bool { return skipped.Commit == each.Commit }); at >= 0 {
			commit.Why = legible.Words(p.Skipped[at].Reason)
		}
		told.Commits = append(told.Commits, commit)
	}
	if len(p.Points) > 0 {
		series := p.document()
		told.Series = &series
	}
	return writeOnOneLine(w, told)
}
