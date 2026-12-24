// Package manifest says what an analysis did not look at, so that a report with no issues is never read as a project
// with no problems.
package manifest

// Manifest is what one analysis did not look at.
type Manifest struct {
	// BlindSpots are those that no run can avoid, the same on every run.
	BlindSpots []BlindSpot
	// Notes are what this run lost, always in the same order.
	Notes []Note
}

// Facts are what happened in one analysis that a report has to tell. A field with its zero value tells that nothing did.
type Facts struct {
	// Platform is the one whose files were read, as "linux/amd64 with cgo". It is never empty.
	Platform string

	// NoHistory is why the history was not read, empty when it was.
	NoHistory NoHistory
	// GitWords are those with which git failed, when that is why: the text of the error, without "git failed" before it.
	GitWords string
	// Edges is the number of commits of the window at the edge of a shallow clone.
	Edges int
}

// New writes the manifest of the analysis with these facts.
func New(facts Facts) Manifest {
	return Manifest{BlindSpots: blindSpots(facts.Platform), Notes: notes(facts)}
}
