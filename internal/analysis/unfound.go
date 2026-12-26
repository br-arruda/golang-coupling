package analysis

import (
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// addUnfound adds to what a commit did to a package that it changed any declaration that these files of it export together. It
// is only for a package of whose use something was not found: a name, given with the names that the declarations of today have
// had, or what is reached through one, as a method of what it returns.
//
// The commit may have changed such a name, unless a file that it changed declares the name and its text says all of its type.
// It may have changed what a declaration that was found rests on.
func (e exportsOfTexts) addUnfound(did *coupling.UseChange, files []churn.FileChange, used namesOfToday, unfound coupling.Unfound) {
	before, after := offer{}, offer{}
	for _, file := range files {
		before.add(e, file.Before)
		after.add(e, file.After)
	}
	if !before.isChangedIn(after, unfound.Names) {
		return
	}
	did.Offered = !did.Unparsed
	for _, name := range unfound.Names {
		if !after.tellsTypeOf(used, name) {
			did.Doubtful = append(did.Doubtful, name)
		}
	}
	did.Doubtful = inOrder(append(did.Doubtful, unfound.Resting...))
}

// isChangedIn says whether a declaration has another text or another name in the other one, or one of these is taken away. Any
// other that is taken away is used by nobody today.
func (o offer) isChangedIn(other offer, unfound []string) bool {
	all := namesOfToday{}
	for name := range other {
		all[name] = name
	}
	for name := range o {
		if other[name] != nil && !o.hasAsIn(other, name) || other[name] == nil && slices.Contains(unfound, name) {
			return true
		}
	}
	for old, name := range renamed(o, other, all) {
		if isSeenByOthers(old, name) {
			return true
		}
	}
	return false
}

// tellsTypeOf says whether it has a declaration of today, under any of the names that it has had, whose text names no other
// declaration, so that the type of what it declares is all there.
func (o offer) tellsTypeOf(used namesOfToday, today string) bool {
	for name, now := range used {
		if now == today && o[name] != nil && !slices.ContainsFunc(o[name], source.NamesAnother) {
			return true
		}
	}
	return false
}
