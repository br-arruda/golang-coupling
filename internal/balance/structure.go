package balance

import (
	"fmt"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// The numbers above which a package is large (ADR-005).
const (
	maxFunctions = 120
	maxTypes     = 60
)

// The numbers above which a package that is large only by its types is no vocabulary (ADR-005). A method of one statement is a
// behaviour as much as one of ten, so the methods count beside the statements, together with the functions. Both are totals and
// not numbers for each type, so that no type that is added makes a finding lighter.
const (
	maxBehaviours = maxFunctions
	maxStatements = 700
)

const splitByResponsibility = "If its responsibilities evolve independently, consider a package for each, named after what " +
	"it provides, as net/http leaves cookies to net/http/cookiejar."

// Limits are the numbers above which a package has too many couplings.
type Limits struct {
	// Dependencies is for the packages that one depends on.
	Dependencies uint
	// Dependents is for the packages that depend on one.
	Dependents uint
}

// Structure finds the packages of a project that are too large, that depend on too many others, or that too many others
// depend on. How far a package is above a limit says how large the problem would be, and its volatility whether there is
// one (ADR-005): for those that depend on it, only that of what they use. An entrypoint and a vocabulary are what they are
// whatever their volatility.
func Structure(project *coupling.Project, limits Limits) []Issue {
	var found []Issue
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		for _, issue := range []Issue{
			godPackage(pkg, traits),
			highEfferentCoupling(pkg, traits, neighbours{
				project.DependencyCount(pkg), len(project.OnlyGeneratedDependencies(pkg)), limits.Dependencies,
			}, project.IsEntrypoint(pkg)),
			highAfferentCoupling(pkg, traits, neighbours{
				len(project.Dependents(pkg)), len(project.OnlyGeneratedDependents(pkg)), limits.Dependents,
			}),
		} {
			if issue.Severity > 0 {
				found = append(found, issue)
			}
		}
	}
	return found
}

// neighbours is how many packages one depends on, or how many depend on it.
type neighbours struct {
	count int
	// generated is how many more there are only by an import of a generated file, which is no source of couplings.
	generated int
	limit     uint
}

// leavingOut says how many the count leaves out, with these words for them, and nothing when it leaves out none.
func (n neighbours) leavingOut(words string) string {
	if n.generated == 0 {
		return ""
	}
	return fmt.Sprintf(", not counting %d %s", n.generated, words)
}

func godPackage(pkg coupling.Package, traits coupling.Traits) Issue {
	counts := fmt.Sprintf("functions: %d/%d, types: %d/%d", traits.Functions, maxFunctions, traits.Types, maxTypes)
	issue := Issue{
		Kind:        GodPackage,
		Severity:    max(severityOfCount(traits.Functions, maxFunctions), severityOfCount(traits.Types, maxTypes)),
		Source:      pkg.ImportPath,
		Target:      fmt.Sprintf("%d functions, %d types", traits.Functions, traits.Types),
		Description: fmt.Sprintf("The package is large (%s).", counts),
		Action:      splitByResponsibility,
		Score:       0.5,
		TimesLimit:  max(timesLimit(traits.Functions, maxFunctions), timesLimit(traits.Types, maxTypes)),
	}
	behaviours := traits.Functions + traits.Methods
	code := fmt.Sprintf("functions and methods together: %d/%d, statements: %d/%d",
		behaviours, maxBehaviours, traits.Statements, maxStatements)
	mayBeVocabulary := traits.Types > maxTypes && behaviours <= maxBehaviours && traits.Statements <= maxStatements
	if mayBeVocabulary && traits.ReadWhole {
		return asVocabulary(issue, counts, code)
	}
	issue = weigh(issue, traits.Volatility)
	if mayBeVocabulary && issue.Severity > Low {
		issue.Description += fmt.Sprintf(" What was read of it has little code (%s), and not all of it was read, so it is not "+
			"taken for a vocabulary.", code)
	}
	return issue
}

