package churn

import (
	"cmp"
	"path"
	"slices"
)

// movesIn gives, by the new path of each Go file that a commit moved, the path that it had. Git keeps no moves, so they are inferred,
// from the files that the commit removed and added, and by nothing that git was not asked for already: a file that is gone and one that
// came are one file when
//   - they have the same text, those with the same name first, as some small files are all alike;
//   - or, among the others, each is the only one with its name;
//   - or, among those with a name that more have, they are the only ones of it between two directories where another file is known to
//     have moved by one of the two signs above.
//
// A copy moves nothing, as the first file stays. A file that got another name and another text in one commit, one that was split and one
// that a commit removed and a later one added are not followed: the file is then a new one. This is the one place of the rule, whatever
// uses it. Spike 165 measured it: 7 of 474 pairs were not of one file.
func movesIn(changes []FileChange) map[string]string {
	found := moving{moves: map[string]string{}, ways: map[[2]string]bool{}}
	for _, each := range slices.SortedFunc(slices.Values(changes), func(a, b FileChange) int { return cmp.Compare(a.Path, b.Path) }) {
		switch {
		case each.After == "" && each.Before != "":
			found.gone = append(found.gone, movingFile{each.Path, each.Before})
		case each.Before == "" && each.After != "":
			found.came = append(found.came, movingFile{each.Path, each.After})
		}
	}
	inOrder := func(gone, came []movingFile) (pairs [][2]movingFile) {
		for i := range min(len(gone), len(came)) {
			pairs = append(pairs, [2]movingFile{gone[i], came[i]})
		}
		return pairs
	}
	found.pair(func(file movingFile) string { return string(file.text) + path.Base(file.path) }, inOrder)
	found.pair(func(file movingFile) string { return string(file.text) }, inOrder)
	name := func(file movingFile) string { return path.Base(file.path) }
	found.pair(name, func(gone, came []movingFile) [][2]movingFile {
		if len(gone) > 1 || len(came) > 1 {
			return nil
		}
		return inOrder(gone, came)
	})
	found.pair(name, found.onlyOnWay)
	return found.moves
}

// moving is what is known of the moves of one commit.
type moving struct {
	// gone and came are the files that are in no pair yet, by path.
	gone, came []movingFile
	// moves are the pairs, and ways the directories that they are between.
	moves map[string]string
	ways  map[[2]string]bool
}

// movingFile is a file with the text that it had, or that it has.
type movingFile struct {
	path string
	text Version
}

// pair gives the files with the same key to what says which of them are one file.
func (m *moving) pair(key func(movingFile) string, match func(gone, came []movingFile) [][2]movingFile) {
	gone := map[string][]movingFile{}
	for _, each := range m.gone {
		gone[key(each)] = append(gone[key(each)], each)
	}
	came := map[string][]movingFile{}
	for _, each := range m.came {
		if of := key(each); len(gone[of]) > 0 {
			came[of] = append(came[of], each)
		}
	}
	var pairs [][2]movingFile
	for of, files := range came {
		pairs = append(pairs, match(gone[of], files)...)
	}
	isGone := map[string]bool{}
	for _, each := range pairs {
		was, is := each[0].path, each[1].path
		m.moves[is], isGone[was] = was, true
		m.ways[[2]string{path.Dir(was), path.Dir(is)}] = true
	}
	m.gone = slices.DeleteFunc(m.gone, func(each movingFile) bool { return isGone[each.path] })
	m.came = slices.DeleteFunc(m.came, func(each movingFile) bool { return m.moves[each.path] != "" })
}

// onlyOnWay pairs those that are alone with each other between two directories where another file moved.
func (m *moving) onlyOnWay(gone, came []movingFile) [][2]movingFile {
	var pairs [][2]movingFile
	from, to := map[string]int{}, map[string]int{}
	for _, was := range gone {
		for _, is := range came {
			if m.ways[[2]string{path.Dir(was.path), path.Dir(is.path)}] {
				pairs = append(pairs, [2]movingFile{was, is})
				from[was.path]++
				to[is.path]++
			}
		}
	}
	return slices.DeleteFunc(pairs, func(each [2]movingFile) bool { return from[each[0].path] > 1 || to[each[1].path] > 1 })
}
