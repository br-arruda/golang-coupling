package balance

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Reason explains the grade of a project.
type Reason struct {
	// Summary is the whole explanation, in one line.
	Summary string
	// Leading are the kinds of the issues that drive the grade, those that weigh most, three at most. With a High or a
	// Critical issue, or with no coupling, the Medium ones drive nothing and are not counted here.
	Leading []Contribution
	// Dimension is the one that weighs most among the issues that drive the grade. It is empty when none does, when the size of
	// packages and the number of their couplings, which are about no dimension, weigh as much, and when every coupling is balanced.
	Dimension Dimension
	// VolatilityNote says how many of the issues that count are of volatility, and how many diagnostics do not count, empty
	// when there is neither.
	VolatilityNote string
	// AtWorstCase is how many of the issues that drive the grade have their severity only because a volatility is not known.
	AtWorstCase int
	// WorstCaseNote says that the grade is what it is for lack of evidence too, and what would give it, empty when it is not.
	WorstCaseNote string
}

// Contribution is the part that the issues of one kind have in a grade.
type Contribution struct {
	Kind  Kind
	Count int
	// Worst is the greatest severity among them.
	Worst Severity
}

// Dimension is the one of the model that an issue is mostly about. Its text is the name a person reads.
type Dimension string

// The dimensions.
const (
	StrengthDimension   Dimension = "strength"
	DistanceDimension   Dimension = "distance"
	VolatilityDimension Dimension = "volatility"
)

// The kinds that are graded and that are about how two packages are coupled, by dimension. The others count what a package has:
// its functions and types, the packages that it depends on, or those that depend on it.
var dimensions = map[Kind]Dimension{
	GlobalComplexity:    DistanceDimension,
	CascadingChangeRisk: VolatilityDimension,
	PrimitiveObsession:  StrengthDimension,
}

// weight is how much a graded issue of this severity counts in the reason for the grade.
func (s Severity) weight() int { return int(s) }

// reasonFor explains the grade of a report from the issues that it lists.
func reasonFor(report Report, history History) Reason {
	listed, internalCouplings := asCounted(report.Issues), report.InternalCouplings
	limit := report.Cap() // what keeps the grade from being better than a B, empty when nothing does
	issues := graded(listed)
	diagnostics := countIf(listed, func(issue Issue) bool { return issue.Kind.Diagnostic() })
	uncounted := notGraded(diagnostics, "diagnostic(s)")
	if len(issues) == 0 {
		return Reason{VolatilityNote: uncounted, Summary: inOneLine(
			cmp.Or(limit, lackOfIssues(internalCouplings)), uncounted, notGraded(len(listed)-diagnostics, "low issue(s)"))}
	}
	if internalCouplings == 0 && !slices.ContainsFunc(issues, isSevere) {
		return Reason{VolatilityNote: uncounted, Summary: inOneLine(
			limit, fmt.Sprintf("%d medium issue(s) reported, with no coupling to weigh against.", len(issues)), uncounted)}
	}
	drivers := driving(issues)
	reason := Reason{
		Leading:        leadingKinds(drivers),
		VolatilityNote: volatilityNote(issues, uncounted),
		AtWorstCase:    countIf(drivers, Issue.AtWorstCase),
	}
	reason.WorstCaseNote = worstCaseNote(reason.AtWorstCase, drivers, history)
	contributor := ""
	if report.Score < 1 {
		reason.Dimension = dominantDimension(drivers)
	} else if internalCouplings > 0 {
		contributor = "; every coupling is balanced, and none lowers the score"
	}
	if reason.Dimension != "" {
		contributor = fmt.Sprintf("; %s is the largest contributor", reason.Dimension)
	}
	reason.Summary = inOneLine(
		fmt.Sprintf("Driven by %s, led by %s%s.", severityPhrase(drivers), kindsPhrase(reason.Leading), contributor),
		reason.VolatilityNote, reason.WorstCaseNote, limit,
	)
	return reason
}

// inOneLine joins the sentences that are not empty.
func inOneLine(sentences ...string) string {
	return strings.Join(slices.DeleteFunc(sentences, func(each string) bool { return each == "" }), " ")
}

// worstCaseNote is the one for this number of the issues that drive the grade.
func worstCaseNote(count int, drivers []Issue, history History) string {
	if count == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %s at worst case, for a volatility that is not known: "+
		"%s would settle this.", count, severityPhrase(drivers), history.settling())
}

// settling is what would make known the volatility that is not. Of a history that was read whole there is no more to read:
// it is no evidence, as when most of its commits are wide.
func (h History) settling() string {
	const declared = "declared subdomains"
	switch {
	case !h.Read:
		return "the history or " + declared
	case h.Cut:
		return "the whole history or " + declared
	default:
		return declared
	}
}

// driving gives the issues that make the grade what it is: the High and the Critical ones, or the Medium ones when there
// is none of those.
func driving(graded []Issue) []Issue {
	if !slices.ContainsFunc(graded, isSevere) {
		return graded
	}
	return slices.DeleteFunc(slices.Clone(graded), func(issue Issue) bool { return !isSevere(issue) })
}

func isSevere(issue Issue) bool { return issue.Severity >= High }

