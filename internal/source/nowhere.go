package source

import (
	"cmp"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"
)

// Undeclared are the names that a package uses and that no file that was read declares, though no import of it leads to what may. Nobody knows
// where such a name leads: the file that declares it is not there, or was not read, and with it the imports of that file, or the file that uses
// the name has lost its own import.
type Undeclared struct {
	Package string
	Names   []string
}

// findUndeclared gives these names of a package. One that an import from outside the project may give is none of them: what is outside leads to no
// package of the project. Nor is one that is declared and is used in a wrong way.
func (r *reader) findUndeclared(pkg *unit, checked checked) []string {
	if len(checked.errors)+len(pkg.notFound) == 0 {
		return nil
	}
	slices.SortFunc(checked.errors, byPlace)
	j := &judge{reader: r, pkg: pkg, checked: checked, ofErrors: true}
	found := map[string]bool{}
	for _, each := range pkg.notFound {
		found[each] = true
	}
	for _, file := range checked.files {
		before := map[string]bool{}
		ast.Inspect(file.tree, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.SelectorExpr:
				if name, ok := node.X.(*ast.Ident); ok && j.isUndefined(name) {
					before[name.Name] = true
				}
				if j.isInNothing(node) {
					found[node.Sel.Name] = true
				}
			case *ast.Ident:
				if !before[node.Name] && j.isUndefined(node) && !j.mayComeFromOutside(node) {
					found[node.Name] = true
				}
			}
			return true
		})
		maps.Copy(found, j.leftOf(before, file.tree))
		for _, each := range j.errorsIn(file.tree) {
			if method := j.missingMethod(each, file.tree); method != "" {
				found[method] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// leftOf are the names before a dot, when there are more of them than imports whose names nobody knows. An import is taken to have the name that
// its path tells, where one is used, and which of the others give the names that are left is not known.
func (j *judge) leftOf(names map[string]bool, tree *ast.File) map[string]bool {
	if len(names) == 0 {
		return nil
	}
	left := 0
	for _, each := range j.importsOf(tree, j.pkg) {
		if each.name == "" && j.byPath[each.path] == nil && IsStandard(each.written) {
			delete(names, nameByPath(each.written))
		}
	}
	for _, each := range j.importsWithNoKnownName(tree) {
		if name := nameByPath(each.written); names[name] {
			delete(names, name)
		} else {
			left++
		}
	}
	if len(names) <= left {
		return nil
	}
	return names
}

// isInNothing says whether what is before a dot is known not to have the name after it: a package of the project, or a type that has nothing
// from outside.
func (j *judge) isInNothing(selector *ast.SelectorExpr) bool {
	return slices.ContainsFunc(j.errorsIn(selector.Sel), func(each types.Error) bool {
		if qualifier, ok := selector.X.(*ast.Ident); ok {
			if imported, ok := j.info.Uses[qualifier].(*types.PkgName); ok {
				return strings.HasPrefix(each.Msg, "undefined: ") && j.byPath[imported.Imported().Path()] != nil
			}
		}
		return strings.Contains(each.Msg, " undefined (type ") && !j.leadsTo(j.info.TypeOf(selector.X), membersFrom, isInvalid)
	})
}

func isInvalid(of types.Type) bool {
	basic, ok := of.(*types.Basic)
	return ok && basic.Kind() == types.Invalid
}

// mayComeFromOutside says whether an import with a dot of a package outside the project may give a name that stands alone, and that neither this
// package nor one of the project that is imported so has it in a file that was not read.
func (j *judge) mayComeFromOutside(name *ast.Ident) bool {
	if !name.IsExported() || j.pkg.elsewhere.declares(name.Name) {
		return false
	}
	isOutside := false
	for _, each := range j.importsOf(j.fileOf(name).tree, j.pkg) {
		if each.name == dot {
			pkg := j.byPath[each.path]
			if pkg != nil && (!j.trusts(each.path) || pkg.elsewhere.declares(name.Name)) {
				return false
			}
			isOutside = isOutside || pkg == nil
		}
	}
	return isOutside
}

// missingMethod is the method that an error says that a type lacks for what is done with it, empty for any other error and for a type that may have
// it from outside. Go itself tells no such error of a struct that embeds one from there, and does of an interface.
func (j *judge) missingMethod(mistake types.Error, tree *ast.File) string {
	_, after, _ := strings.Cut(mistake.Msg, "(missing method ")
	method, _, _ := strings.Cut(after, ")")
	if method == "" {
		return ""
	}
	isOfCall, mayBeOutside := strings.HasPrefix(mistake.Msg, "in call to "), false
	look := func(all ...ast.Expr) {
		mayBeOutside = mayBeOutside || slices.ContainsFunc(all, func(each ast.Expr) bool {
			name, _ := each.(*ast.Ident)
			_, isPackage := j.info.Uses[name].(*types.PkgName)
			return !isPackage && j.leadsTo(j.info.TypeOf(each), membersFrom, isInvalid)
		})
	}
	ast.Inspect(tree, func(node ast.Node) bool {
		if node == nil || mistake.Pos < node.Pos() || node.End() <= mistake.Pos {
			return false
		}
		if call, ok := node.(*ast.CallExpr); ok && isOfCall && mistake.Pos < call.Fun.End() {
			look(call.Args...) // which give the type to a generic function
		} else if each, ok := node.(ast.Expr); ok && each.Pos() == mistake.Pos {
			look(each)
		}
		return true
	})
	if mayBeOutside {
		return ""
	}
	return method
}

func byPlace(a, b types.Error) int { return cmp.Compare(a.Pos, b.Pos) }
