package source

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/regular"
)

// Declared is a declaration at the top of a file, or a member of a type that another package reaches, as its
// text has it. Two versions of a file are compared by it: how the code is laid out and the comments are in none of its texts.
type Declared struct {
	// Name is the one that a trace gives it: "Func", "Type.Method" or "Type.Field".
	Name string
	Kind coupling.DeclarationKind
	// Visible says whether another package can see it: what is exported and, of a type that is not, the type and its exported
	// fields and methods when another package may get a value of it.
	Visible bool
	// Seen is what a package that uses it depends on, and is empty when it is not visible. Of a function or a method it is
	// the signature, with no name of a parameter; of a type, what it is, without the members that are declarations of their
	// own; of a field, its type; of a constant, its type and its value as it is written; and of a variable its type, the one that
	// its value names when none is written. When that names none either, it is the value.
	Seen string
	// IsUntold says of a variable that its text does not name its type, so that the same text may be of two types and another text
	// of the same.
	IsUntold bool
	// Type is the one that the check of the package gave to a variable or, to a constant, its type and its value, empty when it is not
	// known. The text does not have it: who compares two versions adds it.
	Type string
	// RestsOn is what comes from elsewhere and is not known: the value of a constant or the type of a variable that is untold, which are
	// added too, or the lengths of the arrays in Seen. It is empty when all is known.
	RestsOn string
	// OnPointer says of a method that its receiver is a pointer: only a pointer, or what has an address, has the method.
	OnPointer bool
	// Whole is all of it, but for those members.
	Whole string
	// Members are the names of them, in the order in which the type has them, when the order can matter.
	Members []string
	// Order has the names of all the fields of a struct as it has them, those that are not exported too.
	Order []string
	// Parts are the texts of the fields of a struct, or of the methods of an interface, that are not declarations of their own, by name. They
	// are in Whole too.
	Parts map[string]string
	// IsInterface says that it is a type written as an interface, of which Methods has all the methods, by name, with their types: the text
	// without the names of the parameters. Embeds has the texts of what else it has in it, in order, and Frame what stands before it.
	IsInterface bool
	Methods     map[string]string
	Embeds      []string
	Frame       string
	// Types are what others see of the type of each member.
	Types []string
	// IsStruct says that it is a type written as a struct, and Fields how many fields that has, those that are not exported too.
	IsStruct bool
	// HasLiteral says whether another package can write a literal of a type, by its name or by one that leads to it.
	HasLiteral bool
	Fields     int
	// Tags are those of the fields that a type or a variable is written with, at any depth, by their path in it. A field with no tag
	// has an empty one.
	Tags map[string]string
	// In is the type that it is written inside of, for a field and for a method of an interface.
	In string
	// IsEmbedded says that it is a field that is written with its type alone, so that the type that it is in has what it has.
	IsEmbedded bool
	// Line is where it starts.
	Line int
}

// SameOrder says whether the fields that both versions of a struct have come in the same order.
func SameOrder(a, b Declared) bool {
	inBoth := func(fields, others []string) []string {
		return slices.DeleteFunc(slices.Clone(fields), func(name string) bool { return !slices.Contains(others, name) })
	}
	return slices.Equal(inBoth(a.Order, b.Order), inBoth(b.Order, a.Order))
}

// SameUnkeyed says whether a literal with no keys that another package could write of the first version of a struct has each
// of its values in the same field of the second, or in one of the same type with another name in its place. One can be written
// only while every field is exported, and only of a type that the other package can name, or that such a name leads to.
func SameUnkeyed(was, is Declared) bool {
	if !was.HasLiteral || was.Fields != len(was.Members) || was.Fields == 0 {
		return true
	}
	if is.Fields != was.Fields || is.Fields != len(is.Members) || !slices.Equal(was.Types, is.Types) {
		return false
	}
	for place, name := range was.Members {
		if at := slices.Index(is.Members, name); at >= 0 && at != place {
			return false
		}
	}
	return true
}

// TakesUnnamed says whether a struct with no name that another package wrote with the fields of the first version, and that
// could be assigned to it, still can to the second, as far as nothing else tells it: a field that is gone, or that has another
// name or type, is told by itself.
func TakesUnnamed(was, is Declared) bool {
	if was.Fields != len(was.Members) || was.Fields == 0 || !is.IsStruct {
		return true
	}
	return is.Fields <= was.Fields && SameOrder(was, is)
}

// tagsOf has the tag of each field of the structs that a type is written with.
func tagsOf(written ast.Expr) map[string]string {
	tags := map[string]string{}
	var gather func(ast.Expr, string)
	gather = func(written ast.Expr, before string) {
		if written == nil {
			return
		}
		ast.Inspect(written, func(node ast.Node) bool {
			structure, ok := node.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range structure.Fields.List {
				for _, name := range namesOfField(field) {
					at := before + "." + name.Name
					tags[at] = ""
					if field.Tag != nil {
						tags[at] = field.Tag.Value
					}
					gather(field.Type, at)
				}
			}
			return false
		})
	}
	gather(written, "")
	return tags
}