func leadingKinds(issues []Issue) []Contribution {
	contributions, weights := map[Kind]Contribution{}, map[Kind]int{}
	for _, issue := range issues {
		before := contributions[issue.Kind]
		contributions[issue.Kind] = Contribution{issue.Kind, before.Count + 1, max(before.Worst, issue.Severity)}
		weights[issue.Kind] += issue.Severity.weight()
	}
	ranked := slices.SortedFunc(maps.Values(contributions), func(a, b Contribution) int {
		return cmp.Or(
			cmp.Compare(weights[b.Kind], weights[a.Kind]),
			cmp.Compare(b.Count, a.Count),
			cmp.Compare(a.Kind, b.Kind),
		)
	})
	return ranked[:min(3, len(ranked))]
}

// dominantDimension gives a tie to the volatility, then to the distance. It is empty when no dimension weighs more than the
// issues that are about none.
func dominantDimension(issues []Issue) Dimension {
	weights := map[Dimension]int{}
	for _, issue := range issues {
		weights[dimensions[issue.Kind]] += issue.Severity.weight()
	}
	byPrecedence := []Dimension{"", VolatilityDimension, DistanceDimension, StrengthDimension}
	return slices.MaxFunc(byPrecedence, func(a, b Dimension) int { return cmp.Compare(weights[a], weights[b]) })
}

// volatilityNote puts what the volatility contributes before what is said of the diagnostics, if anything.
func volatilityNote(issues []Issue, uncounted string) string {
	volatile := countIf(issues, func(issue Issue) bool { return dimensions[issue.Kind] == VolatilityDimension })
	contributes := fmt.Sprintf("Volatility/churn contributes through %d issue(s)", volatile)
	switch {
	case volatile == 0:
		return uncounted
	case uncounted == "":
		return contributes + "."
	default:
		return contributes + ", plus " + uncounted
	}
}

func severityPhrase(drivers []Issue) string {
	if isSevere(drivers[0]) {
		return fmt.Sprintf("%d high/critical issue(s)", len(drivers))
	}
	return fmt.Sprintf("%d medium issue(s)", len(drivers))
}

func kindsPhrase(contributions []Contribution) string {
	names := make([]string, len(contributions))
	for i, each := range contributions {
		names[i] = fmt.Sprintf("%s (%d)", each.Kind, each.Count)
	}
	return strings.Join(names, ", ")
}

// notGraded says how many of the listed issues did not count, empty when none did.
func notGraded(count int, what string) string {
	if count == 0 {
		return ""
	}
	return fmt.Sprintf("%d %s reported but not graded.", count, what)
}

func lackOfIssues(internalCouplings int) string {
	return fmt.Sprintf("No graded coupling issues across %d internal coupling(s); grade reflects low issue density.", internalCouplings)
}

// shortage says what is missing for a grade better than a B, of evidence that does not certify one. The row "Grade" of the table in the
// README names each of these cases, in this order: one that is added here, and to certifies, goes there too.
func (e evidence) shortage() string {
	var reasons []string
	var missing string
	switch counted := e.couplings + e.fewer; {
	case counted == 0:
		missing = "0 internal couplings:"
	case counted >= enoughCouplings && e.unknown > 0:
		missing = fmt.Sprintf("The volatility of %d of %d internal coupling(s) is not known:", e.unknown, counted)
	case e.unknown > 0:
		missing = fmt.Sprintf("%d internal coupling(s): fewer than %d, and the volatility of %d is not known,",
			counted, enoughCouplings, e.unknown)
	case counted < enoughCouplings:
		missing = fmt.Sprintf("%d internal coupling(s): fewer than %d,", counted, enoughCouplings)
	case e.couplings < enoughCouplings && e.ofAnother == 0:
		missing = fmt.Sprintf("%d of %d internal coupling(s) are of only one of the modules that an import may be of, and fewer than %d are not:",
			e.fewer, counted, enoughCouplings)
	}
	if missing != "" {
		reasons = append(reasons, missing)
	}
	if e.notCheckedOut > 0 {
		reasons = append(reasons, fmt.Sprintf("%d Go file(s) are not in the sparse checkout:", e.notCheckedOut))
	}
	if e.isSparseNotAsked {
		reasons = append(reasons, "the checkout of this repository is sparse, and git could not be asked which files its list leaves out:")
	}
	if e.sparseNotAskedBelow > 0 {
		reasons = append(reasons, fmt.Sprintf("%d repository(ies) below the analyzed directory have a sparse checkout, and git could not be asked which files it leaves out:", e.sparseNotAskedBelow))
	}
	if e.submodules > 0 {
		reasons = append(reasons, fmt.Sprintf("%d submodule(s) with Go code of the project were not read:", e.submodules))
	}
	if e.packages > 0 {
		reasons = append(reasons, fmt.Sprintf("%d package(s) or module(s) with which the project is built were not read:", e.packages))
	}
	if e.ofAnother > 0 {
		reasons = append(reasons, fmt.Sprintf("%d package(s) that an import may be of are not in one of the modules that share their path:", e.ofAnother))
	}
	if e.unchecked > 0 {
		reasons = append(reasons, fmt.Sprintf("%d package(s) have code whose types could not be checked:", e.unchecked))
	}
	for i := range reasons[:len(reasons)-1] {
		reasons[i] = strings.TrimRight(reasons[i], ":,")
	}
	reasons[0] = strings.ToUpper(reasons[0][:1]) + reasons[0][1:]
	return strings.Join(reasons, ", and ") + " too little data to certify balance; grade capped at B."
}
