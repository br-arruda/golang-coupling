package output

import (
	"fmt"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

type panelVolatility struct {
	// Level is absent when it is not known.
	Level coupling.Volatility `json:"level,omitempty"`
	// Basis is what the level rests on, or what is not enough to tell it.
	Basis string `json:"basis"`
	// Subdomain is the one that the configuration declares, absent when it declares none.
	Subdomain coupling.Subdomain `json:"subdomain,omitempty"`
	// RestsOn says how the basis gives the level, or why it does not. It is absent for a package that was not read.
	RestsOn string `json:"rests_on,omitempty"`
	// LeftOut says which commits do not count for a level that comes from the commits.
	LeftOut string `json:"left_out,omitempty"`
	// ForDependents says, as --impact does, how volatile is what others use of the package, when that is what its dependents
	// are weighed by.
	ForDependents string `json:"for_dependents,omitempty"`
	// Arrival is what is inferred of files that came from other directories, as --json has it. Nothing here rests on it.
	Arrival *arrivalDocument `json:"files_from_elsewhere,omitempty"`
}

func (p Panel) volatilityOf(pkg coupling.Package, wasRead bool) panelVolatility {
	traits, _ := p.Project.Traits(pkg)
	evidence := traits.Volatility
	told := panelVolatility{Basis: basisOf(evidence), Subdomain: evidence.Subdomain, Arrival: arrivalDocumentOf(traits.Arrival)}
	if level := evidence.Volatility(); level.Known() {
		told.Level = level
	}
	if !wasRead {
		return told
	}
	told.RestsOn = p.restsOn(evidence)
	if told.Level != "" && evidence.Basis() == coupling.HistoryBasis {
		told.LeftOut = fmt.Sprintf("Commits that changed more than %d packages are left out: they say little about any one of them. "+
			"They still count for one thing: a change of what many packages use, or of a variable that another one writes.", p.MostPackages)
	}
	if ofUse, isOfUse := strings.CutPrefix(Impact{Summary: p.Summary, Of: pkg}.basis(), "; the volatility of what others use"); isOfUse {
		told.RestsOn += " This level weighs God Package and High Efferent Coupling, the issues of a large package and of many dependencies."
		told.ForDependents = "The volatility of what others use" + ofUse + ". This level weighs High Afferent Coupling, the issue of many dependents."
	} else {
		told.RestsOn += " This level weighs God Package, High Efferent Coupling and High Afferent Coupling, " +
			"the issues of a large package, of many dependencies and of many dependents."
	}
	return told
}

func (p Panel) restsOn(evidence coupling.VolatilityEvidence) string {
	switch evidence.Basis() {
	case coupling.SubdomainBasis:
		return "The configuration declares the subdomain of the package, and that decides before any commit." + p.notMovedBy(evidence)
	case coupling.OverrideBasis:
		return "The configuration declares this level for the package, and that decides before any commit." + p.notMovedBy(evidence)
	case coupling.HistoryBasis:
		if !evidence.Volatility().Known() {
			return "The history lacks commits, so there may be more than these, and they do not tell the level. " + countsAsHigh
		}
		return fmt.Sprintf("The level comes from the commits that changed the package in %s: up to %d is Low, up to %d is Medium, "+
			"and more is High.", p.window(), coupling.MostCommitsOfLow, coupling.MostCommitsOfMedium)
	default:
		return "No history was read, and the configuration declares nothing of the package. " + countsAsHigh
	}
}

// countsAsHigh has the words of --impact.
const countsAsHigh = "Its volatility is not known, and counts as High."

func (p Panel) notMovedBy(evidence coupling.VolatilityEvidence) string {
	if !evidence.HistoryRead {
		return ""
	}
	return " In " + p.window() + ", " + atLeast(evidence.HistoryCut) + numbered(evidence.Commits,
		"%d commit changed it, which does not move this level.", "%d commits changed it, which do not move this level.")
}

// window says how far back the history was read.
func (p Panel) window() string {
	const window = "the window of the history"
	switch p.Months {
	case 0:
		return window
	case 1:
		return window + ", the last month"
	default:
		return fmt.Sprintf("%s, the last %d months", window, p.Months)
	}
}
