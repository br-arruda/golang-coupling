package source

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// wordSizes are architectures of Go by which its checker takes a word of 32 bits and one of 64. No system has another size.
var wordSizes = [...]string{"386", "amd64"}

// onEachWord writes what is worked out with each of these sizes, in their order: one text where all give the same.
func onEachWord(texts []string) string { return onEachSystem("", slices.Compact(texts)) }

// tellNarrow adds what the packages declare with words of 32 bits where it is not what they declare with those of the platform, which has
// 64. It is only for a reading that is compared with another: a change may be seen by who builds with the other size alone.
func (r *Reading) tellNarrow(found *Discovery, preferred string) {
	narrow := newReader(found, coupling.NewProject())
	narrow.preferred, narrow.isNarrow = preferred, true
	variables, constants := map[TypeName]string{}, map[TypeName]Constant{}
	for _, each := range narrow.all {
		narrow.read(each)
	}
	for _, each := range narrow.all {
		narrow.addVariables(variables, each)
		narrow.addConstants(constants, each)
	}
	addNarrow(r.Variables, variables)
	addNarrow(r.Formulas, narrow.formulas)
	for file, formulas := range r.Lengths {
		addNarrow(formulas, narrow.lengths[file])
	}
	for name, narrowed := range constants {
		if of, isKnown := r.Constants[name]; isKnown {
			of.Narrow = narrowed.Value
			r.Constants[name] = of
		}
	}
	for file, numbers := range r.Numbers {
		addNarrow(numbers, narrow.numbers[file])
	}
}

// addNarrow leaves alone what is not known with words of 32 bits, as a value that they have no place for: that code is built with the
// others only. The formula of a function is alone too, as the names in its body were not looked at.
func addNarrow[K comparable](wide, narrow map[K]string) {
	for name, text := range wide {
		if narrowed, isKnown := narrow[name]; isKnown && narrowed != text && !strings.Contains(text, "*ast.BlockStmt(") {
			wide[name] = onEachWord([]string{narrowed, text})
		}
	}
}

// keepNumbers keeps the lengths of the arrays of a package that are known and that no digits give, but for those in its functions, which no
// other package sees.
func (j *judge) keepNumbers() {
	for _, each := range j.files {
		numbers := map[int]string{}
		ast.Inspect(each.tree, func(node ast.Node) bool {
			if array, isArray := node.(*ast.ArrayType); isArray && array.Len != nil && !isCounted(array) && j.knowsAll(array.Len) {
				if length := j.numberOf(array, each.tree); length != nil {
					numbers[j.positions.PositionFor(array.Pos(), false).Offset] = length.ExactString()
				}
			}
			_, isInFunction := node.(*ast.BlockStmt)
			return !isInFunction
		})
		if len(numbers) > 0 {
			j.numbers[j.fromRoot(each.Path)] = numbers
		}
	}
}

// numberOf is nil for a length that is written as digits, and for one that has no value. The check does not look at what is given to a
// generic type of a package that was not read, so such a length is checked as the only constant of a copy of the package, with the imports of its file.
func (j *judge) numberOf(array *ast.ArrayType, in *ast.File) constant.Value {
	if _, isWritten := array.Len.(*ast.BasicLit); isWritten {
		return nil
	}
	if checked, isChecked := j.info.Types[array.Len]; isChecked {
		return checked.Value
	}
	alone := &ast.File{Name: in.Name}
	for _, each := range in.Decls {
		if group, isGroup := each.(*ast.GenDecl); isGroup && group.Tok == token.IMPORT {
			alone.Decls = append(alone.Decls, each)
		}
	}
	alone.Decls = append(alone.Decls, &ast.GenDecl{Tok: token.CONST, Specs: []ast.Spec{
		&ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("_")}, Values: []ast.Expr{array.Len}},
	}})
	copied := types.NewPackage(j.pkg.types.Path(), j.pkg.types.Name())
	for _, name := range j.pkg.types.Scope().Names() {
		copied.Scope().Insert(j.pkg.types.Scope().Lookup(name))
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	isEnded := checkerWith(types.Config{
		Importer: importer{j.reader, j.pkg}, FakeImportC: true, Sizes: j.sizes(), Error: func(error) {}, // of an import that it does not use
	}).ends(func(config *types.Config) {
		_ = types.NewChecker(config, j.positions, copied, info).Files([]*ast.File{alone})
	})
	if !isEnded {
		return nil
	}
	return info.Types[array.Len].Value
}

// String is the type of a constant with its value, or with the two that it has with each size of a word.
func (c Constant) String() string {
	return c.Type + " = " + onEachWord([]string{c.Narrow.ExactString(), c.Value.ExactString()})
}
