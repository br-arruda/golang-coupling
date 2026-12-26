package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
)

// checkPassedOver checks the lengths that the check did not look at: those in what a generic type of a package that was not read is given.
// They then have their values, and their names what they stand for, as any other. Only this judge has them, so that the references of a
// reading that is compared are those of one that is not. What is in a function no other package sees.
func (j *judge) checkPassedOver() {
	hasOwn := false
	for _, file := range j.files {
		ast.Inspect(file.tree, func(node ast.Node) bool {
			if array, isArray := node.(*ast.ArrayType); isArray && array.Len != nil && !isCounted(array) && j.isPassedOver(array.Len) {
				if !hasOwn {
					info := *j.info
					info.Types, info.Uses = maps.Clone(j.info.Types), maps.Clone(j.info.Uses)
					j.info, hasOwn = &info, true
				}
				alone := j.checkAlone(array.Len, file.tree)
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

// checkAlone checks an expression of a file as the only constant of a copy of its package, with the imports of the file. The function of Go
// that checks one expression takes no sizes.
func (j *judge) checkAlone(written ast.Expr, in *ast.File) types.Info {
	file := &ast.File{Name: in.Name}
	for _, each := range in.Decls {
		if group, isGroup := each.(*ast.GenDecl); isGroup && group.Tok == token.IMPORT {
			file.Decls = append(file.Decls, each)
		}
	}
	file.Decls = append(file.Decls, &ast.GenDecl{Tok: token.CONST, Specs: []ast.Spec{
		&ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("_")}, Values: []ast.Expr{written}},
	}})
	copied := types.NewPackage(j.pkg.types.Path(), j.pkg.types.Name())
	for _, name := range j.pkg.types.Scope().Names() {
		copied.Scope().Insert(j.pkg.types.Scope().Lookup(name))
	}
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
