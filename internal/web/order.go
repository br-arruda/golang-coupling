package web

import (
	"fmt"
	"slices"
)

// The scores as the document writes them.
const (
	bestScore  = "1.00"
	worstScore = "0.00"
)

// orderOf says in what order couplings of the code are, in words that are true of their scores, and whether these differ, so that
// a row has to say its own. The order is the one of the document. In most projects all have the best score, and a sentence that
// promised the worst first would be false.
//
// More says that what only the history ties comes after them.
func orderOf(lines []line, more bool) (text string, differ bool) {
	scored := slices.DeleteFunc(slices.Clone(lines), func(each line) bool { return each.Score == "" })
	outside := len(lines) - len(scored) // nothing but the strength is known of them
	if len(scored) == 0 {
		return ofModules(outside), false
	}
	first, last := scored[0].Score, scored[len(scored)-1].Score
	ties := orderOfTies(scored)
	which := ""
	switch {
	case more:
		which = " of the code"
	case outside > 0:
		which = " between packages"
	}
	all := fmt.Sprintf("All %d%s", len(scored), which)
	if len(scored) == 2 {
		all = "Both" + which
	}
	switch below := countBelowBest(scored); {
	case len(scored) == 1:
		text = fmt.Sprintf("The balance score%s is %s.", oneOf(which), withPlace(first))
	case first == last:
		text = fmt.Sprintf("%s have the balance score %s: %s.", all, withPlace(first), ties)
	case below == len(scored):
		text = fmt.Sprintf("%s have a balance score below %s: from the lowest.", all, withPlace(bestScore))
	default:
		have, come := "have", "come first"
		if below == 1 {
			have, come = "has", "comes first"
		}
		if first != scored[below-1].Score {
			come += ", from the lowest"
		}
		text = fmt.Sprintf("%d of the %d%s %s a balance score below %s, and %s.", below, len(scored), which, have, withPlace(bestScore), come)
	}
	if first != last && ties != "" {
		text += fmt.Sprintf(" Of those with the same score: %s.", ties)
	}
	switch outside {
	case 0:
	case 1:
		text += " The one to a module outside the project has no score, and comes last."
	default:
		text += fmt.Sprintf(" The %d to modules outside the project have no score, and come last.", outside)
	}
	return text, first != last
}

// oneOf says which one, among others that have no score.
func oneOf(which string) string {
	if which == "" {
		return ""
	}
	return " of the one" + which
}

func ofModules(count int) string {
	if count == 1 {
		return "It is to a module outside the project, which has no balance score."
	}
	return "They are to modules outside the project, which have no balance score: first the module that the most packages use."
}

func withPlace(score string) string {
	switch score {
	case bestScore:
		return score + ", the best there is"
	case worstScore:
		return score + ", the worst there is"
	default:
		return score
	}
}

func countBelowBest(scored []line) int {
	count := 0
	for _, each := range scored {
		if each.Score != bestScore {
			count++
		}
	}
	return count
}

// orderOfTies says the order of those with the same score, or nothing when no two have the same.
func orderOfTies(scored []line) string {
	const strongest = "through which a change passes most easily, and then the most used"
	isTied, isByIssue := false, false
	for i, each := range scored[1:] {
		before := scored[i]
		if each.Score == before.Score {
			isTied = true
			isByIssue = isByIssue || (before.Issue != nil) != (each.Issue != nil)
		}
	}
	switch {
	case !isTied:
		return ""
	case isByIssue:
		return "those with an issue first, then the strongest, " + strongest
	default:
		return "the strongest first, " + strongest
	}
}
