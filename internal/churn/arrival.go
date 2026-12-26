package churn

import (
	"cmp"
	"path"
	"slices"
)

// Arrival is what the files of a directory did before they came to it from others.
type Arrival struct {
	// Files are those that the directory has now and that came, tests left out, by their paths.
	Files []ArrivedFile
	// Commits and Days are those of DirectoryCommits and of DirectoryDays with the commits that changed these files where they were.
	Commits, Days int
}

// ArrivedFile is a file with the path where the window first has it, both from the root of the repository.
type ArrivedFile struct {
	Path, Was string
	// IsChanged says that a commit that moved it left it with another text, so that its name and most of its lines tell that it is the same, or all but its package clause.
	IsChanged bool
}

// FollowFiles follows the files that are there now back through the commits of the window, by the moves of followed, and keeps the Arrivals.
// What is not committed counts as one commit more, that nothing counts. It is apart from the reading, as it asks git
// for texts, and the function says of which part a directory is, as in the reading.
func (h *History) FollowFiles(partOf func(directory string) Part) {
	if len(h.changes) == 0 {
		return
	}
	var notCommitted []FileChange
	if h.isOfCheckout {
		if notCommitted, h.ArrivalsLack = (Revision{Root: h.repository, Commit: "HEAD"}).notCommitted(); h.ArrivalsLack != nil {
			notCommitted = nil
		}
	}
	h.ArrivalsDoubted = h.findArrivals(notCommitted, partsIn(h.repository, partOf))
}

func (h *History) findArrivals(notCommitted []FileChange, partWith func(file string) Part) error {
	changes := make([][]FileChange, 0, len(h.changes)+1) // from the last one
	for _, each := range h.changes {
		changes = append(changes, h.byCommit[each.commit].versions)
	}
	moves, err := followed(h.repository, append(changes, notCommitted))
	now, came := origins{}, map[string]ArrivedFile{}
	goBackOver := func(changes []FileChange, moves map[string]string) {
		texts := map[string]Version{}
		for _, each := range changes {
			texts[each.Path] = cmp.Or(each.After, each.Before)
		}
		for is, was := range moves {
			if file := now.of(is); file != "" && partWith(file) == OfProduct {
				came[file] = ArrivedFile{Path: file, Was: was, IsChanged: came[file].IsChanged || texts[is] != texts[was]}
			}
		}
		now.takeBack(changes, moves)
	}
	goBackOver(notCommitted, moves[len(changes)])
	before := map[string]map[string]bool{} // by the file of now, the commits that changed it where it was
	for at, each := range h.changes {
		for _, change := range changes[at] {
			file := now.of(change.Path)
			if each.isWide || change.After == "" || file == "" || path.Dir(file) == path.Dir(change.Path) {
				continue
			}
			if before[file] == nil {
				before[file] = map[string]bool{}
			}
			before[file][each.commit] = true
		}
		goBackOver(changes[at], moves[at])
	}
	h.Arrivals = map[string]Arrival{}
	commits := map[string]map[string]bool{}
	for _, file := range came {
		is := path.Dir(file.Path)
		if path.Dir(file.Was) == is {
			continue
		}
		if commits[is] == nil {
			commits[is] = map[string]bool{}
		}
		arrival := h.Arrivals[is]
		arrival.Files = append(arrival.Files, file)
		h.Arrivals[is] = arrival
		for commit := range before[file.Path] {
			commits[is][commit] = true
		}
	}
	for directory, arrival := range h.Arrivals {
		slices.SortFunc(arrival.Files, func(a, b ArrivedFile) int { return cmp.Compare(a.Path, b.Path) })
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
	return err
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
