// Package relocated tells which packages of a project were in another directory in an earlier form of it, by what they declare. Git keeps no
// moves, and the name of a file, as types.go or doc.go, says nothing of the package that it is in, so neither is asked.
package relocated

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// enoughNames is how many declarations two packages have to share by name for those with another text to count too, by the words that they
// have in common. Fewer may be alike in packages that have nothing to do with each other, as New and Register are.
const enoughNames = 5

// Side is one of the two forms of a project, with the directory by which the two have the same paths.
type Side struct {
	Found *discovery.Discovery
	Root  string
}

// Between compares the two forms, and gives each package by its directory from the root, with slashes, in the order of those of now. A package that is new in its directory came from another one when more than half of the smaller of the two,
// in words, is in both: in declarations with the same kind and name. Those with the same text count whole. The others count by the words that
// they have in common, and only where the two share enoughNames. A declaration that stayed where it was, or that was there already, is of no
// other package. One that another package of the earlier form has as much alike does not tell the two apart, as the packages of a family have
// some that are the same in each: it counts only where all of the package of now is in the other with the same text, so that nothing in it is
// new, or, where the other packages that have it lost a file too, all of the smaller one. And what a tool wrote is not looked at, as it is
// alike in packages that have nothing else in common.
//
// Only the packages that lost a file and those that got one are read, and the others of the earlier form once two of these are alike.
func Between(earlier, now Side) coupling.InferredMoves {
	was, is := earlier.packages(), now.packages()
	var lost, stayed, got []*code
	for _, each := range sorted(was) {
		each.beside = is[each.directory]
		if each.filesIn(each.beside) < len(each.files) {
			lost = append(lost, each)
		} else {
			stayed = append(stayed, each)
		}
	}
	for _, each := range sorted(is) {
		each.beside = was[each.directory]
		if each.filesIn(each.beside) < len(each.files) {
			got = append(got, each)
		}
	}
	if len(lost) == 0 || len(got) == 0 {
		return coupling.InferredMoves{}
	}
	return chosen(pairsOf(lost, stayed, got))
}

// packages are those that were read, with what is test support, by their directories from the root.
func (s Side) packages() map[string]*code {
	all := map[string]*code{}
	for _, each := range slices.Concat(s.Found.Packages, s.Found.TestSupport) {
		of := &code{directory: s.fromRoot(each.Dir), files: map[string]bool{}}
		for _, file := range each.Files {
			if of.files[filepath.Base(file.Path)] = true; !file.Generated {
				of.written = append(of.written, file.Path)
			}
		}
		all[of.directory] = of
	}
	return all
}

func (s Side) fromRoot(directory string) string {
	if relative, err := filepath.Rel(s.Root, directory); err == nil {
		directory = relative
	}
	return filepath.ToSlash(directory)
}

func sorted(all map[string]*code) []*code {
	return slices.SortedFunc(maps.Values(all), func(a, b *code) int { return cmp.Compare(a.directory, b.directory) })
}

// code is a package on one of the two sides.
type code struct {
	directory string
	// files are the names of all of them, and written the paths of those that no tool wrote.
	files   map[string]bool
	written []string
	// beside is the package of the same directory on the other side, nil when there is none.
	beside *code

	isRead   bool
	declared []*declaration
	byName   map[string]*declaration
	size     int
}

// filesIn is how many of its files the other one has by their names.
func (c *code) filesIn(other *code) int {
	count := 0
	for name := range c.files {
		if other != nil && other.files[name] {
			count++
		}
	}
	return count
}

// isNew says whether most of its files are not those that its directory had.
func (c *code) isNew() bool { return 2*c.filesIn(c.beside) < len(c.files) }

func (c *code) read() *code {
	if c == nil || c.isRead {
		return c
	}
	c.isRead, c.byName = true, map[string]*declaration{}
	for _, file := range c.written {
		for _, each := range declaredIn(file) {
			if c.byName[each.name] != nil {
				continue // as init, which a package may have any number of times
			}
			c.declared, c.byName[each.name] = append(c.declared, each), each
			c.size += each.size
		}
	}
	return c
}

// alikeBeside is how much of a declaration the other side has in the same directory.
func (c *code) alikeBeside(declared *declaration) int {
	if beside := c.beside.read(); beside != nil && beside.byName[declared.name] != nil {
		return declared.alike(beside.byName[declared.name])
	}
	return 0
}

// pair is a package of the earlier form with one of now that shares enough with it.
type pair struct {
	was, is *code
	shared  int
	coupling.Resemblance
}

