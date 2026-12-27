package source

import (
	"go/ast"
	"go/types"
)

// reach finds the types of a package of which another package may get a value, whether or not it can name them. It knows what
// the package writes and not what its values are, so it follows each name of the package from what is exported, and takes too
// many of them rather than one too few: of a value that is not plainly of one type, all that it is made of. After a name that
// nothing tells, any type may be one of them.
//
// A value that is handed out as an interface is not followed: what another package sees of it is the interface.
type reach struct {
	names
	types, values map[string]bool
	// isLost says that any type may be reached.
	isLost bool
}

// reachIn follows what the files of a package export.
func reachIn(files []*ast.File, around Around) *reach {
	r := &reach{names: namesOf(files, around), types: map[string]bool{}, values: map[string]bool{}}
	for name := range r.declared {
		if ast.IsExported(name) {
			r.follow(name)
		}
	}
	return r
}

// follow takes the name of a type or of a value of the package.
func (r *reach) follow(name string) {
	declared, isDeclared := r.declared[name]
	switch {
	case !isDeclared:
		r.isLost = r.isLost || !r.parameters[name] && types.Universe.Lookup(name) == nil
	case len(declared.types) > 0:
		r.followType(name)
	case !r.values[name]:
		r.values[name] = true
		for _, signature := range declared.functions {
			r.seenIn(signature)
		}
		for _, value := range declared.values {
			r.followValue(value)
		}
	}
}

func (r *reach) followType(name string) {
	if r.types[name] {
		return
	}
	r.types[name] = true
	for _, spec := range r.declared[name].types {
		r.seenIn(writtenIn(spec.TypeParams)...)
		r.seenIn(spec.Type)
	}
	for _, method := range r.methods[name] {
		if method.Name.IsExported() {
			r.seenIn(method.Type)
		}
	}
}

// literalsLedTo are the types that a literal of an exported one may be of, or have in it with no name: what an alias stands for,
// what a type is defined from, and what a list or a map has. No other place lets a literal leave its type out.
func (r *reach) literalsLedTo() map[string]bool {
	found := map[string]bool{}
	var lead func(ast.Expr)
	follow := func(name string) {
		if !found[name] {
			found[name] = true
			for _, spec := range r.declared[name].types {
				lead(spec.Type)
			}
		}
	}
	lead = func(written ast.Expr) {
		switch written := written.(type) {
		case *ast.Ident:
			follow(written.Name)
		case *ast.ParenExpr:
			lead(written.X)
		case *ast.StarExpr:
			lead(written.X)
		case *ast.ArrayType:
			lead(written.Elt)
		case *ast.MapType:
			lead(written.Key)
			lead(written.Value)
		case *ast.IndexExpr:
			lead(written.X)
			lead(written.Index)
		case *ast.IndexListExpr:
			lead(written.X)
			for _, each := range written.Indices {
				lead(each)
			}
		}
	}
	for name := range r.declared {
		if ast.IsExported(name) {
			follow(name)
		}
	}
	return found
}

func (r *reach) followValue(value valueSpec) {
	if value.typed != nil {
		r.seenIn(value.typed)
		return
	}
	for _, each := range value.own() {
		r.madeOf(each)
	}
}

// seenIn follows the names in what is written as a type, but for those that another package does not see: the members of a
// struct and of an interface that are not exported nor embedded.
func (r *reach) seenIn(written ...ast.Expr) {
	for _, each := range written {
		ast.Inspect(each, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.SelectorExpr: // a type of another package
				return false
			case *ast.FuncType:
				r.seenIn(writtenIn(node.TypeParams, node.Params, node.Results)...)
				return false
			case *ast.Field:
				if len(node.Names) == 0 || exportsAny(node.Names) {
					r.seenIn(node.Type)
				}
				return false
			case *ast.Ident:
				r.follow(node.Name)
			}
			return true
		})
	}
}

// madeOf follows the names that tell the type of a value: the one that is written or the results of a function or, for any other
// value, each of its parts.
func (r *reach) madeOf(value ast.Expr) {
	ast.Inspect(value, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.CompositeLit:
			r.seenIn(node.Type)
		case *ast.FuncLit:
			r.seenIn(node.Type)
		case *ast.TypeAssertExpr:
			r.seenIn(node.Type)
		case *ast.ArrayType, *ast.ChanType, *ast.FuncType, *ast.InterfaceType, *ast.MapType, *ast.StructType:
			r.seenIn(node.(ast.Expr))
		case *ast.CallExpr:
			results, isPlain := r.resultsOf(node.Fun)
			r.seenIn(results...)
			return !isPlain
		case *ast.SelectorExpr:
			r.selected(node)
		case *ast.Ident:
			r.follow(node.Name)
		default:
			return true
		}
		return false
	})
}

// resultsOf are the types of what a call gives, when they do not depend on what the call gets: for a function of the package
// that has no type parameters.
func (r *reach) resultsOf(called ast.Expr) (results []ast.Expr, isPlain bool) {
	name, ok := called.(*ast.Ident)
	if !ok || len(r.declared[name.Name].functions) == 0 {
		return nil, false
	}
	for _, each := range r.declared[name.Name].functions {
		if each.TypeParams != nil {
			return nil, false
		}
		results = append(results, writtenIn(each.Results)...)
	}
	return results, true
}

// selected follows a member of a value by its name, which any type of the package may have, and the value, for which the
// type of the member may be made. A name of another package leads nowhere.
func (r *reach) selected(selector *ast.SelectorExpr) {
	if name, ok := selector.X.(*ast.Ident); ok {
		if _, isDeclared := r.declared[name.Name]; !isDeclared {
			return
		}
	}
	r.madeOf(selector.X)
	r.seenIn(r.members[selector.Sel.Name]...)
}

func exportsAny(names []*ast.Ident) bool {
	for _, each := range names {
		if each.IsExported() {
			return true
		}
	}
	return false
}

// writtenIn are the types of parameters, of results or of fields.
func writtenIn(lists ...*ast.FieldList) []ast.Expr {
	var found []ast.Expr
	for _, list := range lists {
		if list == nil {
			continue
		}
		for _, each := range list.List {
			found = append(found, each.Type)
		}
	}
	return found
}
