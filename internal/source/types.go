package source

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"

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
	// resolved is what resolve found, preferred the path of the module that it takes where nothing tells one from another, and undecided
	// are the imports of which that is so, with the modules that each may be of.
	resolved  map[importedBy]string
	preferred string
	undecided map[importedBy][]Module
	// published is what publishedFor gives, by the directory of the module that is built.
	published map[string]map[string]bool
	// asNow is what AsNow gives.
	asNow map[string]string
	// owners are those of each field and of each method of an interface.
	owners map[types.Object]owner
	// members are the names of the fields and of the methods, each kept once because a project refers to them many times.
	members map[member]string
	// definitions are the types that the declarations of other types are written with, as T is for "type S T", by what they
	// declare. A struct and an interface that are written there are not here: they are of the declaration itself.
	definitions map[*types.TypeName]types.Type
	// inside, beside and inField are as in Reading.
	inside  map[TypeName][]string
	beside  map[TypeName][]TypeName
	inField map[coupling.Use]string
	// constraints is as in Reading, and constraining are the interfaces that a constraint names.
	constraints  map[TypeName]bool
	constraining map[*types.TypeName]bool
	// givers are the declarations that give their types to the variables that are declared without one.
	givers map[*types.Var][]types.Object
	// unsureConstants and unsureArrays are those whose value or length depends on something that is not known.
	unsureConstants map[*types.Const]bool
	unsureArrays    map[*types.Array]bool
	// doubtful is what the packages declare that may be otherwise with the files that were not read.
	doubtful map[types.Object]bool
	// unsureMethods are, by the type, the methods that it may have, or have otherwise, with those files.
	unsureMethods map[*types.TypeName]map[string]bool
	// formulas and lengths are as in Reading.
	formulas map[TypeName]string
	lengths  map[string]map[int]string
	// numbers are the lengths that are known and that no digits give, kept as lengths are.
	numbers map[string]map[int]string
	// isNarrow says that the check is with words of 32 bits, and only of what the packages declare.
	isNarrow bool
	// linked are, by import path, the names of a package that a linkname of another reaches.
	linked map[string][]string
	// importsOutside says that a package outside the project was asked for.
	importsOutside bool
	// asked are the imports of the packages that were not read, and unread those of them that are of the project, each with the
	// names of its types that a write goes through.
	asked  map[asked]bool
	unread map[string]*unread
	// requirements are what the go.mod files ask for, nil until one is looked at.
	requirements *Requirements
	// proved are the names that another reading of the same files proved, and proving those that this one does. openFiles are those that
	// did not tell by themselves which name is of which import.
	proved, proving provedNames
	openFiles       []openFile
	// found is what there was to read, and options what else is asked of it.
	found   *Discovery
	options Options
	// lacksSome says that a part of the project was not read, so that a type that nothing explains may be of it.
	lacksSome bool
	// needing are the packages that have what their test files may explain.
	needing []needing
	// lost are the uses of what no package that was read declares.
	lost []Lost
	// withLost are where something is declared with a name that a package of the project, which was read, does not have.
	withLost map[token.Pos][]coupling.WrittenType
	// keys are those of literals that are a name of the project when the type of the literal is of it, and ofMembers the uses of what a type
	// that is not known may have.
	keys      []lostKey
	ofMembers []memberOfUnknown
	// mayUse are the packages of which one may use what the other had of a type that is gone.
	mayUse map[Tie]bool
	// telling says, by where something is declared with values, of each name in them whether it tells the type of what is declared.
	telling map[token.Pos]map[any]bool
	// withUnknown are, by where something is declared, the declarations of the project whose own type is not known and that it names.
	withUnknown map[token.Pos][]types.Object
	// unkeyed are the uses of a field that are a value in a struct literal with no keys.
	unkeyed map[coupling.Use]bool
	// literals are those with no keys, by the types of other packages that they are of.
	literals []Literal
	// embedded are the types that others embed, and embedding the structs that embed one.
	embedded, embedding map[TypeName]bool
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
	// parts are the fields and the methods of an interface that it declares and that have an owner.
	parts []types.Object
	// isCut says that the package was checked with an empty one in the place of another of the project, whose check had not
	// ended: the two are in a cycle of imports.
	isCut bool
	// unparsed are its files that were not read whole.
	unparsed []Unparsed
	// shortened are the declarations of which the check of Go had only a part, as it does not come to its end with the whole of them.
	shortened map[ast.Node]bool
	// untied are its files with names of packages that no import explains.
	untied []Untied
	// alone are its files with names that stand alone and are of no certain package.
	alone []Untied
	// missing are its files with names that were not found in the packages of the project that they are of.
	missing []Untied
	// unfound are the names that the other packages use of it and that were not found in it, and unknown the number of their
	// files of which nothing tells what they use of it.
	unfound map[string]bool
	unknown int
	// used are the names that the other packages use of it and that were found, and resting tells which of them rest on a type
	// that was not. It is nil for a package that was read whole.
	used    map[string]bool
	resting *resting
	// untyped are its variables that the others write through a type that was not found, and the declarations of it on such a
	// way that rest on one.
	untyped map[string]bool
	// reasons are why the type of what it declares may not be known, by where that is declared.
	reasons map[token.Pos]reason
	// lacksFiles says that a file of it was left out by the caller or by the checkout, is behind a tag, or could not be read, and
	// may declare what the code that is built uses.
	lacksFiles bool
	// lacksCode says that any file of it was left out, also one that no tag builds for the platform: what is counted of it is then
	// a lower bound.
	lacksCode bool
	// elsewhere are the names that these files declare, those that no tag builds for the platform too.
	elsewhere *elsewhere
	// tests are the absolute paths of the test files of its directory, those of its "_test" twin too.
	tests []string
	// needsTests says that its code uses what only its own test files declare.
	needsTests bool
	// isWithTests says that it is a package with its test files, which is checked once all the others are read.
	isWithTests bool
	// undeclared are the names that Undeclared tells.
	undeclared []string
	// isManyPrograms says that more than one of its files is a program of its own.
	isManyPrograms bool
	// mistakes is the number of errors of types that its code has.
	mistakes int
}

