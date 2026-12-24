package source

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Declared is a declaration at the top of a file, or a member of a type that is exported, as its text has it. Two versions
// of a file are compared by it: how the code is laid out and the comments are in none of its texts.
type Declared struct {
	// Name is the one that a trace gives it: "Func", "Type.Method" or "Type.Field".
	Name string
	Kind coupling.DeclarationKind
	// Exported says whether another package can name it: a method and a field are exported when their types are too.
	Exported bool
	// Seen is what a package that uses it depends on, and is empty when it is not exported. Of a function or a method it is
	// the signature, with no name of a parameter; of a type, what it is, without the members that are declarations of their
	// own; of a field, its type; of a constant, its type and its value as it is written; and of a variable its type or, when
	// it has none, what of its value tells it.
	Seen string
	// Whole is all of it, but for those members.
	Whole string
	// Members are the names of them, in the order in which the type has them, when the order can matter.
	Members []string
	// In is the type that it is written inside of, for a field and for a method of an interface.
	In string
	// Line is where it starts.
	Line int
}

// SameOrder says whether the members that both versions of a type have come in the same order.
func SameOrder(a, b Declared) bool {
	inBoth := func(members, others []string) []string {
		return slices.DeleteFunc(slices.Clone(members), func(name string) bool { return !slices.Contains(others, name) })
	}
	return slices.Equal(inBoth(a.Members, b.Members), inBoth(b.Members, a.Members))
}

// DeclaredIn gives what the text of a Go file declares, in its order. A text with an error of syntax declares nothing, as a
// part of it would read as if the rest were gone.
func DeclaredIn(text string) ([]Declared, error) {
	// The comments are left out, so that none is printed.
	files := token.NewFileSet()
	tree, err := parser.ParseFile(files, "", text, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	of := &declaration{files: files}
	for _, each := range tree.Decls {
		switch each := each.(type) {
		case *ast.FuncDecl:
			of.addFunction(each)
		case *ast.GenDecl:
			of.addGroup(each)
		}
	}
	return of.found, nil
}

// FirstError is the first error of a text that is no Go file, with its line in the text, whatever a "//line" says.
func FirstError(text string, err error) (line int, says string) {
	list, ok := errors.AsType[scanner.ErrorList](err)
	if !ok {
		return 0, causeOf(err).Error()
	}
	first := slices.MinFunc(list, func(a, b *scanner.Error) int { return a.Pos.Offset - b.Pos.Offset })
	return 1 + strings.Count(text[:first.Pos.Offset], "\n"), first.Msg
}

// declaration gathers what a file declares.
type declaration struct {
	files *token.FileSet
	found []Declared
}

// add keeps a declaration with its line. One that is not exported shows nothing.
func (d *declaration) add(at token.Pos, declared Declared) {
	declared.Line = d.files.PositionFor(at, false).Line
	if !declared.Exported {
		declared.Seen = ""
	}
	d.found = append(d.found, declared)
}

func (d *declaration) addFunction(function *ast.FuncDecl) {
	name := function.Name.Name
	declared := Declared{Name: name, Kind: coupling.FunctionDeclaration, Exported: ast.IsExported(name)}
	if function.Recv != nil && len(function.Recv.List) > 0 {
		owner := ""
		if named, _ := receiverOf(function.Recv.List[0].Type); named != nil {
			owner = named.Name
		}
		declared.Name, declared.Kind = owner+"."+name, coupling.MethodDeclaration
		declared.Exported = declared.Exported && ast.IsExported(owner)
	}
	declared.Whole, declared.Seen = texts(function)
	d.add(function.Name.Pos(), declared)
}

// texts are the whole text of a node and what another package sees of it. The node keeps only the second.
func texts(node ast.Node) (whole, seen string) {
	whole = printed(node)
	ast.Inspect(node, keepWhatIsSeen)
	return whole, printed(node)
}

// addGroup adds the types, the constants or the variables that are declared together.
func (d *declaration) addGroup(group *ast.GenDecl) {
	var given ast.ValueSpec
	for place, spec := range group.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			d.addType(spec)
		case *ast.ValueSpec:
			// A constant with neither a type nor a value has those of the one before it.
			if spec.Type != nil || spec.Values != nil {
				given = *spec
			}
			for i, name := range spec.Names {
				own := valueSpec{name: name, typed: given.Type, values: given.Values, count: len(spec.Names), at: i}
				if group.Tok == token.CONST {
					d.addConstant(own, place)
				} else {
					d.addVariable(own)
				}
			}
		}
	}
}
