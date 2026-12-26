package output

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// JSON is the whole analysis for a program. Its report has to list all the issues, the Low ones too. It describes every
// blind spot, whatever the summary asks for.
type JSON struct {
	Summary
	// Version is the one of the tool.
	Version string
	// History is how much of it was read; its zero value says that none was.
	History balance.History
	// CoChanges are the pairs of files that changed together.
	CoChanges []balance.CoChange
	// Outside is what the packages of the project use outside it.
	Outside balance.Outside
	// Baseline is what the analysis is compared with, nil when it is with nothing.
	Baseline *Baseline
}

// schemaVersion changes when a field of the document goes away or changes its meaning.
const schemaVersion = 1

// document is what is written. A field that is absent, and one with the text "Unknown", is something that is not known. The
// packages are told by their import paths, and the files by their paths from the analyzed directory, with "/".
type document struct {
	SchemaVersion   int                 `json:"schema_version"`
	AnalyzerVersion string              `json:"analyzer_version"`
	ScoringVersion  string              `json:"scoring_version"`
	Summary         totalsDocument      `json:"summary"`
	Rationale       rationaleDocument   `json:"grade_rationale"`
	Manifest        manifestDocument    `json:"analysis_manifest"`
	History         historyDocument     `json:"history"`
	Outside         outsideDocument     `json:"external_dependencies"`
	Issues          []issueDocument     `json:"issues"`
	CoChanges       []coChangeDocument  `json:"temporal_couplings"`
	Packages        []packageDocument   `json:"packages"`
	Hotspots        []hotspotDocument   `json:"hotspots"`
	Difference      *differenceDocument `json:"diff,omitempty"`
}

type totalsDocument struct {
	Grade             string  `json:"health_grade"`
	Score             rounded `json:"health_score"`
	Packages          int     `json:"total_packages"`
	Couplings         int     `json:"total_couplings"`
	InternalCouplings int     `json:"internal_couplings"`
	ExternalCouplings int     `json:"external_couplings"`
	Critical          int     `json:"critical_issues"`
	High              int     `json:"high_issues"`
	Medium            int     `json:"medium_issues"`
	Low               int     `json:"low_issues"`
}

type rationaleDocument struct {
	Summary   string                 `json:"summary"`
	Dimension balance.Dimension      `json:"dominant_dimension,omitempty"`
	Leading   []contributionDocument `json:"top_issue_types"`
	// Note says how much volatility has to do with the grade.
	Note string `json:"note,omitempty"`
	// AtWorstCase is how many of the issues that drive the grade may be milder once the volatility is known.
	AtWorstCase int `json:"issues_at_worst_case"`
	// Cap says what keeps the grade from being better than a B.
	Cap string `json:"grade_cap,omitempty"`
}

type contributionDocument struct {
	Kind  balance.Kind `json:"issue_type"`
	Count int          `json:"count"`
	Worst string       `json:"highest_severity"`
}

type manifestDocument struct {
	BlindSpots []unseenDocument `json:"blind_spots"`
	Notes      []unseenDocument `json:"notes"`
}

// unseenDocument is a blind spot or a note. Its area never changes, for a program to look for.
type unseenDocument struct {
	Area        string `json:"area"`
	Description string `json:"description"`
	// Names are all of those of a note that writes only the first.
	Names []string `json:"names,omitempty"`
	// Fails says that --check fails with it, whatever else it is asked for: code of now could not be read whole.
	Fails bool `json:"fails_check,omitempty"`
}

// historyDocument has nothing but its first field when no history was read.
type historyDocument struct {
	Read bool `json:"was_read"`
	*windowDocument
}

type windowDocument struct {
	Months int `json:"months"`
	// Cut says that the history lacks commits, so that every number of commits in the document is a lower bound.
	Cut     bool `json:"is_cut"`
	Counted int  `json:"counted_commits"`
	// Wide is how many commits count for nothing, as they changed too many packages at once.
	Wide int `json:"wide_commits"`
}

// rounded is a number with four decimals at most, so that the last bits, which may depend on the processor, never show. As in
// a text, only a score that is 0 or 1 is written so.
type rounded float64

// MarshalJSON writes the number as any other one.
func (r rounded) MarshalJSON() ([]byte, error) {
	return json.Marshal(math.Round(offTheEnds(float64(r), 4)*10000) / 10000)
}