func newReader(found *Discovery, project *coupling.Project) *reader {
	r := &reader{
		root: found.Root, project: project, positions: token.NewFileSet(), asNow: found.AsNow(),
		linked: map[string][]string{}, byPath: map[string]*unit{}, resolved: map[importedBy]string{}, published: map[string]map[string]bool{}, undecided: map[importedBy][]Module{}, owners: map[types.Object]owner{}, members: map[member]string{},
		inside: map[TypeName][]string{}, beside: map[TypeName][]TypeName{}, inField: map[coupling.Use]string{}, constraints: map[TypeName]bool{}, constraining: map[*types.TypeName]bool{}, definitions: map[*types.TypeName]types.Type{}, givers: map[*types.Var][]types.Object{},
		unsureConstants: map[*types.Const]bool{}, unsureArrays: map[*types.Array]bool{}, doubtful: map[types.Object]bool{}, unsureMethods: map[*types.TypeName]map[string]bool{},
		formulas: map[TypeName]string{}, lengths: map[string]map[int]string{}, numbers: map[string]map[int]string{},
		unkeyed: map[coupling.Use]bool{}, embedded: map[TypeName]bool{}, embedding: map[TypeName]bool{}, asked: map[asked]bool{}, withLost: map[token.Pos][]coupling.WrittenType{}, mayUse: map[Tie]bool{}, telling: map[token.Pos]map[any]bool{}, withUnknown: map[token.Pos][]types.Object{},
		unread: map[string]*unread{}, proving: provedNames{}, found: found,
	}
	notRead, tests := map[string][]string{}, map[string][]string{}
	for _, each := range found.LeftOut {
		directory := filepath.Dir(each.Path)
		switch each.Reason {
		case Excluded, Unreadable, NotCheckedOut, NotBuilt, BehindTag:
			notRead[directory] = append(notRead[directory], each.Path)
		}
		if strings.HasSuffix(each.Path, testSuffix) {
			tests[directory] = append(tests[directory], each.Path)
		}
	}
	for _, each := range found.Packages {
		ofIt := slices.DeleteFunc(notRead[each.Dir], func(file string) bool {
			return !mayDeclare(file, func(name string) bool { return name == each.Name })
		})
		pkg := &unit{
			Package: each, tests: tests[each.Dir], unfound: map[string]bool{}, used: map[string]bool{},
			untyped: map[string]bool{}, reasons: map[token.Pos]reason{},
			lacksFiles: slices.ContainsFunc(ofIt, canBeBuilt), lacksCode: len(ofIt) > 0, elsewhere: elsewhereIn(each, ofIt),
		}
		r.lacksSome = r.lacksSome || pkg.lacksFiles
		r.all = append(r.all, pkg)
		r.byPath[each.ImportPath] = pkg
	}
	return r
}

