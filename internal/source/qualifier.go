package source

import (
	"go/ast"
	"maps"
	"path"
	"slices"
	"strings"
)

// nameGivers are the imports of a file whose own name is not known, for the names before a dot that they may give. The end of a path is taken
// as the name of its package, as people write them, and no other part of it is: a path may have the name of another package in it.
type nameGivers struct {
	// tied are the imports by the name at the end of their paths, where it is the end of no other and no other name is.
	tied map[string]string
	// left are the other imports, and untied the names that may be of any of them.
	left, untied []string
}

func giversOfNames(names map[string]bool, importPaths []string) nameGivers {
	giving := nameGivers{tied: map[string]string{}}
	endingIn := map[string]int{}
	for _, importPath := range importPaths {
		for _, end := range endsOf(importPath) {
			endingIn[end]++
		}
	}
	for _, importPath := range importPaths {
		used := slices.DeleteFunc(endsOf(importPath), func(end string) bool { return !names[end] })
		if len(used) == 1 && endingIn[used[0]] == 1 {
			giving.tied[used[0]] = importPath
		} else {
			giving.left = append(giving.left, importPath)
		}
	}
	for name := range names {
		if giving.tied[name] == "" {
			giving.untied = append(giving.untied, name)
		}
	}
	return giving
}

// endsOf are the names that the end of an import path may be: a version may be the name of the package, as in "k8s.io/api/core/v1".
func endsOf(importPath string) []string {
	return slices.Compact([]string{nameByPath(importPath), path.Base(importPath)})
}

// of are the imports that a name may be of, none when it is of no import.
func (g nameGivers) of(name string) []string {
	if importPath, isTied := g.tied[name]; isTied {
		return []string{importPath}
	}
	return g.left
}

// mayBeOfNone says whether a name may be of something else than these imports, as a value of a file that was not read. Go refuses an import of
// which nothing is used, so each of these imports has one of the names, and there are more names than imports then. A name with a capital
// may be a value from a dot, and it alone is what the others leave.
func (g nameGivers) mayBeOfNone(name string) bool {
	names := g.untied
	if !ast.IsExported(name) {
		names = slices.DeleteFunc(slices.Clone(names), ast.IsExported)
	}
	return g.tied[name] == "" && len(names) > len(g.left)
}

// isToldApart says whether the imports that a name may be of are those of no other name, so that they stand for it in a text. Else the text
// has the name too: two names that nothing tells apart would have one text, and one in the place of the other would be no change.
func (g nameGivers) isToldApart(name string) bool {
	return len(g.of(name)) == 1 && !g.mayBeOfNone(name)
}

// sources are the imports that a name before a dot may be of, by their paths, when nothing declares it.
type sources struct {
	// packages are the imports whose own name is not known, so it may be this one.
	packages []string
	// values are the imports with a dot, which may give a value with this name.
	values []string
}

// sourcesOf finds them, and finds none in a file that has no import with a dot nor for a name with no capital, which is of no such import.
//
// It counts, and takes no name for the one of a package because their letters are alike: Go refuses an import of which nothing is used,
// so each import whose name is not known has one of the names that nothing declares. When there are as many of these as of such
// imports, all are names of packages. When there are as many of those with no capital, these are the packages and the others are values,
// unless a file that was not read may declare some of them.
func (f *formulas) sourcesOf(qualifier *ast.Ident) sources {
	if !qualifier.IsExported() {
		return sources{}
	}
	file := f.fileOf(qualifier)
	names := maps.Clone(f.undeclaredIn(file))
	var found sources
	for _, each := range f.importsOf(file.tree, f.pkg) {
		switch {
		case each.name == dot:
			found.values = append(found.values, each.written)
		case each.name == "" && names[nameByPath(each.written)] && f.isOfGo(each.written):
			delete(names, nameByPath(each.written))
		case each.name == "":
			found.packages = append(found.packages, each.written)
		}
	}
	if len(found.values) == 0 {
		return sources{}
	}
	hidden := 0
	for name := range names {
		if !ast.IsExported(name) {
			hidden++
		}
	}
	switch len(found.packages) {
	case len(names):
		found.values = nil
	case hidden:
		if f.pkg.isWhole() {
			found.packages = nil
		}
	}
	return found
}

func (j *judge) fileOf(name *ast.Ident) syntax {
	return j.files[slices.IndexFunc(j.files, func(each syntax) bool {
		return each.tree.FileStart <= name.Pos() && name.Pos() < each.tree.FileEnd
	})]
}

// undeclaredIn is undeclaredBefore, once for each file however many of its names are asked for.
func (f *formulas) undeclaredIn(file syntax) map[string]bool {
	names, isKnown := f.undeclared[file.tree]
	if !isKnown {
		names = f.undeclaredBefore(file)
		f.undeclared[file.tree] = names
	}
	return names
}

// undeclaredBefore are the names that stand before a dot in a file and that nothing in what was read declares.
func (j *judge) undeclaredBefore(file syntax) map[string]bool {
	m := meaning{Info: j.info, pkg: j.pkg.types}
	names := map[string]bool{}
	ast.Inspect(file.tree, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if name, ok := selector.X.(*ast.Ident); ok && m.meaningOf(name) == nil {
				names[name.Name] = true
			}
		}
		return true
	})
	return names
}

// isOfGo says whether an import path is of the standard library: its first element has no dot, and no go.mod asks for a module with it.
func (j *judge) isOfGo(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	if strings.Contains(first, ".") {
		return false
	}
	required, _ := j.required().For(j.pkg.Identity(), importPath)
	return required.Path == ""
}
