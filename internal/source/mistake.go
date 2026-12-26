package source

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"slices"
	"strings"
)

// judge tells the errors of types that the code itself has from those that come from what was not read. An error is of the
// code when everything that is named around it is known, down to the last type that it is made of, or when it says that a
// name is missing in a package that was read whole, that a type is made of itself, or that nothing declares a name before a dot which no
// import may give. Any other is left out, though it may be of the code too.
type judge struct {
	*reader
	pkg *unit
	checked
	// ofErrors says that it looks for the errors of types of the code: a file that was not read and could be parsed is then known by the names
	// that it declares, which restsOnDoubt looks for, and leaves the rest of its package as it is. For a value or a length it is not enough.
	ofErrors bool
	// ofPrograms are the places of the names that only programs of one directory declare, as onlyInPrograms finds them.
	ofPrograms map[token.Pos]bool
}

// countMistakes is the number of errors of types that the code of a package has. Each field with a type that has no end is one,
// whatever else is not known.
func (r *reader) countMistakes(pkg *unit, checked checked) int {
	if pkg.Module.isForNewerGo() {
		return 0 // what is wrong for this Go may be right for that one, and is told as such
	}
	j := &judge{reader: r, pkg: pkg, checked: checked, ofErrors: true}
	count := 0
	for _, each := range checked.endless {
		if !j.restsOnDoubt(each) {
			count++
		}
	}
	if len(checked.errors) == 0 || !pkg.isKnownByNames() {
		return count
	}
	j.ofPrograms = onlyInPrograms(pkg, checked.files)
	slices.SortFunc(checked.errors, func(a, b types.Error) int { return cmp.Compare(a.Pos, b.Pos) })
	for _, file := range checked.files {
		for _, declaration := range file.tree.Decls {
			count += j.mistakesIn(declaration)
		}
		count += j.namesOfNoPackage(file.tree)
	}
	return count
}

// namesOfNoPackage is how many of the names that stand before a dot in a file are of nothing: neither the file nor its package declares them,
// and no import may give them. An import of Go itself gives its own name. Only the package tells the name of one from outside, so any of these
// names may be that of one; but Go refuses an import of which nothing is used, so each such import takes one of the names, and those that are
// left are of none.
func (j *judge) namesOfNoPackage(tree *ast.File) int {
	names := map[string]bool{}
	ast.Inspect(tree, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if name, ok := selector.X.(*ast.Ident); ok && slices.ContainsFunc(j.errorsIn(name), func(each types.Error) bool { return isUndefined(each.Msg, name) }) && !j.mayBeDeclaredElsewhere(name) {
				names[name.Name] = true
			}
		}
		return true
	})
	if len(names) == 0 {
		return 0
	}
	for _, each := range j.importsOf(tree, j.pkg) {
		if each.name == "" && j.byPath[each.path] == nil && IsStandard(each.written) {
			delete(names, nameByPath(each.written))
		}
	}
	return max(0, len(names)-len(j.importsWithNoKnownName(tree)))
}

// isUndefined says whether an error is that nothing declares a name.
func isUndefined(message string, name *ast.Ident) bool { return message == "undefined: "+name.Name }

// importsItsNames says whether a name that stands alone in the file may come from a package that is not known.
func (j *judge) importsItsNames(tree *ast.File) bool {
	return len(j.unsureDots(j.importsOf(tree, j.pkg), j.pkg)) > 0
}

func (j *judge) mistakesIn(declaration ast.Decl) int {
	if group, ok := declaration.(*ast.GenDecl); ok && group.Tok == token.IMPORT {
		return 0 // an import may be used where the check did not look
	}
	count := 0
	for _, part := range partsOfDeclaration(declaration) {
		errors := j.errorsIn(part)
		if len(errors) > 0 {
			j.findDoubtfulIn(part)
		}
		for _, each := range errors {
			if j.isBetweenPrograms(each) {
				j.pkg.isManyPrograms = true
				continue
			}
			where := surroundingsOf(each.Pos, part)
			if j.isUndeclared(where, each.Msg) || !j.isInDoubt(each, where, part) && j.isMistake(each, where, part) {
				count++
			}
			j.pkg.needsTests = j.pkg.needsTests || j.isOfTests(where, each)
		}
	}
	return count
}

// partsOfDeclaration are what a declaration has that rests on nothing of the others of it, as each type of a group.
func partsOfDeclaration(declaration ast.Decl) []ast.Node {
	group, ok := declaration.(*ast.GenDecl)
	if !ok || group.Tok == token.CONST {
		return []ast.Node{declaration} // a constant may have the value of the one before it
	}
	parts := make([]ast.Node, len(group.Specs))
	for i, each := range group.Specs {
		parts[i] = each
	}
	return parts
}

