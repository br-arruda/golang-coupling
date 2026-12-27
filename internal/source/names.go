package source

import (
	"go/ast"
)

// names are those that the files of a package give, with what they write of each.
type names struct {
	// declared are the ones at the top of a file, but for the methods.
	declared map[string]declaredName
	// methods are those of each type, and members the types of the fields and of the methods with each name, of any type.
	methods map[string][]*ast.FuncDecl
	members map[string][]ast.Expr
	// parameters are the names of type parameters.
	parameters map[string]bool
	around     Around
}

// declaredName is what has one name. There may be several, in files that no build has together.
type declaredName struct {
	types     []*ast.TypeSpec
	functions []*ast.FuncType
	values    []valueSpec
}

func namesOf(files []*ast.File, around Around) names {
	n := names{map[string]declaredName{}, map[string][]*ast.FuncDecl{}, map[string][]ast.Expr{}, map[string]bool{}, around}
	for _, file := range files {
		for _, declaration := range file.Decls {
			switch declaration := declaration.(type) {
			case *ast.FuncDecl:
				n.addFunction(declaration)
			case *ast.GenDecl:
				for _, value := range valuesOf(declaration) {
					of := n.declared[value.name.Name]
					of.values = append(of.values, value)
					n.declared[value.name.Name] = of
				}
			}
		}
		for spec := range typeSpecsOf(file) {
			n.addType(spec)
		}
	}
	return n
}

func (n names) addType(spec *ast.TypeSpec) {
	of := n.declared[spec.Name.Name]
	of.types = append(of.types, spec)
	n.declared[spec.Name.Name] = of
	n.addParameters(spec.TypeParams)
	ast.Inspect(spec.Type, func(node ast.Node) bool {
		if field, ok := node.(*ast.Field); ok {
			for _, name := range namesOfField(field) {
				n.members[name.Name] = append(n.members[name.Name], field.Type)
			}
		}
		return true
	})
}

// namesOfField are those that a field has or, when it is embedded, the one of its type.
func namesOfField(field *ast.Field) []*ast.Ident {
	if len(field.Names) > 0 {
		return field.Names
	}
	if name := embeddedName(field.Type); name != nil {
		return []*ast.Ident{name}
	}
	return nil
}

func (n names) addFunction(function *ast.FuncDecl) {
	name := function.Name.Name
	if function.Recv == nil || len(function.Recv.List) == 0 {
		of := n.declared[name]
		of.functions = append(of.functions, function.Type)
		n.declared[name] = of
		n.addParameters(function.Type.TypeParams)
		return
	}
	receiver := function.Recv.List[0].Type
	owner := n.around.typeBehind(ownerOf(receiver))
	n.methods[owner] = append(n.methods[owner], function)
	n.members[name] = append(n.members[name], function.Type)
	ast.Inspect(receiver, func(node ast.Node) bool {
		if parameter, ok := node.(*ast.Ident); ok && parameter.Name != ownerOf(receiver) {
			n.parameters[parameter.Name] = true
		}
		return true
	})
}

func (n names) addParameters(parameters *ast.FieldList) {
	if parameters == nil {
		return
	}
	for _, each := range parameters.List {
		for _, name := range each.Names {
			n.parameters[name.Name] = true
		}
	}
}
