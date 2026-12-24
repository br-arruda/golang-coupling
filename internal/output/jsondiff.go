package output

import "github.com/br-arruda/golang-coupling/internal/balance"

// differenceDocument is what changed from a revision. Its lists have the documents of the issues, the resolved ones with the
// evidence of the revision.
type differenceDocument struct {
	New        []issueDocument     `json:"new_issues"`
	Resolved   []issueDocument     `json:"resolved_issues"`
	Worsened   []worsenedDocument  `json:"worsened_issues"`
	Unchanged  int                 `json:"unchanged"`
	ScoreDelta rounded             `json:"score_delta"`
	Grades     gradeChangeDocument `json:"grade_change"`
}

// worsenedDocument is an issue as it is now, with what it was at the revision.
type worsenedDocument struct {
	issueDocument
	Was wasDocument `json:"baseline"`
}

type wasDocument struct {
	Severity string  `json:"severity"`
	Score    rounded `json:"balance_score"`
	// Count is in the words of the source or the target of the issue, and absent for an issue that is about no count.
	Count string `json:"count,omitempty"`
}

type gradeChangeDocument struct {
	Before string `json:"baseline"`
	After  string `json:"current"`
}

// difference tells the issues of now with this evidence. It is nil when there is no baseline.
func (b *Baseline) difference(now evidence) *differenceDocument {
	if b == nil {
		return nil
	}
	changed := b.Comparison
	return &differenceDocument{
		New:        listOf(changed.New, now.issue),
		Resolved:   listOf(changed.Resolved, evidenceOf(b.Project, b.CoChanges).issue),
		Worsened:   listOf(changed.Worsened, now.worsened),
		Unchanged:  changed.Unchanged,
		ScoreDelta: rounded(changed.ScoreDelta),
		Grades:     gradeChangeDocument{Before: changed.Before.String(), After: changed.After.String()},
	}
}

func (e evidence) worsened(issue balance.Change) worsenedDocument {
	return worsenedDocument{
		issueDocument: e.issue(issue.Issue),
		Was:           wasDocument{Severity: issue.Was.Severity.String(), Score: rounded(issue.Was.Score), Count: issue.Was.Count()},
	}
}
