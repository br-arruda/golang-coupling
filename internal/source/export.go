package source

import (
	"crypto/sha256"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

// Exporter gives what the texts of Go files export. The versions of a file have most of their declarations in common, and to
// write one in its text costs more than to read it, so each is written once. It keeps what it wrote and not the texts that it
// got, which are large together.
type Exporter struct{ written map[identity]written }

// identity is the one of a declaration as a file has it, with all that its text comes from.
type identity [sha256.Size]byte

// written is the text of a declaration, whether its value depends on its place in its group, and the names in it that may be of
// imports.
type written struct {
	text       string
	usesIota   bool
	qualifiers []string
}

// Exports gives what the text of a Go file offers to other packages: a text for each exported declaration, for each type and
// for each exported method, by its name, "Name" or "Type.Method". A type that is not exported is here too, as another package
// that gets a value of it from a function or a variable can name its fields and its methods. Two versions of a declaration have the same
// text when nothing that another package can see of it differs: bodies, comments, tags, the names of parameters, of types
// too, and the fields that are not exported are not in it, nor how the code is laid out. Of a constant and of a variable it
// has the value as it is written. Before the declaration there is what its file imports by the names in it. A generated file is read like any other: those who use what it declares depend
// on it too. A text that is no Go file is an error.
//
// The functions, the methods, the constants and the variables that are not exported are given apart, in the same way: another
// package sees one only through a variable that is set from it.
func (e *Exporter) Exports(text string) (seen, inside map[string]string, err error) {
	// The comments are left out, so that none is printed.
	tree, err := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, err
	}
	if e.written == nil {
		e.written = map[identity]written{}
	}
	found := exports{e, text, tree.FileStart, &importedNames{tree: tree}, map[string]string{}, map[string]string{}}
	for _, declaration := range tree.Decls {
		switch declaration := declaration.(type) {
		case *ast.FuncDecl:
			found.addFunction(declaration)
		case *ast.GenDecl:
			found.addGroup(declaration)
		}
	}
	return found.seen, found.inside, nil
}

// exports is the text of each declaration that Exports gives, by its name.
type exports struct {
	by *Exporter
	// text is the one of the file, which starts at that position.
	text  string
	start token.Pos
	names *importedNames

	seen, inside map[string]string
}

// asInFile is what the file has between two positions.
func (e exports) asInFile(from, to token.Pos) string { return e.text[from-e.start : to-e.start] }

// written gives the text of a node, which comes from nothing but these parts of the file: one of a function or of a type, and
// the name, the type and the values of a constant or of a variable. What another package cannot see is taken from the node only
// when it is written, after which its positions are no longer those of the file.
func (e exports) written(node ast.Node, parts ...string) written {
	is := identity(sha256.Sum256([]byte(strings.Join(parts, "\x00"))))
	known, isKnown := e.by.written[is]
	if !isKnown {
		ast.Inspect(node, keepWhatIsSeen)
		known.text, known.qualifiers = printed(node), qualifiersIn(node)
		if values, isOfValues := node.(*ast.ValueSpec); isOfValues {
			known.usesIota = usesIota(values.Values)
		}
		e.by.written[is] = known
	}
	return known
}

// of are those that a function or a value with this name is one of.
func (e exports) of(name string) map[string]string {
	if ast.IsExported(name) {
		return e.seen
	}
	return e.inside
}

func (e exports) addFunction(function *ast.FuncDecl) {
	name := function.Name.Name
	texts := e.of(name)
	if function.Recv != nil && len(function.Recv.List) > 0 {
		owner, _ := receiverOf(function.Recv.List[0].Type)
		if owner == nil {
			return
		}
		name = owner.Name + "." + name
	}
	wrote := e.written(function, e.asInFile(function.Pos(), function.Type.End())) // without its body
	texts[name] = e.names.importing(wrote.qualifiers) + wrote.text
}

