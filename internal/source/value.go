package source

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
)

// The types of Go give a value also to what depends on a constant that was not read: none, or a wrong one, as the length 0
// for a string that is not known. So the constants and the lengths that come from outside are kept apart.

// derived is a constant, or an array by its length, with the expressions that its value comes from.
type derived struct {
	constant *types.Const
	array    *types.Array
	from     []ast.Expr
}

// findUnsure keeps the constants and the arrays of a package whose value or length depends on something that is not known.
// Each may depend on another that is declared after it, so it looks again until it finds no more.
func (r *reader) findUnsure(pkg *unit, checked checked) {
	j := &judge{reader: r, pkg: pkg, checked: checked}
	if !r.options.NotCompared {
		j.checkPassedOver()
	}
	j.keepUnsure()
	if !r.options.NotCompared {
		j.keepFormulas()
		j.keepNumbers()
	}
}

func (j *judge) keepUnsure() {
	left := derivedIn(j.checked)
	for before := len(left) + 1; len(left) < before; {
		before = len(left)
		left = slices.DeleteFunc(left, j.isUnsure)
	}
}

// isUnsure says whether a value is not known, and keeps it when it is not.
func (j *judge) isUnsure(value derived) bool {
	isKnown := !slices.ContainsFunc(value.from, func(from ast.Expr) bool { return !j.knowsAll(from) })
	if value.constant == nil {
		if !isKnown {
			j.unsureArrays[value.array] = true
		}
		return !isKnown
	}
	if isKnown && value.constant.Val().Kind() != constant.Unknown {
		return false
	}
	j.unsureConstants[value.constant] = true
	return true
}

// derivedIn are the constants and the arrays that the files of a package write, also inside its functions.
func derivedIn(checked checked) []derived {
	var found []derived
	for _, file := range checked.files {
		ast.Inspect(file.tree, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.GenDecl:
				if node.Tok == token.CONST {
					found = append(found, constantsOf(node, checked.info)...)
				}
			case *ast.ArrayType:
				found = append(found, arrayOf(node, checked.info, node.Len)...)
			case *ast.CompositeLit:
				found = append(found, arrayOf(node.Type, checked.info, keysOf(node)...)...)
			}
			return true
		})
	}
	return found
}

// constantsOf are those of a declaration. One with no expression has those of the constant before it.
func constantsOf(declaration *ast.GenDecl, info *types.Info) []derived {
	var found []derived
	var from []ast.Expr
	for _, each := range declaration.Specs {
		spec, ok := each.(*ast.ValueSpec)
		if !ok {
			continue
		}
		if len(spec.Values) > 0 {
			from = spec.Values
		}
		for _, name := range spec.Names {
			if declared, ok := info.Defs[name].(*types.Const); ok {
				found = append(found, derived{constant: declared, from: from})
			}
		}
	}
	return found
}

// arrayOf is the array that an expression writes, none when it writes another type or when no expression gives its length.
func arrayOf(written ast.Expr, info *types.Info, from ...ast.Expr) []derived {
	from = slices.DeleteFunc(from, func(each ast.Expr) bool { return each == nil })
	array, ok := info.Types[written].Type.(*types.Array)
	if !ok || len(from) == 0 {
		return nil
	}
	return []derived{{array: array, from: from}}
}

// keysOf are the indexes that a literal gives to its elements.
func keysOf(literal *ast.CompositeLit) []ast.Expr {
	var keys []ast.Expr
	for _, element := range literal.Elts {
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			keys = append(keys, pair.Key)
		}
	}
	return keys
}
