// Package manifest says what an analysis did not look at, so that a report with no issues is never read as a project
// with no problems.
package manifest

// Manifest is what one analysis did not look at.
type Manifest struct {
	// BlindSpots are those that no run can avoid, the same on every run.
	BlindSpots []BlindSpot
}

// Facts are what happened in one analysis that a report has to tell.
type Facts struct {
	// Platform is the one whose files were read, as "linux/amd64 with cgo". It is never empty.
	Platform string
}

// New writes the manifest of the analysis with these facts.
func New(facts Facts) Manifest {
	return Manifest{BlindSpots: blindSpots(facts.Platform)}
}
