package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
)

// resting tells which declarations of a package rest on a type that was not found in it: another package that uses one gets
// a value of that type, and what it reaches through the value is of no reference. Nothing types what was not read, so this
// is what the text of the declarations says.
//
// What a declaration gives counts: the results of a function or of a method, and the type of a variable, of a constant or of
// a field. What it only takes does not: who gives a value to a parameter has it from another declaration, or writes the name
// of its type. A field and a method of an interface are declarations of their own, but for what is embedded, whose members
// are reached with no name between.
type resting struct {
	names
	info  *types.Info
	scope *types.Scope
	// following are the names that are being followed, as a type may lead to itself.
	following map[string]bool
}

func restingIn(pkg *unit, checked checked) *resting {
	return &resting{namesOf(treesOf(checked.files), Around{}), checked.info, pkg.types.Scope(), map[string]bool{}}
}

// among are those of these names, as a reference has them, that rest on such a type, in alphabetical order. Who uses a field or
// a method has a value of its type too.
func (r *resting) among(used map[string]bool) []string {
	found := map[string]bool{}
	for name := range used {
		owner, _, _ := strings.Cut(name, ".")
		for _, each := range []string{name, owner} {
			if r.rests(each) {
				found[each] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// rests says whether the declaration with this name does.
func (r *resting) rests(name string) bool {
	if r.following[name] {
		return false
	}
	r.following[name] = true
	defer delete(r.following, name)
	first, rest, isPart := strings.Cut(name, ".")
	if isPart {
		return slices.ContainsFunc(r.partsAt(first, rest), r.gives)
	}
	declared := r.declared[name]
	return slices.ContainsFunc(declared.functions, func(each *ast.FuncType) bool { return r.gives(each) }) ||
		slices.ContainsFunc(declared.types, func(each *ast.TypeSpec) bool { return r.gives(each.Type) }) ||
		slices.ContainsFunc(declared.values, r.isOfUnfound)
}

// partsAt are the types of a member of a declaration: a method, or a field at the end of a path through structs with no name.
func (r *resting) partsAt(name, path string) []ast.Expr {
	for _, method := range r.methods[name] {
		if method.Name.Name == path {
			return []ast.Expr{method.Type}
		}
	}
	declared := r.declared[name]
	var at []ast.Expr
	for _, each := range declared.types {
		at = append(at, each.Type)
	}
	for _, each := range declared.functions {
		at = append(at, each)
	}
	for _, each := range declared.values {
		at = append(at, each.typed)
	}
	for member := range strings.SplitSeq(path, ".") {
		at = membersNamed(member, at)
	}
	return at
}

// membersNamed are the types of the fields and of the methods with this name that are written in these.
func membersNamed(name string, in []ast.Expr) []ast.Expr {
	var found []ast.Expr
	for _, each := range in {
		if each == nil {
			continue
		}
		ast.Inspect(each, func(node ast.Node) bool {
			if field, ok := node.(*ast.Field); ok && slices.ContainsFunc(namesOfField(field), func(given *ast.Ident) bool { return given.Name == name }) {
				found = append(found, field.Type)
			}
			return true
		})
	}
	return found
}

// gives says whether a value of what is written as a type gives one of a type that was not found, with no name of a member
// between.
func (r *resting) gives(written ast.Expr) bool {
	switch written := written.(type) {
	case *ast.Ident:
		return r.isUnfound(written) || len(r.declared[written.Name].types) > 0 && r.rests(written.Name)
	case *ast.ParenExpr:
		return r.gives(written.X)
	case *ast.StarExpr:
		return r.gives(written.X)
	case *ast.ArrayType:
		return r.gives(written.Elt)
	case *ast.ChanType:
		return r.gives(written.Value)
	case *ast.MapType:
		return r.gives(written.Key) || r.gives(written.Value)
	case *ast.IndexExpr:
		return r.gives(written.X) || r.gives(written.Index)
	case *ast.IndexListExpr:
		return r.gives(written.X) || slices.ContainsFunc(written.Indices, r.gives)
	case *ast.FuncType:
		return slices.ContainsFunc(writtenIn(written.Results), r.gives)
	case *ast.StructType:
		return r.embeds(written.Fields)
	case *ast.InterfaceType:
		return r.embeds(written.Methods)
	default:
		return false
	}
}

func (r *resting) embeds(members *ast.FieldList) bool {
	return slices.ContainsFunc(members.List, func(each *ast.Field) bool { return len(each.Names) == 0 && r.gives(each.Type) })
}

// isOfUnfound says it of a constant or of a variable, by its type or, when it has none, by its value.
func (r *resting) isOfUnfound(value valueSpec) bool {
	if value.typed != nil {
		return r.gives(value.typed)
	}
	return slices.ContainsFunc(value.own(), r.isMadeOf)
}

// isMadeOf says whether the type of a value comes from one that was not found, or from a function or a variable that was not.
func (r *resting) isMadeOf(value ast.Expr) bool {
	switch value := value.(type) {
	case *ast.Ident:
		return r.isUnfound(value) || r.rests(value.Name)
	case *ast.ParenExpr:
		return r.isMadeOf(value.X)
	case *ast.StarExpr:
		return r.isMadeOf(value.X)
	case *ast.UnaryExpr:
		return r.isMadeOf(value.X)
	case *ast.BinaryExpr:
		return !isComparison(value.Op) && (r.isMadeOf(value.X) || r.isMadeOf(value.Y))
	case *ast.IndexExpr:
		return r.isMadeOf(value.X)
	case *ast.SliceExpr:
		return r.isMadeOf(value.X)
	case *ast.SelectorExpr:
		return r.isMadeOfMember(value)
	case *ast.CompositeLit:
		return value.Type != nil && r.gives(value.Type)
	case *ast.TypeAssertExpr:
		return value.Type != nil && r.gives(value.Type)
	case *ast.FuncLit:
		return r.gives(value.Type)
	case *ast.CallExpr:
		return r.isMadeOf(value.Fun) || r.passesOn(value.Fun) && slices.ContainsFunc(value.Args, r.isMadeOf)
	default:
		return r.gives(value) // a type that is written, as in a conversion
	}
}

func isComparison(operator token.Token) bool {
	return slices.Contains([]token.Token{token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ}, operator)
}

// isMadeOfMember says it of a member of a value, which any type of the package may have. A name in front of another that the
// package does not declare is the one of another package, whose own name is not known when it was not read.
func (r *resting) isMadeOfMember(selector *ast.SelectorExpr) bool {
	if qualifier, ok := selector.X.(*ast.Ident); ok && r.declared[qualifier.Name].values == nil {
		return false
	}
	return r.isMadeOf(selector.X) || slices.ContainsFunc(r.members[selector.Sel.Name], r.gives)
}

// passesOn says whether the type of what a call gives may be that of what it gets: of a function with type parameters, and
// of one of Go.
func (r *resting) passesOn(called ast.Expr) bool {
	name, ok := called.(*ast.Ident)
	if !ok {
		return false
	}
	_, ofGo := r.info.Uses[name].(*types.Builtin)
	return ofGo && slices.Contains([]string{"new", "make", "append", "min", "max"}, name.Name) ||
		slices.ContainsFunc(r.declared[name.Name].functions, func(each *ast.FuncType) bool { return each.TypeParams != nil })
}

// isUnfound says whether nothing that was read declares a name that stands alone.
func (r *resting) isUnfound(name *ast.Ident) bool {
	_, declared := r.scope.Innermost(name.Pos()).LookupParent(name.Name, token.NoPos)
	return declared == nil
}
