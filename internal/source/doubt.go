package source

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// An error of types fails a gate, so it is only of the code itself when nothing that was not read can explain it. What follows finds what
// may: the names that the files of a package that were not read declare, for whatever system, tag or Go these are, and what rests on them.

// elsewhere are the names that the files of a package that were not read declare.
type elsewhere struct {
	// names are of what they declare, each with the signatures that it has as a function in them and an empty one for anything else.
	names map[string][]string
	// methods are those that they give to each type, by its name, in the same way.
	methods map[string]map[string][]string
	// isUnknown says that one of the files could not be read for it, so any name may be in it.
	isUnknown bool
	// isOfCgo says that a file of the package, read or not, imports C: cgo then writes one more file for the build.
	isOfCgo bool
}

// declares says whether they may declare a name.
func (e *elsewhere) declares(name string) bool {
	return e.isUnknown || len(e.names[name]) > 0 || e.isOfCgo && isOfCgo(name)
}

// mayChange says whether they may give another meaning to what was read with a name: a function with the same signature in all of them is
// the same to whoever calls it.
func (e *elsewhere) mayChange(name, signature string) bool {
	return e.declares(name) && (e.isUnknown || len(e.names[name]) == 0 || areOthers(e.names[name], signature))
}

// areOthers says whether one of the signatures is not this one.
func areOthers(signatures []string, than string) bool {
	return slices.ContainsFunc(signatures, func(each string) bool { return each == "" || each != than })
}

// isOfCgo says whether a name is one of those that cgo gives to what it makes, as _Ctype_int, _Cfunc_free and _cgoCheckPointer.
func isOfCgo(name string) bool {
	return strings.HasPrefix(name, "_C") || strings.HasPrefix(name, "_cgo")
}

func importsC(tree *ast.File) bool {
	return slices.ContainsFunc(tree.Imports, func(each *ast.ImportSpec) bool { return each.Path.Value == `"C"` })
}

// elsewhereIn reads the declarations of these files of a directory. What swig writes in a build for the files of its own there is not known.
func elsewhereIn(directory, name string, files []string) *elsewhere {
	found := declaredIn(files, name)
	entries, _ := os.ReadDir(directory) // a directory that cannot be read has no package
	found.isUnknown = found.isUnknown || slices.ContainsFunc(entries, func(each os.DirEntry) bool {
		return slices.Contains([]string{".swig", ".swigcxx"}, filepath.Ext(each.Name()))
	})
	return found
}

// declaredIn reads the declarations of those of these files that are of the package with this name.
func declaredIn(files []string, name string) *elsewhere {
	found := &elsewhere{names: map[string][]string{}, methods: map[string]map[string][]string{}}
	for _, file := range files {
		tree, err := parseFile(token.NewFileSet(), file, parser.SkipObjectResolution)
		if err != nil {
			found.isUnknown = true
			continue
		}
		if tree.Name.Name != name {
			continue
		}
		found.isOfCgo = found.isOfCgo || importsC(tree)
		for _, declaration := range tree.Decls {
			found.add(declaration, tree)
		}
	}
	return found
}

func (e *elsewhere) add(declaration ast.Decl, in *ast.File) {
	if function, ok := declaration.(*ast.FuncDecl); ok {
		name, signature := function.Name.Name, signatureOf(function, in)
		if function.Recv == nil {
			e.names[name] = append(e.names[name], signature)
			return
		}
		holder := ownerOf(receiverIn(function))
		if e.methods[holder] == nil {
			e.methods[holder] = map[string][]string{}
		}
		e.methods[holder][name] = append(e.methods[holder][name], signature)
		return
	}
	group, ok := declaration.(*ast.GenDecl)
	if !ok {
		return
	}
	for _, each := range group.Specs {
		switch spec := each.(type) {
		case *ast.TypeSpec:
			e.names[spec.Name.Name] = append(e.names[spec.Name.Name], "")
		case *ast.ValueSpec:
			for _, name := range spec.Names {
				if name.Name != "_" {
					e.names[name.Name] = append(e.names[name.Name], "")
				}
			}
		}
	}
}

