package balance

// Severity is how much an issue weighs. A greater one is worse.
type Severity int

// The severities, from the mildest to the worst.
const (
	Low Severity = iota + 1
	Medium
	High
	Critical
)

var severityNames = map[Severity]string{Low: "Low", Medium: "Medium", High: "High", Critical: "Critical"}

func (s Severity) String() string { return severityNames[s] }

// Kind is what is wrong in an issue. Its text is the name a person reads.
type Kind string

// The kinds (ADR-005).
const (
	// GlobalComplexity is a strong coupling to a distant package whose volatility is not High, or not known, or whose
	// packages change often and not the state that they share.
	GlobalComplexity Kind = "Global Complexity"
	// CascadingChangeRisk is a strong coupling to a distant package whose volatility is High: that of the target or, when
	// the two packages share a state, that of either.
	CascadingChangeRisk Kind = "Cascading Change Risk"
	// HighEfferentCoupling is a package that depends on too many others.
	HighEfferentCoupling Kind = "High Efferent Coupling"
	// HighAfferentCoupling is a package that too many others depend on.
	HighAfferentCoupling Kind = "High Afferent Coupling"
	// GodPackage is a package with too many functions or types.
	GodPackage Kind = "God Package"
	// PrimitiveObsession is a function with too many parameters of basic types.
	PrimitiveObsession Kind = "Primitive Obsession"
	// HiddenCoupling is two packages that change together and do not refer to each other.
	HiddenCoupling Kind = "Hidden Coupling"
	// AccidentalVolatility is a package that changes more than its subdomain leads to expect.
	AccidentalVolatility Kind = "Accidental Volatility"
)

// Diagnostic says whether the issues of this kind are only to be looked into: they are listed and never graded. They are
// what the commits show and the code does not, evidence for a person to read (ADR-005).
func (k Kind) Diagnostic() bool { return k == HiddenCoupling || k == AccidentalVolatility }

// Issue is one finding of the analysis.
type Issue struct {
	Kind     Kind
	Severity Severity
	// Source and Target are the import path of a package, or a count: "12 dependencies" or "130 functions, 12 types" as
	// the target, "25 dependents" as the source.
	Source string
	Target string
	// Description says what was found.
	Description string
	// Action is what to do about it.
	Action string
	// Score is the balance of what was found, from 0 to 1, the best.
	Score float64
	// TimesLimit is how many times its limit the count is, for an issue about a count, and 0 for any other. Of the two
	// counts of a god package it is the one that is further above its limit.
	TimesLimit float64

	// volatileByHistory says of a cascading change risk whether only commits show its volatility.
	volatileByHistory bool
	// atWorstCase says whether the severity is the one of a High volatility only because the volatility is not known.
	atWorstCase bool
	// limit is that of the count that an issue about the couplings of a package has.
	limit uint
	// less is by how much its severity counts for less than it is: by all of it where the issue rests on an import that counts for another
	// package that it may be of.
	less Severity
}

// counts is the severity by which the issue counts, 0 when it counts as nothing.
func (i Issue) counts() Severity { return i.Severity - i.less }

// asCounted leaves out of a list the issues that count as nothing, and gives the others the severity by which they count.
func asCounted(listed []Issue) []Issue {
	var all []Issue
	for _, each := range listed {
		if each.counts() > 0 {
			each.Severity, each.less = each.counts(), 0
			all = append(all, each)
		}
	}
	return all
}
