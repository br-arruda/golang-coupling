package source

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// resting tells which declarations of a package rest on a type that was not found in it: another package that uses one gets
// a value of that type, and what it reaches through the value is of no reference. Nothing types what was not read, so this
// is what the text of the declarations says.
//
// What a declaration gives counts, and what it only takes does not: who gives a value to a parameter has it from another
// declaration, or writes the name of its type. The results of a function are given and its parameters are taken, and the two
// turn at each function that is taken: whoever provides one is given its parameters. So an iterator gives what it passes to
// the function that it takes, as does what calls a function or a method of the caller. A field and a variable may be read and
// set, so a function in one of them is both given and taken.
//
// A field and a method of an interface are declarations of their own, but for what is embedded, whose members are reached with
// no name between, and for the methods of an interface that is taken, which the caller writes.
type resting struct {
	names
	info  *types.Info
	scope *types.Scope
	// following are the names that are being followed, as a type may lead to itself.
	following map[followed]bool
}

// followed is a declaration on the way to what it gives, or to what those who provide a value of it are given.
type followed struct {
	name string
	is   passing
}

// passing says which way a value goes between a package and those that use it.
type passing bool

const (
	toUser   passing = false // what the package gives to them
	fromUser passing = true  // what it takes from them
)

func restingIn(pkg *unit, checked checked) *resting {
	return &resting{namesOf(treesOf(checked.files), Around{}), checked.info, pkg.types.Scope(), map[followed]bool{}}
}

// among adds to those that were found the ones of these names, as a reference has them, that rest on such a type. Who uses a
// field or a method has a value of its type too.
func (r *resting) among(used, found map[string]bool) {
	for name := range used {
		owner, _, _ := strings.Cut(name, ".")
		for _, each := range []string{name, owner} {
			if r.rests(each) {
				found[each] = true
			}
		}
	}
}

// rests says whether the declaration with this name does.
func (r *resting) rests(name string) bool { return r.restsAs(name, toUser) }

// restsAs says it of a declaration that is given, or of a type of which a value is taken.
func (r *resting) restsAs(name string, is passing) bool {
	at := followed{name, is}
	if r.following[at] {
		return false
	}
	r.following[at] = true
	defer delete(r.following, at)
	if first, rest, isPart := strings.Cut(name, "."); isPart {
		return slices.ContainsFunc(r.partsAt(first, rest), r.partGives)
	}
	declared := r.declared[name]
	return slices.ContainsFunc(declared.functions, func(each *ast.FuncType) bool { return r.gives(each) }) ||
		slices.ContainsFunc(declared.types, func(each *ast.TypeSpec) bool { return r.passes(each.Type, is, r.isUnfoundAndGiven) }) ||
		slices.ContainsFunc(declared.values, r.isOfUnfound)
}

// holding is a member of a declaration: the type of a field, which may be set, or that of a method.
type holding struct {
	of      ast.Expr
	isField bool
}

func (r *resting) partGives(each holding) bool {
	return r.gives(each.of) || each.isField && r.takes(each.of)
}

// partsAt are the types of a member of a declaration: a method, or a field at the end of a path through structs with no name.
func (r *resting) partsAt(name, path string) []holding {
	for _, method := range r.methods[name] {
		if method.Name.Name == path {
			return []holding{{of: method.Type}}
		}
	}
	declared := r.declared[name]
	var at []holding
	for _, each := range declared.types {
		at = append(at, holding{of: each.Type})
	}
	for _, each := range declared.functions {
		at = append(at, holding{of: each})
	}
	for _, each := range declared.values {
		at = append(at, holding{of: each.typed})
	}
	for member := range strings.SplitSeq(path, ".") {
		at = membersNamed(member, at)
	}
	return at
}

// membersNamed are the fields and the methods with this name that are written in these.
func membersNamed(name string, in []holding) []holding {
	var found []holding
	for _, each := range in {
		if each.of == nil {
			continue
		}
		fields := map[*ast.Field]bool{}
		ast.Inspect(each.of, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.StructType:
				for _, field := range node.Fields.List {
					fields[field] = true
				}
			case *ast.Field:
				if slices.ContainsFunc(namesOfField(node), func(given *ast.Ident) bool { return given.Name == name }) {
					found = append(found, holding{node.Type, fields[node]})
				}
			}
			return true
		})
	}
	return found
}

