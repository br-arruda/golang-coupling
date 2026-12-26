package churn

import (
	"cmp"
	"path/filepath"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// lines are those of a text that tell it from another one, with how many times each is there: neither the comments of one line, the
// package clause and what the file imports, nor what is as short as a bracket, which any Go file has.
type lines map[string]int

func linesOf(text string) lines {
	found := lines{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		isOfAnyFile := strings.HasPrefix(line, "//") || strings.HasPrefix(line, `"`) || strings.HasPrefix(line, "package ") || strings.HasPrefix(line, "import ")
		if len(line) > len("})")+1 && !isOfAnyFile {
			found[line]++
		}
	}
	return found
}

// alike gives how many lines each of the two texts has, and how many are in both, without those that the third one has.
func (l lines) alike(other, without lines) (size, sizeOfOther, both int) {
	for line, times := range l {
		own := max(0, times-without[line])
		size += own
		both += min(own, max(0, other[line]-without[line]))
	}
	for line, times := range other {
		sizeOfOther += max(0, times-without[line])
	}
	return size, sizeOfOther, both
}

// mostIn says whether more than half of the lines of the shorter of the two texts are in both.
func (l lines) mostIn(other lines) bool {
	size, sizeOfOther, both := l.alike(other, nil)
	return 2*both > min(size, sizeOfOther)
}

// butForTheClause is a text without its package clause, its comments of one line and its layout: what the only file of a package keeps when
// the two get another name.
func butForTheClause(text string) string {
	var kept strings.Builder
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "//") && !strings.HasPrefix(line, "package ") {
			kept.WriteString(line + "\n")
		}
	}
	return kept.String()
}

// texts are those of some versions of the files, asked for as they are needed.
type texts struct {
	root string
	all  map[Version]string
}