// pairsOf are those that share most first, and then those whose paths have more in common.
func pairsOf(lost, stayed, got []*code) []pair {
	having := holdersOf(lost)
	remaining := sync.OnceValue(func() holders { return holdersOf(stayed) })
	var pairs []pair
	for _, is := range got {
		most := map[*code]int{} // what they can share at most
		for _, each := range is.read().declared {
			for _, was := range having[each.name] {
				most[was] += min(each.size, was.byName[each.name].size)
			}
		}
		for was, shared := range most {
			if was.directory != is.directory && isMost(shared, was, is) {
				found := compared(was, is, having, nil)
				if isMost(found.shared, was, is) {
					found = compared(was, is, having, remaining())
				}
				if isMost(found.shared, was, is) {
					pairs = append(pairs, found)
				}
			}
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(b.shared, a.shared), cmp.Compare(b.inPath(), a.inPath()),
			cmp.Compare(a.was.directory, b.was.directory), cmp.Compare(a.is.directory, b.is.directory))
	})
	return pairs
}

// isMost says whether so much is more than half of the smaller of the two or, where the package of now was there already, of the one that is
// no more.
func isMost(shared int, was, is *code) bool {
	if is.isNew() {
		return 2*shared > min(was.size, is.size)
	}
	return was.beside == nil && 2*shared > was.size
}

// holders are packages of the earlier form, by the name of each declaration that they had.
type holders map[string][]*code

func holdersOf(packages []*code) holders {
	having := holders{}
	for _, was := range packages {
		for _, each := range was.read().declared {
			having[each.name] = append(having[each.name], was)
		}
	}
	return having
}

// isIn says whether one of them, other than this package, has a declaration as much alike.
func (h holders) isIn(besides *code, declared *declaration, alike int) bool {
	return slices.ContainsFunc(h[declared.name], func(other *code) bool {
		return other != besides && declared.alike(other.byName[declared.name]) >= alike
	})
}

// compared tells how much alike two packages are, by what neither the others that lost a file nor those that did not have as well.
func compared(was, is *code, lost, stayed holders) pair {
	found := pair{was: was, is: is, Resemblance: coupling.Resemblance{Had: len(was.declared), Has: len(is.declared)}}
	whole, wentWhole, partly := 0, 0, 0
	for _, each := range is.declared {
		before := was.byName[each.name]
		if before == nil {
			continue
		}
		alike := each.alike(before)
		if alike <= was.alikeBeside(before) || alike <= is.alikeBeside(each) {
			continue
		}
		found.Both++
		hasStayed := stayed.isIn(was, each, alike)
		isOnly := !hasStayed && !lost.isIn(was, each, alike)
		if each.text == before.text {
			found.Same++
			whole += alike
			if !hasStayed {
				wentWhole += alike
			}
		}
		switch {
		case !isOnly:
		case each.text == before.text:
			found.shared += alike
		default:
			partly += alike
		}
	}
	switch found.Same {
	case found.Has:
		found.shared = whole
	case found.Had:
		found.shared = wentWhole
	}
	if found.Both >= enoughNames {
		found.shared += partly
	}
	return found
}

// inPath is how many elements the two paths have in common at the end and at the start.
func (p pair) inPath() int {
	was, is := strings.Split(p.was.directory, "/"), strings.Split(p.is.directory, "/")
	end, start, shorter := 0, 0, min(len(was), len(is))
	for end < shorter && was[len(was)-1-end] == is[len(is)-1-end] {
		end++
	}
	for start < shorter-end && was[start] == is[start] {
		start++
	}
	return end + start
}

func (p pair) move() coupling.InferredMove {
	return coupling.InferredMove{PackageMove: coupling.PackageMove{Was: p.was.directory, Now: p.is.directory}, Resemblance: p.Resemblance}
}

// chosen gives each new package the one with which it shares most. Where it shares as much with more than one, as small packages that are all
// alike do, it is one that no other new package has. A package that was split is given to each of its parts.
func chosen(pairs []pair) coupling.InferredMoves {
	of, isTaken := map[*code]pair{}, map[*code]bool{}
	for _, isFree := range []bool{true, false} {
		most := map[*code]int{}
		for _, each := range pairs {
			_, isDone := of[each.is]
			most[each.is] = max(most[each.is], each.shared)
			if each.is.isNew() && !isDone && each.shared == most[each.is] && (!isFree || !isTaken[each.was]) {
				of[each.is], isTaken[each.was] = each, true
			}
		}
	}
	var moves coupling.InferredMoves
	for _, each := range of {
		moves.Packages = append(moves.Packages, each.move())
	}
	for _, each := range pairs {
		if each.was.beside == nil && !isTaken[each.was] && 2*each.shared > each.was.size {
			moves.Joined, isTaken[each.was] = append(moves.Joined, each.move()), true
		}
	}
	for _, list := range [][]coupling.InferredMove{moves.Packages, moves.Joined} {
		slices.SortFunc(list, func(a, b coupling.InferredMove) int {
			return cmp.Or(cmp.Compare(a.Now, b.Now), cmp.Compare(a.Was, b.Was))
		})
	}
	return moves
}
