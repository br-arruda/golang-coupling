package balance

import (
	"fmt"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// StrongCouplings finds the strong couplings to a distant package of the project. Each one is High unless its volatility
// is known to be less than that (ADR-005).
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
	if write, volatile := volatileBySource(project, c, c.Volatility); volatile && write != named {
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
		issue.Kind = CascadingChangeRisk
		issue.volatileByHistory = isVolatileByHistory(project, c)
		note = originsOfVolatility(project, c)
	case coupling.MediumVolatility:
		issue.Severity = Medium
		note = whyMedium(project, c)
	case coupling.LowVolatility:
		issue.Severity = Low
		opening = "Acceptable: " + strings.ToLower(opening)
		note = "low volatility neutralizes the distance"
	}
	issue.Description = fmt.Sprintf("%s to a distant package: %s (%s).", opening, strong, note+whyAllOfTargetCount(project, c)+changesOfVariables(project, c))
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

// volatileBySource says whether the source gives the coupling this volatility, which it does only when it writes a variable of
// the target (ADR-007), and gives that write.
func volatileBySource(project *coupling.Project, c coupling.Coupling, level coupling.Volatility) (coupling.Reference, bool) {
	write, writes := firstReference(c, func(kind coupling.Kind) bool { return kind == coupling.VariableWrite })
	return write, writes && volatilityOf(project, c.Source).Volatility() == level
}

// whyAllOfTargetCount says which commits of the target count for a source that writes one of its variables when nobody could
// read whether they changed it. It is empty for any other coupling, and where what the project declared decides, or a
// volatility that is not known.
func whyAllOfTargetCount(project *coupling.Project, c coupling.Coupling) string {
	target, _ := project.Traits(c.Target)
	evidence, because := target.VolatilityForWriters(), whyAllCount(target.Used, "the other package")
	isDeclared := evidence.Basis() != coupling.HistoryBasis || c.Volatility == coupling.HighVolatility && !isVolatileByHistory(project, c)
	if because == "" || isDeclared || !c.Volatility.Known() || len(c.VariablesWritten()) == 0 {
		return ""
	}
	return fmt.Sprintf("; every commit of the other package counts (%s), %s", commitsOf(evidence), because)
}

// changesOfVariables says how many commits changed the variables that the source writes, when these are all that makes the
// coupling strong and a commit did, or may have where only that keeps the volatility High. It is empty for any other coupling.
func changesOfVariables(project *coupling.Project, c coupling.Coupling) string {
	target, _ := project.Traits(c.Target)
	if c.Strength != coupling.VariableWrite.Strength() || !target.Used.Read {
		return ""
	}
	variables, isCut := c.VariablesWritten(), target.Volatility.HistoryCut
	if changed := target.Used.Altering(variables...); changed > 0 {
		return fmt.Sprintf("; %s of the window changed the type or the initial value of %s",
			commitsInWords(changed, isCut), oneOf(len(variables), "one"))
	}
	if uncertain := target.Used.Unparsed(); uncertain > 0 && isVolatileByHistory(project, c) {
		return fmt.Sprintf("; %s of the window may have changed %s, as %s",
			commitsInWords(uncertain, isCut), oneOf(len(variables), "any"), notParsed)
	}
	return ""
}

// oneOf names the only variable, or as many of them as the word says.
func oneOf(variables int, word string) string {
	if variables == 1 {
		return "the variable"
	}
	return fmt.Sprintf("%s of the %d variables", word, variables)
}

// whyMedium says on what a Medium volatility rests: the packages change often when only the variables that the source writes
// make it less than High.
func whyMedium(project *coupling.Project, c coupling.Coupling) string {
	if c.UnchangedVariables == 0 {
		return "medium volatility"
	}
	return originsOfVolatility(project, c) + "; no commit of the window, the wide ones included, changed the type or the initial value of " +
		oneOf(c.UnchangedVariables, "any") + ", " + mediumAtMost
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

// originsOfVolatility says on what evidence the volatility that the packages give the coupling is High, so that the reader can
// judge whether to act now.
func originsOfVolatility(project *coupling.Project, c coupling.Coupling) string {
	source, target := volatilityOf(project, c.Source), volatilityOf(project, c.Target)
	if len(c.VariablesWritten()) > 0 {
		described, _ := project.Traits(c.Target)
		target = described.VolatilityForWriters()
	}
	ofSource := originOfVolatility("the package", source)
	ofTarget := originOfVolatility("the other package", target)
	_, bySource := volatileBySource(project, c, coupling.HighVolatility)
	switch {
	case !bySource:
		return ofTarget
	case target.Volatility() == coupling.HighVolatility:
		return "both packages are volatile; " + ofTarget + "; " + ofSource
	default:
		return ofSource
	}
}

func originOfVolatility(name string, evidence coupling.VolatilityEvidence) string {
	return fmt.Sprintf("high volatility of %s, %s", name, basisOf(evidence))
}
