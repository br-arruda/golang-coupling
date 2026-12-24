package coupling

import "slices"

// UseEvidence is what the commits of the window did to the declarations of a package that other packages of the project use
// today. Its zero value says that nobody looked, which is no sign of stability.
type UseEvidence struct {
	// Read says whether the commits were looked at.
	Read bool
	// Wide is the number of wide commits that changed the package, known also when what they changed is not. They are not
	// among the Commits of its volatility.
	Wide int
	// Changes are those of the commits, the wide ones too, that changed one of these declarations or may have, the last
	// commit first. When the history is cut there may be more.
	Changes []UseChange
	// Unreadable says of a package to look at that the repository did not give the earlier versions of its files.
	Unreadable bool
}

// UseChange is what one commit did to the declarations of a package that others use. They have the names of today, "Name" or
// "Type.Method", in alphabetical order.
type UseChange struct {
	// Altered are those that it changed.
	Altered []string
	// Renamed are those that it gave another name and changed in nothing else.
	Renamed []string
	// Unparsed says that a version of a file could not be parsed, so that the commit may have changed any of them.
	Unparsed bool
	// Doubtful are those that it may have changed in a file with such a version, as they are declared there on one side of it,
	// and those of today that were not found, when it changed anything else.
	Doubtful []string
	// Offered says, of a package of whose use something was not found, that it changed some declaration that the
	// package offers, which may be the one that they use.
	Offered bool
}

// Unfound is what is not known of how the other packages of the project use a package. With any of it, a declaration that no
// reference names may be one that they use.
type Unfound struct {
	// Names are those that they use and that were not found in what was read of the package, in alphabetical order. A field or
	// a method has the name of its type in front, as a reference names it.
	Names []string
	// Resting are the declarations that they use and that rest on a type which was not found in what was read of the package, by
	// their names in alphabetical order: what they reach through a value of that type is of no reference.
	Resting []string
	// Files is the number of files that import it and of which nothing tells what they use of it.
	Files int
}

// Any says whether there is anything.
func (u Unfound) Any() bool { return len(u.Names) > 0 || len(u.Resting) > 0 || u.Files > 0 }

// Uncertain is the number of commits that count only because a version of a file could not be parsed.
func (e UseEvidence) Uncertain() int {
	return countOf(e.Changes, func(change UseChange) bool { return len(change.Altered)+len(change.Renamed) == 0 && !change.Offered })
}

// Altering is the number of commits that changed one of these declarations. One that only gave it another name did not.
func (e UseEvidence) Altering(names ...string) int {
	return countOf(e.Changes, func(change UseChange) bool { return change.altersAny(names) })
}

func (c UseChange) altersAny(names []string) bool {
	return isAnyOf(names, c.Altered)
}

// MayAlter is the number of the other commits that may have changed one of these declarations, because a version of the file
// that declares it could not be parsed or because it was not found in what was read of today.
func (e UseEvidence) MayAlter(names ...string) int {
	return countOf(e.Changes, func(change UseChange) bool {
		return !change.altersAny(names) && isAnyOf(names, change.Doubtful)
	})
}

// MayAlterUnparsed is the number of those of MayAlter that count because of a version that could not be parsed.
func (e UseEvidence) MayAlterUnparsed(names ...string) int {
	return countOf(e.Changes, func(change UseChange) bool {
		return change.Unparsed && !change.altersAny(names) && isAnyOf(names, change.Doubtful)
	})
}

func isAnyOf(names, others []string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return slices.Contains(others, name) })
}

func countOf(changes []UseChange, counts func(UseChange) bool) int {
	count := 0
	for _, change := range changes {
		if counts(change) {
			count++
		}
	}
	return count
}