// read asks git for these texts, but for those that are known. When it does not have them all it says so, and none is known: which ones it
// gives before the one that is missing is another thing in each git.
func (t *texts) read(wanted map[Version]bool) error {
	unknown := map[Version]bool{}
	for version := range wanted {
		if _, isKnown := t.all[version]; !isKnown {
			unknown[version] = true
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	given := map[Version]string{}
	if err := readTexts(t.root, unknown, len(unknown), func(version Version, text string) { given[version] = text }); err != nil {
		return err
	}
	for version, text := range given {
		t.all[version] = text
	}
	return nil
}

// readHere takes the text of a file that is in no commit from the working tree. One that cannot be read is not known.
func (t *texts) readHere(file movingFile) {
	if text, err := regular.Read(filepath.Join(t.root, filepath.FromSlash(file.path))); err == nil {
		t.all[file.text] = string(text)
	}
}

// has says whether all of these are known.
func (t *texts) has(versions ...Version) bool {
	for _, each := range versions {
		if _, isKnown := t.all[each]; !isKnown {
			return false
		}
	}
	return true
}

// movesOfCommit are the moves of one commit, by the new paths, and those that are not known to be moves, as a text of the two is missing.
type movesOfCommit struct{ moves, unknown map[string]string }

// commitsWithMoves has those of each commit of a history, the last one first, and in the end those of what is not committed.
type commitsWithMoves []movesOfCommit

func (m commitsWithMoves) moves() []map[string]string {
	all := make([]map[string]string, len(m))
	for at, each := range m {
		all[at] = each.moves
	}
	return all
}

// withUnknown takes each of the unknown ones for a move too, which is the most that there may be.
func (m commitsWithMoves) withUnknown() []map[string]string {
	all := make([]map[string]string, len(m))
	for at, each := range m {
		all[at] = map[string]string{}
		for _, some := range []map[string]string{each.unknown, each.moves} {
			for is, was := range some {
				all[at][is] = was
			}
		}
	}
	return all
}

// KnownMoves are what was found of the moves of the commits of a repository, for another history of it. The zero one has none.
type KnownMoves struct {
	// followed has, by the name of a commit, what followed gave of it, and doubted why some of these are unknown.
	followed map[string]movesOfCommit
	doubted  error
	// certain has what isCertain gave of a file that a commit moved.
	certain map[movedFile]certainty
}

type movedFile struct{ commit, path string }

// followed are the moves of each commit, of which the last one is of what is not committed, that only the working tree has. They are those of
// movesIn, but for two files that have only their name in common: that of a file, as types.go or doc.go, says nothing of what is in it. And
// they are those of a file with another name, where it is the only one that left its directory and the only one that came to the other, and
// nothing but its package clause and its comments changed: so a package of one file is renamed. Where a text is missing, as in a clone
// without them, the two are not known to be one file, and the error says why.
func (f *following) followed(known *KnownMoves) (commitsWithMoves, error) {
	all, alone, doubted := make(commitsWithMoves, len(f.commits)), make([]lone, len(f.commits)), make([][][2]movingFile, len(f.commits))
	wanted := map[Version]bool{}
	want := func(was, is movingFile, isCommitted bool) {
		if wanted[was.text] = true; isCommitted {
			wanted[is.text] = true
		} else {
			f.texts.readHere(is)
		}
	}
	isNew := make([]bool, len(f.commits))
	for at, each := range f.commits {
		var isKnown bool
		if all[at], isKnown = known.followed[each.commit]; isKnown && each.commit != "" {
			continue
		}
		isNew[at] = true
		all[at].moves, alone[at] = movesIn(each.versions)
		versions := versionsOf(each.versions)
		for is, was := range all[at].moves {
			if pair := [2]movingFile{{was, versions[was]}, {is, versions[is]}}; pair[0].text != pair[1].text {
				doubted[at] = append(doubted[at], pair)
				want(pair[0], pair[1], each.commit != "")
			}
		}
		if len(alone[at].came) == 0 {
			continue
		}
		for _, was := range alone[at].gone {
			for _, is := range alone[at].came {
				want(was, is, each.commit != "")
			}
		}
	}
	err := f.texts.read(wanted)
	if known.followed == nil {
		known.followed = map[string]movesOfCommit{}
	}
	for at, each := range f.commits {
		if !isNew[at] {
			continue
		}
		all[at].confirm(doubted[at], alone[at], f.texts)
		if each.commit != "" {
			known.followed[each.commit] = all[at]
		}
	}
	known.doubted = cmp.Or(known.doubted, err)
	return all, known.doubted
}

// confirm takes away the pairs that only their names make, and adds a file that is alone.
func (m *movesOfCommit) confirm(doubted [][2]movingFile, alone lone, texts texts) {
	m.unknown = map[string]string{}
	for _, each := range doubted {
		was, is := each[0], each[1]
		if !texts.has(was.text, is.text) {
			m.unknown[is.path] = was.path
		} else if linesOf(texts.all[was.text]).mostIn(linesOf(texts.all[is.text])) {
			continue
		}
		delete(m.moves, is.path)
	}
	alone.pair(func(file movingFile) string { return butForTheClause(texts.all[file.text]) }, m.moves)
	if len(alone.gone) == 1 && len(alone.came) == 1 && !texts.has(alone.gone[0].text, alone.came[0].text) {
		m.unknown[alone.came[0].path] = alone.gone[0].path
	}
}

// versionsOf has, by its path, the text that each file of a commit has or, for one that is gone, had.
func versionsOf(changes []FileChange) map[string]Version {
	versions := map[string]Version{}
	for _, each := range changes {
		versions[each.Path] = cmp.Or(each.After, each.Before)
	}
	return versions
}

// pair adds to the moves the files of which this, when there is any, is the same in one that is gone and in one that came, and in no other.
func (l lone) pair(of func(movingFile) string, moves map[string]string) {
	gone, came := map[string][]movingFile{}, map[string][]movingFile{}
	for _, each := range l.gone {
		gone[of(each)] = append(gone[of(each)], each)
	}
	for _, each := range l.came {
		came[of(each)] = append(came[of(each)], each)
	}
	for text, files := range came {
		if text != "" && len(files) == 1 && len(gone[text]) == 1 {
			moves[files[0].path] = gone[text][0].path
		}
	}
}
