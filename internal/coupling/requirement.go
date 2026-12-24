package coupling

// Requirement is a module outside the project as a go.mod of the project asks for it.
type Requirement struct {
	// Path is the one that the code imports, whatever replaces the module.
	Path    string
	Version string
	// Replaced says whether that go.mod, or a go.work that uses it, takes the module from another place.
	Replaced bool
}
