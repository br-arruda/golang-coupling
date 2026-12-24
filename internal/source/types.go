package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// reader checks each package of a discovery with the types of Go, and puts it in the model.
type reader struct {
	root      string
	project   *coupling.Project
	positions *token.FileSet
	all       []*unit
	// byPath are the packages by their import path.
	byPath map[string]*unit
	// owners are the names of the types that declare each field.
	owners map[*types.Var]string
	// importsOutside says that a package outside the project was asked for.
	importsOutside bool
	// cycles are the import paths of those that were found.
	cycles [][]string
}

// unit is a package and how far its reading went.
type unit struct {
	Package
	started bool
	// importer is the package that was being checked when this one was asked for, nil when none was.
	importer *unit
	// types are what the package declares, nil until its check ends.
	types *types.Package
	// isCut says that the package was checked with an empty one in the place of another of the project, whose check had not
	// ended: the two are in a cycle of imports.
	isCut bool
	// unparsed are its files that were not read whole.
	unparsed []Unparsed
}

func newReader(found *Discovery, project *coupling.Project) *reader {
	r := &reader{
		root: found.Root, project: project, positions: token.NewFileSet(),
		byPath: map[string]*unit{}, owners: map[*types.Var]string{},
	}
	for _, each := range found.Packages {
		pkg := &unit{Package: each}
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
func (r *reader) read(pkg *unit) {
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
func (r *reader) check(pkg *unit) ([]syntax, *types.Info) {
	files := r.parse(pkg)
	info := &types.Info{
		Defs:   map[*ast.Ident]types.Object{},
		Uses:   map[*ast.Ident]types.Object{},
		Types:  map[ast.Expr]types.TypeAndValue{},
		Scopes: map[ast.Node]*types.Scope{},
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

// importer gives to a package those that it imports.
type importer struct {
	*reader
	to *unit
}

// Import gives an empty package for one that is outside the project, and for one whose check has not ended. The first gets
// a name that no file can write, because its own is not known and a wrong one could hide another package.
func (i importer) Import(importPath string) (*types.Package, error) {
	if importPath == "unsafe" {
		return types.Unsafe, nil
	}
	if pkg, ok := i.byPath[importPath]; ok {
		if !pkg.started {
			pkg.importer = i.to
			i.read(pkg)
		}
		if pkg.types != nil {
			return pkg.types, nil
		}
		i.to.isCut = true
		i.cycles = append(i.cycles, cycleOf(i.to, pkg))
		return emptyPackage(importPath, pkg.Name), nil
	}
	i.importsOutside = true
	return emptyPackage(importPath, "not read: "+importPath), nil
}

// cycleOf are the import paths of the packages from the first to the last, which imports the first, turned so that the one
// that sorts first begins.
func cycleOf(last, first *unit) []string {
	cycle := []string{last.ImportPath}
	for pkg := last; pkg != first; {
		pkg = pkg.importer
		cycle = append(cycle, pkg.ImportPath)
	}
	slices.Reverse(cycle)
	start := slices.Index(cycle, slices.Min(cycle))
	return slices.Concat(cycle[start:], cycle[:start])
}

func emptyPackage(importPath, name string) *types.Package {
	empty := types.NewPackage(importPath, name)
	empty.MarkComplete()
	return empty
}

// syntax is a file of a package after its parsing.
type syntax struct {
	File
	tree *ast.File
}

// parse reads the whole files of a package. One with errors of syntax keeps the declarations that could be read.
func (r *reader) parse(pkg *unit) []syntax {
	const mode = parser.SkipObjectResolution | parser.ParseComments | parser.AllErrors
	pkg.unparsed = nil
	var parsed []syntax
	for _, file := range pkg.Files {
		tree, err := parser.ParseFile(r.positions, file.Path, nil, mode)
		if err != nil {
			pkg.unparsed = append(pkg.unparsed, r.unparsed(file, tree, err))
		}
		if tree != nil {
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
