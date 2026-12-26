package review

// Crossed is a changed name that files of other owners use. Its directory is the one of the package that declares it. It has no owner when
// nobody owns the file that has it.
type Crossed struct {
	Name, Directory string
	Owners          []string
	// Others are never empty.
	Others []Owned
}

// Owned are packages with files that the same people own, as a person declared it.
type Owned struct {
	Owners   []string
	Packages []Neighbour
}

// OwnersFile is a file of the owners that changed, by its path from the root of the repository.
type OwnersFile struct {
	Path      string
	IsRemoved bool
}
