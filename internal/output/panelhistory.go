package output

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// PanelHistory is the history for its page of the web panel, as far as it was analyzed: its points are those that --history gives,
// from the same document. The page concludes nothing: when the grade changed, and what differs between two points, is told here.
type PanelHistory struct {
	// Name is what the project is called now, for before there is a point.
	Name string
	// Taken are the commits that the history takes, from the oldest.
	Taken []CommitTaken
	// Issues has those of each point, by the whole name of its commit.
	Issues map[string]IssuesAt
	// Series may have no point yet.
	SeriesJSON
}

// CommitAt is a commit with its date.
type CommitAt struct {
	Commit string
	Date   time.Time
}

// CommitTaken is one that the history takes, with its place among all those of the window that it could take, from 0.
type CommitTaken struct {
	CommitAt
	Place int
}

// IssuesAt is what is kept of the issues of an analysis to compare them with those of another one, without its project.
type IssuesAt struct {
	report balance.Report
	names  names
}

// NewIssuesAt gives the issues of an analysis, whose report has to list all of them.
func NewIssuesAt(found Summary) IssuesAt { return IssuesAt{found.Report, namesOf(found.Project)} }

type panelHistoryDocument struct {
	PanelVersion int    `json:"schema_version"`
	Project      string `json:"project"`
	Months       int    `json:"months"`
	// Answer says whether the grade changed and when, by the points that are there, and Changes has each time that it did, from the newest.
	Answer  string             `json:"answer"`
	Changes []panelGradeChange `json:"changes"`
	// Remedy is what gives a clone the commits that it lacks, when a grade is what it is for lack of them: the answer has its reason.
	Remedy string `json:"remedy,omitempty"`
	// Whole is what differs between the oldest point and the newest, once all are there.
	Whole []string `json:"whole,omitempty"`
	// About says which commits these are, and Legend what their numbers are.
	About  []string `json:"about"`
	Legend []string `json:"legend"`
	// Commits are from the newest.
	Commits []panelHistoryCommit `json:"commits"`
	// Notes are those of the history itself. Each analysis has its own.
	Notes []unseenDocument `json:"notes"`
	// Series is what --history gives as a document with the points that are there, and absent before the first of them.
	Series *seriesDocument `json:"series,omitempty"`
}

// panelGradeChange is a time that the grade changed, with the commit at which it is another one.
type panelGradeChange struct {
	Short string `json:"short"`
	Text  string `json:"text"`
}

// panelHistoryCommit has its numbers and the place of its point in the series, or why it could not be analyzed, and neither while it was not.
type panelHistoryCommit struct {
	panelCommit
	Point   *int   `json:"point,omitempty"`
	Why     string `json:"why,omitempty"`
	Grade   string `json:"grade,omitempty"`
	Numbers string `json:"numbers,omitempty"`
	// Mark tells why the grade has its mark, or that the answer has the reason, and is empty where what differs has the whole of it already.
	Mark string `json:"mark,omitempty"`
	// Step is what differs from the point before, and NoStep why nothing is told of that.
	Step   *panelDifference `json:"step,omitempty"`
	NoStep string           `json:"no_step,omitempty"`
}

// panelDifference is what differs between two points. It says of no issue that it is new or resolved: what came and went between the two is not
// seen, and a package that was not read has none.
type panelDifference struct {
	// From names the point before.
	From string `json:"from"`
	// Numbers are those that are not the same.
	Numbers []string `json:"numbers"`
	// Note says that a part of the difference may be in what is known, and not in the code.
	Note string `json:"note,omitempty"`
	// Grade is there when it is another one.
	Grade *panelGradeStep `json:"grade,omitempty"`
	// Issues say in a line how many differ, and Lists has them by their names. Both are absent when none does.
	Issues string            `json:"issues,omitempty"`
	Lists  []panelIssuesOnly `json:"lists,omitempty"`
}

type panelGradeStep struct {
	Text string `json:"text"`
	// Was and Is are why each of the two has its grade.
	Was string `json:"was"`
	Is  string `json:"is"`
}

// panelIssuesOnly is a list of issues that differ in the same way. They are in the analysis of the commit that is named.
type panelIssuesOnly struct {
	Title  string           `json:"title"`
	Short  string           `json:"short"`
	Issues []panelIssueName `json:"issues"`
}

