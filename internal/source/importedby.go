package source

// importedBy is an import path that a file of a module has.
type importedBy struct{ module, written string }

// choice is an import of which nothing tells the module: the path of the one that has the import, and those that it may be of.
type choice struct {
	by    string
	among []Module
}

// resolve is that of the discovery, which is asked once for each import path of a module.
func (r *reader) resolve(by Module, written string) string {
	at := importedBy{by.Dir, written}
	found, isKnown := r.resolved[at]
	if !isKnown {
		var among []Module
		found, among = r.found.resolve(by, written, r.preferred)
		if len(among) > 0 {
			r.undecided[at] = choice{by.Path, among}
		}
		r.resolved[at] = found
	}
	return found
}

// isUndecided says whether nothing tells of which of some modules with one path this import is, at least one of which has the package.
func (r *reader) isUndecided(of asked) bool {
	written := r.found.written(of.importPath)
	for at, each := range r.undecided {
		if at.written == written && each.by == of.from.ModulePath {
			return true
		}
	}
	return false
}

// inTexts is the import path that stands for a package in the texts of types and of formulas, which a review compares: the one of now. So
// nothing in these texts, as the order of some parts or what a long one is cut to, comes from a path that only this side has.
func (r *reader) inTexts(importPath string) string {
	if as, isAnother := r.asNow[importPath]; isAnother {
		return as
	}
	if r.byPath[importPath] != nil {
		return r.found.written(importPath)
	}
	return r.found.AbsentAsNow(Module{}, importPath) // what resolve gives says of which module it is, where the one that imports it tells
}