func (j *judge) errorsIn(node ast.Node) []types.Error {
	before := func(each types.Error, at token.Pos) int { return cmp.Compare(each.Pos, at) }
	first, _ := slices.BinarySearchFunc(j.errors, node.Pos(), before)
	after, _ := slices.BinarySearchFunc(j.errors, node.End(), before)
	return j.errors[first:after]
}

func (j *judge) isMistake(mistake types.Error, where surroundings, part ast.Node) bool {
	if isRecursion(mistake) {
		return true
	}
	if where.name != nil && j.isMissing(where, mistake.Msg) {
		return true
	}
	if isOfWhole(mistake, where) {
		return j.knowsAll(part)
	}
	return !slices.ContainsFunc(where.own, func(each ast.Node) bool { return !j.knowsAll(each) }) && (where.returns == nil || j.knowsAll(where.returns))
}

// isOfWhole says whether an error may come from any statement of its declaration: that a variable is not used, that a return is missing, since
// the check passes over a call of panic with an error in what it is given, or one that is in no part of its statement.
func isOfWhole(mistake types.Error, where surroundings) bool {
	return mistake.Soft || mistake.Msg == "missing return" ||
		!slices.ContainsFunc(where.own, func(each ast.Node) bool { return each.Pos() <= mistake.Pos && mistake.Pos < each.End() })
}

// isRecursion says whether an error is that a type is made of itself. Every name on the way was found, in the package itself, so
// nothing that was not read can make the error. The type is then of none that is known, as if it had not been read.
func isRecursion(mistake types.Error) bool {
	return strings.HasPrefix(mistake.Msg, "invalid recursive type")
}

// surroundings are what is around an error.
type surroundings struct {
	// statement is the innermost one around the error, and the whole declaration when there is none.
	statement ast.Node
	// own is what the statement has of its own, without the statements in it.
	own []ast.Node
	// returns is the type of the function that the statement returns from, nil for any other statement.
	returns *ast.FuncType
	// name is the one that has the error, nil when it is not in a name, and selector is what the name is a part of, if any.
	name     *ast.Ident
	selector *ast.SelectorExpr
}

func surroundingsOf(at token.Pos, declaration ast.Node) surroundings {
	found := surroundings{statement: declaration}
	ast.PreorderStack(declaration, nil, func(node ast.Node, around []ast.Node) bool {
		if at < node.Pos() || node.End() <= at {
			return false
		}
		switch node := node.(type) {
		case *ast.BlockStmt, *ast.CaseClause: // what is wrong in it depends on the statement that it is a part of
		case *ast.ReturnStmt:
			found.statement, found.returns = node, functionAround(around)
		case ast.Stmt:
			found.statement, found.returns = node, nil
		case *ast.Ident:
			found.name = node
			found.selector, _ = around[len(around)-1].(*ast.SelectorExpr)
		}
		return true
	})
	found.own = ownOf(found.statement)
	return found
}

// ownOf is what a statement or a declaration has of its own, without the statements in it, on which nothing of it rests.
func ownOf(node ast.Node) []ast.Node {
	var own []ast.Node
	add := func(isThere bool, part ast.Node) {
		if isThere {
			own = append(own, part)
		}
	}
	addCases := func(body *ast.BlockStmt) {
		for _, each := range body.List {
			for _, value := range each.(*ast.CaseClause).List {
				own = append(own, value)
			}
		}
	}
	switch node := node.(type) {
	case *ast.FuncDecl:
		add(node.Recv != nil, node.Recv)
		own = append(own, node.Type)
	case *ast.IfStmt:
		add(node.Init != nil, node.Init)
		own = append(own, node.Cond)
	case *ast.ForStmt:
		add(node.Init != nil, node.Init)
		add(node.Cond != nil, node.Cond)
		add(node.Post != nil, node.Post)
	case *ast.RangeStmt:
		add(node.Key != nil, node.Key)
		add(node.Value != nil, node.Value)
		own = append(own, node.X)
	case *ast.SwitchStmt:
		add(node.Init != nil, node.Init)
		add(node.Tag != nil, node.Tag)
		addCases(node.Body)
	case *ast.TypeSwitchStmt:
		add(node.Init != nil, node.Init)
		own = append(own, node.Assign)
		addCases(node.Body)
	default:
		own = append(own, node)
	}
	return own
}

