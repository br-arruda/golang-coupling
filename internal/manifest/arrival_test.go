package manifest

import (
	"fmt"
	"strings"
	"testing"
)

func TestThePackagesWithFilesThatCameFromElsewhereAreToldWithBothVolatilities(t *testing.T) {
	const (
		counted    = " files that came from another directory within the window of the history, and "
		counts     = " volatility counts the commits that changed them there, without which it would be another: "
		notCounted = " files that may have come from another directory within the window of the history, and would have another volatility with the commits that " +
			"changed them there, which neither it nor the grade counts: "
	)
	arrival := func(name string, files int, from ...Origin) Arrival {
		return Arrival{Package: name, Files: files, From: from, Is: Volatility{Commits: 36, Level: "High"}, WouldBe: Volatility{Commits: 1, Level: "Low"}}
	}
	cut := arrival("./e", 1, Origin{"./old", 1, 0})
	cut.Is.IsCut, cut.WouldBe.IsCut, cut.WouldBe.Level = true, true, ""
	var many []Arrival
	for i := range 7 {
		many = append(many, arrival(fmt.Sprintf("./p%d", i), 1, Origin{"./old", 1, 0}))
	}
	const ofOne = ", with its only file from ./old, has 36 commits (High), and would have 1 commit (Low) without them; "
	for want, packages := range map[string][]Arrival{
		"1 package has" + counted + "its" + counts + "./cmd/store, with 3 of its 4 files from ./cmd/shop, has 36 commits (High), and would have 1 commit (Low) without them. " + InferredMoves: {
			arrival("./cmd/store", 4, Origin{"./cmd/shop", 3, 0})},
		"3 packages have" + counted + "their" + counts + "., with all its 2 files from ./old, has 36 commits (High), and would have 1 commit (Low) without them; " +
			"./d, with 3 of its 9 files from ./a, 2 from ./b and 1 from ./c, has 36 commits (High), and would have 1 commit (Low) without them; " +
			"./e, with its only file from ./old, has at least 36 commits (High), and would have at least 1 commit (not known) without them. " + InferredMoves: {
			arrival(".", 2, Origin{"./old", 2, 0}), arrival("./d", 9, Origin{"./a", 3, 0}, Origin{"./b", 2, 0}, Origin{"./c", 1, 0}), cut},
		"1 package has" + counted + "its" + counts + "./d, with 5 of its 9 files from ./a (2 with changes) and 1 from ./b (1 with changes), has 36 commits (High), and would have 1 commit (Low) without them. " + InferredMoves: {
			arrival("./d", 9, Origin{"./a", 5, 2}, Origin{"./b", 1, 1})},
		"7 packages have" + counted + "their" + counts + "./p0" + ofOne + "./p1" + ofOne + "./p2" + ofOne + "./p3" + ofOne + "./p4" + ofOne + "and 2 more. " + InferredMoves: many,
		"1 package has" + counted + "its" + counts + "./d, with 2 of its 9 files from ./a, 1 from ./b, 1 from ./c, 1 from ./d, 1 from ./e and others from 2 more directories, " +
			"has 36 commits (High), and would have 1 commit (Low) without them. " + InferredMoves: {
			arrival("./d", 9, Origin{"./a", 2, 0}, Origin{"./b", 1, 0}, Origin{"./c", 1, 0}, Origin{"./d", 1, 0}, Origin{"./e", 1, 0}, Origin{"./f", 1, 0}, Origin{"./g", 1, 0})},
	} {
		expectNotes(t, Facts{Arrivals: packages}, told{"commits-from-elsewhere", want})
		want = strings.NewReplacer(counted+"its"+counts, notCounted, counted+"their"+counts, notCounted, "without them", "with them", InferredMoves, DoubtfulMoves).Replace(want)
		expectNotes(t, Facts{ArrivalsNotCounted: packages}, told{"files-from-elsewhere", want})
	}
	names := New(Facts{Arrivals: many, ArrivalsNotCounted: many[1:]}).Names
	if counted, notCounted := names["commits-from-elsewhere"], names["files-from-elsewhere"]; len(counted) != 7 || len(notCounted) != 6 {
		t.Errorf("the names are %v and %v, want all the 7 packages and the 6", counted, notCounted)
	}
}

func TestWhereFilesCameFromWithNoCommitMayNotBeKnown(t *testing.T) {
	expectNotes(t, Facts{ArrivalsDoubted: PartialClone}, told{"files-from-elsewhere-not-compared", "Whether files that came to a package are those that " +
		"another directory lost, with another text, is not known, because the repository is a partial clone."})
	expectNotes(t, Facts{ArrivalsLack: GitFailed}, told{"files-from-elsewhere-not-read",
		"Whether files came from another directory by a move that is not committed is not known, because git failed."})
}
