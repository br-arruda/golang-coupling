package balance

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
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
	note = cmp.Or(changesOfVariables(project, c), note+whyAllOfTargetCount(project, c)+beside) + whyPackagesWeigh(project, c) + whyMostVolatile(project, c)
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
	evidence, because := target.VolatilityForWriters(), whyAllCount(target.Used, "that package")
	isDeclared := evidence.Basis() != coupling.HistoryBasis || c.Volatility == coupling.HighVolatility && !isVolatileByHistory(project, c)
	if because == "" || isDeclared || len(c.VariablesWritten()) == 0 {
		return ""
	}
	return fmt.Sprintf("; every commit of %s counts (%s), %s", legible.Name(c.Target.ImportPath), commitsOf(evidence), because)
}

// changesOfVariables says which commits changed the variables that the source writes and what they give, for a coupling whose
// volatility comes only from them. It is empty for any other.
func changesOfVariables(project *coupling.Project, c coupling.Coupling) string {
	evidence := project.Evidence(c)
	if evidence.Variables == nil || evidence.Variables.Volatility() != c.Volatility {
		return ""
	}
	if evidence.Target != nil && len(origins(c, evidence)) > 0 {
		return ""
	}
	written, isCut := evidence.Counted, evidence.Variables.HistoryCut
	counted := written.Altered + written.MayAlter
	who, did, what, why := commitsInWords(counted, isCut)+" of the window", "changed", whatChanged(written), ""
	switch {
	case counted == 0:
		who, what = "no commit of the window", whatDidNotChange(written)
		if isCut {
			who = "none of the commits that were read"
		}
	case written.Altered == 0:
		did, what, why = "may have changed", whatMayHaveChanged(written), ", as "+whyMayHave(project, c, written)
	case written.MayAlter > 0:
		why = fmt.Sprintf(", counting %d that may have, as %s", written.MayAlter, whyMayHave(project, c, written))
	}
	whose := "its"
	if len(written.Variables) > 1 {
		whose = "their"
	}
	return fmt.Sprintf("%s, the wide ones included, %s %s%s: %s volatility is %s, %s",
		who, did, what, why, whose, levelOf(*evidence.Variables), consequenceOf(c.Volatility))
}

// whyPackagesWeigh says that something on the way of what the source writes was not found. It is empty for any other coupling.
func whyPackagesWeigh(project *coupling.Project, c coupling.Coupling) string {
	if c.Strength != coupling.VariableWrite.Strength() || !project.Evidence(c).Untold {
		return ""
	}
	return "; nothing tells every type that the write goes through, so the two packages weigh it"
}

// whyMostVolatile says which packages of the types on the way the project puts in more than one place, as only one of them is that
// of each. It is empty for any other coupling.
func whyMostVolatile(project *coupling.Project, c coupling.Coupling) string {
	said := ""
	for _, each := range project.Evidence(c).Types {
		if places := project.CandidateNames(each.Package); len(places) > 0 {
			for i := range places {
				places[i] = legible.Name(places[i])
			}
			said += fmt.Sprintf("; the project puts %s in more than one place (%s), and nothing says which of them this is, so the most volatile of them counts",
				legible.Name(each.Package.ImportPath), someOf(places))
		}
	}
	return said
}

// changesBesidePackages says that a commit changed one of the variables that the source writes, or may have, where the
// volatility comes from the commits of a package, which would not count without such a commit. It is empty for any other
// coupling.
func changesBesidePackages(project *coupling.Project, c coupling.Coupling) string {
	evidence := project.Evidence(c)
	if c.Strength != coupling.VariableWrite.Strength() || evidence.Source == nil {
		return ""
	}
	written := evidence.Counted
	if !evidence.Source.IsDeclared() && evidence.Source.Volatility() == c.Volatility && c.Volatility != coupling.LowVolatility {
		written = project.Writes(c) // a change of a variable that is declared makes the commits of the source count too
	}
	if written.Altered+written.MayAlter == 0 {
		return ""
	}
	target, _ := project.Traits(c.Target)
	isCut := target.Volatility.HistoryCut
	if written.Altered > 0 {
		return fmt.Sprintf("; %s of the window changed %s", commitsInWords(written.Altered, isCut), whatChanged(written))
	}
	return fmt.Sprintf("; %s of the window may have changed %s, as %s",
		commitsInWords(written.MayAlter, isCut), oneOf(len(written.Variables), "any")+orOf(written, written.Types), whyMayHave(project, c, written))
}

// typeOrValue is what a change of the declaration of a variable is.
const typeOrValue = "the type or the initial value of "

// whatChanged names what the commits changed of what is written: the variable, the types that the write goes through and what
// the variable is set from, or some of these.
func whatChanged(written coupling.Writes) string {
	changed := dependedOn(written, written.AlteredTypes)
	if written.AlteredVariable || len(changed) == 0 {
		changed = slices.Insert(changed, 0, typeOrValue+oneOf(len(written.Variables), "one"))
	}
	return strings.Join(changed, ", or ")
}

func whatMayHaveChanged(written coupling.Writes) string {
	return typeOrValue + oneOf(len(written.Variables), "any") + orOf(written, written.Types)
}

func whatDidNotChange(written coupling.Writes) string {
	what := []string{typeOrValue + oneOf(len(written.Variables), "any")}
	return strings.Join(append(what, dependedOn(written, written.Types)...), ", nor ")
}

// orOf adds types to what a commit changed, nothing when there is none.
func orOf(written coupling.Writes, types []coupling.WrittenType) string {
	what := ""
	for _, each := range dependedOn(written, types) {
		what += ", or " + each
	}
	return what
}

