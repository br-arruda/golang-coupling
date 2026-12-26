package review

import (
	"cmp"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// File is a file of a package with what it declares.
type File struct {
	Path     string
	Declared []source.Declared
}

// Compare tells what the changed files of a package declare otherwise than they did, whichever of them has it. The files that
// did not change are not needed: what goes to another file or comes from it changes both. In a package that cannot be
// imported, nothing is seen by another. A struct whose literals with no keys changed is told as changed for others, until
// Settle knows whether there is one.
func Compare(before, after []File, importable bool) []Declaration {
	were, are := byName(before), byName(after)
	var found []Declaration
	for name, was := range were {
		if is, ok := are[name]; !ok {
			if stands(was, are) {
				gone := was.changed(Removed, importable)
				gone.Unembedded = was[0].IsEmbedded
				found = append(found, gone)
			}
		} else if change := changeOf(was, is, importable); change != "" {
			told := is.changed(change, importable)
			told.Unembedded = was[0].IsEmbedded && !is[0].IsEmbedded
			found = append(found, told)
		}
		if is := are[name]; is != nil && importable && is[0].Visible && !source.SameUnkeyed(was[0].Declared, is[0].Declared) {
			found = slices.DeleteFunc(found, func(each Declaration) bool { return each.Name == name })
			told := is.changed(Visible, importable)
			told.Unkeyed, told.NoStruct, told.Otherwise = true, !is[0].IsStruct, changeOf(was, is, importable)
			found = append(found, told)
		}
	}
	for name, is := range are {
		if _, ok := were[name]; !ok && stands(is, were) {
			found = append(found, is.changed(Added, importable))
		}
	}
	inOrder(found)
	return found
}

func inOrder(all []Declaration) {
	slices.SortFunc(all, func(a, b Declaration) int {
		return cmp.Or(
			cmp.Compare(slices.Index(Changes, a.Change), slices.Index(Changes, b.Change)),
			cmp.Compare(a.Name, b.Name),
		)
	})
}

// Settle leaves each struct that changed for a literal with no keys as it is without one, when no literal of it was found, and
// gives the names of those. One that is told as changed for others all the same is not among them.
func (p *Package) Settle(isFound func(name string) bool) []Named {
	var without []Named
	for i := range p.Declarations {
		if each := &p.Declarations[i]; each.Unkeyed && !isFound(each.Name) {
			if each.Otherwise != Visible {
				without = append(without, Named{p.Directory, each.Name})
			}
			each.Unkeyed, each.NoStruct, each.Change = false, false, each.Otherwise
		}
	}
	p.Declarations = slices.DeleteFunc(p.Declarations, func(each Declaration) bool { return each.Change == "" })
	inOrder(p.Declarations)
	return without
}

// declared is a declaration with its file.
type declared struct {
	source.Declared
	file string
}

// named are the declarations of one name: more than one of "init" and of "_".
type named []declared

// names has what some files of a package declare, by name.
type names map[string]named

func byName(files []File) names {
	all := names{}
	for _, file := range files {
		for _, each := range file.Declared {
			all[each.Name] = append(all[each.Name], declared{each, file.Path})
		}
	}
	return all
}

// stands says whether a declaration that the other side does not have is told by itself: a member of a type that the other
// side does not have either is told with the type.
func stands(of named, other names) bool {
	owner := of[0].In
	return owner == "" || other[owner] != nil
}

// changeOf judges what a declaration has otherwise. One whose text is as it was may have changed for others all the same, by what
// that rests on.
func changeOf(was, is named, importable bool) Change {
	seen := Inside
	if importable && is[0].Visible {
		seen = seenOf(was, is)
	}
	isSame := was[0].Kind == is[0].Kind && sameTexts(was, is, func(d declared) string { return d.Whole }) && source.SameOrder(was[0].Declared, is[0].Declared)
	if isSame && seen != Visible && (seen != Unsure || restsOnSame(was, is)) {
		return ""
	}
	return seen
}

// seenOf says whether what another package depends on is not as it was. What a declaration is, a constant, a variable, a type or a
// function, is always a part of it: only a constant is the length of an array, and only a variable has an address. Of a variable it
// is its type, and of a constant its type and its value: those that the check gave on the two sides or, when one of them has none, the
// ones that the two texts name.
func seenOf(was, is named) Change {
	if was[0].Kind != is[0].Kind || is[0].OnPointer && !was[0].OnPointer {
		return Visible
	}
	isSame := was[0].Type == is[0].Type
	if was[0].Type == "" || is[0].Type == "" {
		if slices.ContainsFunc(slices.Concat(was, is), func(d declared) bool { return d.IsUntold }) {
			return Unsure
		}
		isSame = sameTexts(was, is, func(d declared) string { return d.Seen })
	}
	switch {
	case !isSame:
		return Visible
	case !restsOnSame(was, is):
		return Unsure
	default:
		return Inside
	}
}

// restsOnSame says whether what is not known of a declaration, the value of a constant or the length of an array, comes from the same.
func restsOnSame(was, is named) bool {
	return sameTexts(was, is, func(d declared) string { return d.RestsOn })
}

func sameTexts(a, b named, text func(declared) string) bool {
	texts := func(of named) []string {
		all := make([]string, len(of))
		for i, each := range of {
			all[i] = text(each)
		}
		return slices.Sorted(slices.Values(all))
	}
	return slices.Equal(texts(a), texts(b))
}

func (n named) changed(change Change, importable bool) Declaration {
	first := n[0]
	return Declaration{
		Name: first.Name, Kind: first.Kind, Change: change, Visible: importable && first.Visible, File: first.file, Line: first.Line,
	}
}

// Unshown names, of what is on both sides of a package, what may break who uses it and that no use shows: the structs that a
// struct with no name can no longer be assigned to, and the fields with another tag.
func Unshown(before, after []File, importable bool) (rearranged, tagged []string) {
	were, are := byName(before), byName(after)
	for name, was := range were {
		is := are[name]
		if is == nil {
			continue
		}
		if importable && !source.TakesUnnamed(was[0].Declared, is[0].Declared) {
			rearranged = append(rearranged, name)
		}
		for field, tag := range was[0].Tags {
			if now, isThere := is[0].Tags[field]; isThere && now != tag {
				tagged = append(tagged, name+field)
			}
		}
	}
	slices.Sort(rearranged)
	slices.Sort(tagged)
	return rearranged, tagged
}
