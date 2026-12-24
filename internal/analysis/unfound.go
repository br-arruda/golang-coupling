package analysis

import (
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// addUnfound adds to what a commit did to a package that it changed any declaration that these files of it export together. It
// is only for a package of whose use something was not found: a name, given with the names that the declarations of today have
// had, or what is reached through one, as a method of what it returns.
func (e exportsOfTexts) addUnfound(did *coupling.UseChange, files []churn.FileChange, used namesOfToday, unfound []string) {
	before, after := offer{}, offer{}
	for _, file := range files {
		before.add(e, file.Before)
		after.add(e, file.After)
	}
	if !before.isChangedIn(after, unfound) {
		return
	}
	did.Offered = !did.Unparsed
	for _, name := range unfound {
		if !after.hasAny(used, name) {
			did.Doubtful = append(did.Doubtful, name)
		}
	}
	did.Doubtful = inOrder(did.Doubtful)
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

// hasAny says whether it has a declaration of today, under any of the names that it has had.
func (o offer) hasAny(used namesOfToday, today string) bool {
	for name, now := range used {
		if now == today && o[name] != nil {
			return true
		}
	}
	return false
}
