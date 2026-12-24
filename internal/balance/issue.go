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

// Why says why the issues of this kind matter, in whole sentences.
func (k Kind) Why() string { return importance[k] }

var importance = map[Kind]string{
	GlobalComplexity: "Strong coupling to a distant package increases cognitive load and makes the system harder to " +
		"understand and modify.",
	CascadingChangeRisk: "Strong coupling to a distant package where changes are frequent means that they will cascade " +
		"from one package to the other, requiring updates in both.",
	HighEfferentCoupling: "A package that depends on too many others is fragile and hard to test. Changes in any of them " +
		"affect it.",
	HighAfferentCoupling: "A package that many others depend on is hard to change. Any modification risks breaking its " +
		"dependents.",
	GodPackage: "A package with too many functions or types is likely to have too many responsibilities, which makes it " +
		"harder to understand and to change one without the others.",
	PrimitiveObsession: "A function with many parameters of basic types is easy to call with two of them swapped, which " +
		"the compiler does not see. A named type, as `type UserID string`, makes it safe and clear.",
	HiddenCoupling: "Files of two packages frequently change together with no reference between the packages. This " +
		"suggests implicit shared knowledge or a missing abstraction.",
	AccidentalVolatility: "A package of a supporting or generic subdomain changes frequently despite being expected to be " +
		"stable. This suggests churn from design or ownership issues rather than essential business volatility.",
}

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
}
