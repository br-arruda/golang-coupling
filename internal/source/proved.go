package source

import (
	"maps"
	"slices"
)

// provedNames are the names of packages that were not read, by an import of each. A package has one name in every file of a module, so what
// one file proves tells the others; two names for one import, which can only be of two versions of it, tell nothing.
type provedNames map[importedBy][]string

func (p provedNames) add(at importedBy, name string) (isNew bool) {
	if slices.Contains(p[at], name) {
		return false
	}
	p[at] = append(p[at], name)
	return true
}

// follow adds what the open files prove in turn, once the names that are proved already are taken from them. Each round looks at all of
// them before it adds anything, so their order changes nothing.
func (p provedNames) follow(all []openFile) {
	for isMore := true; isMore; {
		found := provedNames{}
		for _, each := range all {
			if at, name, isOne := each.without(p.givers(each)).proof(); isOne {
				found.add(at, name)
			}
		}
		isMore = false
		for at, names := range found {
			for _, name := range names {
				isMore = p.add(at, name) || isMore
			}
		}
	}
}

// givers are the imports of a file whose names are proved, by those of the names that it uses. A name that would be the one of two of its
// imports is left out, as Go lets a file have it for one of them only.
func (p provedNames) givers(of openFile) map[string]string {
	having := map[string][]string{}
	for _, importPath := range of.importPaths {
		if proved := p[importedBy{of.module, importPath}]; len(proved) == 1 && of.names[proved[0]] {
			having[proved[0]] = append(having[proved[0]], importPath)
		}
	}
	giving := map[string]string{}
	for name, importPaths := range having {
		if len(importPaths) == 1 {
			giving[name] = importPaths[0]
		}
	}
	return giving
}

// openFile is what a file has that is not tied: the names that stand before a dot and that nothing declares, and the imports whose own name
// is not known.
type openFile struct {
	module      string
	names       map[string]bool
	importPaths []string
	// isCutShort says that the file was not read whole, so that it may use more names than these.
	isCutShort bool
}

// proof is the only name and the only import that the ends of the paths leave, false when they leave more of any of the two. Go refuses an
// import of which nothing is used, so the name is the one of that package.
func (o openFile) proof() (at importedBy, name string, isOne bool) {
	giving := giversOfNames(o.names, o.importPaths)
	if o.isCutShort || len(giving.untied) != 1 || len(giving.left) != 1 {
		return importedBy{}, "", false
	}
	return importedBy{o.module, giving.left[0]}, giving.untied[0], true
}

// without is what is left when these imports are tied to these names.
func (o openFile) without(tied map[string]string) openFile {
	names := maps.Clone(o.names)
	maps.DeleteFunc(names, func(name string, _ bool) bool { return tied[name] != "" })
	importPaths := slices.DeleteFunc(slices.Clone(o.importPaths), func(each string) bool {
		return slices.Contains(slices.Collect(maps.Values(tied)), each)
	})
	return openFile{o.module, names, importPaths, o.isCutShort}
}
