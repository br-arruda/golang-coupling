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
	// ForDependents says, as --impact does, what counts for those that depend on the package when it is not this level.
	ForDependents string `json:"for_dependents,omitempty"`
}

func (p Panel) volatilityOf(pkg coupling.Package, wasRead bool) panelVolatility {
	traits, _ := p.Project.Traits(pkg)
	evidence := traits.Volatility
	told := panelVolatility{Basis: basisOf(evidence), Subdomain: evidence.Subdomain}
	if level := evidence.Volatility(); level.Known() {
		told.Level = level
	}
	if wasRead {
		told.RestsOn = restsOn(evidence)
		told.ForDependents = sentence(strings.TrimPrefix(Impact{Summary: p.Summary, Of: pkg}.basis(), "; "))
	}
	return told
}

func restsOn(evidence coupling.VolatilityEvidence) string {
	switch evidence.Basis() {
	case coupling.SubdomainBasis:
		return "The configuration declares the subdomain of the package, and that decides before any commit." + notMovedBy(evidence)
	case coupling.OverrideBasis:
		return "The configuration declares this level for the package, and that decides before any commit." + notMovedBy(evidence)
	case coupling.HistoryBasis:
		if !evidence.Volatility().Known() {
			return "The history lacks commits, so there may be more than these, and they do not tell the level."
		}
		return fmt.Sprintf("The level comes from the commits that changed the package in the window of the history, "+
			"the wide ones left out: up to %d is Low, up to %d is Medium, and more is High.",
			coupling.MostCommitsOfLow, coupling.MostCommitsOfMedium)
	default:
		return "No history was read, and the configuration declares nothing of the package."
	}
}

func notMovedBy(evidence coupling.VolatilityEvidence) string {
	if !evidence.HistoryRead {
		return ""
	}
	return " In the window of the history " + atLeast(evidence.HistoryCut) + numbered(evidence.Commits,
		"%d commit changed it, which does not move this level.", "%d commits changed it, which do not move this level.")
}

// sentence makes one of a part of another, and nothing of nothing.
func sentence(part string) string {
	if part == "" {
		return ""
	}
	return strings.ToUpper(part[:1]) + part[1:] + "."
}