// asVocabulary makes an issue about the size of a package only Low, whatever its volatility. Types with little behaviour are a
// contract that others share, and the size of a contract is no mix of responsibilities by itself. It stays listed because the
// types may be the contracts of many subjects.
func asVocabulary(issue Issue, counts, code string) Issue {
	issue.Severity = Low
	issue.Description = fmt.Sprintf("The package is a vocabulary: it is large only by its types (%s) and has little code of its "+
		"own (%s). It would count with more than %d functions and methods together, or with more than %d statements.",
		counts, code, maxBehaviours, maxStatements)
	issue.Action = "No action needed for its size. If its types are of subjects that change apart, consider a package for each."
	return issue
}

func highEfferentCoupling(pkg coupling.Package, traits coupling.Traits, on neighbours, entrypoint bool) Issue {
	count, limit, leavingOut := on.count, on.limit, on.leavingOut("that only its generated files import")
	issue := Issue{
		Kind:     HighEfferentCoupling,
		Severity: severityOfCount(count, limit),
		Source:   pkg.ImportPath,
		Target:   fmt.Sprintf("%d dependencies", count),
		Description: fmt.Sprintf("The package depends on %d other packages of the project (threshold: %d)%s.",
			count, limit, leavingOut),
		Action:     splitByResponsibility,
		Score:      scoreOfCount(count, limit),
		TimesLimit: timesLimit(count, limit),
		limit:      limit,
	}
	if !entrypoint {
		issue.Description += changesWithTheMost(traits, count)
		return weigh(issue, traits.Volatility)
	}
	issue.Severity = min(issue.Severity, Low)
	issue.Description = fmt.Sprintf("The entrypoint wires %d packages of the project (threshold: %d)%s: "+
		"expected where a program starts, not a defect.", count, limit, leavingOut)
	issue.Action = "No action needed: an entrypoint is expected to depend on many packages."
	return issue
}

// changesWithTheMost names the one of so many dependencies that most of the commits of a package changed too, so that a reader starts with it, and
// is empty when half of them did not, or too few did to tell. The history shows it, and it weighs nothing.
func changesWithTheMost(traits coupling.Traits, dependencies int) string {
	with, all := traits.MostChangedWith, traits.Volatility
	if with.Commits < minCommitsTogether || float64(with.Commits) < minRatioTogether*float64(all.Commits) {
		return ""
	}
	of := fmt.Sprintf("%d of its %d commits", with.Commits, all.Commits)
	if all.HistoryCut {
		of = fmt.Sprintf("at least %d of its commits", with.Commits)
	}
	return fmt.Sprintf(" Of the %d, it changed with %s the most: %s in the window of the history changed both.",
		dependencies, legible.Name(with.Package.ImportPath), of)
}

func highAfferentCoupling(pkg coupling.Package, traits coupling.Traits, by neighbours) Issue {
	if traits.Prelude {
		return Issue{}
	}
	count, limit := by.count, by.limit
	return weighByUse(Issue{
		Kind:     HighAfferentCoupling,
		Severity: severityOfCount(count, limit),
		Source:   fmt.Sprintf("%d dependents", count),
		Target:   pkg.ImportPath,
		Description: fmt.Sprintf("%d other packages of the project depend on this one (threshold: %d)%s.",
			count, limit, by.leavingOut("of which only generated files import it")),
		Action:     "If it hides volatile knowledge, consider a small interface that offers only what its dependents use.",
		Score:      scoreOfCount(count, limit),
		TimesLimit: timesLimit(count, limit),
		limit:      limit,
	}, traits)
}

// weigh gives an issue about the size of something the severity that the volatility of its package leaves to it, and says
// what that rests on.
func weigh(issue Issue, evidence coupling.VolatilityEvidence) Issue {
	level := levelOf(evidence)
	if evidence.Volatility().Known() {
		level += fmt.Sprintf(" (%s)", basisOf(evidence))
	}
	return ground{"Its volatility is " + level, "this package", "the package"}.weigh(issue, evidence.Volatility())
}