// functionAround is the type of the innermost function.
func functionAround(around []ast.Node) *ast.FuncType {
	for _, node := range slices.Backward(around) {
		switch node := node.(type) {
		case *ast.FuncLit:
			return node.Type
		case *ast.FuncDecl:
			return node.Type
		}
	}
	return nil
}

// isUndeclared says whether an error is that no file, read or not, declares its name, which stands alone or is of a package of the project.
// No type is a part of that, so it is so whatever is in doubt around the name.
func (j *judge) isUndeclared(at surroundings, message string) bool {
	switch {
	case at.name == nil:
		return false
	case at.selector == nil:
		return isUndefined(message, at.name) && !j.mayBeDeclaredElsewhere(at.name)
	case at.selector.Sel != at.name:
		return false
	}
	qualifier, _ := at.selector.X.(*ast.Ident)
	imported, isOfPackage := j.info.Uses[qualifier].(*types.PkgName)
	if !isOfPackage {
		return false
	}
	of := j.byPath[imported.Imported().Path()]
	return of != nil && j.trusts(of.ImportPath) && !of.elsewhere.declares(at.name.Name)
}

// isMissing says whether an error is that its name is one that what should have it, which is known, does not offer. The check
// puts no other error in a name that follows a dot.
func (j *judge) isMissing(at surroundings, message string) bool {
	if at.selector == nil {
		return isUndefined(message, at.name)
	}
	if at.selector.Sel != at.name {
		return false // what is in front of another name may be a package that was not read: namesOfNoPackage tells it
	}
	if qualifier, ok := at.selector.X.(*ast.Ident); ok {
		if imported, ok := j.info.Uses[qualifier].(*types.PkgName); ok {
			return j.trusts(imported.Imported().Path())
		}
	}
	return j.knows(j.info.TypeOf(at.selector.X), membersFrom)
}

// knowsAll says whether everything that is named in a node is known.
func (j *judge) knowsAll(in ast.Node) bool {
	known := true
	ast.Inspect(in, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			qualifier, ok := node.X.(*ast.Ident)
			known = known && (!ok || j.info.Uses[qualifier] != nil)
		case *ast.Ident:
			known = known && j.knowsName(node)
		}
		return known
	})
	return known
}

// knowsName says whether what a name stands for is known. Where a constant is declared, its value is what the declaration
// gives, right or wrong.
func (j *judge) knowsName(name *ast.Ident) bool {
	if declared, ok := j.info.Defs[name].(*types.Const); ok {
		return j.knows(declared.Type(), partsOf)
	}
	if _, declares := j.info.Defs[name]; !declares && j.info.Uses[name] == nil {
		return !j.mayBeDeclaredElsewhere(name)
	}
	return j.knowsObject(j.info.ObjectOf(name))
}

// mayBeDeclaredElsewhere says whether a name that nothing in what was read declares may be of a file of the package that was not read, or of
// an import with a dot. It is a mistake in the code when it is not.
func (j *judge) mayBeDeclaredElsewhere(name *ast.Ident) bool {
	if j.ofErrors {
		return j.mayBeInFileNotRead(name) || j.pkg.inTests().declares(name.Name)
	}
	return !j.pkg.isWhole() || j.importsItsNames(j.fileOf(name).tree)
}

// mayBeInFileNotRead is mayBeDeclaredElsewhere for the errors of types, without the test files of the package.
func (j *judge) mayBeInFileNotRead(name *ast.Ident) bool {
	return j.pkg.elsewhere.declares(name.Name) || name.IsExported() && j.mayBeOfADot(name)
}

func (j *judge) knowsObject(object types.Object) bool {
	switch object := object.(type) {
	case nil, *types.Builtin, *types.Label:
		return true
	case *types.PkgName:
		return j.trusts(object.Imported().Path())
	case *types.Const:
		return !j.unsureConstants[object] && j.isOfTrusted(object) && j.knows(object.Type(), partsOf)
	default:
		return j.isOfTrusted(object) && j.knows(object.Type(), partsOf)
	}
}

// isOfTrusted says whether Go itself or a trusted package declares an object.
func (j *judge) isOfTrusted(object types.Object) bool {
	return object.Pkg() == nil || j.trusts(object.Pkg().Path())
}

// trusts is isTrusted for the package that is looked at, and for its errors also of a package with files that are known by their names.
func (j *judge) trusts(importPath string) bool {
	if pkg := j.byPath[importPath]; j.ofErrors && pkg != nil {
		return pkg.isKnownByNames() && pkg.Module == j.pkg.Module
	}
	return j.isTrusted(importPath, j.pkg)
}