// addGroup adds the types, the constants or the variables that are declared together.
func (e exports) addGroup(group *ast.GenDecl) {
	var given givenValues
	keyword := group.Tok.String() + " " // only a constant is the length of an array, and only a variable has an address
	for place, spec := range group.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			wrote := e.written(spec, e.asInFile(spec.Pos(), spec.End()))
			e.seen[spec.Name.Name] = e.names.importing(wrote.qualifiers) + keyword + wrote.text
		case *ast.ValueSpec:
			// A constant with neither a type nor a value has those of the one before it.
			if spec.Type != nil || spec.Values != nil {
				given = e.givenBy(spec)
			}
			e.addValues(keyword, spec.Names, given, place)
		}
	}
}

// givenValues is the type and the values that constants or variables are declared with, each with its text in the file.
type givenValues struct {
	kind         ast.Expr
	values       []ast.Expr
	kindInFile   string
	valuesInFile []string
}

func (e exports) givenBy(spec *ast.ValueSpec) givenValues {
	all := givenValues{kind: spec.Type, values: spec.Values}
	if spec.Type != nil {
		all.kindInFile = e.asInFile(spec.Type.Pos(), spec.Type.End())
	}
	for _, value := range spec.Values {
		all.valuesInFile = append(all.valuesInFile, e.asInFile(value.Pos(), value.End()))
	}
	return all
}

// addValues adds constants or variables with what they are given, at that place of their group.
func (e exports) addValues(keyword string, names []*ast.Ident, given givenValues, place int) {
	for i, name := range names {
		own := &ast.ValueSpec{Names: []*ast.Ident{name}, Type: given.kind, Values: given.values}
		inFile := given.valuesInFile
		if len(given.values) == len(names) {
			own.Values, inFile = own.Values[i:i+1], inFile[i:i+1]
		}
		wrote := e.written(own, append([]string{name.Name, given.kindInFile}, inFile...)...)
		texts := e.of(name.Name)
		texts[name.Name] = e.names.importing(wrote.qualifiers) + keyword + wrote.text
		if wrote.usesIota {
			texts[name.Name] += iotaText + strconv.Itoa(place)
		}
	}
}

// NamesAnother says whether the type of a variable may be in another declaration than this text of it, which Exports gave: the
// type that it is written with names one that is not of Go, or it has none and its value has such a name.
func NamesAnother(text string) bool {
	declaration, _ := parsedText(text)
	group, ok := declaration.(*ast.GenDecl)
	if !ok {
		return true
	}
	declared, isOfValues := group.Specs[0].(*ast.ValueSpec)
	if !isOfValues {
		return namesAny(group.Specs[0].(*ast.TypeSpec).Type)
	}
	if declared.Type != nil {
		return namesAny(declared.Type)
	}
	return slices.ContainsFunc(declared.Values, namesAny)
}

// namesAny says whether an expression has a name that Go does not declare, but for those that it gives to fields and methods.
func namesAny(expression ast.Expr) bool {
	found := false
	ast.Inspect(expression, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Field:
			found = found || namesAny(node.Type)
			return false
		case *ast.KeyValueExpr:
			found = found || namesAny(node.Value)
			return false
		case *ast.Ident:
			found = found || types.Universe.Lookup(node.Name) == nil
		}
		return !found
	})
	return found
}

func usesIota(values []ast.Expr) bool {
	found := false
	for _, value := range values {
		ast.Inspect(value, func(node ast.Node) bool {
			name, ok := node.(*ast.Ident)
			found = found || ok && name.Name == "iota"
			return !found
		})
	}
	return found
}

