package source

// RefusedRepository is one below the analyzed directory of which git tells nothing, so that nobody knows what its checkout does
// not have.
type RefusedRepository struct {
	// Dir is the absolute path of its directory.
	Dir string
	// IsOfAnotherOwner says that git takes it as one of another person, and Words are those of git.
	IsOfAnotherOwner bool
	Words            string
	// IsSparse says that its checkout is sparse, by its files.
	IsSparse bool
}

// refusedSparse is the number of these that may leave out files of the project.
func (d *Discovery) refusedSparse() int {
	count := 0
	for _, each := range d.Refused {
		if each.IsSparse {
			count++
		}
	}
	return count
}
