package output

// differenceDocument is what changed from a revision. Its lists have the documents of the issues, the resolved ones with the
// evidence of the revision.
type differenceDocument struct {
	New        []issueDocument     `json:"new_issues"`
	Resolved   []issueDocument     `json:"resolved_issues"`
	Worsened   []issueDocument     `json:"worsened_issues"`
	Unchanged  int                 `json:"unchanged"`
	ScoreDelta rounded             `json:"score_delta"`
	Grades     gradeChangeDocument `json:"grade_change"`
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
		Worsened:   listOf(changed.Worsened, now.issue),
		Unchanged:  changed.Unchanged,
		ScoreDelta: rounded(changed.ScoreDelta),
		Grades:     gradeChangeDocument{Before: changed.Before.String(), After: changed.After.String()},
	}
}