// isTrusted says whether a package was read whole and in the version that another uses, which is certain only inside one
// module: a go.mod may ask for another version of a module than the one that is in the project.
func (r *reader) isTrusted(importPath string, by *unit) bool {
	if importPath == types.Unsafe.Path() {
		return true
	}
	pkg, ok := r.byPath[importPath]
	return ok && pkg.isWhole() && pkg.Module == by.Module
}

// isWhole says whether all that a package declares for the platform of the analysis was read.
func (p *unit) isWhole() bool { return !p.lacksFiles && len(p.unparsed) == 0 && len(p.shortened) == 0 }

// isKnownByNames says whether all that a package declares was read, or at least the names of it.
func (p *unit) isKnownByNames() bool {
	return !p.elsewhere.isUnknown && len(p.unparsed) == 0 && len(p.shortened) == 0
}

// knows says whether a type is known, with those that it leads to.
func (j *judge) knows(of types.Type, leadsTo func(types.Type) []types.Type) bool {
	return !j.leadsTo(of, leadsTo, func(each types.Type) bool { return !j.knowsAlone(each) })
}

// leadsTo says whether a type, or one of those that it leads to, is such a one.
func (j *judge) leadsTo(of types.Type, leadsTo func(types.Type) []types.Type, isOne func(types.Type) bool) bool {
	seen := map[types.Type]bool{}
	left := []types.Type{of}
	for len(left) > 0 {
		next := types.Unalias(left[0])
		left = left[1:]
		if next == nil || seen[next] {
			continue
		}
		seen[next] = true
		if isOne(next) {
			return true
		}
		left = append(left, leadsTo(next)...)
	}
	return false
}

// knowsAlone says whether a type is known, whatever it leads to.
func (j *judge) knowsAlone(of types.Type) bool {
	switch of := of.(type) {
	case *types.Basic:
		return of.Kind() != types.Invalid
	case *types.Named:
		return j.isOfTrusted(of.Obj())
	case *types.Array:
		return !j.unsureArrays[of]
	default:
		return true
	}
}

// partsOf are the types that a type is made of.
func partsOf(of types.Type) []types.Type {
	switch of := of.(type) {
	case *types.Map:
		return []types.Type{of.Key(), of.Elem()}
	case interface{ Elem() types.Type }: // a pointer, a slice, an array or a channel
		return []types.Type{of.Elem()}
	case *types.Named:
		origin := of.Origin()
		return slices.Concat(slices.Collect(of.TypeArgs().Types()), limitsOf(origin.TypeParams()),
			[]types.Type{origin.Underlying()})
	case *types.Struct:
		return typesOf(of.Fields())
	case *types.Interface:
		return append(typesOf(of.ExplicitMethods()), slices.Collect(of.EmbeddedTypes())...)
	case *types.Signature:
		return slices.Concat(typesOf(of.Params().Variables()), typesOf(of.Results().Variables()), limitsOf(of.TypeParams()))
	case *types.TypeParam:
		return []types.Type{of.Constraint()}
	case *types.Union:
		return termsOf(of)
	default:
		return nil
	}
}

// membersFrom are the types that give their fields and methods to a type.
func membersFrom(of types.Type) []types.Type {
	switch of := of.(type) {
	case *types.Pointer:
		return []types.Type{of.Elem()}
	case *types.Named:
		return []types.Type{of.Underlying()}
	case *types.Struct:
		var embedded []types.Type
		for field := range of.Fields() {
			if field.Embedded() {
				embedded = append(embedded, field.Type())
			}
		}
		return embedded
	case *types.Interface:
		return slices.Collect(of.EmbeddedTypes())
	case *types.TypeParam:
		return []types.Type{of.Constraint()}
	default:
		return nil
	}
}

func typesOf[O types.Object](objects iter.Seq[O]) []types.Type {
	var parts []types.Type
	for each := range objects {
		parts = append(parts, each.Type())
	}
	return parts
}

// limitsOf are the constraints of the type parameters.
func limitsOf(parameters *types.TypeParamList) []types.Type {
	var limits []types.Type
	for each := range parameters.TypeParams() {
		limits = append(limits, each.Constraint())
	}
	return limits
}

func termsOf(union *types.Union) []types.Type {
	var terms []types.Type
	for each := range union.Terms() {
		terms = append(terms, each.Type())
	}
	return terms
}