// signatureOf is the text of what a function takes and gives, with the packages that it names and without the names of its parameters. Of a
// method it says whether a pointer has it alone.
func signatureOf(function *ast.FuncDecl, in *ast.File) string {
	text := &strings.Builder{}
	write := func(fields *ast.FieldList) {
		if fields == nil {
			return
		}
		for _, field := range fields.List {
			for range max(1, len(field.Names)) {
				text.WriteString(types.ExprString(field.Type) + ",")
			}
		}
	}
	if receiver := receiverIn(function); receiver != nil {
		_, isOfPointer := ast.Unparen(receiver).(*ast.StarExpr)
		fmt.Fprintf(text, "%t", isOfPointer)
	}
	for _, each := range []*ast.FieldList{function.Type.TypeParams, function.Type.Params, function.Type.Results} {
		text.WriteString("(")
		write(each)
		text.WriteString(")")
	}
	ast.Inspect(function.Type, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if qualifier, ok := selector.X.(*ast.Ident); ok {
				text.WriteString(" " + importedAs(qualifier.Name, in))
			}
		}
		return true
	})
	return text.String()
}

// receiverIn is the type that a method is written for, nil for a function and for a method that has parentheses with nothing in them.
func receiverIn(function *ast.FuncDecl) ast.Expr {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return nil
	}
	return function.Recv.List[0].Type
}

// importedAs is the path of the import that gives this name to a package, as far as the text of the file tells it.
func importedAs(name string, in *ast.File) string {
	for _, each := range in.Imports {
		if path := pathIn(each); each.Name != nil && each.Name.Name == name || each.Name == nil && nameByPath(path) == name {
			return path
		}
	}
	return ""
}

// based is a declaration at the top level of a package, with what its type or its value comes from. The body of a function is no such part.
type based struct {
	names []*ast.Ident
	on    []ast.Node
	// signature is that of a function, and holder the name of the type that it is a method of, if any.
	signature, holder string
}

func basedIn(file *ast.File) []based {
	var found []based
	for _, declaration := range file.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok {
			one := based{names: []*ast.Ident{function.Name}, on: []ast.Node{function.Type}, signature: signatureOf(function, file)}
			one.holder = ownerOf(receiverIn(function))
			found = append(found, one)
			continue
		}
		found = append(found, basedInGroup(declaration)...)
	}
	return found
}

// basedInGroup are the declarations of a group of types, of constants or of variables, and none of anything else.
func basedInGroup(declaration ast.Decl) []based {
	group, ok := declaration.(*ast.GenDecl)
	if !ok {
		return nil
	}
	var found []based
	var before []ast.Node // of the constant before, for one that has nothing of its own
	for _, each := range group.Specs {
		switch spec := each.(type) {
		case *ast.TypeSpec:
			found = append(found, based{names: []*ast.Ident{spec.Name}, on: []ast.Node{spec}})
		case *ast.ValueSpec:
			if spec.Type != nil && group.Tok == token.VAR {
				before = []ast.Node{spec.Type}
			} else if spec.Type != nil || len(spec.Values) > 0 {
				before = []ast.Node{spec}
			}
			found = append(found, based{names: spec.Names, on: before})
		}
	}
	return found
}

// findDoubtful keeps what a package declares at its top level and may be otherwise with what was not read. Each may rest on another that is
// declared after it, so it looks again until it finds no more.
func (r *reader) findDoubtful(pkg *unit, checked checked) {
	j := &judge{reader: r, pkg: pkg, checked: checked, ofErrors: true}
	var left []based
	for _, file := range checked.files {
		left = append(left, basedIn(file.tree)...)
	}
	read := map[[2]string]string{} // the signatures of the methods
	for _, each := range left {
		if each.holder != "" {
			read[[2]string{each.holder, each.names[0].Name}] = each.signature
		}
	}
	for holder, methods := range pkg.elsewhere.methods {
		for name, signatures := range methods {
			if areOthers(signatures, read[[2]string{holder, name}]) {
				r.addUnsureMethod(pkg, holder, name)
			}
		}
	}
	for before := len(left) + 1; len(left) < before; {
		before = len(left)
		left = slices.DeleteFunc(left, func(each based) bool {
			isDoubtful := slices.ContainsFunc(each.on, j.restsOnDoubt) ||
				areOthers(pkg.elsewhere.methods[each.holder][each.names[0].Name], each.signature) || slices.ContainsFunc(each.names, func(name *ast.Ident) bool {
				return each.holder == "" && pkg.elsewhere.mayChange(name.Name, each.signature)
			})
			if isDoubtful {
				for _, name := range each.names {
					r.doubtful[j.info.ObjectOf(name)] = true
				}
			}
			if isDoubtful && each.holder != "" {
				r.addUnsureMethod(pkg, each.holder, each.names[0].Name)
			}
			return isDoubtful
		})
	}
}