// mayDeclare says whether a file that was left out may be of the package of its directory, for which the function tells the names.
// One that says another name is not, as a program that is only run by hand beside the package, nor is a test, also one that cannot be read.
func mayDeclare(file string, isOfPackage func(name string) bool) bool {
	return !strings.HasSuffix(file, testSuffix) && isOf(file, isOfPackage)
}

// isOf says whether a file is of a package, for which the function tells the names, or cannot be read.
func isOf(file string, isOfPackage func(name string) bool) bool {
	clause, err := parseFile(token.NewFileSet(), file, parser.PackageClauseOnly)
	return err != nil || isOfPackage(clause.Name.Name)
}

// readAll puts every package in the model. The packages of a cycle of imports, which Go forbids, are checked once more,
// when there is no empty package left in it.
func (r *reader) readAll() {
	for _, each := range r.all {
		r.read(each)
		r.readTestImports(each)
	}
	for _, each := range r.all {
		if each.isCut {
			checked := r.check(each)
			r.describe(each, checked)
			r.addReferences(each, checked)
			each.undeclared = r.findUndeclared(each, checked)
		}
	}
	r.settleNeeding()
	for _, each := range r.all {
		r.declare(each)
		r.describeUnfound(each)
		r.keepConstraints(each)
	}
	r.describeUnread()
}

// read checks a package, those that it imports first, and puts it in the model with its references.
func (r *reader) read(pkg *unit) {
	if pkg.started {
		return
	}
	pkg.started = true
	checked := r.check(pkg)
	if r.isNarrow {
		r.findUnsure(pkg, checked)
		return
	}
	r.project.AddPackage(pkg.identity())
	r.describe(pkg, checked)
	r.findUnsure(pkg, checked)
	r.findDoubtful(pkg, checked)
	if !pkg.isCut {
		r.addReferences(pkg, checked)
		pkg.mistakes = r.countMistakes(pkg, checked)
		pkg.undeclared = r.findUndeclared(pkg, checked)
		r.keepNeeding(pkg, checked)
	}
}

// describeUnfound keeps what is not known of how the others use a package, once all of them are read.
func (r *reader) describeUnfound(pkg *unit) {
	traits, _ := r.project.Traits(pkg.identity())
	if pkg.resting != nil {
		pkg.resting.among(pkg.used, pkg.untyped)
	}
	traits.Unfound = coupling.Unfound{
		Names: slices.Sorted(maps.Keys(pkg.unfound)), Resting: slices.Sorted(maps.Keys(pkg.untyped)), Files: pkg.unknown,
	}
	r.project.Describe(pkg.identity(), traits)
}

// checked is what the check of a package gives: its files, what their names stand for, the errors of types, and the embedded
// fields that were checked as fields with a name because their types have no end.
type checked struct {
	files   []syntax
	info    *types.Info
	errors  []types.Error
	endless []*ast.Field
}

