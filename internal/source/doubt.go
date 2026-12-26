package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// An error of types fails a gate, so it is only of the code itself when nothing that was not read can explain it. What follows finds what
// may: the names that the files of a package that were not read declare, for whatever system, tag or Go these are, and what rests on them.

// elsewhere are the names that the files of a package that were not read declare.
type elsewhere struct {
	// names are of what they declare, and holders the types that they give a method to.
	names, holders map[string]bool
	// isUnknown says that one of the files could not be read for it, so any name may be in it.
	isUnknown bool
	// isOfCgo says that a file of the package, read or not, imports C: cgo then writes one more file for the build.
	isOfCgo bool
}

// declares says whether they may give another meaning to a name.
func (e *elsewhere) declares(name string) bool {
	return e.isUnknown || e.names[name] || e.isOfCgo && isOfCgo(name)
}

// isOfCgo says whether a name is one of those that cgo gives to what it makes, as _Ctype_int, _Cfunc_free and _cgoCheckPointer.
func isOfCgo(name string) bool {
	return strings.HasPrefix(name, "_C") || strings.HasPrefix(name, "_cgo")
}

func importsC(tree *ast.File) bool {
	return slices.ContainsFunc(tree.Imports, func(each *ast.ImportSpec) bool { return each.Path.Value == `"C"` })
}

// elsewhereIn reads the declarations of these files of a directory. What swig writes in a build for the files of its own there is not known.
func elsewhereIn(directory string, files []string) *elsewhere {
	found := &elsewhere{names: map[string]bool{}, holders: map[string]bool{}}
	entries, _ := os.ReadDir(directory) // a directory that cannot be read has no package
	found.isUnknown = slices.ContainsFunc(entries, func(each os.DirEntry) bool {
		return slices.Contains([]string{".swig", ".swigcxx"}, filepath.Ext(each.Name()))
	})
	for _, file := range files {
		tree, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			found.isUnknown = true
			continue
		}
		found.isOfCgo = found.isOfCgo || importsC(tree)
		for _, declaration := range tree.Decls {
			found.add(declaration)
		}
	}
	return found
}

func (e *elsewhere) add(declaration ast.Decl) {
	if function, ok := declaration.(*ast.FuncDecl); ok {
		if function.Recv == nil {
			e.names[function.Name.Name] = true
			return
		}
		for _, each := range function.Recv.List {
			if holder := receiverName(each.Type); holder != nil {
				e.holders[holder.Name] = true
			}
		}
		return
	}
	group, ok := declaration.(*ast.GenDecl)
	if !ok {
		return
	}
	for _, each := range group.Specs {
		switch spec := each.(type) {
		case *ast.TypeSpec:
			e.names[spec.Name.Name] = true
		case *ast.ValueSpec:
			for _, name := range spec.Names {
				if name.Name != "_" {
					e.names[name.Name] = true
				}
			}
		}
	}
}

// receiverName is the name of the type that a method is of, nil for a receiver that Go refuses.
func receiverName(receiver ast.Expr) *ast.Ident {
	for {
		switch of := receiver.(type) {
		case *ast.ParenExpr:
			receiver = of.X
		case *ast.StarExpr:
			receiver = of.X
		case *ast.IndexExpr:
			receiver = of.X
		case *ast.IndexListExpr:
			receiver = of.X
		case *ast.Ident:
			return of
		default:
			return nil
		}
	}
}

// based is a declaration at the top level of a package, with what its type or its value comes from. The body of a function is no such part.
type based struct {
	names []*ast.Ident
	on    []ast.Node
}

func basedIn(file *ast.File) []based {
	var found []based
	for _, declaration := range file.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok {
			one := based{names: []*ast.Ident{function.Name}, on: []ast.Node{function.Type}}
			if function.Recv != nil {
				// What a method takes and gives decides which interfaces its type has.
				for _, each := range function.Recv.List {
					one.names = append(one.names, receiverName(each.Type))
				}
			}
			found = append(found, one)
			continue
		}
		group, ok := declaration.(*ast.GenDecl)
		if !ok {
			continue // it did not parse
		}
		var before []ast.Node // of the constant before, for one that has nothing of its own
		for _, each := range group.Specs {
			switch spec := each.(type) {
			case *ast.TypeSpec:
				found = append(found, based{[]*ast.Ident{spec.Name}, []ast.Node{spec}})
			case *ast.ValueSpec:
				if spec.Type != nil && group.Tok == token.VAR {
					before = []ast.Node{spec.Type}
				} else if spec.Type != nil || len(spec.Values) > 0 {
					before = []ast.Node{spec}
				}
				found = append(found, based{spec.Names, before})
			}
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
	for before := len(left) + 1; len(left) < before; {
		before = len(left)
		left = slices.DeleteFunc(left, func(each based) bool {
			isDoubtful := slices.ContainsFunc(each.names, func(name *ast.Ident) bool {
				return name != nil && (pkg.elsewhere.declares(name.Name) || pkg.elsewhere.holders[name.Name])
			}) || slices.ContainsFunc(each.on, j.restsOnDoubt)
			if isDoubtful {
				for _, name := range each.names {
					if name != nil {
						r.doubtful[j.info.ObjectOf(name)] = true
					}
				}
			}
			return isDoubtful
		})
	}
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
					isIn = isIn || of != nil && of.elsewhere.declares(node.Sel.Name)
				default:
					isIn = isIn || object.Parent() == types.Universe && len(j.importsWithNoKnownName(j.fileOf(from).tree)) > 0
				}
			}
			isIn = isIn || j.restsOnDoubt(node.X) || j.info.ObjectOf(node.Sel) != nil && j.isDoubtful(node.Sel)
			return false // a name after a dot that was not found is one of what is before it
		case *ast.Ident:
			isIn = isIn || j.isDoubtful(node)
		}
		return !isIn
	})
	return isIn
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
