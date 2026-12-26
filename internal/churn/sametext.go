package churn

import (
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

// confirmed leaves out, of the moves of each commit, those of two files that have only their name in common: that of a file, as types.go or
// doc.go, says nothing of what is in it. The last ones are of what is not committed, which only the working tree has. Where a text is
// missing, as in a clone without them, the two are not known to be one file, and the error says why.
func confirmed(root string, changes [][]FileChange) ([]map[string]string, error) {
	moves := make([]map[string]string, len(changes))
	type pair struct {
		at            int
		is            string
		before, after Version
	}
	var doubted []pair
	wanted, texts := map[Version]bool{}, map[Version]lines{}
	for at, each := range changes {
		moves[at] = movesIn(each)
		before, after := map[string]Version{}, map[string]Version{}
		for _, change := range each {
			before[change.Path], after[change.Path] = change.Before, change.After
		}
		for is, was := range moves[at] {
			if before[was] == after[is] {
				continue
			}
			doubted = append(doubted, pair{at, is, before[was], after[is]})
			wanted[before[was]] = true
			if at < len(changes)-1 {
				wanted[after[is]] = true
			} else if text, err := regular.Read(filepath.Join(root, filepath.FromSlash(is))); err == nil {
				texts[after[is]] = linesOf(string(text))
			}
		}
	}
	var err error
	if len(wanted) > 0 {
		err = readTexts(root, wanted, len(wanted), func(version Version, text string) { texts[version] = linesOf(text) })
	}
	for _, each := range doubted {
		if !texts[each.before].mostIn(texts[each.after]) {
			delete(moves[each.at], each.is)
		}
	}
	return moves, err
}