// gives says whether a value of what is written as a type gives one of a type that was not found, with no name of a member
// between.
func (r *resting) gives(written ast.Expr) bool { return r.passes(written, toUser, r.isUnfoundAndGiven) }

// takes says whether those who provide a value of what is written as a type are given one of a type that was not found.
func (r *resting) takes(written ast.Expr) bool {
	return r.passes(written, fromUser, r.isUnfoundAndGiven)
}

func (r *resting) isUnfoundAndGiven(name *ast.Ident, is passing) bool {
	return is == toUser && r.isUnfound(name)
}

// passes says whether a name that is sought is reached in what is written as a type, of which a value is given or taken.
func (r *resting) passes(written ast.Expr, is passing, isSought func(*ast.Ident, passing) bool) bool {
	inside := func(each ast.Expr) bool { return r.passes(each, is, isSought) }
	switch written := written.(type) {
	case *ast.Ident:
		return isSought(written, is) || len(r.declared[written.Name].types) > 0 && r.restsAs(written.Name, is)
	case *ast.ParenExpr:
		return inside(written.X)
	case *ast.StarExpr:
		return inside(written.X)
	case *ast.ArrayType:
		return inside(written.Elt)
	case *ast.Ellipsis:
		return inside(written.Elt)
	case *ast.ChanType:
		return inside(written.Value)
	case *ast.MapType:
		return inside(written.Key) || inside(written.Value)
	case *ast.IndexExpr:
		return inside(written.X) || r.passesArgument(written.X, []ast.Expr{written.Index}, is, isSought)
	case *ast.IndexListExpr:
		return inside(written.X) || r.passesArgument(written.X, written.Indices, is, isSought)
	case *ast.FuncType:
		return slices.ContainsFunc(writtenIn(written.Results), inside) ||
			slices.ContainsFunc(writtenIn(written.Params), func(each ast.Expr) bool { return r.passes(each, !is, isSought) })
	case *ast.StructType:
		return r.embeds(written.Fields, inside)
	case *ast.InterfaceType:
		if is == fromUser { // the caller writes the methods
			return slices.ContainsFunc(writtenIn(written.Methods), inside)
		}
		return r.embeds(written.Methods, inside)
	default:
		return false
	}
}

// passesArgument says it of the type arguments of a generic type. What such a type does with them is known only of one of the
// package: of another one, a value that is given may give them, and one that is taken only takes them.
func (r *resting) passesArgument(of ast.Expr, arguments []ast.Expr, is passing, isSought func(*ast.Ident, passing) bool) bool {
	for i, argument := range arguments {
		if is == toUser && r.passes(argument, toUser, isSought) {
			return true
		}
		for _, way := range []passing{toUser, fromUser} {
			if is == fromUser && r.passes(argument, way, isSought) && r.usesParameter(of, i, way) {
				return true
			}
		}
	}
	return false
}

// usesParameter says whether those who provide a value of a generic type are given, or give, one of its type parameter.
func (r *resting) usesParameter(of ast.Expr, at int, way passing) bool {
	name, ok := of.(*ast.Ident)
	if !ok {
		return false
	}
	here := followed{fmt.Sprintf("%s[%d]", name.Name, at), way}
	if r.following[here] {
		return false
	}
	r.following[here] = true
	defer delete(r.following, here)
	return slices.ContainsFunc(r.declared[name.Name].types, func(each *ast.TypeSpec) bool {
		_, parameters := eachAlone(each.TypeParams)
		return at < len(parameters) && r.passes(each.Type, fromUser, func(used *ast.Ident, is passing) bool {
			return used.Name == parameters[at].Name && is == way
		})
	})
}

func (r *resting) embeds(members *ast.FieldList, passes func(ast.Expr) bool) bool {
	return slices.ContainsFunc(members.List, func(each *ast.Field) bool { return len(each.Names) == 0 && passes(each.Type) })
}

// isOfUnfound says it of a constant or of a variable, by its type or, when it has none, by its value.
func (r *resting) isOfUnfound(value valueSpec) bool {
	if value.typed != nil {
		return r.gives(value.typed) || r.takes(value.typed)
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
		return r.gives(value.Type) || r.takes(value.Type)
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
