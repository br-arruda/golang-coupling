package balance

import (
	"cmp"
	"fmt"
	"slices"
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
	beside := changesBesidePackages(project, c)
	opening, note := string(c.Strength)+" coupling", "its volatility is "+notTakenAsStable+", "+notLowered
	switch c.Volatility {
	case coupling.HighVolatility:
		issue.Kind = CascadingChangeRisk
		issue.volatileByHistory = isVolatileByHistory(project, c)
		note = originsOfVolatility(project, c)
	case coupling.MediumVolatility:
		issue.Severity = Medium
		note = "medium volatility"
		if beside != "" || project.Evidence(c).Variables != nil {
			note = originsOfVolatility(project, c)
		}
	case coupling.LowVolatility:
		issue.Severity = Low
		opening = "Acceptable: " + strings.ToLower(opening)
		note = "low volatility neutralizes the distance"
	}
	note = cmp.Or(changesOfVariables(project, c), note+whyAllOfTargetCount(project, c)+beside)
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

// volatileBySource says whether the source gives the coupling this volatility, which it may only when it writes a variable of
// the target (ADR-007), and gives that write.
func volatileBySource(project *coupling.Project, c coupling.Coupling, level coupling.Volatility) (coupling.Reference, bool) {
	write, writes := firstReference(c, func(kind coupling.Kind) bool { return kind == coupling.VariableWrite })
	source := project.Evidence(c).Source
	return write, writes && source != nil && source.Volatility() == level
}

// whyAllOfTargetCount says which commits of the target count for a source that writes one of its variables when nobody could
// read whether they changed it. It is empty for any other coupling, and where what the project declared decides.
func whyAllOfTargetCount(project *coupling.Project, c coupling.Coupling) string {
	target, _ := project.Traits(c.Target)
	evidence, because := target.VolatilityForWriters(), whyAllCount(target.Used, "the other package")
	isDeclared := evidence.Basis() != coupling.HistoryBasis || c.Volatility == coupling.HighVolatility && !isVolatileByHistory(project, c)
	if because == "" || isDeclared || len(c.VariablesWritten()) == 0 {
		return ""
	}
	return fmt.Sprintf("; every commit of the other package counts (%s), %s", commitsOf(evidence), because)
}

// changesOfVariables says which commits changed the variables that the source writes and what they give, for a coupling whose
// volatility comes only from them. It is empty for any other.
func changesOfVariables(project *coupling.Project, c coupling.Coupling) string {
	evidence := project.Evidence(c)
	if evidence.Variables == nil || evidence.Variables.Volatility() != c.Volatility {
		return ""
	}
	if evidence.Target != nil && len(origins(evidence, c.Volatility)) > 0 {
		return ""
	}
	target, _ := project.Traits(c.Target)
	variables, isCut := c.VariablesWritten(), target.Volatility.HistoryCut
	uncertain, counted := target.Used.MayAlter(variables...), evidence.Variables.Commits
	who, did, of, why := commitsInWords(counted, isCut)+" of the window", "changed", "one", ""
	if counted == 0 && isAnyUnfound(target, variables) {
		why = ", nor may have, though " + namesNotFound(target.Unfound, "the other package")
	}
	switch {
	case counted == 0 && isCut:
		who, of = "none of the commits that were read", "any"
	case counted == 0:
		who, of = "no commit of the window", "any"
	case uncertain == counted:
		did, of, why = "may have changed", "any", ", as "+whyMayHave(target, variables)
	case uncertain > 0:
		why = fmt.Sprintf(", counting %d that may have, as %s", uncertain, whyMayHave(target, variables))
	}
	whose := "its"
	if len(variables) > 1 {
		whose = "their"
	}
	return fmt.Sprintf("%s, the wide ones included, %s the type or the initial value of %s%s: %s volatility is %s, %s",
		who, did, oneOf(len(variables), of), why, whose, levelOf(*evidence.Variables), consequenceOf(c.Volatility))
}

// changesBesidePackages says that a commit changed one of the variables that the source writes, or may have, where the
// volatility comes from the commits of a package, which would not count without such a commit. It is empty for any other
// coupling.
func changesBesidePackages(project *coupling.Project, c coupling.Coupling) string {
	target, _ := project.Traits(c.Target)
	variables, isCut := c.VariablesWritten(), target.Volatility.HistoryCut
	isOnlyWrites := c.Strength == coupling.VariableWrite.Strength()
	if !isOnlyWrites || target.Used.Altering(variables...)+target.Used.MayAlter(variables...) == 0 {
		return ""
	}
	evidence := project.Evidence(c)
	restsOnSource := !evidence.Source.IsDeclared() && evidence.Source.Volatility() == c.Volatility && c.Volatility != coupling.LowVolatility
	if evidence.Variables == nil && !restsOnSource {
		return ""
	}
	if changed := target.Used.Altering(variables...); changed > 0 {
		return fmt.Sprintf("; %s of the window changed the type or the initial value of %s",
			commitsInWords(changed, isCut), oneOf(len(variables), "one"))
	}
	return fmt.Sprintf("; %s of the window may have changed %s, as %s",
		commitsInWords(target.Used.MayAlter(variables...), isCut), oneOf(len(variables), "any"), whyMayHave(target, variables))
}

// whyMayHave says why commits may have changed these variables of a package.
func whyMayHave(target coupling.Traits, variables []string) string {
	var reasons []string
	unparsed := target.Used.MayAlterUnparsed(variables...)
	if unparsed > 0 {
		reasons = append(reasons, notParsed)
	}
	if target.Used.MayAlter(variables...) > unparsed {
		reasons = append(reasons, namesNotFound(target.Unfound, "the other package"))
	}
	return strings.Join(reasons, " and ")
}

// isAnyUnfound says whether one of these variables was not found in what was read of the package.
func isAnyUnfound(target coupling.Traits, variables []string) bool {
	return slices.ContainsFunc(variables, func(name string) bool { return slices.Contains(target.Unfound.Names, name) })
}

// consequenceOf says what a volatility does to the severity of a strong coupling.
func consequenceOf(volatility coupling.Volatility) string {
	switch volatility {
	case coupling.LowVolatility:
		return "which neutralizes the distance"
	case coupling.MediumVolatility:
		return mediumAtMost
	default:
		return notLowered
	}
}

// oneOf names the only variable, or as many of them as the word says.
func oneOf(variables int, word string) string {
	if variables == 1 {
		return "the variable"
	}
	return fmt.Sprintf("%s of the %d variables", word, variables)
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

// originsOfVolatility says on what evidence the packages give the coupling its volatility, so that the reader can judge
// whether to act now.
func originsOfVolatility(project *coupling.Project, c coupling.Coupling) string {
	found := origins(project.Evidence(c), c.Volatility)
	if len(found) > 1 {
		return "both packages are volatile; " + strings.Join(found, "; ")
	}
	return strings.Join(found, "")
}

// origins has the evidence of each of the two packages that gives this volatility, in words.
func origins(evidence coupling.CouplingEvidence, level coupling.Volatility) []string {
	var found []string
	for _, each := range []struct {
		name string
		is   *coupling.VolatilityEvidence
	}{{"the other package", evidence.Target}, {"the package", evidence.Source}} {
		if each.is != nil && each.is.Volatility() == level {
			found = append(found, fmt.Sprintf("%s volatility of %s, %s", strings.ToLower(string(level)), each.name, basisOf(*each.is)))
		}
	}
	return found
}
