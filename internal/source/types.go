package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"regexp"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// reader checks each package of a discovery with the types of Go, and puts it in the model.
type reader struct {
	root      string
	project   *coupling.Project
	positions *token.FileSet
	all       []*reading
	// byPath are the packages by their import path.
	byPath map[string]*reading
	// owners are the names of the types that declare each field.
	owners map[*types.Var]string
}

// reading is a package and how far its reading went.
type reading struct {
	Package
	started bool
	// types are what the package declares, nil until its check ends.
	types *types.Package
	// isCut says that the package was checked with an empty one in the place of another of the project, whose check had not
	// ended: the two are in a cycle of imports.
	isCut bool
}

func newReader(found *Discovery, project *coupling.Project) *reader {
	r := &reader{
		root: found.Root, project: project, positions: token.NewFileSet(),
		byPath: map[string]*reading{}, owners: map[*types.Var]string{},
	}
	for _, each := range found.Packages {
		pkg := &reading{Package: each}
		r.all = append(r.all, pkg)
		r.byPath[each.ImportPath] = pkg
	}
	return r
}

// readAll puts every package in the model. The packages of a cycle of imports, which Go forbids, are checked once more,
// when there is no empty package left in it.
func (r *reader) readAll() {
	for _, each := range r.all {
		r.read(each)
	}
	for _, each := range r.all {
		if each.isCut {
			files, info := r.check(each)
			r.addReferences(each, files, info)
		}
	}
}

// read checks a package, those that it imports first, and puts it in the model with its references.
func (r *reader) read(pkg *reading) {
	if pkg.started {
		return
	}
	pkg.started = true
	files, info := r.check(pkg)
	r.project.AddPackage(pkg.identity())
	r.project.Describe(pkg.identity(), pkg.traits(files))
	r.nameOwners(files, info)
	if !pkg.isCut {
		r.addReferences(pkg, files, info)
	}
}

// check gives the files of a package and what their names stand for. The errors of types stop nothing: most of them come
// from the packages that are outside the project.
func (r *reader) check(pkg *reading) ([]syntax, *types.Info) {
	files := r.parse(pkg.Files)
	info := &types.Info{
		Defs:  map[*ast.Ident]types.Object{},
		Uses:  map[*ast.Ident]types.Object{},
		Types: map[ast.Expr]types.TypeAndValue{},
	}
	config := types.Config{
		Importer:    importer{r, pkg},
		FakeImportC: true,
		Error:       func(error) {},
		Sizes:       types.SizesFor(platform.Compiler, platform.GOARCH),
	}
	pkg.types, _ = config.Check(pkg.ImportPath, r.positions, treesOf(files), info)
	return files, info
}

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

// importer gives to a package those that it imports.
type importer struct {
	*reader
	to *reading
}

// Import gives an empty package for one that is outside the project, and for one whose check has not ended.
func (i importer) Import(importPath string) (*types.Package, error) {
	if importPath == "unsafe" {
		return types.Unsafe, nil
	}
	if pkg, ok := i.byPath[importPath]; ok {
		i.read(pkg)
		if pkg.types != nil {
			return pkg.types, nil
		}
		i.to.isCut = true
	}
	empty := types.NewPackage(importPath, nameByPath(importPath))
	empty.MarkComplete()
	return empty, nil
}

var majorVersion = regexp.MustCompile(`^v[0-9]+$`)

// nameByPath is the name that a package most likely declares, by the end of its import path that is no version.
func nameByPath(importPath string) string {
	if name := path.Base(importPath); !majorVersion.MatchString(name) {
		return name
	}
	return path.Base(path.Dir(importPath))
}

// syntax is a file of a package after its parsing.
type syntax struct {
	File
	tree *ast.File
}

// parse reads the whole files. One with errors of syntax keeps the declarations that could be read, and one that can no
// longer be opened is left out.
func (r *reader) parse(files []File) []syntax {
	var parsed []syntax
	for _, file := range files {
		if tree, _ := parser.ParseFile(r.positions, file.Path, nil, parser.SkipObjectResolution|parser.AllErrors); tree != nil {
			parsed = append(parsed, syntax{File: file, tree: tree})
		}
	}
	return parsed
}

func treesOf(files []syntax) []*ast.File {
	trees := make([]*ast.File, len(files))
	for i, file := range files {
		trees[i] = file.tree
	}
	return trees
}