// addUnsureMethod keeps that a type of the package may have this method, or have it otherwise, with what was not read.
func (r *reader) addUnsureMethod(pkg *unit, holder, method string) {
	named, _ := pkg.types.Scope().Lookup(holder).(*types.TypeName)
	if named == nil {
		return // the type itself was not found
	}
	if behind, ok := types.Unalias(named.Type()).(*types.Named); ok {
		named = behind.Obj()
	}
	if r.unsureMethods[named] == nil {
		r.unsureMethods[named] = map[string]bool{}
	}
	r.unsureMethods[named][method] = true
}

// methodInError is what the check says of a method that a type has not, or has otherwise than an interface asks for.
var methodInError = regexp.MustCompile(`\bmethod ([\pL_][\pL\pN_]*)`)

// isOfUnsureMethod says whether an error is that a type has not a method, or not as an interface asks for it, which what was not read may give
// to a type of the statement. A type with such a method is what it is for all the rest.
func (j *judge) isOfUnsureMethod(mistake types.Error, where surroundings) bool {
	return j.isOfMethod(mistake, where, func(of *types.TypeName, method string) bool { return j.unsureMethods[of][method] }) || j.isOfMethodOfTests(mistake, where)
}

func (j *judge) isOfMethodOfTests(mistake types.Error, where surroundings) bool {
	return j.isOfMethod(mistake, where, func(of *types.TypeName, method string) bool {
		return of.Pkg() == j.pkg.types && len(j.pkg.inTests().methods[of.Name()][method]) > 0
	})
}

// isOfTests says whether an error is that the code uses what only the test files of its package declare.
func (j *judge) isOfTests(where surroundings, mistake types.Error) bool {
	if where.name != nil && where.selector == nil && isUndefined(mistake.Msg, where.name) {
		return !j.mayBeInFileNotRead(where.name) && len(j.pkg.inTests().names[where.name.Name]) > 0
	}
	return j.isOfMethodOfTests(mistake, where)
}

// isOfMethod says whether an error is that a type of the statement has not a method, or not as an interface asks for it, and it is such a one.
func (j *judge) isOfMethod(mistake types.Error, where surroundings, isSuch func(of *types.TypeName, method string) bool) bool {
	said := methodInError.FindStringSubmatch(mistake.Msg)
	if said == nil {
		return false
	}
	mayHaveIt := func(of types.Type) bool {
		return j.leadsTo(of, membersFrom, func(of types.Type) bool {
			named, ok := of.(*types.Named)
			return ok && isSuch(named.Obj(), said[1])
		})
	}
	isIn := false
	look := func(node ast.Node) bool {
		if written, ok := node.(ast.Expr); ok {
			isIn = isIn || mayHaveIt(j.info.TypeOf(written))
		}
		return !isIn
	}
	for _, each := range where.own {
		ast.Inspect(each, look)
	}
	if where.returns != nil {
		ast.Inspect(where.returns, look)
	}
	return isIn
}

// restsOnDoubt says whether something that is named in a node may be otherwise with what was not read: it is doubtful, or it is of a package
// of the project whose version here may not be the one that is used, or it was not found and a file that was not read declares it.
func (j *judge) restsOnDoubt(node ast.Node) bool {
	isIn := false
	ast.Inspect(node, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			if from, ok := node.X.(*ast.Ident); ok {
				switch object := j.info.Uses[from].(type) {
				case nil:
				case *types.PkgName:
					of := j.byPath[object.Imported().Path()]
					isIn = isIn || of != nil && j.info.Uses[node.Sel] == nil && of.elsewhere.declares(node.Sel.Name)
				default:
					isIn = isIn || object.Parent() == types.Universe && len(j.importsWithNoKnownName(j.fileOf(from).tree)) > 0
				}
			}
			isIn = isIn || j.restsOnDoubt(node.X) || j.info.ObjectOf(node.Sel) != nil && j.isDoubtful(node.Sel)
			return false // a name after a dot that was not found is one of what is before it
		case *ast.FuncLit:
			isIn = isIn || j.restsOnDoubt(node.Type)
			return false // what it does is no part of what it is
		case *ast.Ident:
			isIn = isIn || j.isDoubtful(node)
		}
		return !isIn
	})
	return isIn
}

// restsOnDoubtWithin asks restsOnDoubt also of what the functions that are written in a node do.
func (j *judge) restsOnDoubtWithin(node ast.Node) bool {
	isIn := j.restsOnDoubt(node)
	ast.Inspect(node, func(node ast.Node) bool {
		if function, ok := node.(*ast.FuncLit); ok {
			isIn = isIn || j.restsOnDoubt(function.Body)
		}
		return !isIn
	})
	return isIn
}

