package review

// Shared are the rules that a person declares that packages share, for those that a change touches. Nothing of them was found in
// the code: they are apart from every list that has what was.
type Shared struct {
	// File is the one that declares them, by its path from the analyzed directory, or by its name alone when it is not in it, as
	// where the machine has it is of nobody else.
	File string
	// HasChanged says that the file is itself among what changed: its rules are those of now, and the ones that it had are not told.
	HasChanged bool
	// Removed is a file that the change removed, by its path as File, empty when there is none. File is empty when no other declares a rule.
	Removed string
	// Rules are in the order of the file.
	Rules []SharedRule
}

// SharedRule is a rule with a package that changed or, for a focus, with the one that is about to.
type SharedRule struct {
	// ID is of no other rule of the file.
	ID, Description string
	// Verification is what the file says that verifies the rule, and may be empty. It was neither read nor run.
	Verification []string
	// Touched are the packages of the rule that changed, or the one in focus, and Others are the ones that it selects besides them.
	Touched, Others []Neighbour
	// Uncompared are the packages of the rule that changed in a Go file that was not compared, by directory. Such a one is also among Touched when
	// something else of it is not as it was, and never among Others.
	Uncompared []Uncompared
}

// HasChanged says whether a declaration of the package, its name or the package itself is not as it was.
func (p Package) HasChanged() bool { return len(p.Declarations) > 0 || p.Is != "" || p.Was != "" }