// DeclaredIn gives what the text of a Go file declares, in its order. A text with an error of syntax declares nothing, as a
// part of it would read as if the rest were gone.
func (a Around) DeclaredIn(text string) ([]Declared, error) {
	// The comments are left out, so that none is printed.
	files := token.NewFileSet()
	tree, err := parser.ParseFile(files, "", text, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	way := oneWay{lengths: a.nameWhole(files, tree), formulas: map[*ast.ArrayType]string{}}
	ast.Inspect(tree, func(node ast.Node) bool {
		if array, ok := node.(*ast.ArrayType); ok {
			at := files.PositionFor(array.Pos(), false).Offset
			way.formulas[array] = a.lengths[at]
			if number, isOnEach := a.numbers[at]; isOnEach {
				way.lengths[array] = number
			}
		}
		return true
	})
	ast.Inspect(tree, func(node ast.Node) bool {
		if structure, ok := node.(*ast.StructType); ok {
			structure.Fields = eachFieldAlone(structure.Fields)
			for _, field := range structure.Fields.List {
				inOneQuotes(field.Tag)
			}
		}
		return true
	})
	of := &declaration{around: a, files: files, way: way}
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
		return 0, regular.CauseOf(err).Error()
	}
	first := slices.MinFunc(list, func(a, b *scanner.Error) int { return a.Pos.Offset - b.Pos.Offset })
	return 1 + strings.Count(text[:first.Pos.Offset], "\n"), first.Msg
}

// declaration gathers what a file declares.
type declaration struct {
	around Around
	files  *token.FileSet
	way    oneWay
	found  []Declared
}

// add keeps a declaration with its line. One that is not visible shows nothing.
func (d *declaration) add(at token.Pos, declared Declared) {
	declared.Line = d.files.PositionFor(at, false).Line
	declared.Visible = declared.Visible || d.around.tied[declared.Name]
	if !declared.Visible {
		declared.Seen = ""
	}
	d.found = append(d.found, declared)
}

func (d *declaration) addFunction(function *ast.FuncDecl) {
	name := function.Name.Name
	declared := Declared{Name: name, Kind: coupling.FunctionDeclaration, Visible: ast.IsExported(name)}
	if function.Recv != nil && len(function.Recv.List) > 0 {
		owner := d.around.typeBehind(ownerOf(function.Recv.List[0].Type))
		declared.Name, declared.Kind = owner+"."+name, coupling.MethodDeclaration
		declared.Visible = declared.Visible && d.around.isReached(owner)
	}
	nameAllByPlace(function)
	declared.Whole = printed(function)
	if function.Recv != nil && len(function.Recv.List) > 0 {
		declared.OnPointer = d.around.withoutPointer(function.Recv.List[0])
	}
	declared.Seen = d.seen(function)
	declared.RestsOn = d.way.formulasIn(function)
	d.add(function.Name.Pos(), declared)
}

// withoutPointer makes a receiver one of the type alone, by its own name, and says whether it was a pointer to it.
func (a Around) withoutPointer(receiver *ast.Field) bool {
	pointer, isPointer := ast.Unparen(receiver.Type).(*ast.StarExpr)
	if isPointer {
		receiver.Type = pointer.X
	}
	receiver.Type = ast.Unparen(receiver.Type)
	name := ownerOf(receiver.Type)
	behind := a.typeBehind(name)
	if behind == name {
		return isPointer
	}
	receiver.Type = ast.NewIdent(behind)
	for ; name != behind; name = a.aliases[name] {
		isPointer = isPointer || a.pointers[name]
	}
	return isPointer
}

// seen is the text of what another package sees of a node, which keeps only that, in one way for all that is the same to Go. The names of one line share their type, so
// what is wanted whole of any of them is printed before.
//
// A struct that is written with no name stays whole, its tags and what it does not export too: all of it makes the type, and
// another package that writes one out has to write the same.
func (d *declaration) seen(node ast.Node) string {
	ast.Inspect(node, func(node ast.Node) bool {
		if _, isStruct := node.(*ast.StructType); isStruct {
			return true
		}
		return keepWhatIsSeen(node)
	})
	d.way.declaration(node)
	return printed(node)
}

// seenType is that text of a type alone.
func (d *declaration) seenType(written ast.Expr) string {
	of := &ast.ValueSpec{Type: written}
	d.seen(of)
	return printed(of.Type)
}

// inOneQuotes writes a tag between the same quotes whichever the file has.
func inOneQuotes(tag *ast.BasicLit) {
	if tag == nil {
		return
	}
	if text, err := strconv.Unquote(tag.Value); err == nil {
		tag.Value = strconv.Quote(text)
	}
}

// eachFieldAlone gives each field of a struct a line of its own.
func eachFieldAlone(fields *ast.FieldList) *ast.FieldList {
	alone := &ast.FieldList{}
	for _, each := range fields.List {
		if len(each.Names) == 0 {
			alone.List = append(alone.List, each)
		}
		for _, name := range each.Names {
			alone.List = append(alone.List, &ast.Field{Names: []*ast.Ident{name}, Type: each.Type, Tag: each.Tag})
		}
	}
	return alone
}

// addGroup adds the types, the constants or the variables that are declared together.
func (d *declaration) addGroup(group *ast.GenDecl) {
	for _, spec := range group.Specs {
		if spec, ok := spec.(*ast.TypeSpec); ok {
			d.addType(spec)
		}
	}
	if group.Tok == token.CONST {
		d.addConstants(valuesOf(group))
	} else {
		d.addVariables(valuesOf(group))
	}
}
