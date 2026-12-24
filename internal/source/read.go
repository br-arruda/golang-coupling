package source

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/scanner"
	"io/fs"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Reading is what the source code of a project says, and what could not be read of it. Every list is in the same order on
// every run and on every system. Files are named by their path from the analyzed directory, with "/".
type Reading struct {
	// Project has the packages that were found and what they refer to.
	Project *coupling.Project
	// Unparsed are the files with errors of syntax, of which only a part was read, and those that could not be opened.
	Unparsed []Unparsed
	// TypeErrors are the packages with errors of types that the code itself has. Those that a package that was not read may
	// cause are not told, so none here is no proof that there are none.
	TypeErrors []TypeErrors
	// Cycles are the cycles of imports, which Go forbids: the import paths of the packages of each one in the order in which
	// they import each other, from the one that sorts first. When cycles share packages, no cycle is without an import of
	// one that is here. What passes through the types of a package of a cycle may be missing from the references, those
	// between its packages and those of any other package that uses them.
	Cycles [][]string
	// Untied are the files that use names of packages which could not be tied to one of their imports, because the package
	// alone tells its name. The references through these names are missing.
	Untied []Untied
	// Alone are the files that use exported names which stand alone and that nothing declares, when more than one import with a
	// dot may give them, or the package itself, which was not read whole. The references through these names are missing.
	Alone []Untied
	// Missing are the files that use names of packages of the project where they were not found, when a package was not read
	// whole or is maybe not in the version that is used. The references through these names are missing.
	Missing []Untied
	// OutsideNotRead says that the project imports packages from outside it, whose types are not known.
	OutsideNotRead bool
	// Lost are the uses of a name that the package of the project that should declare it does not, by package, file and line.
	Lost []Lost
}

// Unparsed is a file that was not read whole.
type Unparsed struct {
	File string
	// Line and Error are those of the first error, and Line is 0 for a file that could not be opened.
	Line  int
	Error string
}

// Untied is how many names of a file are tied to nothing.
type Untied struct {
	File  string
	Names int
}

// TypeErrors is how many errors of types the package with this import path has.
type TypeErrors struct {
	Package string
	Count   int
}

// Read reads the packages that the discovery found and the references that they make. It compiles nothing and runs no
// program: the types come from the files of the project alone.
func Read(found *Discovery) *Reading {
	modules := make([]string, len(found.Modules))
	for i, each := range found.Modules {
		modules[i] = each.Path
	}
	project := coupling.NewProject(modules...)
	project.SetRoot(found.Root)
	project.SetNotCheckedOut(found.notCheckedOut())
	reader := newReader(found, project)
	reader.readAll()
	project.SetSubmodulesNotRead(found.submodulesOfTheProject(reader.notFound))
	return reader.told()
}

// told is the answer, with what each package keeps of what could not be read of it.
func (r *reader) told() *Reading {
	reading := &Reading{Project: r.project, Cycles: r.cycles, OutsideNotRead: r.importsOutside, Lost: lostOnce(r.lost)}
	slices.SortFunc(reading.Cycles, slices.Compare)
	for _, each := range r.all {
		reading.Unparsed = append(reading.Unparsed, each.unparsed...)
		reading.Untied = append(reading.Untied, each.untied...)
		reading.Alone = append(reading.Alone, each.alone...)
		reading.Missing = append(reading.Missing, each.missing...)
		if each.mistakes > 0 {
			reading.TypeErrors = append(reading.TypeErrors, TypeErrors{Package: each.ImportPath, Count: each.mistakes})
		}
	}
	return reading
}

// unparsed tells the first error of a file, in the place that it has in this file, whatever a "//line" says.
func (r *reader) unparsed(file File, tree *ast.File, err error) Unparsed {
	told := Unparsed{File: r.fromRoot(file.Path), Error: causeOf(err).Error()}
	if syntax, ok := errors.AsType[scanner.ErrorList](err); ok {
		first := slices.MinFunc(syntax, func(a, b *scanner.Error) int { return cmp.Compare(a.Pos.Offset, b.Pos.Offset) })
		read := r.positions.File(tree.FileStart)
		told.Line, told.Error = read.PositionFor(read.Pos(first.Pos.Offset), false).Line, first.Msg
	}
	return told
}

// unreadable is the error of a file or a directory that cannot be read, in plain words.
func unreadable(path string, err error) error {
	return fmt.Errorf("%s cannot be read: %w", path, causeOf(err))
}

// causeOf is an error without the name of the system call and the path on the machine, when it has them.
func causeOf(err error) error {
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return failed.Err
	}
	return err
}

// identity is the package as the model names it.
func (p Package) identity() coupling.Package {
	return coupling.Package{ImportPath: p.ImportPath, ModulePath: p.Module.Path}
}

// traits is what the source files of the package say of it.
func (p Package) traits(files []syntax) coupling.Traits {
	traits := coupling.Traits{Directory: p.Dir, Command: p.Name == "main"}
	for _, file := range files {
		if file.Generated {
			continue
		}
		for _, declaration := range file.tree.Decls {
			traits.Functions += functionsIn(declaration)
			traits.Types += namedTypesIn(declaration)
		}
	}
	return traits
}

// functionsIn counts the functions of a declaration, and no method.
func functionsIn(declaration ast.Decl) int {
	if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil {
		return 1
	}
	return 0
}

// namedTypesIn counts the types of a declaration, and no alias.
func namedTypesIn(declaration ast.Decl) int {
	group, ok := declaration.(*ast.GenDecl)
	if !ok {
		return 0
	}
	count := 0
	for _, each := range group.Specs {
		if spec, ok := each.(*ast.TypeSpec); ok && !spec.Assign.IsValid() {
			count++
		}
	}
	return count
}
