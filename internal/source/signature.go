package source

import (
	"go/ast"
	"go/types"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// signaturesIn are those of the functions and methods with parameters that the source files of a package declare.
func (r *reader) signaturesIn(checked checked) []coupling.Signature {
	var signatures []coupling.Signature
	for _, file := range checked.files {
		if file.Generated {
			continue
		}
		for _, declaration := range file.tree.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if declared, ok := checked.info.Defs[function.Name].(*types.Func); ok && declared.Signature().Params().Len() > 0 {
				signatures = append(signatures, r.signatureOf(declared, file))
			}
		}
	}
	return signatures
}

func (r *reader) signatureOf(function *types.Func, file syntax) coupling.Signature {
	parameters := function.Signature().Params()
	signature := coupling.Signature{
		Name: r.nameOf(function), File: r.fromRoot(file.Path), Line: r.lineOf(function.Pos()), Parameters: parameters.Len(),
	}
	for parameter := range parameters.Variables() {
		if isBasic(parameter.Type()) || isBasic(elementOf(parameter.Type())) {
			signature.Basic++
		}
	}
	return signature
}

// isBasic says whether a type is one that Go predeclares for a boolean, a number or a string, by its name or by an alias. A
// type that could not be known is none of them.
func isBasic(of types.Type) bool {
	basic, ok := types.Unalias(of).(*types.Basic)
	return ok && basic.Info()&(types.IsBoolean|types.IsNumeric|types.IsString) != 0
}

// elementOf is the type that a pointer, a slice or an array is of, nil for any other type. A variadic parameter is a slice.
func elementOf(of types.Type) types.Type {
	switch of := types.Unalias(of).(type) {
	case *types.Pointer:
		return of.Elem()
	case *types.Slice:
		return of.Elem()
	case *types.Array:
		return of.Elem()
	default:
		return nil
	}
}
