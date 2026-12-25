package source

import (
	"go/ast"
	"go/types"
	"maps"
	"slices"
)

// dot is the name of an import whose names stand alone in the file.
const dot = "."

// unsureDots are the imports with a dot of which nobody knows all the names, because the package was not read, not whole or
// maybe not in the version that this one uses.
func (r *reader) unsureDots(imports []*imported, of *unit) []*imported {
	return slices.DeleteFunc(slices.Clone(imports), func(each *imported) bool { return each.name != dot || r.isTrusted(each.path, of) })
}

func (u *user) importsWithADot() bool {
	return slices.ContainsFunc(u.imports, func(each *imported) bool { return each.name == dot })
}

// addAlone keeps the reference of an exported name that stands alone and that nothing declares, until the whole file is read.
func (u *user) addAlone(name *ast.Ident, around []ast.Node) {
	if len(u.unsure) == 0 || !name.IsExported() || !u.standsAlone(name, around) || u.meaningOf(name, around) != nil {
		return
	}
	kind := u.outsideKind(place{name, around}.withoutParentheses())
	u.alone[name.Name] = append(u.alone[name.Name], nameUse{reference: u.referenceAt(kind, name.Name, name.Pos()), of: declaredWithName(name, around)})
}

// standsAlone says whether a name uses what a file, a package or an import with a dot declares under it. It is false for a
// name that is of what is in front of it or around it, and for one that declares something. The key of a literal whose type
// is not known is taken for a field, as most are.
func (u *user) standsAlone(name *ast.Ident, around []ast.Node) bool {
	if declared, declares := u.info.Defs[name]; declares {
		field, ok := declared.(*types.Var)
		return ok && field.Embedded() // whose name is that of the type that it uses
	}
	switch parent := around[len(around)-1].(type) {
	case *ast.SelectorExpr:
		return parent.Sel != name
	case *ast.LabeledStmt:
		return false
	case *ast.BranchStmt:
		return false
	case *ast.KeyValueExpr:
		return parent.Key != name || u.hasKeys(around[len(around)-2])
	default:
		return !slices.Contains(declaredBy(parent), ast.Expr(name))
	}
}

// hasKeys says whether the keys of a literal are values, and not the names of fields.
func (u *user) hasKeys(literal ast.Node) bool {
	expression, ok := literal.(*ast.CompositeLit)
	if !ok || u.info.TypeOf(expression) == nil {
		return false
	}
	switch u.info.TypeOf(expression).Underlying().(type) {
	case *types.Map, *types.Slice, *types.Array:
		return true
	default:
		return false
	}
}

// explainAlone ties the names that stand alone to the only import with a dot that can give them. A name is of no certain
// import when more than one can, when it may be of the package itself, which was not read whole, or when it may be the name
// of another import. What could not be read of a package of the project is told by itself, so nothing is tied to it.
func (u *user) explainAlone() {
	isCertain := len(u.unsure) == 1 && u.byPath[u.unsure[0].path] == nil && u.pkg.isWhole()
	namesOfPackages := len(u.unexplained(func(string) bool { return true })) > 0
	untied := 0
	for _, name := range slices.Sorted(maps.Keys(u.alone)) {
		_, isInFront := u.undeclared[name]
		switch {
		case u.used[name] || isInFront && namesOfPackages: // it is told as the name of a package
		case !isCertain:
			untied++
			u.mayBeOfTheProject(name)
			for _, each := range u.alone[name] {
				for _, unsure := range u.unsure {
					u.explainByImport(each.of, unsure.path, name)
				}
			}
		default:
			for _, each := range u.alone[name] {
				u.add(u.target(u.unsure[0].path), each.reference)
				u.explainByImport(each.of, u.unsure[0].path, name)
			}
			u.dotted[u.unsure[0].path] = true
		}
	}
	if untied > 0 && !u.isGenerated {
		u.pkg.alone = append(u.pkg.alone, Untied{File: u.file, Names: untied})
	}
}

// mayBeOfTheProject keeps a name of no certain import as one that was not found in each package of the project that may give it.
func (u *user) mayBeOfTheProject(name string) {
	for _, each := range u.unsure {
		if pkg := u.byPath[each.path]; pkg != nil && !u.isGenerated {
			pkg.unfound[name] = true
			u.lacking[each.path] = true
		}
	}
}

// aloneInAnother is what a name that stands alone is where the check did not look, when an import with a dot gives it; nil
// when none does.
func (u *user) aloneInAnother(name *ast.Ident, around []ast.Node) types.Object {
	if !u.importsWithADot() || !name.IsExported() || !u.standsAlone(name, around) {
		return nil
	}
	if object := u.meaningOf(name, around); isOfPackage(object) {
		return object
	}
	return nil
}

// isOfPackage says whether an object is declared at the top level of a package.
func isOfPackage(object types.Object) bool {
	return object != nil && object.Pkg() != nil && object.Parent() == object.Pkg().Scope()
}