// panelIssueName is an issue as a list names it.
type panelIssueName struct {
	ID             string       `json:"id"`
	Kind           balance.Kind `json:"issue_type"`
	Severity       string       `json:"severity"`
	Diagnostic     bool         `json:"diagnostic,omitempty"`
	CountsForGrade bool         `json:"counts_for_grade"`
	Source         string       `json:"source"`
	Target         string       `json:"target"`
	// Was says what it was at the other point, for one that is at both.
	Was string `json:"was,omitempty"`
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

func (c CommitAt) inWords() string { return ShortCommit(c.Commit) + " of " + dayOf(c.Date) }

// placed is a commit that the history takes, with its point when it is there.
type placed struct {
	CommitTaken
	point *Point
	at    int
	why   string
}

// isWaiting says that it was not analyzed yet.
func (p placed) isWaiting() bool { return p.point == nil && p.why == "" }

func (p PanelHistory) placed() []placed {
	return listOf(p.Taken, func(taken CommitTaken) placed {
		found := placed{CommitTaken: taken}
		if at := slices.IndexFunc(p.Points, func(point Point) bool { return point.commit == taken.Commit }); at >= 0 {
			found.point, found.at = &p.Points[at], at
		}
		if at := slices.IndexFunc(p.Skipped, func(skipped Skipped) bool { return skipped.Commit == taken.Commit }); at >= 0 {
			found.why = legible.Words(p.Skipped[at].Reason)
		}
		return found
	})
}

// Write writes the document at once, on one line.
func (p PanelHistory) Write(w io.Writer) error {
	all := p.placed()
	told := panelHistoryDocument{
		PanelVersion: panelVersion, Project: legible.Name(p.Name), Months: p.Months,
		About: withText(p.whatTheyAre(len(p.Taken))), Legend: withText(p.legend()), Notes: noteDocuments(p.Notes, nil),
	}
	told.Changes = gradeChanges(all)
	told.Answer = answerOf(all, told.Changes)
	above := p.ofCutHistory()
	if above.reason != "" {
		told.Answer, told.Remedy = told.Answer+" "+above.sentence, above.remedy
	}
	if points := withPoint(all); len(points) > 1 && !slices.ContainsFunc(all, placed.isWaiting) {
		told.Whole = differences(*points[0].point, *points[len(points)-1].point)
	}
	for i, each := range slices.Backward(all) {
		commit := panelHistoryCommit{panelCommit: each.forPanel(), Why: each.why}
		if each.point != nil {
			commit.Point, commit.Grade, commit.Numbers = &each.at, each.point.grade(), each.point.numbers()
			commit.Step, commit.NoStep = p.step(all[:i], each)
			if each.point.isHeldDown() && (commit.Step == nil || commit.Step.Grade == nil) {
				commit.Mark = "* " + each.point.lacking
				if each.point.lacking == above.reason {
					commit.Mark = saidAbove
				}
			}
		}
		told.Commits = append(told.Commits, commit)
	}
	if len(p.Points) > 0 {
		series := p.document()
		told.Series = &series
	}
	return writeOnOneLine(w, told)
}

func withText(sentences []string) []string {
	return slices.DeleteFunc(sentences, func(each string) bool { return each == "" })
}

func withPoint(all []placed) []placed {
	return slices.DeleteFunc(slices.Clone(all), func(each placed) bool { return each.point == nil })
}

// between says how two commits are placed: how many of the window are between them, of which no analysis tells anything.
func between(before, after CommitTaken) string {
	text := fmt.Sprintf("between %s and %s", before.inWords(), after.inWords())
	if left := after.Place - before.Place - 1; left > 0 {
		text += numbered(left, ", with %d commit between the two that was not analyzed", ", with %d commits between the two that were not analyzed")
	}
	return text
}

// gradeChanges are from the newest. A change is between two points that follow each other, whatever is not analyzed yet between them.
func gradeChanges(all []placed) []panelGradeChange {
	changes := []panelGradeChange{}
	points := withPoint(all)
	for i := len(points) - 1; i > 0; i-- {
		before, after := points[i-1], points[i]
		if from, to := before.point.totals.Grade, after.point.totals.Grade; from != to {
			changes = append(changes, panelGradeChange{ShortCommit(after.Commit), fmt.Sprintf("From %s to %s %s", from, to, between(before.CommitTaken, after.CommitTaken))})
		}
	}
	return changes
}

// answerOf is what the page is opened for: when the grade of the project changed.
func answerOf(all []placed, changes []panelGradeChange) string {
	points := withPoint(all)
	waiting, lost := 0, 0
	for _, each := range all {
		if each.isWaiting() {
			waiting++
		} else if each.why != "" {
			lost++
		}
	}
	if len(points) == 0 {
		if waiting > 0 {
			return "No commit was analyzed yet, so nothing is known of the grade."
		}
		return "No commit could be analyzed, so nothing is known of the grade."
	}
	soFar := ""
	if waiting > 0 {
		soFar = fmt.Sprintf("So far, with %d of %d commits analyzed, ", len(points), len(all))
	}
	switch newest := points[len(points)-1].point.totals.Grade; {
	case len(all) == 1:
		return fmt.Sprintf("There is one commit to show, so there is no change to tell. The grade at it is %s.", newest)
	case len(changes) == 1:
		return capitalized(soFar + "the grade went " + strings.ToLower(changes[0].Text[:1]) + changes[0].Text[1:] + ".")
	case len(changes) > 1:
		return capitalized(fmt.Sprintf("%sthe grade changed %d times, and is %s at the newest commit.", soFar, len(changes), newest))
	case waiting > 0:
		return soFar + "the grade is " + newest + " at " + atThose(len(points), lost) + "."
	case lost > 0:
		return "The grade is " + newest + " at " + atThose(len(points), lost) + "."
	default:
		return fmt.Sprintf("The grade is %s at all %d commits.", newest, len(all))
	}
}

// saidAbove is the mark of a grade whose reason the answer has.
const saidAbove = "* For the reason said above."

// lackOfCommits is why a grade is what it is where the clone lacks commits, the sentence of the answer that says it, and what gives them.
type lackOfCommits struct{ reason, sentence, remedy string }

// ofCutHistory says why a grade is what it is where the clone lacks commits, by the reason that the analysis gives for it, and what gives
// them. It names the newest of such points, unless the reason is the same at each. A project that is graded as well without them has none.
func (p PanelHistory) ofCutHistory() lackOfCommits {
	isOfCut := func(point Point) bool {
		return point.history.Read && point.history.Cut && point.unknown > 0 && point.isHeldDown()
	}
	at := -1
	for i, point := range p.Points {
		if isOfCut(point) {
			at = i
		}
	}
	if at < 0 {
		return lackOfCommits{}
	}
	point := p.Points[at]
	found := lackOfCommits{reason: point.lacking, sentence: point.lacking}
	if slices.ContainsFunc(p.Points, func(each Point) bool { return each.lacking != found.reason }) {
		found.sentence = "At " + ShortCommit(point.commit) + ": " + found.reason
	}
	for _, note := range slices.Concat(p.Notes, point.unseen.Notes) {
		if note.Name == "series-cut" || note.Name == "shallow-history" {
			found.remedy = note.Text
			break
		}
	}
	return found
}

// atThose names the points among the commits that were tried.
func atThose(points, lost int) string {
	switch {
	case lost > 0 && points == 1:
		return "the only commit that could be analyzed"
	case lost > 0:
		return fmt.Sprintf("the %d commits that could be analyzed", points)
	case points == 1:
		return "that one"
	default:
		return "each of them"
	}
}

// numbers are the ones of the point in a line, without the severities that have no issue.
func (p Point) numbers() string {
	told := []string{
		"Balance score " + scoreWith(float64(p.totals.Score), scoreDecimals),
		numbered(p.totals.Packages, "%d package", "%d packages"), numbered(p.totals.InternalCouplings, "%d coupling", "%d couplings"),
	}
	var issues []string
	all := 0
	for _, each := range []struct {
		name  string
		count int
	}{{"Critical", p.totals.Critical}, {"High", p.totals.High}, {"Medium", p.totals.Medium}, {"Low", p.totals.Low}} {
		if all += each.count; each.count > 0 {
			issues = append(issues, fmt.Sprintf("%d %s", each.count, each.name))
		}
	}
	if all == 0 {
		return strings.Join(append(told, "no issue"), " · ")
	}
	text := numbered(all, "%d issue", "%d issues")
	if p.diagnostics > 0 {
		text += numbered(p.diagnostics, ", %d of them a diagnostic", ", %d of them diagnostics")
	}
	return strings.Join(append(told, text+": "+strings.Join(issues, ", ")), " · ")
}

// differences are the numbers of two points that are not the same.
func differences(before, after Point) []string {
	told := []string{}
	if one, other := float64(before.totals.Score), float64(after.totals.Score); one != other {
		told = append(told, "Balance score "+strings.ReplaceAll(scoreChange(one, other), "->", "→"))
	}
	for _, each := range counts {
		if was, is := each.of(before), each.of(after); was != is {
			told = append(told, fmt.Sprintf("%s %d → %d (%+d)", each.title, was, is, is-was))
		}
	}
	return told
}

// step compares a point with the last one before it, unless one between the two is not analyzed yet: that one may be what it is compared with.
func (p PanelHistory) step(earlier []placed, after placed) (*panelDifference, string) {
	if len(earlier) == 0 {
		return nil, "It is the oldest of these commits, so there is none to compare it with."
	}
	var before placed
	for _, each := range slices.Backward(earlier) {
		if each.isWaiting() {
			return nil, "What differs from the commit before it here is told once that one is analyzed."
		}
		if before = each; each.point != nil {
			break
		}
	}
	if before.point == nil {
		return nil, "None of the commits before it here could be analyzed, so there is none to compare it with."
	}
	from := "What differs from " + ShortCommit(before.Commit) + ", the one before here"
	if left := after.Place - before.Place - 1; left > 0 {
		from += numbered(left, ", with %d commit between the two", ", with %d commits between the two")
	}
	told := &panelDifference{From: from, Numbers: differences(*before.point, *after.point)}
	if was, is := before.point.totals.Grade, after.point.totals.Grade; was != is {
		told.Grade = &panelGradeStep{fmt.Sprintf("The grade went from %s to %s.", was, is), before.point.rationale.Summary, after.point.rationale.Summary}
	}
	if before.point.unknown != after.point.unknown {
		told.Note = otherUnknown
	}
	told.Issues, told.Lists = issuesBetween(p.Issues[before.Commit], p.Issues[after.Commit], ShortCommit(before.Commit), ShortCommit(after.Commit))
	return told, ""
}

// issuesThatDiffer are those that do so in the same way, in the analysis that has them.
type issuesThatDiffer struct {
	title, line string
	of          IssuesAt
	short       string
	changes     []balance.Change
}

// weight is that of the first of them, which weighs most.
func (i issuesThatDiffer) weight() balance.Severity {
	if len(i.changes) == 0 {
		return 0
	}
	return worstCounted(i.changes[0])
}

// worstCounted is the greatest severity with which an issue counts for the grade at one of the two points, and nothing when it counts at none.
func worstCounted(change balance.Change) (most balance.Severity) {
	for _, each := range []balance.Issue{change.Issue, change.Was} {
		if each.Kind != "" && each.Graded() {
			most = max(most, each.Severity)
		}
	}
	return most
}

// issuesBetween tells the issues that are not the same at two points, by the keys by which --baseline finds an issue in another report. What
// moved the grade comes first: the list with the worst issue that counts, and, of two alike, what is worse before what is only at one of the
// two points, or what is milder when the grade is better.
func issuesBetween(before, after IssuesAt, beforeName, afterName string) (string, []panelIssuesOnly) {
	changed := balance.Compare(before.report, after.report)
	milder := listOf(balance.Compare(after.report, before.report).Worsened, func(each balance.Change) balance.Change {
		return balance.Change{Issue: each.Was, Was: each.Issue}
	})
	kinds := []issuesThatDiffer{
		{"In both, and worse here", "%d worse here", after, afterName, changed.Worsened},
		{"In this list and not in the one before", "%d only here", after, afterName, balance.NewOnes(changed.New)},
		{"In the one before and not in this list", "%d only in the one before", before, beforeName, balance.NewOnes(changed.Resolved)},
		{"In both, and milder here", "%d milder here", after, afterName, milder},
	}
	if after.report.Grade > before.report.Grade {
		slices.Reverse(kinds)
	}
	for _, each := range kinds {
		slices.SortStableFunc(each.changes, func(a, b balance.Change) int { return cmp.Compare(worstCounted(b), worstCounted(a)) })
	}
	slices.SortStableFunc(kinds, func(a, b issuesThatDiffer) int { return cmp.Compare(b.weight(), a.weight()) })
	var lines []string
	var lists []panelIssuesOnly
	for _, each := range kinds {
		if len(each.changes) == 0 {
			continue
		}
		lines = append(lines, fmt.Sprintf(each.line, len(each.changes)))
		lists = append(lists, panelIssuesOnly{fmt.Sprintf("%s: %d", each.title, len(each.changes)), each.short, listOf(each.changes, each.of.named)})
	}
	if len(lists) == 0 {
		return "", nil
	}
	return "Issues that differ: " + strings.Join(lines, ", "), lists
}

func (i IssuesAt) named(change balance.Change) panelIssueName {
	return panelIssueName{
		ID: identifierOf(change.Key()), Kind: change.Kind, Severity: change.Severity.String(),
		Diagnostic: change.Kind.Diagnostic(), CountsForGrade: change.Graded(),
		Source: legible.Name(i.names.of(change.Source)), Target: legible.Name(i.names.of(change.Target)), Was: whatItWas(change),
	}
}

// whatItWas tells of an issue that is at two points what is another thing at the later one, and is empty for one that is at one point alone.
func whatItWas(change balance.Change) string {
	was := change.Was
	if was == (balance.Issue{}) {
		return ""
	}
	var told []string
	if was.Severity != change.Severity {
		told = append(told, was.Severity.String())
	}
	if was.Kind != change.Kind {
		told = append(told, string(was.Kind))
	}
	switch count := change.Count(); {
	case count != was.Count():
		told = append(told, was.Count())
	case count == "" && change.ScoreMoved():
		now, before := apart(change.Score, was.Score)
		score := fmt.Sprintf("Score %s → %s", before, now)
		if len(told) == 0 {
			return score
		}
		return "It was " + strings.Join(told, ", ") + " · " + score
	}
	return "It was " + strings.Join(told, ", ")
}