// weighByUse is weigh for an issue about those that depend on a package: a commit reaches them only when it changes what
// they use of it. What the project declared of the package decides before that.
func weighByUse(issue Issue, traits coupling.Traits) Issue {
	evidence := traits.VolatilityForDependents()
	if evidence.Basis() != coupling.HistoryBasis {
		return weigh(issue, traits.Volatility)
	}
	if !traits.Used.Read {
		issue = weigh(issue, evidence)
		if why := whyAllCount(traits.Used, "the package"); why != "" {
			issue.Description += " Every commit counts, " + why + "."
		}
		return issue
	}
	said := changesOfWhatIsUsed(traits) + ": the volatility of what they use is " + levelOf(evidence)
	return ground{said, "what the others use", "what they use"}.weigh(issue, evidence.Volatility())
}

// changesOfWhatIsUsed says how many commits changed a package, and how many of them something that others use or, when a part of
// that was not found, anything that they could use.
func changesOfWhatIsUsed(traits coupling.Traits) string {
	all, counted, isCut := traits.CommitsWithWide(), len(traits.Used.Changes), traits.Volatility.HistoryCut
	who, did, why := countOf(counted, isCut)+" of them", "changed", ""
	declaration, whose := "a declaration", " that another package uses today"
	if traits.Unfound.Any() {
		whose = " that it offers"
	}
	switch {
	case all == 1 && !isCut:
		who = "it"
		if counted == 0 {
			declaration = "no declaration"
		}
	case counted == 0 && isCut:
		who = "none of those that were read"
	case counted == 0:
		who = "none of them"
	}
	switch uncertain := traits.Used.Uncertain(); uncertain {
	case 0:
	case counted:
		did, why = "may have changed", ", as "+notParsed
	default:
		why = fmt.Sprintf(", counting %d that may have, as %s", uncertain, notParsed)
	}
	if traits.Unfound.Any() {
		why += "; any such change counts, as " + notFound(traits.Unfound)
	}
	return fmt.Sprintf("The package changed in %s of the window of the history, wide ones included, and %s %s %s%s%s",
		commitsInWords(all, isCut), who, did, declaration, whose, why)
}

// levelOf words a volatility, whether or not it is known.
func levelOf(evidence coupling.VolatilityEvidence) string {
	if volatility := evidence.Volatility(); volatility.Known() {
		return string(volatility)
	}
	return notTakenAsStable
}

// ground is what the severity of an issue rests on, in words.
type ground struct {
	// said is the volatility and where it comes from.
	said string
	// stable is what has to stay stable for a Low issue to be acceptable, and risky what makes it a risk by becoming volatile.
	stable, risky string
}

func (g ground) weigh(issue Issue, volatility coupling.Volatility) Issue {
	consequence := notLowered + "."
	switch volatility {
	case coupling.LowVolatility:
		issue.Severity = min(issue.Severity, Low)
		issue.Action = fmt.Sprintf("No action needed while %s stays stable.", g.stable)
		consequence = fmt.Sprintf("so this is acceptable, and only risky if %s becomes volatile.", g.risky)
	case coupling.MediumVolatility:
		issue.Severity = min(issue.Severity, Medium)
		consequence = mediumAtMost + "."
	}
	issue.atWorstCase = !volatility.Known()
	issue.Description += fmt.Sprintf(" %s, %s", g.said, consequence)
	return issue
}

// severityOfCount is the severity of a count before anything else is known, and none when the count is within its limit.
func severityOfCount(count int, limit uint) Severity {
	switch counted := uint(count); {
	case counted <= limit:
		return 0
	case counted <= 2*limit:
		return Medium
	default:
		return High
	}
}

// scoreOfCount falls from 1 with no coupling to 0 at three times the limit.
func scoreOfCount(count int, limit uint) float64 {
	return max(0, 1-float64(count)/(3*float64(limit)))
}

// timesLimit is how many times the limit a count is. It is told also for the counts whose score is already 0. A limit of 0
// counts as 1, so that two counts above it still differ.
func timesLimit(count int, limit uint) float64 { return float64(count) / float64(max(limit, 1)) }
