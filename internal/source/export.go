package source

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"strings"
)

// Exports gives what the text of a Go file offers to other packages: a text for each exported declaration, and for each
// exported method of an exported type, by its name, "Name" or "Type.Method". Two versions of a declaration have the same
// text when nothing that another package can see of it differs: bodies, comments, tags, the names of parameters, of types
// too, and the fields that are not exported are not in it, nor how the code is laid out. Of a constant and of a variable it
// has the value as it is written. A generated file offers nothing that a person decided, so one whose comments tell it exports
// nothing here; IsGeneratedName tells the others. A text that is no Go file is an error.
func Exports(text string) (map[string]string, error) {
	clause, err := parser.ParseFile(token.NewFileSet(), "", text, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return nil, err
	}
	if hasMark(clause) {
		return map[string]string{}, nil
	}
	// The comments are left out from here on, so that none is printed.
	tree, err := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	ast.Inspect(tree, keepWhatIsSeen)
	found := exports{}
	for _, declaration := range tree.Decls {
		switch declaration := declaration.(type) {
		case *ast.FuncDecl:
			found.addFunction(declaration)
		case *ast.GenDecl:
			found.addGroup(declaration)
		}
	}
	return found, nil
}

// exports is the text of each exported declaration, by its name.
type exports map[string]string

func (e exports) addFunction(function *ast.FuncDecl) {
	name := function.Name.Name
	if !ast.IsExported(name) {
		return
	}
	if function.Recv != nil && len(function.Recv.List) > 0 {
		owner, _ := receiverOf(function.Recv.List[0].Type)
		if owner == nil || !owner.IsExported() {
			return
		}
		name = owner.Name + "." + name
	}
	e[name] = printed(function)
}

// addGroup adds the types, the constants or the variables that are declared together.
func (e exports) addGroup(group *ast.GenDecl) {
	var given ast.ValueSpec
	for place, spec := range group.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			if spec.Name.IsExported() {
				e[spec.Name.Name] = printed(spec)
			}
		case *ast.ValueSpec:
			// A constant with neither a type nor a value has those of the one before it.
			if spec.Type != nil || spec.Values != nil {
				given = *spec
			}
			e.addValues(spec.Names, given, place)
		}
	}
}

// addValues adds constants or variables with what they are given, at that place of their group.
func (e exports) addValues(names []*ast.Ident, given ast.ValueSpec, place int) {
	for i, name := range names {
		if !name.IsExported() {
			continue
		}
		own := ast.ValueSpec{Names: []*ast.Ident{name}, Type: given.Type, Values: given.Values}
		if len(given.Values) == len(names) {
			own.Values = given.Values[i : i+1]
		}
		e[name.Name] = printed(&own)
		if usesIota(own.Values) {
			e[name.Name] += fmt.Sprintf(" with iota = %d", place)
		}
	}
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
		if node.Recv != nil && len(node.Recv.List) > 0 {
			_, names := receiverOf(node.Recv.List[0].Type)
			nameByPlace(names, node.Type)
		}
		parameters, names := eachAlone(node.Type.TypeParams)
		node.Type.TypeParams = parameters
		nameByPlace(names, node.Type)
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

// printed writes a node in one way however its lines were broken: the printer looks for them in the positions of the file,
// which this empty set of files does not have.
func printed(node ast.Node) string {
	var text strings.Builder
	// It fails only when the text cannot be written, which a strings.Builder never refuses.
	_ = printer.Fprint(&text, token.NewFileSet(), node)
	return text.String()
}
