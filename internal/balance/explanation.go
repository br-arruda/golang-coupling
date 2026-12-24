package balance

import "strings"

// Explanation says what the issues of a kind are, to a person who does not know the model.
type Explanation struct {
	// Meaning says what was found.
	Meaning string
	// Reasons say why it matters, in whole sentences.
	Reasons []string
	// Check says what to find out before changing the code.
	Check string
	// Example is one in Go, empty when none helps.
	Example string
}

// Explanation is the one of this kind.
func (k Kind) Explanation() Explanation { return explanations[k] }

// Why says why the issues of this kind matter: the reasons of the explanation, as one text.
func (k Kind) Why() string { return strings.Join(explanations[k].Reasons, " ") }

var explanations = map[Kind]Explanation{
	GlobalComplexity: {
		Meaning: "Two distant packages share a variable that one of them writes, or what is reached with go:linkname or unsafe",
		Reasons: []string{
			"Strong coupling to a distant package increases cognitive load.",
			"The system is harder to understand and modify.",
		},
		Check:   "Compare keeping the boundary as it is, moving the two closer, and hiding what they share behind a function of its owner",
		Example: "e.g., config.SetLimit(10) in place of config.Limit = 10",
	},
	CascadingChangeRisk: {
		Meaning: "Two distant packages share a state or an internal detail, and one of them is expected to change often",
		Reasons: []string{
			"Strong coupling to a distant package where changes are frequent means that they will cascade from one package to " +
				"the other.",
			"Each of them requires updates in both.",
		},
		Check:   "Confirm what the two share, and which changes are expected, before putting a function or an interface between them",
		Example: "e.g., pricing.SetDiscount(0.5), which can refuse a wrong value, in place of pricing.Discount = 0.5",
	},
	HighEfferentCoupling: {
		Meaning: "This package depends on too many other packages of the project",
		Reasons: []string{
			"A package that depends on too many others is fragile and hard to test.",
			"Changes in any of them affect it.",
		},
		Check:   "Look for unrelated responsibilities before splitting it; a package that wires the others can depend on many",
		Example: "e.g., cmd/server/main.go wires what internal/server, internal/store and internal/api each do",
	},
	HighAfferentCoupling: {
		Meaning: "Too many other packages of the project depend on this one",
		Reasons: []string{
			"A package that many others depend on is hard to change.",
			"A change of what it exports may break any of its dependents.",
		},
		Check:   "Find out whether they rely on details that change; a shared package that stays stable can stay as it is",
		Example: "e.g., a function that only reads takes an io.Reader, and not an *os.File",
	},
	GodPackage: {
		Meaning: "This package declares too many functions or types",
		Reasons: []string{
			"A package with too many functions or types is likely to have too many responsibilities.",
			"Each is harder to understand, and to change without the others.",
		},
		Check:   "Look for parts that change for different reasons before splitting it; a large package with one purpose can stay whole",
		Example: "e.g., net/http leaves cookies to net/http/cookiejar",
	},
	PrimitiveObsession: {
		Meaning: "A function takes many parameters of basic types, such as string and int",
		Reasons: []string{
			"A function with many parameters of basic types is easy to call with two of them swapped, which the compiler does not see.",
			"The call does not say what each value means.",
		},
		Check:   "Find out whether the values have a meaning of their own, and who calls the function, before changing its signature",
		Example: "e.g., with type UserID string and type OrderID string, swapping the two does not compile",
	},
	HiddenCoupling: {
		Meaning: "Two packages that do not refer to each other keep changing in the same commits",
		Reasons: []string{
			"Files of two packages frequently change together with no reference between the packages.",
			"This suggests implicit shared knowledge or a missing abstraction.",
		},
		Check:   "Read the commits that changed both, to confirm that one requirement led to them, before sharing code",
		Example: "e.g., internal/client writes a message and internal/server reads it, and each has its own names of the fields",
	},
	AccidentalVolatility: {
		Meaning: "The project declares this package Supporting or Generic, and it is among those that keep changing",
		Reasons: []string{
			"A package of a supporting or generic subdomain changes frequently despite being expected to be stable.",
			"This suggests churn from design or ownership issues rather than essential business volatility.",
		},
		Check: "Find out whether the business asks for the changes, and the subdomain is another, or the design does",
	},
}
