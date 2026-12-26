package source

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Known is what the reading of a project tells of the names that a file has from elsewhere. The one with no value knows nothing.
type Known struct {
	// Own is the import path of the package of the file, and Packages are those of the project by theirs.
	Own      string
	Packages map[string]KnownPackage
	// Absent gives the import path that stands in the texts for a package that is not one of those, nil when it is the one of the file.
	Absent func(importPath string) string
}

// KnownPackage is a package of the project as another file names it.
type KnownPackage struct {
	Name string
	// As is the import path that stands for the package in the texts, which is another one when its module changed its path.
	As string
	// Constants are the values that are known, also of those that are not exported.
	Constants map[string]constant.Value
}

// Knowing is the same with what the reading of the project tells.
func (a Around) Knowing(known Known) Around {
	a.known = known
	return a
}

// WithLengths is the same for one file, with the formulas of the lengths of its arrays that are not known, and the numbers of those that
// are, which rest on more than the file has.
func (a Around) WithLengths(lengths, numbers map[int]string) Around {
	a.lengths, a.numbers = lengths, numbers
	return a
}

// Import gives the package that a file imports, for its check: only the name, by the reading or by the path, and the constants.
func (k Known) Import(importPath string) (*types.Package, error) {
	name := nameByPath(importPath)
	if known, isOfProject := k.Packages[importPath]; isOfProject {
		name = known.Name
	}
	made := types.NewPackage(importPath, name)
	k.declareIn(made, importPath)
	made.MarkComplete()
	return made, nil
}

// declareIn gives a package its constants.
func (k Known) declareIn(pkg *types.Package, importPath string) {
	untyped := map[constant.Kind]types.BasicKind{constant.Int: types.UntypedInt, constant.String: types.UntypedString}
	for name, value := range k.Packages[importPath].Constants {
		if kind, ok := untyped[value.Kind()]; ok { // the others are in the length of no array that people write
			pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, name, types.Typ[kind], value))
		}
	}
}

// inTexts is an import path as the texts have it, which no name of Go is like.
func (k Known) inTexts(importPath string) string {
	if known, isOfProject := k.Packages[importPath]; isOfProject {
		importPath = known.As
	} else if k.Absent != nil {
		importPath = k.Absent(importPath)
	}
	return strconv.Quote(importPath)
}

// ofPackage is before a name of Go that the package gives to something of its own.
const ofPackage = `"".`

// withoutPackage is a name without what the texts have before it.
func withoutPackage(name string) string { return name[strings.LastIndex(name, ".")+1:] }

// meaning is what the names of a file stand for, as far as the file and what is known tell it.
type meaning struct {
	Around
	*types.Info
	tree *ast.File
	pkg  *types.Package
}

// nameWhole writes in the names of a file which package each is of, so that two texts are the same only when they name the same
// things: "t" is then the import path of what the file imports by it. It gives the length of each array that is known.
func (a Around) nameWhole(files *token.FileSet, tree *ast.File) map[*ast.ArrayType]string {
	noInfo := func() *types.Info {
		return &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
	}
	var m meaning
	checkShortened([]*ast.File{tree}, func(trees []*ast.File) (isEnded bool) {
		m = meaning{a, noInfo(), tree, types.NewPackage(a.known.Own, tree.Name.Name)}
		a.known.declareIn(m.pkg, a.known.Own)
		return checkerWith(types.Config{Importer: a.known, FakeImportC: true, Error: func(error) {}}).ends(func(config *types.Config) {
			_ = types.NewChecker(config, files, m.pkg, m.Info).Files(trees) // what is in the other files is an error
		})
	})

	lengths := map[*ast.ArrayType]string{}
	ast.Inspect(tree, func(node ast.Node) bool {
		if array, ok := node.(*ast.ArrayType); ok && array.Len != nil && !isCounted(array) {
			if _, isChecked := m.Types[array.Len]; !isChecked {
				found := noInfo()
				isEnded := new(checker).ends(func(*types.Config) {
					_ = types.CheckExpr(files, m.pkg, array.Len.Pos(), array.Len, found) // a length that is not known is an error
				})
				if isEnded {
					maps.Copy(m.Uses, found.Uses)
					maps.Copy(m.Types, found.Types)
				}
			}
			if length := m.Types[array.Len].Value; length != nil {
				lengths[array] = length.ExactString()
			}
		}
		return true
	})
	m.namePackages()
	m.nameAlone()
	return lengths
}

// declaresAny has the names of all that the files declare, but for the methods.
func (n names) declaresAny() map[string]bool {
	all := map[string]bool{}
	for name := range n.declared {
		all[name] = true
	}
	return all
}

// isEmbedded says whether an object is a field that has its name from its type.
func isEmbedded(object types.Object) bool {
	field, ok := object.(*types.Var)
	return ok && field.Embedded()
}