// dependedOn names the types that a write goes through, and what gives its type to the variable, each with what it is to the
// write, and nothing for those that there are none of.
func dependedOn(written coupling.Writes, types []coupling.WrittenType) []string {
	isGiver := func(each coupling.WrittenType) bool { return each.Gives != "" }
	through, givers := slices.DeleteFunc(slices.Clone(types), isGiver), []string{}
	for _, each := range types {
		if isGiver(each) {
			givers = append(givers, fmt.Sprintf("the %s %s", each.Gives, nameFor(written, each)))
		}
	}
	var found []string
	if len(through) > 0 {
		found = append(found, typesOf(written, through))
	}
	if len(givers) > 0 {
		set := ", which the variable is set from"
		if len(written.Variables) > 1 {
			set = ", which the variables are set from"
		}
		found = append(found, someOf(givers)+set)
	}
	return found
}

// nameFor is the name of what a write depends on, with the package in front when it is not the one of the variable.
func nameFor(written coupling.Writes, each coupling.WrittenType) string {
	if each.Package == written.Target {
		return each.Name
	}
	return legible.Name(each.Package.ImportPath + "." + each.Name)
}

// typesNamed is how many types a finding names.
const typesNamed = 3

// someOf lists the first names, and counts the others.
func someOf(names []string) string {
	last := names[len(names)-1]
	switch more := len(names) - typesNamed; {
	case more > 0:
		names, last = names[:typesNamed], fmt.Sprintf("%d more", more)
	default:
		names = names[:len(names)-1]
	}
	if len(names) == 0 {
		return last
	}
	return strings.Join(names, ", ") + " and " + last
}

// typesOf names the types that a write goes through or that make up what it writes, those of the target by their names alone.
func typesOf(written coupling.Writes, types []coupling.WrittenType) string {
	names := make([]string, len(types))
	for i, each := range types {
		names[i] = nameFor(written, each)
	}
	noun := "the type "
	if len(names) > 1 {
		noun = "the types "
	}
	depends := ", which this write depends on"
	if len(written.Variables) > 1 {
		depends = ", which these writes depend on"
	}
	return noun + someOf(names) + depends
}

// whyMayHave says why commits may have changed what the source writes.
func whyMayHave(project *coupling.Project, c coupling.Coupling, written coupling.Writes) string {
	var reasons []string
	if written.MayAlterUnparsed > 0 {
		reasons = append(reasons, notParsed)
	}
	if written.MayAlter > written.MayAlterUnparsed {
		reasons = append(reasons, notFoundOfWritten(project, c, written)...)
	}
	return strings.Join(reasons, " and ")
}

// notFoundOfWritten says what was not found of what the source writes, nothing when all of it was.
func notFoundOfWritten(project *coupling.Project, c coupling.Coupling, written coupling.Writes) []string {
	var found []string
	target, _ := project.Traits(c.Target)
	if haveAny(written.Variables, target.Unfound.Names) {
		found = append(found, namesNotFound(target.Unfound, "the other package"))
	}
	restsOn := func(name string) bool { return project.RestsOnTheWay(c, c.Target, name) }
	if slices.ContainsFunc(written.Variables, restsOn) {
		found = append(found, "a type that "+oneOf(len(written.Variables), "one")+" rests on was not found in what was read")
	}
	for _, each := range written.Types {
		switch traits, _ := project.Traits(each.Package); {
		case slices.Contains(traits.Unfound.Names, each.Name):
			found = append(found, legible.Name(each.Package.ImportPath+"."+each.Name)+" was not found in what was read")
		case each.Package != c.Target && project.RestsOnTheWay(c, each.Package, each.Name):
			found = append(found, "a type that "+legible.Name(each.Package.ImportPath+"."+each.Name)+" rests on was not found in what was read")
		}
	}
	return found
}

func haveAny(names, others []string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return slices.Contains(others, name) })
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
	text := fmt.Sprintf("%s %s at %s:%d", strongKinds[reference.Kind].use, legible.Name(reference.Name), legible.Name(reference.File), reference.Line)
	if reference.OfUnread {
		text += ", from a value whose type was not read"
	}
	return text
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
	evidence := project.Evidence(c)
	found := origins(c, evidence)
	if len(found) == 2 && len(evidence.Types) == 0 {
		return "both packages are volatile; " + strings.Join(found, "; ")
	}
	return strings.Join(found, "; ")
}

// origins has the evidence of each of the two packages that gives the coupling its volatility, in words, and that of the others
// that declare a type that the write goes through. Each is named, as the commits of one could be taken for those of the other.
func origins(c coupling.Coupling, evidence coupling.CouplingEvidence) []string {
	var found []string
	level := c.Volatility
	for _, each := range []struct {
		pkg coupling.Package
		is  *coupling.VolatilityEvidence
	}{{c.Target, evidence.Target}, {c.Source, evidence.Source}} {
		if each.is != nil && each.is.Volatility() == level {
			found = append(found, fmt.Sprintf("%s volatility of %s, %s", strings.ToLower(string(level)), legible.Name(each.pkg.ImportPath), basisOf(*each.is)))
		}
	}
	for _, each := range evidence.Types {
		if each.Volatility() == level {
			found = append(found, fmt.Sprintf("%s volatility of %s, which has the %s %s that the write depends on, %s",
				strings.ToLower(string(level)), legible.Name(each.Package.ImportPath), cmp.Or(string(each.Gives), "type"), each.Name, basisOf(each.VolatilityEvidence)))
		}
	}
	return found
}
