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
	// Count is that of the commits that changed a file of the directory, or one of these where it was. One that changed two counts once.
	Count
}

// ArrivedFile is a file with the path where the window first has it in another directory, both from the root of the repository.
type ArrivedFile struct {
	Path, Was string
	// IsChanged says that a commit that moved it left it with another text, so that its name and its lines tell that it is the same, or all but its package clause.
	IsChanged bool
}

// FollowFiles follows the files that are there now back through the commits of the window, and keeps the Arrivals, by the moves that are
// certain, and the DoubtfulArrivals, by all those of followed. What is not committed counts as one commit more, that nothing counts. It is
// apart from the reading, as it asks git for texts. The function says of which part a directory is, as in the reading. What another
// history of the repository found of the same commits is not looked for again, and is kept in the same place.
func (h *History) FollowFiles(partOf func(directory string) Part, known *KnownMoves) {
	if len(h.changes) == 0 {
		return
	}
	var notCommitted []FileChange
	if h.isOfCheckout {
		if notCommitted, h.ArrivalsLack = (Revision{Root: h.repository, Commit: "HEAD"}).notCommitted(); h.ArrivalsLack != nil {
			notCommitted = nil
		}
	}
	follows := &following{history: h, partWith: partsIn(h.repository, partOf), texts: texts{root: h.repository, all: map[Version]string{}}}
	for _, each := range h.changes {
		follows.commits = append(follows.commits, h.byCommit[each.commit])
	}
	follows.commits = append(follows.commits, change{versions: notCommitted})
	all, doubted := follows.followed(known)
	told := follows.back(all.moves())
	certain, lacks := follows.certain(all, told, known)
	h.ArrivalsDoubted = cmp.Or(doubted, lacks)
	counted := follows.back(certain.moves())
	h.Arrivals, h.arrivedAt = follows.arrivals(counted), counted.at
	h.DoubtfulArrivals = follows.arrivals(told)
	if h.ArrivalsDoubted != nil {
		h.mostOfArrivals = follows.arrivals(follows.back(certain.withUnknown()))
	}
}

// following is what it takes to follow the files of a history.
type following struct {
	history *History
	// commits are those of the changes of the history, whole and in the same order, and one more, of what is not committed.
	commits  []change
	partWith func(file string) Part
	texts    texts
}

// journey is where the files of now were, by some moves.
type journey struct {
	// came are the files of now that were in another directory, by their paths.
	came map[string]ArrivedFile
	// files has, for each commit, the file of now that each one is that it moved.
	files []map[string]string
	// at has, for each commit, the directory of now of each file that it changed in another one.
	at []map[string]string
	// before has, by the file of now, the commits that changed it in another directory, by their places.
	before map[string]map[int]bool
}

// back goes over the commits from the last one, by the moves of each.
func (f *following) back(moves []map[string]string) journey {
	now, found := origins{}, journey{
		map[string]ArrivedFile{}, make([]map[string]string, len(f.commits)), make([]map[string]string, len(f.commits)), map[string]map[int]bool{},
	}
	isChanged := map[string]bool{}
	last := len(f.commits) - 1
	for _, at := range append([]int{last}, placesUpTo(last)...) {
		found.files[at] = map[string]string{}
		changes, elsewhere, texts := f.commits[at].versions, map[string]string{}, map[string]Version{}
		for _, each := range changes {
			texts[each.Path] = cmp.Or(each.After, each.Before)
			file := now.of(each.Path)
			if each.After == "" || file == "" || path.Dir(file) == path.Dir(each.Path) || f.partWith(file) != OfProduct {
				continue
			}
			elsewhere[each.Path] = path.Dir(file)
			if found.before[file] == nil {
				found.before[file] = map[int]bool{}
			}
			found.before[file][at] = true
		}
		for is, was := range moves[at] {
			file := cmp.Or(now.of(is), now.of(was)) // another branch may have made the same move, and joined it before
			if file == "" || f.partWith(file) != OfProduct {
				continue
			}
			found.files[at][is] = file
			isChanged[file] = isChanged[file] || texts[is] != texts[was]
			if path.Dir(file) != path.Dir(was) {
				found.came[file] = ArrivedFile{Path: file, Was: was, IsChanged: isChanged[file]}
				elsewhere[was] = path.Dir(file) // where it is gone from
			}
		}
		found.at[at] = elsewhere
		now.takeBack(changes, moves[at])
	}
	return found
}

func placesUpTo(last int) []int {
	places := make([]int, last)
	for at := range places {
		places[at] = at
	}
	return places
}

// arrivals are those of the journey, by the directory of now.
func (f *following) arrivals(of journey) map[string]Arrival {
	all, commits := map[string]Arrival{}, map[string]map[int]bool{}
	for _, file := range of.came {
		is := path.Dir(file.Path)
		if commits[is] == nil {
			commits[is] = map[int]bool{}
		}
		arrival := all[is]
		arrival.Files = append(arrival.Files, file)
		all[is] = arrival
		for at := range of.before[file.Path] {
			commits[is][at] = true
		}
	}
	for directory, arrival := range all {
		slices.SortFunc(arrival.Files, func(a, b ArrivedFile) int { return cmp.Compare(a.Path, b.Path) })
		days := map[int64]bool{}
		for at, each := range f.history.changes {
			switch {
			case !commits[directory][at] && !each.isIn(directory):
			case each.isWide:
				arrival.Wide++
			default:
				arrival.Commits++
				days[f.commits[at].day] = true
			}
		}
		arrival.Days = len(days)
		all[directory] = arrival
	}
	return all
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
