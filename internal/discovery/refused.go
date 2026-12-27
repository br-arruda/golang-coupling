package discovery

// RefusedRepository is one of which git tells nothing, so that nobody knows what its checkout does not have.
type RefusedRepository struct {
	// Dir is the absolute path of its directory, or that of the analyzed directory for the repository that holds it.
	Dir string
	// IsOfAnotherOwner says that git takes it as one of another person, and Words are those of git.
	IsOfAnotherOwner bool
	Words            string
	// Remedy is what a person can do where the index of the repository is why, in words.
	Remedy string
	// Unasked is why git was not asked, in the terms of the caller, empty when it was.
	Unasked string
	// IsSparse says that its checkout is sparse, by its files.
	IsSparse bool
}

// SparseNotAsked says whether the checkout of the analyzed directory is sparse and may leave out files of the project that nobody
// tells, and gives how many of those below it do.
func (d *Discovery) SparseNotAsked() (isRoot bool, below int) {
	for _, each := range d.Refused {
		switch {
		case !each.IsSparse:
		case each.Dir == d.Root:
			isRoot = true
		default:
			below++
		}
	}
	return isRoot, below
}
