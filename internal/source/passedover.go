package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// checkPassedOver checks the lengths that the check did not look at: those in what a generic type of a package that was not read is given.
// They then have their values, and their names what they stand for, as any other. Only this judge has them, so that the references of a
// reading that is compared are those of one that is not. What is in a function no other package sees.
func (j *judge) checkPassedOver() {
	var copied *types.Package
	for _, file := range j.files {
		imports := importGroupsOf(file.tree)
		ast.Inspect(file.tree, func(node ast.Node) bool {
			if array, isArray := node.(*ast.ArrayType); isArray && array.Len != nil && !isCounted(array) && j.isPassedOver(array.Len) {
				if copied == nil {
					copied = copyOf(j.pkg.types)
					info := *j.info
					info.Types, info.Uses = maps.Clone(j.info.Types), maps.Clone(j.info.Uses)
					j.info = &info
				}
				alone := j.checkAlone(array.Len, imports, copied)
				maps.Copy(j.info.Types, alone.Types)
				maps.Copy(j.info.Uses, alone.Uses)
			}
			_, isInFunction := node.(*ast.BlockStmt)
			return !isInFunction
		})
	}
}

// isPassedOver says whether the check told nothing of an expression, neither its value nor what a name in it is.
func (j *judge) isPassedOver(written ast.Expr) bool {
	isTold := j.info.Types[written].Type != nil
	ast.Inspect(written, func(node ast.Node) bool {
		if name, isName := node.(*ast.Ident); isName && j.info.Uses[name] != nil {
			isTold = true
		}
		return !isTold
	})
	return !isTold
}

// copyOf is a package with what another has at its top.
func copyOf(pkg *types.Package) *types.Package {
	copied := types.NewPackage(pkg.Path(), pkg.Name())
	for _, name := range pkg.Scope().Names() {
		copied.Scope().Insert(pkg.Scope().Lookup(name))
	}
	return copied
}

func importGroupsOf(tree *ast.File) []ast.Decl {
	var imports []ast.Decl
	for _, each := range tree.Decls {
		if group, isGroup := each.(*ast.GenDecl); isGroup && group.Tok == token.IMPORT {
			imports = append(imports, each)
		}
	}
	return imports
}

// checkAlone checks an expression as the only constant that a file with these imports adds to a copy of its package. That constant is "_",
// which no package keeps, so one copy serves for all when it does not keep the imports either: one for each expression, or all of these at
// each, would take a time that grows with the square of how many there are. The function of Go that checks one expression takes no sizes.
func (j *judge) checkAlone(written ast.Expr, imports []ast.Decl, copied *types.Package) types.Info {
	defer copied.SetImports(nil)
	file := &ast.File{Name: ast.NewIdent(copied.Name()), Decls: append(slices.Clip(imports), &ast.GenDecl{Tok: token.CONST, Specs: []ast.Spec{
		&ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("_")}, Values: []ast.Expr{written}},
	}})}
	info := types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	isEnded := checkerWith(types.Config{
		Importer: importer{j.reader, j.pkg}, FakeImportC: true, Sizes: j.sizes(), Error: func(error) {}, // of an import that it does not use
	}).ends(func(config *types.Config) {
		_ = types.NewChecker(config, j.positions, copied, &info).Files([]*ast.File{file})
	})
	if !isEnded {
		return types.Info{}
	}
	return info
}
