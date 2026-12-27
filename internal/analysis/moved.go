package analysis

import (
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/relocated"
)

// findMoves keeps, in the analysis of a revision, which packages of now came from another directory. The files of the revision were read
// below this root, in place of that of the repository.
func (a *Analysis) findMoves(there, root string, now *discovery.Discovery) {
	a.Moves = relocated.Between(relocated.Side{Found: a.found, Root: there}, relocated.Side{Found: now, Root: root})
	for _, list := range [][]coupling.InferredMove{a.Moves.Packages, a.Moves.Joined} {
		for i, each := range list {
			list[i].Was = directoryName(now.Root, filepath.Join(root, filepath.FromSlash(each.Was)))
			list[i].Now = directoryName(now.Root, filepath.Join(root, filepath.FromSlash(each.Now)))
		}
	}
}

// directoriesOfNow are the names of the directories where the packages of this analysis, which is of a revision, are now, by their import
// paths there: those of the revision but for a package that is no more and whose files went to another directory.
func (a *Analysis) directoriesOfNow(now *Analysis) map[string]string {
	names, isThere := a.directories(), map[string]bool{}
	for _, name := range now.directories() {
		isThere[name] = true
	}
	for importPath, name := range names {
		if went := slices.IndexFunc(a.Moves.Packages, func(each coupling.InferredMove) bool { return each.Was == name }); went >= 0 && !isThere[name] {
			names[importPath] = a.Moves.Packages[went].Now
		}
	}
	return names
}
