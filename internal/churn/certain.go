package churn

import (
	"maps"
	"path"
	"slices"
	"strings"
)

// linesOfTen is how many lines in 10 of the longer of two texts have to be in both for the commits of one file to count for the other
// (ADR-005).
const linesOfTen = 9

// certainty says whether the commits of a file that is gone are those of one that came, and that this is not known, as a text is missing.
type certainty struct{ isCertain, isUnknown bool }

// certain are those of the moves by which the commits of a file count for the package that it came to: of one with the same text, or with
// nearly all of its lines, that no other file of the project had when the commit made the move. Where one had them, as the files of a
// template, they do not show from which one the file came. Of the others only those are looked at that lead to a file of the journey.
func (f *following) certain(all commitsWithMoves, told journey, known *KnownMoves) (commitsWithMoves, error) {
	found, asked := make(commitsWithMoves, len(all)), make([][]*candidateMove, len(all))
	isAsked := false
	for at, each := range all {
		found[at] = movesOfCommit{map[string]string{}, maps.Clone(each.unknown)}
		versions := versionsOf(f.commits[at].versions)
		for _, is := range slices.Sorted(maps.Keys(each.moves)) {
			was := each.moves[is]
			if _, hasCome := told.came[told.files[at][is]]; !hasCome {
				continue
			}
			move := &candidateMove{was: movingFile{was, versions[was]}, is: movingFile{is, versions[is]}}
			if of, isKnown := known.certain[movedFile{f.commits[at].commit, is}]; isKnown && f.commits[at].commit != "" {
				found[at].take(move, of)
				continue
			}
			asked[at] = append(asked[at], move)
			isAsked = true
		}
	}
	if !isAsked {
		return found, nil
	}
	if err := f.findOthers(asked); err != nil {
		return found, err
	}
	wanted := map[Version]bool{}
	for _, moves := range asked {
		for _, move := range moves {
			for _, version := range append(move.others, move.was.text, move.is.text) {
				if version != "" {
					wanted[version] = true
				}
			}
		}
	}
	err := f.texts.read(wanted)
	if known.certain == nil {
		known.certain = map[movedFile]certainty{}
	}
	linesOf := linesOfEach(f.texts)
	for at, moves := range asked {
		for _, move := range moves {
			of := move.certainty(linesOf)
			found[at].take(move, of)
			if commit := f.commits[at].commit; commit != "" {
				known.certain[movedFile{commit, move.is.path}] = of
			}
		}
	}
	return found, err
}

func (m *movesOfCommit) take(move *candidateMove, of certainty) {
	switch {
	case of.isCertain:
		m.moves[move.is.path] = move.was.path
	case of.isUnknown:
		m.unknown[move.is.path] = move.was.path
	}
}

// candidateMove is a file that is gone and one that came, with the texts of the files that may be of one template with them.
type candidateMove struct {
	was, is movingFile
	others  []Version
}

// certainty compares the lines without those that each of the others has, by itself: what is left is what tells these two from it.
func (m candidateMove) certainty(linesOf func(Version) (lines, bool)) certainty {
	isSame := m.was.text == m.is.text
	if isSame && slices.Contains(m.others, m.is.text) {
		return certainty{}
	}
	was, isWasKnown := linesOf(m.was.text)
	is, isKnown := linesOf(m.is.text)
	if !isWasKnown || !isKnown {
		return certainty{isSame, !isSame}
	}
	if isSame && len(is) == 0 {
		return certainty{isCertain: true}
	}
	isUnknown := false
	for _, each := range append(m.others, "") {
		others, isKnown := linesOf(each)
		if !isKnown {
			isUnknown = isUnknown || !isSame
			continue
		}
		size, sizeOfOther, both := was.alike(is, others)
		if both == 0 || 10*both < linesOfTen*max(size, sizeOfOther) {
			return certainty{}
		}
	}
	return certainty{!isUnknown, isUnknown}
}

// linesOfEach gives the lines of a version, once, and says whether its text is known. No file has no lines.
func linesOfEach(texts texts) func(Version) (lines, bool) {
	known := map[Version]lines{"": {}}
	return func(version Version) (lines, bool) {
		found, isKnown := known[version]
		if text, isThere := texts.all[version]; !isKnown && isThere {
			found, isKnown = linesOf(text), true
			known[version] = found
		}
		return found, isKnown
	}
}

// findOthers gives each move the files that the project had before its commit and that may be of a template with it: those with the name of
// one of the two or, for a file with another name and another text, those that are alone in their directories as it is, and those with the
// same text.
func (f *following) findOthers(asked [][]*candidateMove) error {
	list, err := git(f.history.repository, "", "ls-tree", "-r", "-z", "--full-tree", f.history.last)
	if err != nil {
		return err
	}
	files := map[string]Version{}
	set := func(file string, version Version) {
		if version == "" {
			delete(files, file)
		} else if strings.HasSuffix(file, ".go") && f.partWith(file) == OfProduct {
			files[file] = version
		}
	}
	for record := range strings.SplitSeq(list, "\x00") {
		about, file, _ := strings.Cut(record, "\t") // "<mode> <kind> <identity>"
		if fields := strings.Fields(about); len(fields) == 3 {
			set(file, versionOf(fields[0], fields[2]))
		}
	}
	last := len(asked) - 1
	giveOthers(asked[last], files)
	for at, moves := range asked[:last] {
		for _, each := range f.commits[at].versions {
			set(each.Path, each.Before)
		}
		giveOthers(moves, files)
	}
	return nil
}

func giveOthers(moves []*candidateMove, files map[string]Version) {
	if len(moves) == 0 {
		return
	}
	named, same, alone := map[string][]*candidateMove{}, map[Version][]*candidateMove{}, []*candidateMove{}
	for _, move := range moves {
		was, is := path.Base(move.was.path), path.Base(move.is.path)
		named[is] = append(named[is], move)
		if was != is {
			named[was] = append(named[was], move)
		}
		same[move.is.text] = append(same[move.is.text], move)
		if was != is && move.was.text != move.is.text {
			alone = append(alone, move)
		}
	}
	inDirectory := map[string]int{}
	if len(alone) > 0 {
		for file := range files {
			inDirectory[path.Dir(file)]++
		}
	}
	for file, version := range files {
		for _, some := range [][]*candidateMove{named[path.Base(file)], same[version]} {
			for _, move := range some {
				move.add(file, version)
			}
		}
		if inDirectory[path.Dir(file)] == 1 {
			for _, move := range alone {
				move.add(file, version)
			}
		}
	}
}

func (m *candidateMove) add(file string, version Version) {
	if file != m.was.path && !slices.Contains(m.others, version) {
		m.others = append(m.others, version)
	}
}
