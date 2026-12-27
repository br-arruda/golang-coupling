package manifest

import "strconv"

// SeriesFacts are what happened in a series of analyses, of commits of a branch, that no one of them tells.
type SeriesFacts struct {
	// Commits is the number of those of the branch in the window that changed the code, and Taken how many of them the series looked at.
	Commits, Taken int
	// CutAt is the first commit, with its date, when it is only where the history of a shallow clone starts.
	CutAt string
	// Lacking is how many of them could not be analyzed because a partial clone does not have what they need.
	Lacking int
	// Uncommitted are the files with changes that are not committed.
	Uncommitted []string
}

// OfSeries are the notes of a series itself, nil when there is none. The manifest of each analysis has its own.
func OfSeries(facts SeriesFacts) []Note {
	var all []Note
	in := Naming{}
	for _, each := range []Note{
		{Name: "series-cut", Text: about(facts.CutAt, "The history starts at ", ", inside the window, because this is a shallow clone that does not have "+
			"the commits before it, nor what that one changed; "+fetchAll+".")},
		{Name: "commits-of-partial-clone", Text: ofPartialClone(facts.Lacking)},
		{Name: "commits-between-points", Text: betweenPoints(facts)},
		{Name: "files-not-committed", Text: in.listed(facts.Uncommitted,
			"file {names} has changes that are not committed, and each point is a commit, so it is at none as it is now",
			"files {names} have changes that are not committed, and each point is a commit, so they are at none as they are now")},
	} {
		if each.Text != "" {
			all = append(all, each)
		}
	}
	return all
}

func ofPartialClone(lacking int) string {
	if lacking == 0 {
		return ""
	}
	return counted(lacking, "commit could not be analyzed because "+thatLacks("what it needs"),
		"commits could not be analyzed because "+thatLacks("what they need")) + "; " + fetchMissing + "."
}

func betweenPoints(facts SeriesFacts) string {
	missing := facts.Commits - facts.Taken
	if missing == 0 {
		return ""
	}
	are := "are"
	if missing == 1 {
		are = "is"
	}
	return strconv.Itoa(missing) + " of " + counted(facts.Commits, "commit", "commits") + " of the branch in the window that changed the code " + are +
		" at no point, so what came and went between two points is not seen; --history=N takes up to N of them."
}
