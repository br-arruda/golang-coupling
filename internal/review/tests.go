package review

// TestCandidates are the packages whose tests may cover the change, found by what was read and not by running any.
type TestCandidates struct {
	// Packages come by the first of their reasons, in the order of the fields of Candidate, and then by directory.
	Packages []Candidate
	// Reached are those of another kind, none of which is in Packages, the nearest first and then by directory.
	Reached []ReachedCandidate
	// Tested is how many directories of the project have test files.
	Tested int
	// Without are the changed packages with no test file in their directory. A test elsewhere may cover them.
	Without []Neighbour
	// Unread are those of which it is not known, because the checkout does not have test files of the directory or the
	// configuration leaves them out.
	Unread []Neighbour
	// Files are the test files that changed.
	Files []TestFile
}

// Candidate is a directory with test files. It may have no other Go file.
type Candidate struct {
	Neighbour
	// Module is the directory that go test has to run from, as Directory: the one of the module, or the analyzed one when the
	// module starts above it.
	Module string
	// OutOfWorkspace says that the go.work over the module does not use it, so that go test runs there only without that file.
	OutOfWorkspace bool
	// Changed says that a Go file of the directory changed, a test too.
	Changed bool
	// Uses are the packages of the names that were removed or changed and that this one uses, with these names.
	Uses []Used
	// Imports are the packages that changed and that its test files import.
	Imports []Neighbour
	// NotBuilt says that none of the test files that make it a candidate builds for the platform with no tag.
	NotBuilt bool
}

// ReachedCandidate is a directory with test files in which nothing that is used changed, and to which references lead from what changed
// inside a package: it uses a name that is declared as it was and that may behave otherwise. That is weaker evidence than each reason of a
// Candidate, whose fields for these are empty here.
type ReachedCandidate struct {
	Candidate
	// MayUse are these names, those of the nearest packages alone.
	MayUse []Used
	// Asserts are the interfaces that it asserts, or switches on, and whose methods are not as they were, by package. It is a reason of its
	// own: the interface did change, and the same assertion may have another answer.
	Asserts []Asserted
	// Steps is how many packages away the change is, 1 for a package that uses a name of the one that changed.
	Steps int
}

// Used are names of a package.
type Used struct {
	Neighbour
	Names []string
}

// Asserted are interfaces of a package, with the declarations that assert one of them or switch on it, both in order.
type Asserted struct {
	Used
	By []string
}

// TestFile is a test file that is not as it was.
type TestFile struct {
	Path string
	// Change is Added, Removed or, for one that both sides have, empty.
	Change Change
}

// The reasons of a candidate, by strength.
const (
	ItChanged Because = iota
	ItUses
	ItsTestsImport
)

// Because is a reason of a candidate.
type Because int

// FirstReason is the strongest one of the candidate.
func (c Candidate) FirstReason() Because {
	switch {
	case c.Changed:
		return ItChanged
	case len(c.Uses) > 0:
		return ItUses
	default:
		return ItsTestsImport
	}
}
