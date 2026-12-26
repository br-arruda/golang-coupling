package output

import (
	"encoding/json"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// differenceDocument is what changed from a revision. Its lists have the documents of the issues, the resolved ones with the
// evidence of the revision.
type differenceDocument struct {
	Baseline  baselineDocument   `json:"baseline"`
	New       []comparedDocument `json:"new_issues"`
	Resolved  []comparedDocument `json:"resolved_issues"`
	Worsened  []worsenedDocument `json:"worsened_issues"`
	Unchanged int                `json:"unchanged"`
	// LessSevere is there only when an issue of a package that is in another directory now has a lower severity. They are among those
	// that Unchanged counts.
	LessSevere []worsenedDocument `json:"less_severe_issues,omitempty"`
	// NotCompared is there only when nobody knows what some packages were at the revision (balance.Comparison).
	NotCompared []comparedDocument `json:"not_compared_issues,omitempty"`
	// OfTestSupport is there only when what some resolved issues rest on is test support now (balance.Comparison). They have the
	// evidence of the revision.
	OfTestSupport []comparedDocument  `json:"test_support_issues,omitempty"`
	ScoreDelta    deltaNumber         `json:"score_delta"`
	Grades        gradeChangeDocument `json:"grade_change"`
	// Notes has how the issues were found when the packages or their modules are not where they were, and what the analysis of
	// the revision has and the manifest, which is about the current one, does not.
	Notes []unseenDocument `json:"baseline_notes"`
}

// baselineDocument is the revision that the analysis is compared with, as the person named it and by its commit.
type baselineDocument struct {
	Revision string `json:"revision"`
	Commit   string `json:"commit"`
}

// comparedDocument is an issue with its source and its target as the text of the comparison names them. The import paths do
// not say which packages are the same, as they change with the path of a module, and the list of the packages has only those
// of now.
type comparedDocument struct {
	issueDocument
	SourceName string `json:"source_name"`
	TargetName string `json:"target_name"`
}

// worsenedDocument is an issue as it is now, with what it was at the revision.
type worsenedDocument struct {
	comparedDocument
	Was wasDocument `json:"baseline"`
}

type wasDocument struct {
	// ID and Kind are not those of the issue now when a strong coupling took the other of its two kinds, nor is ID when the
	// path of a module changed.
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
func (b *Baseline) difference(now evidence, current Summary) *differenceDocument {
	if b == nil {
		return nil
	}
	changed, namesOfNow := b.Comparison, namesOf(current.Project)
	then := evidenceOf(b.Project, b.CoChanges).compared(namesOf(b.Project))
	return &differenceDocument{
		Baseline:      baselineDocument{Revision: b.Revision, Commit: b.Commit},
		New:           listOf(changed.New, now.compared(namesOfNow)),
		Resolved:      listOf(changed.Resolved, then),
		Worsened:      listOf(changed.Worsened, now.worsened(namesOfNow)),
		Unchanged:     changed.Unchanged,
		LessSevere:    listOf(changed.LessSevere, now.worsened(namesOfNow)),
		NotCompared:   listOf(changed.NotCompared, now.compared(namesOfNow)),
		OfTestSupport: listOf(changed.OfTestSupport, then),
		ScoreDelta:    deltaNumber(changed.ScoreDelta),
		Grades:        gradeChangeDocument{Before: changed.Before.String(), After: changed.After.String()},
		Notes:         noteDocuments(b.notes(current), b.Manifest.Names),
	}
}

// compared gives what documents an issue of the project with these names.
func (e evidence) compared(names names) func(balance.Issue) comparedDocument {
	return func(issue balance.Issue) comparedDocument {
		return comparedDocument{issueDocument: e.issue(issue), SourceName: names.of(issue.Source), TargetName: names.of(issue.Target)}
	}
}

func (e evidence) worsened(names names) func(balance.Change) worsenedDocument {
	compared := e.compared(names)
	return func(issue balance.Change) worsenedDocument {
		return worsenedDocument{
			comparedDocument: compared(issue.Issue),
			Was: wasDocument{
				ID:       identifierOf(issue.Was.Key()),
				Kind:     issue.Was.Kind,
				Severity: issue.Was.Severity.String(),
				Score:    rounded(issue.Was.Score),
				Count:    issue.Was.Count(),
			},
		}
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