// check checks a package. The errors of types stop nothing: most of them come from the packages that are outside the
// project.
func (r *reader) check(pkg *unit) checked {
	files := r.parse(pkg)
	var found checked
	var declared *types.Package
	pkg.shortened = checkShortened(treesOf(files), func(trees []*ast.File) (isEnded bool) {
		found = checked{files: files, info: &types.Info{
			Defs:   map[*ast.Ident]types.Object{},
			Uses:   map[*ast.Ident]types.Object{},
			Types:  map[ast.Expr]types.TypeAndValue{},
			Scopes: map[ast.Node]*types.Scope{},
			// Implicits has the variable of each case of a switch by type.
			Implicits: map[ast.Node]types.Object{},
		}}
		if r.options.FollowsInside {
			found.info.Selections = map[*ast.SelectorExpr]*types.Selection{}
		}
		if found.endless, isEnded = r.endlessIn(pkg, trees); !isEnded {
			return false
		}
		declared, isEnded = r.checkWithNamed(found.endless, pkg, trees, found.info, func(err error) {
			mistake, ok := errors.AsType[types.Error](err)
			// A line that starts with a tab only goes on with the error before it.
			if ok && !strings.HasPrefix(mistake.Msg, "\t") && !isOfEndless(mistake, found.endless) {
				found.errors = append(found.errors, mistake)
			}
		})
		return isEnded
	})
	pkg.types = declared
	r.lacksSome = r.lacksSome || len(pkg.shortened) > 0
	return found
}

// isShortened says whether the check had only a part of the declaration that an object is in.
func (p *unit) isShortened(object types.Object) bool {
	for declaration := range p.shortened {
		if declaration.Pos() <= object.Pos() && object.Pos() < declaration.End() {
			return true
		}
	}
	return false
}

// checkWithNamed checks the files of a package with these embedded fields as fields with a name, and says whether the check ended.
func (r *reader) checkWithNamed(embedded []*ast.Field, pkg *unit, files []*ast.File, info *types.Info, onError func(error)) (declared *types.Package, isEnded bool) {
	defer nameEmbedded(embedded)()
	language := pkg.Module.language
	if pkg.Module.isForNewerGo() {
		language = "" // the check knows no later rules than its own, which it takes when it is told none
	}
	isEnded = checkerWith(types.Config{
		GoVersion:        language,
		Importer:         importer{r, pkg},
		FakeImportC:      true,
		Error:            onError,
		Sizes:            r.sizes(),
		IgnoreFuncBodies: r.isNarrow,
	}).ends(func(config *types.Config) {
		declared, _ = config.Check(pkg.ImportPath, r.positions, files, info)
	})
	return declared, isEnded
}

// sizes are those of the types on the platform, or on one with words of 32 bits.
func (r *reader) sizes() types.Sizes {
	if r.isNarrow {
		return types.SizesFor(platform.Compiler, wordSizes[0])
	}
	return types.SizesFor(platform.Compiler, platform.GOARCH)
}

// importer gives to a package those that it imports.
type importer struct {
	*reader
	to *unit
}

// Import gives an empty package for one that is outside the project, and for one whose check has not ended. The first gets
// a name that no file can write, because its own is not known and a wrong one could hide another package.
func (i importer) Import(written string) (*types.Package, error) {
	if written == "unsafe" {
		return types.Unsafe, nil
	}
	importPath := i.resolve(i.to.Module, written)
	if pkg := i.byPath[importPath]; i.to.isWithTests && (pkg == nil || pkg.types == nil) {
		return emptyPackage(importPath, "not read: "+importPath), nil // what only the tests import is nothing that the project asks for
	} else if pkg != nil {
		if !pkg.started {
			pkg.importer = i.to
			i.read(pkg)
		}
		if pkg.types != nil {
			return pkg.types, nil
		}
		i.to.isCut, i.lacksSome = true, true
		if cycle := cycleOf(i.to, pkg); !slices.ContainsFunc(i.cycles, func(each []string) bool { return slices.Equal(each, cycle) }) {
			i.cycles = append(i.cycles, cycle) // a package may be checked more than once
		}
		return emptyPackage(importPath, pkg.Name), nil
	}
	i.importsOutside = true
	i.asked[asked{i.to.identity(), importPath}] = true
	i.lacksSome = i.lacksSome || i.unreadFor(i.to, importPath) != nil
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
		tree, err := parseFile(r.positions, file.Path, mode)
		if err != nil {
			pkg.unparsed = append(pkg.unparsed, r.unparsed(file, tree, err))
			r.lacksSome = true
		}
		if tree != nil {
			parsed = append(parsed, syntax{File: file, tree: tree})
			pkg.elsewhere.isOfCgo = pkg.elsewhere.isOfCgo || importsC(tree)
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
