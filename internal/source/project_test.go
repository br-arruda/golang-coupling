package source_test

import "github.com/br-arruda/golang-coupling/internal/projecttest"

// The helpers of the tests that make a project and find what it has, by their short names.
var (
	write        = projecttest.Write
	writeModules = projecttest.WriteModules
	link         = projecttest.Link
	from         = projecttest.From
	closeTo      = projecttest.CloseTo
	listedByGo   = projecttest.ListedByGo
	find         = projecttest.Find
	leftOut      = projecttest.LeftOut
	leavingOut   = projecttest.LeavingOut
)
