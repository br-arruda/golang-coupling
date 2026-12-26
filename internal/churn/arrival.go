package churn

import "path"

// Arrival is what the files of a directory did before they came to it from others.
type Arrival struct {
	// From is how many of the files that the directory has now each other one had, tests left out: the one where the window first has them.
	From map[string]int
	// Commits and Days are those of DirectoryCommits and of DirectoryDays with the commits that changed these files where they were.
	Commits, Days int
}

// findArrivals follows the files that are there now back through the commits of the window, by the rule of movesIn, as Revision.Moves follows
// them back to a revision. What is not committed counts as one commit more, that nothing counts.
func (h *History) findArrivals(notCommitted []FileChange, partWith func(file string) Part) {
	now, from := origins{}, map[string]string{}
	goBackOver := func(changes []FileChange) {
		moves := movesIn(changes)
		for is, was := range moves {
			if file := now.of(is); file != "" && partWith(file) == OfProduct {
				from[file] = path.Dir(was)
			}
		}
		now.takeBack(changes, moves)
	}
	goBackOver(notCommitted)
	before := map[string]map[string]bool{} // by the file of now, the commits that changed it where it was
	for _, each := range h.changes {
		whole := h.byCommit[each.commit]
		for _, change := range whole.versions {
			file := now.of(change.Path)
			if each.isWide || change.After == "" || file == "" || path.Dir(file) == path.Dir(change.Path) {
				continue
			}
			if before[file] == nil {
				before[file] = map[string]bool{}
			}
			before[file][each.commit] = true
		}
		goBackOver(whole.versions)
	}
	h.Arrivals = map[string]Arrival{}
	commits := map[string]map[string]bool{}
	for file, directory := range from {
		is := path.Dir(file)
		if directory == is {
			continue
		}
		if commits[is] == nil {
			h.Arrivals[is], commits[is] = Arrival{From: map[string]int{}}, map[string]bool{}
		}
		h.Arrivals[is].From[directory]++
		for commit := range before[file] {
			commits[is][commit] = true
		}
	}
	for directory, arrival := range h.Arrivals {
		days := map[int64]bool{}
		for _, each := range h.changes {
			if commits[directory][each.commit] || !each.isWide && each.isIn(directory) {
				arrival.Commits++
				days[h.byCommit[each.commit].day] = true
			}
		}
		arrival.Days = len(days)
		h.Arrivals[directory] = arrival
	}
}

// isIn says whether the commit changed a file of the directory, those of the directories below it left out.
func (c Change) isIn(directory string) bool {
	for _, each := range c.Files {
		if path.Dir(each.Path) == directory {
			return true
		}
	}
	return false
}
