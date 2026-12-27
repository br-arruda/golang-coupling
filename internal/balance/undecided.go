package balance

import (
	"cmp"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// maxReadings is how many ways of taking the undecided imports are looked at one by one.
const maxReadings = 1 << 10

// oneWay is a reading of the project: one way of taking the imports of which nothing tells the module, by the path of the module of each
// choice.
type oneWay []string

// tally is what a reading gives: how many issues of each severity there are in it, and how many couplings.
type tally struct {
	issues    severities
	couplings int
}

// compareTallies puts the one with the more severe issues first, and then the one with fewer couplings.
func compareTallies(a, b tally) int {
	for severity := Critical; severity >= Low; severity-- {
		if order := cmp.Compare(b.issues[severity], a.issues[severity]); order != 0 {
			return order
		}
	}
	return cmp.Compare(a.couplings, b.couplings)
}

// taken is a coupling that is there only in the readings that take this module for this choice.
type taken struct {
	choice int
	module string
}

// resting is an issue that may be another one, or none, in some of the readings.
type resting struct {
	at int
	// decided is how many of the couplings that it is about rest on no choice, and by how many each module gives.
	decided int
	by      map[taken]int
	// ofHub says that the issue is about how many they are, above a limit.
	ofHub bool
	limit uint
}

// severityIn is the severity of the issue in a reading, 0 when it is not there.
func (r resting) severityIn(issue Issue, way oneWay) Severity {
	there := r.decided
	for each, couplings := range r.by {
		if way[each.choice] == each.module {
			there += couplings
		}
	}
	switch {
	case r.ofHub:
		return min(issue.Severity, severityOfCount(there, r.limit))
	case there == 0:
		return 0
	default:
		return issue.Severity
	}
}

// undecided is what the imports of a project of which nothing tells the module may give.
type undecided struct {
	issues  []Issue
	resting []resting
	// fixed has what is there in every reading, and by the couplings that each module gives.
	fixed tally
	by    map[taken]int
	// isFree has the choices on which something of this rests.
	choices []coupling.Choice
	isFree  []bool
}

// once gives the issues as they count: the imports of which nothing tells the module are taken as in the worst of the readings, so that no
// import counts for two modules. An issue that is not there in that one counts as nothing, and stays in the list.
func once(project *coupling.Project, issues []Issue) []Issue {
	if len(project.Choices()) == 0 {
		return issues
	}
	counted, _ := undecidedOf(project, issues).settled(compareTallies)
	return counted
}

// onceForGrade is once with the worst reading by the grade, before the severities. It also gives how many couplings are in that one.
func onceForGrade(project *coupling.Project, issues []Issue, gradeOf func(tally) Grade) (counted []Issue, couplings int) {
	found := undecidedOf(project, issues)
	for _, each := range project.Couplings() {
		if !each.Internal() {
			continue
		}
		if at, isUndecided := project.ChoiceOf(each.Source, each.Target); isUndecided {
			found.by[taken{at, each.Target.ModulePath}]++
			found.isFree[at] = true
		} else {
			found.fixed.couplings++
		}
	}
	return found.settled(func(a, b tally) int { return cmp.Or(cmp.Compare(gradeOf(a), gradeOf(b)), compareTallies(a, b)) })
}

// settled gives the issues as they are in the reading that comes first by the comparison, and its couplings.
func (u undecided) settled(compare func(a, b tally) int) (counted []Issue, couplings int) {
	worst, couplings, isExact := u.worst(compare)
	counted = slices.Clone(u.issues)
	for i := range counted {
		counted[i].less = 0
	}
	for _, each := range u.resting {
		if isExact || !each.ofHub {
			counted[each.at].less = counted[each.at].Severity - each.severityIn(counted[each.at], worst)
		}
	}
	return counted, couplings
}

func undecidedOf(project *coupling.Project, issues []Issue) undecided {
	found := undecided{issues: issues, by: map[taken]int{}, choices: project.Choices(), isFree: make([]bool, len(project.Choices()))}
	packages := map[string]coupling.Package{}
	for _, each := range project.Packages() {
		packages[each.ImportPath] = each
	}
	for at, issue := range issues {
		of := resting{at: at, limit: issue.limit, by: map[taken]int{}}
		add := func(source, target coupling.Package) {
			if choice, isUndecided := project.ChoiceOf(source, target); isUndecided {
				of.by[taken{choice, target.ModulePath}]++
				found.isFree[choice] = true
			} else {
				of.decided++
			}
		}
		switch source, target := packages[issue.Source], packages[issue.Target]; {
		case issue.isOfStrongCoupling():
			add(source, target)
		case issue.Kind == HighAfferentCoupling:
			of.ofHub = true
			for _, each := range project.Dependents(target) {
				add(each, target)
			}
		case issue.Kind == HighEfferentCoupling:
			of.ofHub = true
			for _, each := range project.Dependencies(source) {
				add(source, each)
			}
		}
		if len(of.by) > 0 {
			found.resting = append(found.resting, of)
		} else if issue.Severity == Low || issue.Graded() {
			found.fixed.issues[issue.Severity]++
		}
	}
	return found
}

func (u undecided) tallyOf(way oneWay) tally {
	all := u.fixed
	for each, couplings := range u.by {
		if way[each.choice] == each.module {
			all.couplings += couplings
		}
	}
	for _, each := range u.resting {
		if severity := each.severityIn(u.issues[each.at], way); severity > 0 {
			all.issues[severity]++
		}
	}
	return all
}

// worst is the reading that comes first by the comparison, with its couplings. Where they are too many to look at, each choice is taken by
// itself, as the one with the most severe issues, and it is not exact: an issue about how many couplings a package has then counts whatever
// the reading, and the couplings are as few as any reading has. The grade by it is never better than by the worst.
func (u undecided) worst(compare func(a, b tally) int) (found oneWay, couplings int, isExact bool) {
	way, readings := make(oneWay, len(u.choices)), 1
	for i, each := range u.choices {
		way[i] = each.Among[0]
		if u.isFree[i] {
			readings = min(readings*len(each.Among), maxReadings+1)
		}
	}
	if readings > maxReadings {
		way, couplings = u.worstOfEach(way)
		return way, couplings, false
	}
	worst, least := slices.Clone(way), u.tallyOf(way)
	for range readings - 1 {
		u.next(way)
		if found := u.tallyOf(way); compare(found, least) < 0 {
			worst, least = slices.Clone(way), found
		}
	}
	return worst, least.couplings, true
}

// next makes of a reading the one after it.
func (u undecided) next(way oneWay) {
	for i, each := range u.choices {
		if !u.isFree[i] {
			continue
		}
		if at := slices.Index(each.Among, way[i]) + 1; at < len(each.Among) {
			way[i] = each.Among[at]
			return
		}
		way[i] = each.Among[0]
	}
}

func (u undecided) worstOfEach(way oneWay) (oneWay, int) {
	given := map[taken]tally{}
	for _, each := range u.resting {
		if each.ofHub {
			continue
		}
		for of := range each.by { // it rests on one choice
			all := given[of]
			all.issues[u.issues[each.at].Severity]++
			given[of] = all
		}
	}
	couplings := u.fixed.couplings
	for i, each := range u.choices {
		fewest := u.by[taken{i, each.Among[0]}]
		for _, module := range each.Among {
			fewest = min(fewest, u.by[taken{i, module}])
		}
		couplings += fewest
		way[i] = slices.MinFunc(each.Among, func(a, b string) int { return compareTallies(given[taken{i, a}], given[taken{i, b}]) })
	}
	if len(u.by) > 0 {
		couplings = max(couplings, 1) // with none, no share of the issues is above a limit
	}
	return way, couplings
}
