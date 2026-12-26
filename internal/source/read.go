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
	"github.com/br-arruda/golang-coupling/internal/legible"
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
	// NeedTests are the import paths of the packages whose code uses what only their own test files declare, so that Go builds them with
	// their tests alone. It is told apart from TypeErrors.
	NeedTests []string
	// Undeclared are the packages that use a name which nothing that was read declares, whatever another list tells of them. There is
	// none when Options.TellsUndeclared is not set.
	Undeclared []Undeclared
	// ManyPrograms are the import paths of the packages of which more than one file is a program of its own, with a name that another one
	// declares too, so that Go builds each file and not the package. It is told apart from TypeErrors.
	ManyPrograms []string
	// Unchecked are the import paths of the packages with declarations on which the check of the types of Go panics. Of each such
	// declaration only the names are known, or all but the body of a function.
	Unchecked []string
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
	// Missing are the files that use names of packages of the project where they were not found, or fields and methods that a
	// type of one was not found to have, when a package was not read whole or is maybe not in the version that is used. The
	// references through these names are missing.
	Missing []Untied
	// Unread is the code that the project is built with and that was not read, but for what the discovery tells otherwise.
	Unread []Unread
	// Undecided are the absolute paths of the modules of which an import may be, where more than one has the path that it names and nothing
	// tells which is meant: it is taken for one of each.
	Undecided []string
	// OutsideNotRead says that the project imports packages from outside it, whose types are not known.
	OutsideNotRead bool
	// Lost are the uses of a name that the package of the project that should declare it does not, and the values that literals
	// with no keys have for a struct with no field, by package, file and line.
	Lost []Lost
	// MayUse are the packages of which one uses a field or a method that a type or a value may have from a type of the other one that
	// was not found.
	MayUse map[Tie]bool
	// Unkeyed are the uses of a field that are a value in a struct literal with no keys, which its place ties to the field.
	Unkeyed map[coupling.Use]bool
	// Literals are the literals with no keys that have a value, once for each type of another package that they are of.
	Literals []Literal
	// Variables are the types of the variables that the packages export, but for those that are not known whole.
	Variables map[TypeName]string
	// Constants are those of the packages whose values are known, also the ones that are not exported.
	Constants map[TypeName]Constant
	// Formulas are what the others rest on, those with a value that is not known: two versions of one with the same formula have the
	// same value. Those of the variables and of the functions are what the type rests on when it is not known, or the type of what is not
	// exported. Lengths are those of the arrays of such a length, by file and by the place in bytes of the type of the array.
	Formulas map[TypeName]string
	Lengths  map[string]map[int]string
	// Numbers are the lengths that are known and that no digits give, each with its two numbers where it is not the same with each size of a
	// word, kept as Lengths are.
	Numbers map[string]map[int]string
	// Embedded are the types of the project that a struct or an interface embeds, and Embedding the structs that embed a type.
	Embedded, Embedding map[TypeName]bool
	// Inside are the declarations of each package that use a name of that package, as In of a reference has them, by the
	// name: a function, a method, a variable, a constant, a type or a field. In the struct or the interface that a type is written as, it is
	// the field or the method that uses a name, as "Type.Field". SetOf an interface has who asserts it. A selection uses also what it passes: each embedded field on the way, and the name by the types that
	// have it from one, as "Type.Member". Unkeyed has who writes a literal with no keys. It is empty unless the discovery asks for it.
	Inside map[TypeName][]string
	// Beside are the declarations of other packages that pass a name in that way, and InField the fields where a reference is, when it is
	// in one of such a struct, which In does not tell. Both are there with Inside.
	Beside  map[TypeName][]TypeName
	InField map[coupling.Use]string
	// Constraints are the interfaces that only constrain types, or that may, so that who names one rests on what it takes. It is there with
	// Inside.
	Constraints map[TypeName]bool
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

// Options say what else a reading tells, or that it does not tell something.
type Options struct {
	// NotCompared says that the reading is compared with no other one, so that it does not tell what only a comparison asks: in Reading,
	// Lost, MayUse, Formulas, Lengths, Numbers and the values with words of 32 bits.
	NotCompared bool
	// FollowsInside says that the reading has Inside, which only the review of a change asks for.
	FollowsInside bool
	// TellsUndeclared says that the reading has Undeclared, which only the decisions that a review answers ask for.
	TellsUndeclared bool
}

// Read is Options.Read with none of them.
func Read(found *Discovery) *Reading { return Options{}.Read(found) }

// Read reads the packages that the discovery found and the references that they make. It compiles nothing and runs no
// program: the types come from the files of the project alone. The packages that are test support are set apart first.
func (o Options) Read(found *Discovery) *Reading {
	found.setTestSupportApart()
	return o.readForAny(found)
}

// readWith reads the packages with the ones of this module, given by its path, wherever an import may be of more than one, and gives
// these imports with all the modules that each may be of. When a file proves the name of a package that another one could not tell, all are
// read once more with what was proved: what a package refers to is asked for while those that import it are read, so it cannot wait.
func (o Options) readWith(found *Discovery, preferred string) (*Reading, map[importedBy][]Module) {
	reader := o.readKnowing(nil, found, preferred)
	reader.proving.follow(reader.openFiles)
	if slices.ContainsFunc(reader.openFiles, func(each openFile) bool { return len(reader.proving.givers(each)) > 0 }) {
		reader = o.readKnowing(reader.proving, found, preferred)
	}
	reading := reader.told()
	reading.Unread = reader.unreadIn(found)
	if !o.NotCompared {
		reading.tellNarrow(found, o, preferred)
	}
	return reading, reader.undecided
}