// keepWhatIsSeen takes from a node what another package cannot see of it.
func keepWhatIsSeen(node ast.Node) bool {
	switch node := node.(type) {
	case *ast.FuncDecl:
		var names []*ast.Ident
		if node.Recv != nil && len(node.Recv.List) > 0 {
			_, names = receiverOf(node.Recv.List[0].Type)
		}
		parameters, own := eachAlone(node.Type.TypeParams)
		node.Type.TypeParams = parameters
		nameByPlace(append(names, own...), node.Type) // in one sequence, as a signature may have both
		node.Recv, node.Body = unnamed(node.Recv), nil
	case *ast.TypeSpec:
		parameters, names := eachAlone(node.TypeParams)
		node.TypeParams = parameters
		if len(names) > 0 {
			nameByPlace(names, parameters, node.Type) // and not its own name, which one of them may have
		}
	case *ast.FuncLit:
		node.Body = &ast.BlockStmt{}
	case *ast.FuncType:
		node.Params, node.Results = unnamed(node.Params), unnamed(node.Results)
	case *ast.StructType:
		node.Fields = exportedFields(node.Fields)
	}
	return true
}

// unnamed gives the type of each parameter.
func unnamed(parameters *ast.FieldList) *ast.FieldList {
	if parameters == nil {
		return nil
	}
	types := &ast.FieldList{}
	for _, each := range parameters.List {
		for range max(1, len(each.Names)) {
			types.List = append(types.List, &ast.Field{Type: each.Type})
		}
	}
	return types
}

// exportedFields gives the fields that another package can name, each one alone. An embedded type stays whatever its name:
// what it exports belongs to the struct too.
func exportedFields(fields *ast.FieldList) *ast.FieldList {
	seen := &ast.FieldList{}
	for _, each := range fields.List {
		if len(each.Names) == 0 {
			seen.List = append(seen.List, &ast.Field{Type: each.Type})
		}
		for _, name := range each.Names {
			if name.IsExported() {
				seen.List = append(seen.List, &ast.Field{Names: []*ast.Ident{name}, Type: each.Type})
			}
		}
	}
	return seen
}

// printed writes a node in one way however its lines were broken.
func printed(node ast.Node) string {
	var text strings.Builder
	if values, isOfValues := node.(*ast.ValueSpec); isOfValues {
		printValues(&text, values)
	} else {
		printNode(&text, node)
	}
	return text.String()
}

// printNode looks for the lines in the positions of the file, which this empty set of files does not have.
func printNode(text *strings.Builder, node ast.Node) {
	// It fails only when the text cannot be written, which a strings.Builder never refuses.
	_ = printer.Fprint(text, token.NewFileSet(), node)
}

// printValues writes constants or variables as the printer does.
func printValues(text *strings.Builder, values *ast.ValueSpec) {
	for i, name := range values.Names {
		if i > 0 {
			text.WriteString(", ")
		}
		text.WriteString(name.Name)
	}
	if values.Type != nil {
		text.WriteString(" ")
		printNode(text, values.Type)
	}
	if len(values.Values) > 0 {
		text.WriteString(" = ")
		printEach(text, values.Values)
	}
}

func printEach(text *strings.Builder, expressions []ast.Expr) {
	for i, each := range expressions {
		if i > 0 {
			text.WriteString(", ")
		}
		printExpression(text, each)
	}
}

// printExpression writes by itself what the rows of a table are made of. The printer writes each part of a literal once more
// for each literal that it is in, to know its size, and a table may be all that a file has.
func printExpression(text *strings.Builder, expression ast.Expr) {
	if of, isUnary := expression.(*ast.UnaryExpr); isUnary && of.Op == token.AND {
		text.WriteString("&")
		expression = of.X
	}
	switch expression := expression.(type) {
	case *ast.Ident:
		text.WriteString(expression.Name)
	case *ast.BasicLit:
		text.WriteString(expression.Value)
	case *ast.SelectorExpr:
		printExpression(text, expression.X)
		text.WriteString("." + expression.Sel.Name)
	case *ast.KeyValueExpr:
		printExpression(text, expression.Key)
		text.WriteString(": ")
		printExpression(text, expression.Value)
	case *ast.CompositeLit:
		if expression.Type != nil {
			printExpression(text, expression.Type)
		}
		text.WriteString("{")
		printEach(text, expression.Elts)
		text.WriteString("}")
	default:
		printNode(text, expression)
	}
}
