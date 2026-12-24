package source

import (
	"go/ast"
	"go/types"
)

// nameOwners keeps the name of the type that declares each field of these files, which the types of Go do not tell.
func (r *reader) nameOwners(files []syntax, info *types.Info) {
	for _, file := range files {
		ast.Inspect(file.tree, func(node ast.Node) bool {
			if spec, ok := node.(*ast.TypeSpec); ok {
				if structure, ok := spec.Type.(*ast.StructType); ok {
					r.nameOwner(spec.Name.Name, structure, info)
				}
			}
			return true
		})
	}
}

func (r *reader) nameOwner(owner string, structure *ast.StructType, info *types.Info) {
	for _, line := range structure.Fields.List {
		names := line.Names
		if len(names) == 0 {
			names = []*ast.Ident{embeddedName(line.Type)}
		}
		for _, name := range names {
			if field, ok := info.Defs[name].(*types.Var); ok {
				r.owners[field] = owner
			}
		}
	}
}

// embeddedName is the name that an embedded type gives to its field, nil when it has a wrong form.
func embeddedName(embedded ast.Expr) *ast.Ident {
	switch embedded := embedded.(type) {
	case *ast.Ident:
		return embedded
	case *ast.SelectorExpr:
		return embedded.Sel
	case *ast.StarExpr:
		return embeddedName(embedded.X)
	case *ast.IndexExpr:
		return embeddedName(embedded.X)
	case *ast.IndexListExpr:
		return embeddedName(embedded.X)
	default:
		return nil
	}
}

// nameOf is the name of an object in its package, with the name of its type when it is a field or a method of one.
func (r *reader) nameOf(object types.Object) string {
	owner := ""
	switch object := object.(type) {
	case *types.Var:
		owner = r.owners[object.Origin()]
	case *types.Func:
		if receiver := object.Signature().Recv(); receiver != nil {
			owner = typeName(receiver.Type())
		}
	}
	if owner == "" {
		return object.Name()
	}
	key := member{owner, object.Name()}
	if r.members[key] == "" {
		r.members[key] = owner + "." + object.Name()
	}
	return r.members[key]
}

// member is a field or a method of a type, by the names of the two.
type member struct{ owner, name string }

// typeName is the name of a type, or of what it points to, empty when it has none.
func typeName(of types.Type) string {
	if pointer, ok := types.Unalias(of).(*types.Pointer); ok {
		of = pointer.Elem()
	}
	if named, ok := types.Unalias(of).(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}