// Write writes the document at once, indented and with a line break at the end.
func (j JSON) Write(w io.Writer) error {
	inside, _ := j.couplings()
	found := evidenceOf(j.Project, j.CoChanges)
	return writeIndented(w, document{
		SchemaVersion:   schemaVersion,
		AnalyzerVersion: j.Version,
		ScoringVersion:  coupling.ScoringVersion,
		Summary:         j.totals(len(j.Project.CountedOutside())),
		Rationale:       j.rationale(),
		Manifest:        manifestOf(j.Manifest),
		History:         historyOf(j.History),
		Outside:         outsideOf(j.Outside, len(j.Project.Packages())),
		Issues:          listOf(j.Report.Issues, found.issue),
		CoChanges:       listOf(balance.MostTogether(j.CoChanges), coChangeOf),
		Packages:        j.packages(inside),
		Hotspots:        j.hotspots(maxHotspotsDocument),
		Difference:      j.Baseline.difference(found, j.Summary),
	})
}

// writeOnOneLine writes a document that only the pages of the panel read: its texts as they are, and a line break at the end.
func writeOnOneLine(w io.Writer, document any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(document)
}

// writeIndented writes a document as every other is written: its texts as they are, but for the characters that a person cannot
// read, which are escaped so that they act on no terminal, and a line break at the end.
func writeIndented(w io.Writer, document any) error {
	text, err := indented(document)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, text)
	return err
}

func indented(document any) (string, error) {
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(document); err != nil {
		return "", err
	}
	return escaped(text.String()), nil
}

// escaped is a document of JSON with the same values, in which what the encoder leaves as it is and a person cannot read is
// written by its number.
func escaped(document string) string {
	var text strings.Builder
	from := 0
	for at, character := range document {
		if character < 0x7f || legible.Is(string(character)) { // the encoder escapes those of ASCII, but for the last one
			continue
		}
		text.WriteString(document[from:at])
		for _, unit := range utf16.Encode([]rune{character}) {
			_, _ = fmt.Fprintf(&text, `\u%04x`, unit)
		}
		from = at + utf8.RuneLen(character)
	}
	return text.String() + document[from:]
}

func (s Summary) totals(outside int) totalsDocument {
	return totalsDocument{
		Grade:             s.Report.Grade.String(),
		Score:             rounded(s.Report.Score),
		Packages:          len(s.Project.Packages()),
		Couplings:         s.Report.InternalCouplings + outside,
		InternalCouplings: s.Report.InternalCouplings,
		ExternalCouplings: outside,
		Critical:          s.Report.Count(balance.Critical),
		High:              s.Report.Count(balance.High),
		Medium:            s.Report.Count(balance.Medium),
		Low:               s.Report.Count(balance.Low),
	}
}

func (s Summary) rationale() rationaleDocument {
	reason := s.Report.Reason
	return rationaleDocument{
		Summary:   reason.Summary,
		Dimension: reason.Dimension,
		Leading: listOf(reason.Leading, func(of balance.Contribution) contributionDocument {
			return contributionDocument{Kind: of.Kind, Count: of.Count, Worst: of.Worst.String()}
		}),
		Note:        reason.VolatilityNote,
		AtWorstCase: reason.AtWorstCase,
		Cap:         s.Report.Cap(),
	}
}

func manifestOf(unseen manifest.Manifest) manifestDocument {
	return manifestDocument{
		BlindSpots: listOf(unseen.BlindSpots, func(spot manifest.BlindSpot) unseenDocument {
			return unseenDocument{Area: spot.Name, Description: spot.Description}
		}),
		Notes: noteDocuments(unseen.Notes, unseen.Names),
	}
}

// noteDocuments has the notes with all the names of those that do not write each, which are given by the name of the note.
func noteDocuments(notes []manifest.Note, names map[string][]string) []unseenDocument {
	return listOf(notes, func(note manifest.Note) unseenDocument {
		return unseenDocument{Area: note.Name, Description: note.Text, Names: names[note.Name], Fails: note.Lacks != ""}
	})
}

func historyOf(history balance.History) historyDocument {
	if !history.Read {
		return historyDocument{}
	}
	return historyDocument{Read: true, windowDocument: &windowDocument{
		Months: history.Months, Cut: history.Cut, Counted: history.Counted, Wide: history.Wide,
	}}
}

// listOf gives what the function makes of each part, and an empty list, which is not null in JSON, for no part.
func listOf[From, To any](parts []From, of func(From) To) []To {
	all := make([]To, len(parts))
	for i, part := range parts {
		all[i] = of(part)
	}
	return all
}
