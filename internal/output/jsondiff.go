package output

import (
	"encoding/json"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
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
	// that Unchanged counts, or among the worsened ones when what they count grew.
	LessSevere []worsenedDocument `json:"less_severe_issues,omitempty"`
	// NotCompared is there only when nobody knows what some packages were at the revision (balance.Comparison).
	NotCompared []comparedDocument `json:"not_compared_issues,omitempty"`
	// OfTestSupport is there only when what some resolved issues rest on is test support now (balance.Comparison). They have the
	// evidence of the revision.
	OfTestSupport []comparedDocument `json:"test_support_issues,omitempty"`
	fromElsewhere
	ScoreDelta deltaNumber         `json:"score_delta"`
	Grades     gradeChangeDocument `json:"grade_change"`
	// Notes has how the issues were found when the packages or their modules are not where they were, and what the analysis of
	// the revision has and the manifest, which is about the current one, does not.
	Notes []unseenDocument `json:"baseline_notes"`
}

// fromElsewhere has every package that what it declares shows to be elsewhere since the revision, of which the notes name the first ones. Its
// lists are there only when there is one.
type fromElsewhere struct {
	// Moved are the packages of now that came from another directory.
	Moved []moveDocument `json:"packages_from_elsewhere,omitempty"`
	// Joined are those of the revision that are in another package now, which has more than them.
	Joined []moveDocument `json:"packages_in_others,omitempty"`
}

// moveDocument is a package of now with the one of the revision that it was, or that it has in it, by their directories, and what that rests on.
type moveDocument struct {
	Now string `json:"directory"`
	Was string `json:"directory_at_baseline"`
	// IsInferred is always true: nothing says that they are the same.
	IsInferred bool `json:"is_inferred"`
	Has        int  `json:"declarations"`
	Had        int  `json:"declarations_at_baseline"`
	Both       int  `json:"declarations_in_both"`
	Same       int  `json:"declarations_with_same_text"`
}

func (b *Baseline) fromElsewhere() fromElsewhere {
	tell := func(each coupling.InferredMove) moveDocument {
		return moveDocument{Now: each.Now, Was: each.Was, IsInferred: true, Has: each.Has, Had: each.Had, Both: each.Both, Same: each.Same}
	}
	return fromElsewhere{listOf(b.Moves.Packages, tell), listOf(b.Moves.Joined, tell)}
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

func wasOf(issue balance.Change) wasDocument {
	was := issue.Was
	return wasDocument{ID: identifierOf(was.Key()), Kind: was.Kind, Severity: was.Severity.String(), Score: rounded(was.Score), Count: was.Count()}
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
		fromElsewhere: b.fromElsewhere(),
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
			Was:              wasOf(issue),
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