// isInDoubt says whether what was not read may explain an error: something that its statement names may be otherwise with it. What else a
// function has is no part of the error, but for one of the whole function.
func (j *judge) isInDoubt(mistake types.Error, where surroundings, part ast.Node) bool {
	if isOfWhole(mistake, where) {
		return j.restsOnDoubtWithin(part)
	}
	return slices.ContainsFunc(where.own, j.restsOnDoubt) || where.returns != nil && j.restsOnDoubt(where.returns) || j.isOfUnsureMethod(mistake, where)
}

// local is what a part of a function declares, with what its type or its value comes from.
type local struct {
	objects []types.Object
	on      []ast.Node
}

// findDoubtfulIn is findDoubtful for what is declared inside of a declaration.
func (j *judge) findDoubtfulIn(declaration ast.Node) {
	left := j.localsIn(declaration)
	for before := len(left) + 1; len(left) < before; {
		before = len(left)
		left = slices.DeleteFunc(left, func(each local) bool {
			isDoubtful := slices.ContainsFunc(each.on, j.restsOnDoubt)
			if isDoubtful {
				for _, object := range each.objects {
					j.doubtful[object] = true
				}
			}
			return isDoubtful
		})
	}
}

func (j *judge) localsIn(declaration ast.Node) []local {
	var found []local
	add := func(names []*ast.Ident, on ...ast.Node) {
		one := local{on: on}
		for _, name := range names {
			if object := j.info.Defs[name]; object != nil {
				one.objects = append(one.objects, object)
			}
		}
		if len(one.objects) > 0 {
			found = append(found, one)
		}
	}
	ast.Inspect(declaration, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncDecl:
			if node.Recv != nil {
				for _, each := range node.Recv.List {
					add(each.Names, each.Type)
				}
			}
		case *ast.FuncType:
			for _, fields := range []*ast.FieldList{node.TypeParams, node.Params, node.Results} {
				if fields != nil {
					for _, each := range fields.List {
						add(each.Names, each.Type)
					}
				}
			}
		case *ast.AssignStmt:
			for i, each := range node.Lhs {
				if len(node.Lhs) == len(node.Rhs) {
					add(identifiers(each), node.Rhs[i])
				} else {
					add(identifiers(each), node.Rhs[0])
				}
			}
		case *ast.RangeStmt:
			add(identifiers(node.Key, node.Value), node.X)
		case *ast.DeclStmt:
			for _, each := range basedInGroup(node.Decl) {
				add(each.names, each.on...)
			}
		case *ast.TypeSwitchStmt:
			for _, each := range node.Body.List {
				one := local{on: []ast.Node{node.Assign}}
				if object := j.info.Implicits[each]; object != nil {
					one.objects = append(one.objects, object)
				}
				for _, of := range each.(*ast.CaseClause).List {
					one.on = append(one.on, of)
				}
				found = append(found, one)
			}
		}
		return true
	})
	return found
}

// importsWithNoKnownName are those of a file whose name nobody knows here: only a package tells its own, and these were not read, or maybe not
// in the version that is used, but for one of Go itself. Any name before a dot may be that of one, also a name that Go itself declares.
func (j *judge) importsWithNoKnownName(tree *ast.File) []*imported {
	return slices.DeleteFunc(j.importsOf(tree, j.pkg), func(each *imported) bool {
		pkg := j.byPath[each.path]
		return each.at.Name != nil || pkg != nil && pkg.Module == j.pkg.Module || pkg == nil && IsStandard(each.written)
	})
}

// mayBeOfADot says whether an import with a dot of the file may give an exported name.
func (j *judge) mayBeOfADot(name *ast.Ident) bool {
	return slices.ContainsFunc(j.importsOf(j.fileOf(name).tree, j.pkg), func(each *imported) bool {
		pkg := j.byPath[each.path]
		return each.name == dot && (pkg == nil || !j.trusts(each.path) || pkg.elsewhere.declares(name.Name))
	})
}

func (j *judge) isDoubtful(name *ast.Ident) bool {
	object := j.info.Uses[name] // before what the name declares, as an embedded field does both
	if object == nil {
		object = j.info.Defs[name]
		if field, ok := object.(*types.Var); ok && field.Embedded() {
			object = nil // it is the name of a type that was not found
		}
	}
	switch {
	case object == nil:
		return j.mayBeDeclaredElsewhere(name)
	case object.Parent() == types.Universe:
		return j.pkg.elsewhere.declares(name.Name)
	case object.Pkg() == nil: // as the method of the type error
		return false
	default:
		of := j.byPath[object.Pkg().Path()]
		return j.doubtful[object] || of != nil && of != j.pkg && !j.trusts(of.ImportPath)
	}
}
