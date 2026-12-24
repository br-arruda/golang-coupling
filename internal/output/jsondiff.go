package output

import (
	"encoding/json"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// differenceDocument is what changed from a revision. Its lists have the documents of the issues, the resolved ones with the
// evidence of the revision.
type differenceDocument struct {
	Baseline   baselineDocument    `json:"baseline"`
	New        []issueDocument     `json:"new_issues"`
	Resolved   []issueDocument     `json:"resolved_issues"`
	Worsened   []worsenedDocument  `json:"worsened_issues"`
	Unchanged  int                 `json:"unchanged"`
	ScoreDelta deltaNumber         `json:"score_delta"`
	Grades     gradeChangeDocument `json:"grade_change"`
	// Notes are those of the analysis of the revision that are not in the manifest, which is about the current one.
	Notes []unseenDocument `json:"baseline_notes"`
}

// baselineDocument is the revision that the analysis is compared with, as the person named it and by its commit.
type baselineDocument struct {
	Revision string `json:"revision"`
	Commit   string `json:"commit"`
}

// worsenedDocument is an issue as it is now, with what it was at the revision.
type worsenedDocument struct {
	issueDocument
	Was wasDocument `json:"baseline"`
}

type wasDocument struct {
	// ID and Kind are not those of the issue now when a strong coupling took the other of its two kinds.
	ID       string       `json:"id"`
	Kind     balance.Kind `json:"issue_type"`
	Severity string       `json:"severity"`
	Score    rounded      `json:"balance_score"`
	// Count is in the words of the source or the target of the issue, and absent for an issue that is about no count.
	Count string `json:"count,omitempty"`
}

type gradeChangeDocument struct {
	Before string `json:"baseline"`
	After  string `json:"current"`
}

// difference tells the issues of now with this evidence. It is nil when there is no baseline.
func (b *Baseline) difference(now evidence, current manifest.Manifest) *differenceDocument {
	if b == nil {
		return nil
	}
	changed := b.Comparison
	return &differenceDocument{
		Baseline:   baselineDocument{Revision: b.Revision, Commit: b.Commit},
		New:        listOf(changed.New, now.issue),
		Resolved:   listOf(changed.Resolved, evidenceOf(b.Project, b.CoChanges).issue),
		Worsened:   listOf(changed.Worsened, now.worsened),
		Unchanged:  changed.Unchanged,
		ScoreDelta: deltaNumber(changed.ScoreDelta),
		Grades:     gradeChangeDocument{Before: changed.Before.String(), After: changed.After.String()},
		Notes:      listOf(b.notes(current), noteDocument),
	}
}

func (e evidence) worsened(issue balance.Change) worsenedDocument {
	return worsenedDocument{
		issueDocument: e.issue(issue.Issue),
		Was: wasDocument{
			ID:       identifierOf(issue.Was.Key()),
			Kind:     issue.Was.Kind,
			Severity: issue.Was.Severity.String(),
			Score:    rounded(issue.Was.Score),
			Count:    issue.Was.Count(),
		},
	}
}

// deltaNumber is a difference of scores with the four decimals of any other number, or as many as show that there is one.
type deltaNumber float64

// MarshalJSON writes the number as any other one.
func (d deltaNumber) MarshalJSON() ([]byte, error) {
	number, err := strconv.ParseFloat(deltaText(float64(d), 4), 64)
	if err != nil {
		return nil, err
	}
	return json.Marshal(number)
}
