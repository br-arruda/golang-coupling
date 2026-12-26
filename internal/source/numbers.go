package source

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
)

// lengths work out those of arrays from the constants of a package, with each size that a word has on the systems of Go.
type lengths [2]*numbers

func lengthsOf(textsOf func(name string) []string) lengths {
	var all lengths
	for i, system := range []string{"386", "amd64"} {
		all[i] = &numbers{textsOf, types.SizesFor("gc", system), types.NewPackage("", "p"), map[string]bool{}}
	}
	return all
}

// numbers work out constants with one size of a word, given the texts of the declarations of a package.
type numbers struct {
	textsOf func(name string) []string
	sizes   types.Sizes
	// pkg has the constants that are known, and the types that these are of.
	pkg *types.Package
	// asked says of each name of the package whether it is one of these. One that is still being worked out is not.
	asked map[string]bool
}

// in is the number that a length is, or the two that it is with each size of a word. It is not known where it rests on another package or
// on what is not the same on each system, where the values of a literal give it, and where Go refuses it.
func (l lengths) in(written ast.Expr) (number *ast.BasicLit, isKnown bool) {
	var all []string
	for _, each := range l {
		value := constant.ToInt(each.value(written).Value)
		if value.Kind() != constant.Int {
			return nil, false
		}
		all = append(all, value.ExactString())
	}
	return &ast.BasicLit{Kind: token.INT, Value: onEachSystem("", slices.Compact(all))}, true
}

func (n *numbers) value(written ast.Expr) types.TypeAndValue {
	return n.of(written, token.CONST, &ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("_")}, Values: []ast.Expr{written}})
}

// of is what the checker of Go says of a constant, or of the type of one, in a declaration of it, when all the names in it are known.
func (n *numbers) of(written ast.Expr, as token.Token, declared *ast.ValueSpec) types.TypeAndValue {
	isKnown := written != nil
	ast.Inspect(written, func(node ast.Node) bool {
		name, isName := node.(*ast.Ident)
		isKnown = isKnown && (!isName || n.isKnown(name.Name))
		return isKnown
	})
	if !isKnown {
		return types.TypeAndValue{}
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	var err error
	isEnded := checkerWith(types.Config{Sizes: n.sizes}).ends(func(config *types.Config) {
		file := &ast.File{Name: ast.NewIdent("p"), Decls: []ast.Decl{&ast.GenDecl{Tok: as, Specs: []ast.Spec{declared}}}}
		err = types.NewChecker(config, token.NewFileSet(), n.pkg, info).Files([]*ast.File{file})
	})
	if !isEnded || err != nil {
		return types.TypeAndValue{}
	}
	return info.Types[written]
}

// isKnown says whether a name is of Go, or of a constant or a type that is the same on each system.
func (n *numbers) isKnown(name string) bool {
	if isKnown, isAsked := n.asked[name]; isAsked {
		return isKnown
	}
	n.asked[name] = false
	if place, err := strconv.Atoi(name); err == nil { // which was iota
		n.pkg.Scope().Insert(types.NewConst(token.NoPos, n.pkg, name, types.Typ[types.UntypedInt], constant.MakeInt64(int64(place))))
		n.asked[name] = true
		return true
	}
	var object types.Object
	for _, text := range n.textsOf(name) {
		declaration, _ := parsedText(text)
		found := n.declared(name, declaration)
		if found == nil || object != nil && !isSame(object, found) {
			return false
		}
		object = found
	}
	if object != nil {
		n.pkg.Scope().Insert(object)
	}
	n.asked[name] = true
	return true
}

func isSame(a, b types.Object) bool {
	one, isConstant := a.(*types.Const)
	other, areBoth := b.(*types.Const)
	return types.Identical(a.Type(), b.Type()) && isConstant == areBoth && (!isConstant || constant.Compare(one.Val(), token.EQL, other.Val()))
}

// declared is the constant or the type of a declaration, nil for anything else.
func (n *numbers) declared(name string, declaration ast.Decl) types.Object {
	group, isGroup := declaration.(*ast.GenDecl)
	if !isGroup {
		return nil
	}
	switch spec := group.Specs[0].(type) {
	case *ast.TypeSpec:
		if of := n.of(spec.Type, token.VAR, &ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("_")}, Type: spec.Type}); of.IsType() {
			return types.NewTypeName(token.NoPos, n.pkg, name, of.Type) // what it is defined as tells what a constant of it can be
		}
	case *ast.ValueSpec:
		if len(spec.Values) != 1 {
			return nil
		}
		value := spec.Values[0]
		if spec.Type != nil {
			value = &ast.CallExpr{Fun: spec.Type, Args: []ast.Expr{value}}
		}
		if of := n.value(value); of.Value != nil {
			return types.NewConst(token.NoPos, n.pkg, name, of.Type, of.Value)
		}
	}
	return nil
}
