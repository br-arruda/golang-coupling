package churn

import (
	"cmp"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
)

// ErrCutSince is why the moves since a revision are not known in a clone that has only the last commits of each branch.
var ErrCutSince = errors.New("the repository is a shallow clone that does not have every commit since the revision")

// Moves gives where each Go file of the working tree that moved since the revision was at it, both by their paths from the root. A file that
// came since and then moved is there too, by where it came: the revision has no such file. The moves are those of each commit since the last
// one that the revision and what is checked out have, and of what is not committed, which counts as one commit more: those that only the
// revision has are taken back. A commit that the history has is not asked for again.
func (r Revision) Moves(known History) (map[string]string, error) {
	list, err := git(r.Root, "", "rev-list", "--topo-order", "--left-right", "--parents", r.Commit+"...HEAD", "--")
	if err != nil {
		return nil, err
	}
	var commits []commit // the last one first, and each before those that it was made on
	var parentless []string
	isOfRevision := map[string]bool{}
	for line := range strings.Lines(list) {
		name, _, hasParents := strings.Cut(strings.TrimSpace(line[1:]), " ")
		commits = append(commits, commit{name: name})
		if isOfRevision[name] = line[0] == '<'; !hasParents {
			parentless = append(parentless, name)
		}
	}
	if edges, err := edgesAmong(r.Root, parentless); err != nil || len(edges) > 0 {
		return nil, cmp.Or(err, ErrCutSince)
	}
	since := origins{}
	if len(commits) > 0 {
		changes, err := changesOf(r.Root, commits, known.byCommit)
		if err != nil {
			return nil, err
		}
		for _, each := range changes {
			if isOfRevision[each.commit] {
				since.takeBack(each.versions, movesIn(each.versions))
			}
		}
		for _, each := range slices.Backward(changes) {
			if !isOfRevision[each.commit] {
				since.take(each.versions)
			}
		}
	}
	notCommitted, err := Revision{Root: r.Root, Commit: "HEAD"}.notCommitted()
	if err != nil {
		return nil, err
	}
	since.take(notCommitted)
	moves := map[string]string{}
	for file, was := range since {
		if was != "" && was != file {
			moves[file] = was
		}
	}
	return moves, nil
}

// notCommitted is what was done to Go files in the working tree since the revision, by those that are gone and those that came.
func (r Revision) notCommitted() ([]FileChange, error) {
	found, err := r.candidates()
	if err != nil {
		return nil, err
	}
	var files []FileChange
	var came []*candidate
	for file, each := range found {
		if !strings.HasSuffix(file, ".go") || each.nested {
			continue
		}
		info, err := os.Lstat(r.fileOf(each))
		switch isThere := each.isKept || err == nil; {
		case each.Before && !isThere:
			files = append(files, FileChange{Path: file, Before: versionOf(each.modes[0], each.object)})
		case !each.Before && err == nil && info.Mode().IsRegular():
			came = append(came, each)
		}
	}
	objects, err := r.objectsOf(came)
	for file, object := range objects {
		files = append(files, FileChange{Path: file, After: Version(object)})
	}
	return files, err
}

// origins has, by the path of a file at some moment, the one that it had at the revision, empty for one that is no more. A path that is not
// here is as it was.
type origins map[string]string

func (o origins) of(file string) string {
	if was, isKnown := o[file]; isKnown {
		return was
	}
	return file
}

// take goes over one commit, from what was there before it to what it left.
func (o origins) take(changes []FileChange) { o.follow(changes, movesIn(changes)) }

// takeBack goes over one commit the other way, by the moves of it. A file that it removed is there before it, and is no more after.
func (o origins) takeBack(changes []FileChange, moves map[string]string) {
	back := map[string]string{}
	for is, was := range moves {
		back[was] = is
	}
	undone := make([]FileChange, len(changes))
	for i, each := range changes {
		undone[i] = FileChange{Path: each.Path, Before: each.After, After: each.Before}
	}
	o.follow(undone, back)
	for _, each := range changes {
		if _, isMoved := back[each.Path]; each.After == "" && !isMoved {
			o[each.Path] = ""
		}
	}
}

func (o origins) follow(changes []FileChange, moves map[string]string) {
	moved := map[string]string{}
	for is, was := range moves {
		moved[is] = o.of(was)
	}
	for _, each := range changes {
		if each.After == "" {
			o[each.Path] = ""
		}
	}
	for is, was := range moved {
		if was != "" || o[is] == "" { // another branch may have made the same move, and joined it before
			o[is] = was
		}
	}
}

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
