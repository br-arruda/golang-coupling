package balance

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// StrongCouplings finds the strong couplings to a distant package of the project. Each one is High unless its volatility
// is known to be less than that (ADR-005), or the history shows that the state that the two packages share does not change.
func StrongCouplings(project *coupling.Project) []Issue {
	var found []Issue
	for _, c := range project.Couplings() {
		if c.Strength.IsStrong() && c.Distance == coupling.DifferentPackage {
			found = append(found, strongCoupling(project, c))
		}
	}
	return found
}

func strongCoupling(project *coupling.Project, c coupling.Coupling) Issue {
	named, _ := firstReference(c, func(kind coupling.Kind) bool { return kind.Strength() == c.Strength })
	strong := whatIsStrong(c, named)
	if write, volatile := volatileBySource(project, c); volatile && write != named {
		strong += "; it also " + withPlace(write)
	}
	issue := Issue{
		Kind:     GlobalComplexity,
		Severity: High,
		Source:   c.Source.ImportPath,
		Target:   c.Target.ImportPath,
		Action:   strongKinds[named.Kind].action,
		Score:    c.Score(),

		atWorstCase: !c.Volatility.Known(),
	}
	opening, note := string(c.Strength)+" coupling", "its volatility is "+notTakenAsStable+", "+notLowered
	switch c.Volatility {
	case coupling.HighVolatility:
		still, why := stateInHistory(project, c)
		note = originsOfVolatility(project, c) + why
		if still {
			issue.Severity = Medium
		} else {
			issue.Kind = CascadingChangeRisk
			issue.volatileByHistory = isVolatileByHistory(project, c)
		}
	case coupling.MediumVolatility:
		issue.Severity = Medium
		note = "medium volatility"
	case coupling.LowVolatility:
		issue.Severity = Low
		opening = "Acceptable: " + strings.ToLower(opening)
		note = "low volatility neutralizes the distance"
	}
	issue.Description = fmt.Sprintf("%s to a distant package: %s (%s).", opening, strong, note)
	return issue
}

// firstReference is the first of the references of the coupling whose kind is wanted; false when there is none.
func firstReference(c coupling.Coupling, wanted func(coupling.Kind) bool) (coupling.Reference, bool) {
	for _, reference := range c.References {
		if wanted(reference.Kind) {
			return reference, true
		}
	}
	return coupling.Reference{}, false
}

// volatileBySource says whether the coupling is as volatile as its source, which counts only when the source writes a
// variable of the target (ADR-007), and gives that write.
func volatileBySource(project *coupling.Project, c coupling.Coupling) (coupling.Reference, bool) {
	write, writes := firstReference(c, func(kind coupling.Kind) bool { return kind == coupling.VariableWrite })
	return write, writes && volatilityOf(project, c.Source).Volatility() == c.Volatility
}

// stateInHistory says whether the variables of the target that the source writes are all that makes the coupling strong and
// the history, which alone shows its volatility, shows that none of them changed: the packages change often, and the state
// that they share does not, so nothing cascades through it. It gives the words for that, or for why nobody looked.
func stateInHistory(project *coupling.Project, c coupling.Coupling) (isUnchanged bool, why string) {
	if c.Strength != coupling.VariableWrite.Strength() || !isVolatileByHistory(project, c) {
		return false, ""
	}
	target, _ := project.Traits(c.Target)
	if because := whyNotRead(target.Exports, "the other package"); because != "" {
		return false, "; every commit counts, " + because
	}
	var written []string
	for _, reference := range c.References {
		if reference.Kind == coupling.VariableWrite && !slices.Contains(written, reference.Name) {
			written = append(written, reference.Name)
		}
	}
	if !target.LeftUnchanged(written...) {
		return false, ""
	}
	unchanged := "the variable"
	if len(written) > 1 {
		unchanged = fmt.Sprintf("any of the %d variables", len(written))
	}
	return true, "; no commit of the window changed " + unchanged + ", " + mediumAtMost
}

func volatilityOf(project *coupling.Project, pkg coupling.Package) coupling.VolatilityEvidence {
	traits, _ := project.Traits(pkg)
	return traits.Volatility
}

// withPlace says what a strong reference does, to what and where.
func withPlace(reference coupling.Reference) string {
	return fmt.Sprintf("%s %s at %s:%d", strongKinds[reference.Kind].use, reference.Name, reference.File, reference.Line)
}

// whatIsStrong names a reference with its place, and counts the strong ones of the coupling.
func whatIsStrong(c coupling.Coupling, named coupling.Reference) string {
	text := withPlace(named)
	strong := 0
	for _, reference := range c.References {
		if reference.Kind.Strength().IsStrong() {
			strong++
		}
	}
	if strong > 1 {
		text += fmt.Sprintf(", one of %d strong references", strong)
	}
	return text
}

// strongKinds says of each strong kind what such a reference does to what it names, and what to do about it.
var strongKinds = map[coupling.Kind]struct{ use, action string }{
	coupling.VariableWrite: {
		use: "writes the variable",
		action: "If the package has to change this state, consider a function of the other package that sets it, " +
			"so that only its owner changes it.",
	},
	coupling.Linkname: {
		use: "a //go:linkname to",
		action: "If the package needs what it reaches in the other package, consider exporting it there, " +
			"or moving the code next to what it reaches.",
	},
	// Such a conversion depends on how the memory of the type is laid out (ADR-007), which no compiler checks.
	coupling.UnsafeConversion: {
		use: "a conversion through unsafe of",
		action: "If the two types stand for the same data, consider a function that converts one into the other " +
			"field by field, offered by the package that owns one of them, so that a change that breaks the conversion " +
			"fails to compile instead of going unseen.",
	},
}

// originsOfVolatility says on what evidence the volatility of the coupling is High, so that the reader can judge whether
// to act now.
func originsOfVolatility(project *coupling.Project, c coupling.Coupling) string {
	source, target := volatilityOf(project, c.Source), volatilityOf(project, c.Target)
	ofSource := originOfVolatility("the package", source)
	ofTarget := originOfVolatility("the other package", target)
	_, bySource := volatileBySource(project, c)
	switch {
	case !bySource:
		return ofTarget
	case target.Volatility() == c.Volatility:
		return "both packages are volatile; " + ofTarget + "; " + ofSource
	default:
		return ofSource
	}
}

func originOfVolatility(name string, evidence coupling.VolatilityEvidence) string {
	return fmt.Sprintf("high volatility of %s, %s", name, basisOf(evidence))
}