// readKnowing reads all the packages with the names of others that were proved.
func (o Options) readKnowing(proved provedNames, found *Discovery, preferred string) *reader {
	var modules []string
	for _, each := range found.Modules {
		modules = append(modules, each.Path, each.Declared())
	}
	project := coupling.NewProject(modules...)
	project.SetRoot(found.Root)
	project.SetNotCheckedOut(found.notCheckedOut())
	project.SetSubmodulesNotRead(found.submodulesNotRead())
	project.SetSparseNotAsked(found.sparseNotAsked())
	for _, each := range found.TestSupport {
		project.AddTestSupport(coupling.Package{ImportPath: each.ImportPath, ModulePath: each.Module.Path}, each.Dir)
	}
	reader := newReader(found, project)
	reader.options, reader.preferred, reader.proved = o, preferred, proved
	reader.readAll()
	return reader
}

// told is the answer, with what each package keeps of what could not be read of it.
func (r *reader) told() *Reading {
	r.settleKeys()
	r.settleMembers()
	reading := &Reading{Project: r.project, Cycles: r.cycles, OutsideNotRead: r.importsOutside, Lost: lostOnce(r.lost), MayUse: r.mayUse, Unkeyed: r.unkeyed, Literals: literalsInOrder(r.literals),
		Inside: r.inside, Beside: r.beside, InField: r.inField, Constraints: r.constraints, Embedded: r.embedded, Embedding: r.embedding, Variables: map[TypeName]string{}, Constants: map[TypeName]Constant{},
		Formulas: r.formulas, Lengths: r.lengths, Numbers: r.numbers}
	slices.SortFunc(reading.Cycles, slices.Compare)
	for _, each := range r.all {
		r.addVariables(reading.Variables, each)
		r.addConstants(reading.Constants, each)
		reading.Unparsed = append(reading.Unparsed, each.unparsed...)
		reading.Untied = append(reading.Untied, each.untied...)
		reading.Alone = append(reading.Alone, each.alone...)
		reading.Missing = append(reading.Missing, each.missing...)
		if each.mistakes > 0 {
			reading.TypeErrors = append(reading.TypeErrors, TypeErrors{Package: each.ImportPath, Count: each.mistakes})
		}
		if len(each.undeclared) > 0 {
			reading.Undeclared = append(reading.Undeclared, Undeclared{Package: each.ImportPath, Names: each.undeclared})
		}
		if each.needsTests {
			reading.NeedTests = append(reading.NeedTests, each.ImportPath)
		}
		if each.isManyPrograms {
			reading.ManyPrograms = append(reading.ManyPrograms, each.ImportPath)
		}
		if len(each.shortened) > 0 {
			reading.Unchecked = append(reading.Unchecked, each.ImportPath)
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
	return fmt.Errorf("%s cannot be read: %w", legible.Name(path), causeOf(err))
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

// describe keeps what the files of a package declare.
func (r *reader) describe(pkg *unit, checked checked) {
	traits := coupling.Traits{
		Directory: pkg.Dir, Command: pkg.Name == "main", Signatures: r.signaturesIn(checked),
		Methods: methodsIn(checked.files), Statements: statementsIn(checked.files), ReadWhole: pkg.isWhole() && !pkg.lacksCode,
	}
	counted := r.countedIn(checked.files)
	for _, each := range counted {
		if each.Kind == coupling.TypeDeclaration {
			traits.Types++
		} else {
			traits.Functions++
		}
	}
	r.project.Describe(pkg.identity(), traits)
	r.project.Count(pkg.identity(), counted)
	r.nameOwners(pkg, checked)
	r.keepGivers(checked)
	if !pkg.isWhole() {
		pkg.resting = restingIn(pkg, checked)
	}
}

// countedIn are the functions and the types that the size of a package counts, in the order of the files.
func (r *reader) countedIn(files []syntax) []coupling.Declaration {
	var counted []coupling.Declaration
	for _, file := range files {
		if file.Generated {
			continue
		}
		add := func(name *ast.Ident, kind coupling.DeclarationKind) {
			counted = append(counted, coupling.Declaration{
				Name: name.Name, Kind: kind, File: r.fromRoot(file.Path), Line: r.lineOf(name.Pos()),
			})
		}
		for _, declaration := range file.tree.Decls {
			switch declaration := declaration.(type) {
			case *ast.FuncDecl:
				if declaration.Recv == nil { // a method is of its type
					add(declaration.Name, coupling.FunctionDeclaration)
				}
			case *ast.GenDecl:
				for _, each := range declaration.Specs {
					if spec, ok := each.(*ast.TypeSpec); ok && !spec.Assign.IsValid() { // an alias is no new type
						add(spec.Name, coupling.TypeDeclaration)
					}
				}
			}
		}
	}
	return counted
}

// methodsIn is the number of methods with a body in the files that a person wrote.
func methodsIn(files []syntax) int {
	count := 0
	for _, file := range files {
		if file.Generated {
			continue
		}
		for _, declaration := range file.tree.Decls {
			if method, ok := declaration.(*ast.FuncDecl); ok && method.Recv != nil && method.Body != nil {
				count++
			}
		}
	}
	return count
}

// statementsIn is the number of statements in the files that a person wrote, which are those that the size of a package counts.
// Each one counts, also inside another and in a function literal, as in a table of functions. A block is no statement by itself.
func statementsIn(files []syntax) int {
	count := 0
	for _, file := range files {
		if file.Generated {
			continue
		}
		ast.Inspect(file.tree, func(node ast.Node) bool {
			if _, isStatement := node.(ast.Stmt); isStatement {
				if _, isBlock := node.(*ast.BlockStmt); !isBlock {
					count++
				}
			}
			return true
		})
	}
	return count
}
