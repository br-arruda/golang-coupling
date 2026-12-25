package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// addReferences puts in the model what the source files of a package refer to in the others.
func (r *reader) addReferences(pkg *unit, checked checked) {
	for _, file := range checked.files {
		in := &user{
			reader: r, pkg: pkg, file: r.fromRoot(file.Path), info: checked.info,
			imports: r.importsOf(file.tree), used: map[string]bool{}, undeclared: map[string][]nameUse{},
			dotted: map[string]bool{}, missing: map[string]bool{}, lacking: map[string]bool{}, alone: map[string][]nameUse{},
			isGenerated: file.Generated,
		}
		in.unsure = r.unsureDots(in.imports, pkg)
		if file.Generated {
			in.explainGenerated(file.tree)
			ast.PreorderStack(file.tree, nil, func(node ast.Node, around []ast.Node) bool {
				if name, ok := node.(*ast.Ident); ok {
					in.keepUnknown(name, around)
				}
				return true
			})
			for _, each := range in.imports {
				r.project.AddGeneratedImport(pkg.identity(), r.target(each.path))
			}
			continue
		}
		ast.PreorderStack(file.tree, nil, func(node ast.Node, around []ast.Node) bool {
			in.enter(node, around)
			switch node := node.(type) {
			case *ast.Ident:
				in.addUse(node, around)
				in.addLostName(node, around)
				in.addAlone(node, around)
				in.explainBeside(node, around)
				in.keepUnknown(node, around)
				in.addMember(node, around)
			case *ast.CompositeLit:
				in.addUnkeyed(node, around)
				in.addPositions(node)
			case *ast.StructType:
				in.addEmbedded(node.Fields, true, around)
			case *ast.InterfaceType:
				in.addEmbedded(node.Methods, false, around)
			case *ast.SelectorExpr:
				in.addOutside(node, around)
				in.addLostSelection(node, around)
			}
			return true
		})
		in.within = ""
		in.explain()
		in.addLostInFront()
		in.explainAlone()
		in.addBareImports()
		in.countMissing()
		in.addLinknames(file.tree.Comments)
	}
}

// fromRoot is the path of a file from the analyzed directory, with "/".
func (r *reader) fromRoot(file string) string {
	if relative, err := filepath.Rel(r.root, file); err == nil {
		file = relative
	}
	return filepath.ToSlash(file)
}

// user is a source file that refers to other packages.
type user struct {
	*reader
	pkg  *unit
	file string
	info *types.Info
	// imports are the packages that the file imports, and used the names of those to which a reference is tied.
	imports []*imported
	used    map[string]bool
	// undeclared are the references by each name, in front of another, that nothing declares.
	undeclared map[string][]nameUse
	// missing are the names that the file takes from packages of the project where they are not, after the import paths.
	missing map[string]bool
	// lacking are the import paths of the packages of the project that do not have a name that the file uses, or may not have it.
	lacking map[string]bool
	// dotted are the import paths of the packages that are imported with a dot and of which the file uses a name.
	dotted map[string]bool
	// unsure are the imports with a dot that may give more names than those that are known, and alone the references by each
	// name that stands alone and that nothing declares.
	unsure []*imported
	alone  map[string][]nameUse
	// inFront are the names in front of a dot that a package which is imported with a dot does not have.
	inFront []lostInFront
	// isGenerated says that nothing that the file refers to counts, and only why the types of what it declares are not known.
	isGenerated bool
	// within is the top-level declaration that is being read, as a reference names it.
	within string
}

// addUse adds the reference that a name makes.
func (u *user) addUse(name *ast.Ident, around []ast.Node) {
	object := u.info.Uses[name]
	if object == nil {
		object = u.skipped(name, around)
	}
	if target := u.otherPackageOf(object); target != nil {
		if isOfPackage(object) {
			u.dotted[target.ImportPath] = true
		}
		at := placeOf(name, around)
		reference := u.referenceAt(u.kindOf(object, at), u.nameOf(object), name.Pos())
		if variable, ok := object.(*types.Var); ok && reference.Kind == coupling.VariableWrite {
			u.addWrite(variable, at)
		}
		if reference.Kind == coupling.UnsafeConversion {
			_, reference.OfUnread = u.reinterpretation(at)
		} else if _, isType := object.(*types.TypeName); isType && u.mayConvert(at, nil) {
			u.converted[Tie{u.pkg.identity(), target.identity()}] = true
		} else if isType {
			u.keepOfUnknown(at, ofUnknown{tie: Tie{u.pkg.identity(), target.identity()}, lost: noneLost})
		}
		u.add(target.identity(), reference)
	}
}

// addPositions adds the references of a struct literal that gives its fields by their position.
func (u *user) addPositions(literal *ast.CompositeLit) {
	structure := structOf(u.info.TypeOf(literal))
	if structure == nil {
		return
	}
	for i, value := range literal.Elts {
		if _, keyed := value.(*ast.KeyValueExpr); keyed || i >= structure.NumFields() {
			return
		}
		field := structure.Field(i)
		if target := u.otherPackageOf(field); target != nil {
			reference := u.referenceAt(coupling.LiteralField, u.nameOf(field), value.Pos())
			u.add(target.identity(), reference)
			u.unkeyed[coupling.Use{Package: u.pkg.identity(), Reference: reference}] = true
		}
	}
}

// otherPackageOf is the package of the project that declares an object, nil when none does or when it is this one.
func (u *user) otherPackageOf(object types.Object) *unit {
	if object == nil || object.Pkg() == nil || object.Pkg() == u.pkg.types {
		return nil
	}
	return u.byPath[object.Pkg().Path()]
}

func (u *user) add(target coupling.Package, reference coupling.Reference) {
	if u.isGenerated {
		return
	}
	u.project.AddReference(u.pkg.identity(), target, reference)
	if pkg := u.byPath[target.ImportPath]; pkg != nil {
		pkg.used[reference.Name] = true
	}
}

func (u *user) referenceAt(kind coupling.Kind, name string, at token.Pos) coupling.Reference {
	return coupling.Reference{Kind: kind, File: u.file, Line: u.lineOf(at), Name: name, In: u.within}
}

// lineOf is the line in the file itself, whatever a "//line" says.
func (r *reader) lineOf(at token.Pos) int { return r.positions.PositionFor(at, false).Line }

// structOf is the struct that a type is, or points to, nil when it is another.
func structOf(of types.Type) *types.Struct {
	if of == nil {
		return nil
	}
	if pointer, ok := of.Underlying().(*types.Pointer); ok {
		of = pointer.Elem()
	}
	structure, _ := of.Underlying().(*types.Struct)
	return structure
}
