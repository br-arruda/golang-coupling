package manifest

// BlindSpot is something that the analysis cannot see by design.
type BlindSpot struct {
	// Name is short, in kebab-case, and never changes.
	Name string
	// Description says what is not seen, and why.
	Description string
}

// blindSpots are those of every analysis whose files are the ones of this platform. ADR-003, ADR-005, ADR-006 and ADR-007
// decide what is not seen.
func blindSpots(platform string) []BlindSpot {
	return []BlindSpot{
		{"dynamic-connascence", "What happens only when the program runs is not in its source: the order and the timing of " +
			"calls, the values that have to agree and the objects that are shared (dynamic connascence). A coupling " +
			"through them is not reported."},
		{"implicit-functional-coupling", "Packages that follow the same business rule, transaction or order of calls with " +
			"no reference between them are coupled in a way that the code does not show. The history shows only a part, " +
			"the files that change together: a rule written twice whose copies do not change together stays unseen."},
		{"distance-axes", "Distance is measured only by where the packages are in the project and in its modules. The " +
			"teams that own them and what is deployed together are not known, so two packages may be further apart than " +
			"reported."},
		{"local-complexity", "The cohesion inside a package, and neighbouring packages that share little or nothing, are not " +
			"looked for. Only the references between packages are read, and one between two neighbours does not show how much " +
			"they share, so things that are not related and sit together (local complexity) are not reported."},
		{"untyped-access", "Reflection, `unsafe` where it names no type of the other package, the names of `C` and " +
			"assembly reach other code with no reference that can be read. A coupling through them is not reported. Where the " +
			"function does not show what an `unsafe` pointer points to, its conversion to a type of the other package counts " +
			"only as a use of that type."},
		{"interface-satisfaction", "A type satisfies an interface of another package with no declaration that says so, and often no " +
			"reference ties the two packages. A method added to the interface, or a type that stops satisfying it, breaks the " +
			"code that uses one as the other: that coupling of the two is not reported."},
		{"domain-or-integration-type", "The code does not say whether a struct is the model of a domain or a type made " +
			"for integration, such as options or a request. The use of its fields is always read as Model, the stronger of " +
			"the two readings."},
		{"indirect-writes", "A write to a variable of another package through its address, or by a method with a pointer " +
			"receiver, cannot be told from a use that writes nothing. Only a write that names the variable is read as " +
			"Functional, so state that two packages share may be missed."},
		{"changes-behind-a-declaration", "The weight of a package that many others depend on, and of a variable that " +
			"others write, comes from the commits that changed the declarations that other packages use today. A change of " +
			"behaviour behind the same declaration is not seen, nor one of a declaration that was since removed, or replaced " +
			"by another with a different text."},
		{"other-platforms", "Only the files that build for " + platform + " are read. The couplings in files for other " +
			"systems, architectures or build tags are not seen."},
		{"tests-and-generated-files", "Test files and generated files are no sources of couplings, so what only they " +
			"depend on is not reported. What a generated file declares is still seen when another package refers to it. " +
			"The imports of the test files are read only to know that the code shows a tie between two packages, which are " +
			"then no hidden coupling."},
	}
}
