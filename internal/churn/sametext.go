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

// mostIn says whether more than half of the lines of the shorter of the two texts are in both.
func (l lines) mostIn(other lines) bool {
	size, sizeOfOther, both := 0, 0, 0
	for line, times := range l {
		size += times
		both += min(times, other[line])
	}
	for _, times := range other {
		sizeOfOther += times
	}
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

// followed are the moves of each commit, of which the last one is of what is not committed, that only the working tree has. They are those of
// movesIn, but for two files that have only their name in common: that of a file, as types.go or doc.go, says nothing of what is in it. And
// they are those of a file with another name, where it is the only one that left its directory and the only one that came to the other, and
// nothing but its package clause and its comments changed: so a package of one file is renamed. Where a text is missing, as in a clone
// without them, the two are not known to be one file, and the error says why.
func followed(root string, changes [][]FileChange) ([]map[string]string, error) {
	moves, alone, doubted := make([]map[string]string, len(changes)), make([]lone, len(changes)), make([][][2]movingFile, len(changes))
	wanted, texts := map[Version]bool{}, map[Version]string{}
	want := func(was, is movingFile, isCommitted bool) {
		if wanted[was.text] = true; isCommitted {
			wanted[is.text] = true
		} else if text, err := regular.Read(filepath.Join(root, filepath.FromSlash(is.path))); err == nil {
			texts[is.text] = string(text)
		}
	}
	for at, each := range changes {
		moves[at], alone[at] = movesIn(each)
		versions, isCommitted := versionsOf(each), at < len(changes)-1
		for is, was := range moves[at] {
			if pair := [2]movingFile{{was, versions[was]}, {is, versions[is]}}; pair[0].text != pair[1].text {
				doubted[at] = append(doubted[at], pair)
				want(pair[0], pair[1], isCommitted)
			}
		}
		for _, was := range alone[at].gone {
			for _, is := range alone[at].came {
				want(was, is, isCommitted)
			}
		}
	}
	var err error
	if len(wanted) > 0 {
		err = readTexts(root, wanted, len(wanted), func(version Version, text string) { texts[version] = text })
	}
	for at := range changes {
		for _, each := range doubted[at] {
			if !linesOf(texts[each[0].text]).mostIn(linesOf(texts[each[1].text])) {
				delete(moves[at], each[1].path)
			}
		}
		alone[at].pair(func(file movingFile) string { return butForTheClause(texts[file.text]) }, moves[at])
	}
	return moves, err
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