// namePackages gives each name of a package its import path, or every one that may be its own.
func (m meaning) namePackages() {
	sure, dotted, untold := map[string]string{}, []string(nil), []string(nil)
	for _, spec := range m.tree.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		known, isOfProject := m.known.Packages[importPath]
		switch {
		case err != nil:
		case spec.Name != nil && spec.Name.Name == dot:
			dotted = append(dotted, importPath)
		case spec.Name != nil:
			sure[spec.Name.Name] = importPath
		case isOfProject:
			sure[known.Name] = importPath
		default:
			untold = append(untold, importPath)
		}
	}
	names, before := map[string]bool{}, map[string][]*ast.Ident{}
	ast.Inspect(m.tree, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if name, ok := selector.X.(*ast.Ident); ok {
				_, isPackage := m.meaningOf(name).(*types.PkgName)
				if importPath, isSure := sure[name.Name]; isPackage && isSure {
					name.Name = m.known.inTexts(importPath)
				} else if isPackage || m.isUnknown(name) {
					names[name.Name] = true
					before[name.Name] = append(before[name.Name], name)
				}
			}
		}
		return true
	})
	giving := giversOfNames(names, untold)
	for name, all := range before {
		if from := giving.of(name); len(from) > 0 {
			if giving.mayBeOfNone(name) && ast.IsExported(name) { // and is then a name of the package itself or of a dot
				from = slices.Concat(from, dotted)
			}
			text := m.known.anyOf(from)
			if !giving.isToldApart(name) {
				text += "." + name
			}
			for _, each := range all {
				each.Name = text
			}
		}
	}
}

// anyOf writes that a name is of one of these packages, empty for none.
func (k Known) anyOf(importPaths []string) string {
	var all []string
	for _, each := range importPaths {
		all = append(all, k.inTexts(each))
	}
	slices.Sort(all)
	return strings.Join(all, " or ")
}

// meaningOf is what a name stands for. The check leaves out what is written of a type that it does not know, as the "T" of a
// "kit.List[T]" from outside: there the place of the name tells.
func (m meaning) meaningOf(name *ast.Ident) types.Object {
	if used := m.Uses[name]; used != nil || m.Defs[name] != nil {
		return used
	}
	scope := m.pkg.Scope().Innermost(name.Pos())
	if scope == nil {
		return nil
	}
	_, found := scope.LookupParent(name.Name, name.Pos())
	return found
}

// isUnknown says that nothing in the package that was read declares a name.
func (m meaning) isUnknown(name *ast.Ident) bool {
	return m.meaningOf(name) == nil && (m.Defs[name] == nil || isEmbedded(m.Defs[name])) && !m.own[name.Name]
}

// nameAlone does it for the names that stand alone: those of an import with a dot, and those of Go that the package has given to
// something of its own.
func (m meaning) nameAlone() {
	var dotted []string
	for _, spec := range m.tree.Imports {
		if importPath, err := strconv.Unquote(spec.Path.Value); err == nil && spec.Name != nil && spec.Name.Name == dot {
			dotted = append(dotted, importPath)
		}
	}
	giving := m.known.anyOf(dotted)
	receivers := receiversIn(m.tree)
	ast.PreorderStack(m.tree, nil, func(node ast.Node, around []ast.Node) bool {
		name, ok := node.(*ast.Ident)
		if !ok || receivers[name] || isPartOf(name, around) {
			return true
		}
		switch object := m.meaningOf(name); {
		case object == nil:
			if giving != "" && name.IsExported() && m.isUnknown(name) {
				name.Name = giving + "." + name.Name
			}
		case object.Parent() == types.Universe && m.own[name.Name], object.Parent() == m.pkg.Scope() && types.Universe.Lookup(name.Name) != nil:
			name.Name = ofPackage + name.Name
		case object.Pkg() != nil && object.Pkg() != m.pkg && object.Parent() == object.Pkg().Scope():
			name.Name = m.known.inTexts(object.Pkg().Path()) + "." + name.Name
		}
		return true
	})
}

// isPartOf says that a name is one of what stands before it, the one of a field or a key that may be a field. The key of a literal that is
// written with the type of an array, of a slice or of a map is a value.
func isPartOf(name *ast.Ident, around []ast.Node) bool {
	switch parent := around[len(around)-1].(type) {
	case *ast.SelectorExpr:
		return parent.Sel == name
	case *ast.KeyValueExpr:
		literal, isLiteral := around[len(around)-2].(*ast.CompositeLit)
		return parent.Key == name && (!isLiteral || !isOfValues(literal.Type))
	case *ast.Field:
		return slices.Contains(parent.Names, name)
	default:
		return false
	}
}

func isOfValues(literal ast.Expr) bool {
	switch literal.(type) {
	case *ast.ArrayType, *ast.MapType:
		return true
	default:
		return false
	}
}

// receiversIn are the names of the types that the methods are of, which are always of the package.
func receiversIn(tree *ast.File) map[*ast.Ident]bool {
	all := map[*ast.Ident]bool{}
	for _, each := range tree.Decls {
		if function, ok := each.(*ast.FuncDecl); ok && function.Recv != nil && len(function.Recv.List) > 0 {
			owner, _ := receiverOf(function.Recv.List[0].Type)
			all[owner] = true
		}
	}
	return all
}
