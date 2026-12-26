package source

import (
	"go/ast"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// addType adds a type and, when it is visible, the members that are declarations of their own: the exported fields of a
// struct and the exported methods of an interface.
func (d *declaration) addType(spec *ast.TypeSpec) {
	declared := Declared{Name: spec.Name.Name, Kind: coupling.TypeDeclaration, Visible: d.around.isReached(spec.Name.Name),
		HasLiteral: d.around.hasLiteral(spec.Name.Name), Tags: tagsOf(spec.Type)}
	if _, parameters := eachAlone(spec.TypeParams); len(parameters) > 0 {
		nameByPlace(parameters, spec.TypeParams, spec.Type)
	}
	structure, isStruct := spec.Type.(*ast.StructType)
	if isStruct {
		declared.IsStruct, declared.Parts = true, map[string]string{}
		declared.Fields = structure.Fields.NumFields() // before the members are taken out of it
		for _, field := range structure.Fields.List {
			for _, name := range namesOfField(field) {
				declared.Order = append(declared.Order, name.Name)
				declared.Parts[name.Name] = textOfField(field)
			}
		}
	}
	written, isInterface := spec.Type.(*ast.InterfaceType)
	var methods []*ast.Field
	if isInterface {
		declared.IsInterface, declared.Parts, methods = true, map[string]string{}, written.Methods.List
		for _, each := range methods {
			for _, name := range each.Names {
				declared.Parts[name.Name] = printed(each.Type)
			}
		}
	}
	var members []part
	var all *ast.FieldList
	if isStruct {
		all = structure.Fields
	}
	if declared.Visible {
		members = membersOf(spec)
	}
	if isStruct {
		for _, each := range members {
			declared.Members = append(declared.Members, each.name.Name)
		}
	}
	for _, each := range members {
		delete(declared.Parts, each.name.Name)
	}
	wholes := make([]string, len(members))
	for i, each := range members {
		wholes[i] = each.how() + printed(each.is)
		if each.tag != nil {
			wholes[i] += " " + each.tag.Value
		}
	}
	declared.Whole = printed(spec)
	if isStruct {
		structure.Fields = exportedFields(structure.Fields)
		if spec.Assign.IsValid() { // it only names a struct with no name
			structure.Fields = all
		}
	}
	declared.Seen = d.seen(spec)
	declared.RestsOn = d.way.formulasIn(spec)
	if isStruct && spec.Assign.IsValid() {
		declared.Whole += declared.Seen
	}
	for _, each := range members {
		declared.Types = append(declared.Types, d.seenType(each.is))
	}
	if isInterface {
		declared.Methods, declared.Embeds = methodsWritten(methods)
		declared.Frame = frameOf(spec)
	}
	d.add(spec.Name.Pos(), declared)
	for i, each := range members {
		d.add(each.name.Pos(), Declared{
			Name: declared.Name + "." + each.name.Name, Kind: each.kind, Visible: true, In: declared.Name, Whole: wholes[i], Seen: each.how() + declared.Types[i], IsEmbedded: each.isEmbedded,
			RestsOn: d.way.formulasIn(each.is),
		})
	}
}

// textOfField is what a field of a struct is, without its name.
func textOfField(field *ast.Field) string {
	if field.Tag != nil {
		return printed(field.Type) + " " + field.Tag.Value
	}
	return printed(field.Type)
}

// part is a member of a type that another package can name, and a declaration of its own.
type part struct {
	name *ast.Ident
	kind coupling.DeclarationKind
	is   ast.Expr
	tag  *ast.BasicLit
	// isEmbedded says that the type has the fields and the methods of this one too, which a field of the same name does not give.
	isEmbedded bool
}

// how is before the type of a member in its text.
func (p part) how() string {
	if p.isEmbedded {
		return "embedded "
	}
	return ""
}

// membersOf takes the members out of a type, which keeps the others: the fields that are not exported, the methods that are
// not, which no other package can write, and what an interface embeds.
func membersOf(spec *ast.TypeSpec) []part {
	var fields **ast.FieldList
	kind := coupling.FieldDeclaration
	switch of := spec.Type.(type) {
	case *ast.StructType:
		fields = &of.Fields
	case *ast.InterfaceType:
		fields, kind = &of.Methods, coupling.MethodDeclaration
	default:
		return nil
	}
	var members []part
	others := &ast.FieldList{}
	for _, field := range (*fields).List {
		names := field.Names
		if len(names) == 0 && kind == coupling.FieldDeclaration {
			names = namesOfField(field)
		}
		var hidden []*ast.Ident
		for _, name := range names {
			if name.IsExported() {
				members = append(members, part{name, kind, field.Type, field.Tag, len(field.Names) == 0})
			} else {
				hidden = append(hidden, name)
			}
		}
		if len(names) > 0 && len(hidden) == 0 {
			continue
		}
		if len(field.Names) == 0 {
			hidden = nil // what is embedded is written with no name
		}
		others.List = append(others.List, &ast.Field{Names: hidden, Type: field.Type, Tag: field.Tag})
	}
	*fields = others
	return members
}

// embeddedName is the name that an embedded type gives to its field, nil when it has a wrong form.
func embeddedName(embedded ast.Expr) *ast.Ident {
	switch embedded := embedded.(type) {
	case *ast.Ident:
		return &ast.Ident{NamePos: embedded.NamePos, Name: withoutPackage(embedded.Name)}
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
