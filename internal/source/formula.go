package source

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

// formulas write what a value that is not known comes from, so that it is the same in two versions of a package when its text is:
// a name that has a known value is written as that value, and any other of the package as what the package gives to it.
type formulas struct {
	*judge
	written map[types.Object]writtenValue
	told    map[types.Object]formula
	members map[*ast.Ident]bool // the names that only the value or the type before them gives a meaning to
	// undeclared are the names of each file that undeclaredIn was asked for.
	undeclared map[*ast.File]map[string]bool
	// unknown is how many names were written of which nothing tells the value.
	unknown int
}

type formula struct {
	text      string
	isUnknown bool // in some part
}

// writtenValue is what a package gives to a name: the parts of its declaration, and the place of a constant in its group.
type writtenValue struct {
	parts []ast.Node
	place int
}

// keepFormulas keeps those of the constants at the top of a package and of the lengths of its arrays, where they are not known.
func (j *judge) keepFormulas() {
	f := &formulas{judge: j, written: givenAtTop(j.checked), told: map[types.Object]formula{}, members: map[*ast.Ident]bool{}, undeclared: map[*ast.File]map[string]bool{}}
	scope := j.pkg.types.Scope()
	for _, name := range scope.Names() {
		if object, ok := scope.Lookup(name).(*types.Const); ok && j.unsureConstants[object] {
			j.formulas[TypeName{j.pkg.Identity(), name}] = f.object(object)
		}
	}
	for _, each := range j.files {
		file := j.fromRoot(each.Path)
		ast.Inspect(each.tree, func(node ast.Node) bool {
			if array, from := lengthOf(node); slices.ContainsFunc(from, func(length ast.Expr) bool { return !j.knowsAll(length) }) {
				if j.lengths[file] == nil {
					j.lengths[file] = map[int]string{}
				}
				at := j.positions.PositionFor(array.Pos(), false).Offset
				for _, length := range from {
					j.lengths[file][at] += f.text(length, 0) + ";"
				}
			}
			_, isInFunction := node.(*ast.BlockStmt)
			return !isInFunction // no other package sees what is in one
		})
	}
	f.keepBehind()
}

// lengthOf is the array that a node writes with the expressions that its length comes from, none for any other node.
func lengthOf(node ast.Node) (*ast.ArrayType, []ast.Expr) {
	switch node := node.(type) {
	case *ast.ArrayType:
		if node.Len != nil && !isCounted(node) {
			return node, []ast.Expr{node.Len}
		}
	case *ast.CompositeLit:
		if array, ok := node.Type.(*ast.ArrayType); ok && isCounted(array) {
			return array, keysOf(node)
		}
	}
	return nil, nil
}

// givenAtTop are the constants, the variables and the types at the top of the files.
func givenAtTop(checked checked) map[types.Object]writtenValue {
	all := map[types.Object]writtenValue{}
	for _, file := range checked.files {
		for spec := range typeSpecsOf(file.tree) {
			all[checked.info.Defs[spec.Name]] = writtenValue{parts: []ast.Node{spec.Type}}
		}
		for _, each := range file.tree.Decls {
			group, ok := each.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, each := range valuesOf(group) {
				of := writtenValue{place: each.place}
				if each.typed != nil {
					of.parts = append(of.parts, each.typed)
				}
				if each.typed == nil || group.Tok == token.CONST { // the type of a variable is all that a constant may rest on
					for _, value := range each.own() {
						of.parts = append(of.parts, value)
					}
				}
				all[checked.info.Defs[each.name]] = of
			}
		}
	}
	return all
}

// text writes a node of the declaration that has this place in its group.
func (f *formulas) text(node ast.Node, place int) string {
	switch node := node.(type) {
	case *ast.ParenExpr:
		return f.text(node.X, place)
	case *ast.BasicLit:
		return f.value(types.Typ[untypedOf[node.Kind]], constant.MakeFromLiteral(node.Value, node.Kind, 0))
	case *ast.Ident:
		return f.named(node, place)
	case *ast.SelectorExpr:
		if qualifier, ok := node.X.(*ast.Ident); ok {
			switch meant := f.objectOf(qualifier).(type) {
			case nil:
				if before := f.before(qualifier); before != "" {
					return before + "." + node.Sel.Name
				}
			case *types.PkgName:
				if f.info.Uses[node.Sel] == nil {
					f.unknown++
					return strconv.Quote(f.inTexts(meant.Imported().Path())) + "." + node.Sel.Name
				}
				return f.named(node.Sel, place)
			}
		}
	}
	before := f.unknown
	text := f.parts(node, place)
	if of, ok := node.(ast.Expr); ok && f.unknown == before && !usesIota([]ast.Expr{of}) {
		if known := f.info.Types[of]; known.Value != nil {
			return f.value(known.Type, known.Value)
		}
	}
	return text
}

var untypedOf = map[token.Token]types.BasicKind{
	token.INT: types.UntypedInt, token.FLOAT: types.UntypedFloat, token.IMAG: types.UntypedComplex, token.CHAR: types.UntypedRune, token.STRING: types.UntypedString,
}

func (f *formulas) value(of types.Type, value constant.Value) string {
	return f.typed(of) + " " + value.ExactString()
}

// typed writes a type with what each one that has a name in it is defined as, as neither a name nor a value tells how many bytes there are, nor
// how a division is made. What only a call gives is left out: a type that has methods would else bring most of a project.
func (f *formulas) typed(of types.Type) string {
	var text strings.Builder
	text.WriteString(f.textOf(of))
	seen := map[types.Type]bool{}
	left := []types.Type{of}
	for len(left) > 0 {
		next := types.Unalias(left[0])
		left = left[1:]
		if seen[next] {
			continue
		}
		seen[next] = true
		switch next := next.(type) {
		case *types.Interface, *types.Signature:
			continue
		case *types.Named:
			text.WriteString("," + f.textOf(next.Origin()) + "=")
			switch is := next.Origin().Underlying().(type) {
			case *types.Interface, *types.Signature:
				_, _ = fmt.Fprintf(&text, "%T", is)
			default:
				text.WriteString(f.textOf(is))
			}
		}
		left = append(left, partsOf(next)...)
	}
	return text.String()
}

// packageOf writes what a name that nothing declares may stand for: the import with no name of its own whose path gives it or, when
// that is not certain, any of them.
func (f *formulas) packageOf(name *ast.Ident) string {
	f.unknown++
	file := f.fileOf(name)
	var untold []string
	for _, each := range f.importsOf(file.tree, f.pkg) {
		if each.name == "" {
			untold = append(untold, each.written)
		}
	}
	giving := giversOfNames(f.undeclaredIn(file), untold)
	text := f.anyOf(giving.of(name.Name))
	if text != "" && !giving.isToldApart(name.Name) {
		text += "." + name.Name
	}
	return text
}

// anyOf writes that a name is of one of these packages, which are as a file imports them. Each path that is found by the imports of a file
// comes into a formula here, as the one of now.
func (f *formulas) anyOf(written []string) string {
	return Known{Absent: func(importPath string) string { return f.inTexts(f.resolve(f.pkg.Module, importPath)) }}.anyOf(written)
}

// before writes the package that a qualifier that nothing declares stands for, or what it may be, empty when it is the name of a value.
func (f *formulas) before(qualifier *ast.Ident) string {
	switch from := f.sourcesOf(qualifier); {
	case len(from.values) == 0 && len(from.packages) == 0:
		return f.packageOf(qualifier)
	case len(from.packages) == 0:
		return ""
	case len(from.values) == 0 && len(from.packages) == 1:
		f.unknown++
		return f.anyOf(from.packages)
	default:
		f.unknown++
		return f.anyOf(slices.Concat(from.packages, from.values)) + "." + qualifier.Name
	}
}

// dotted writes the package that a name that nothing declares is of, when the file has an import with a dot, empty for none.
func (f *formulas) dotted(name *ast.Ident) string {
	if !name.IsExported() {
		return ""
	}
	return f.anyOf(f.importsAround(name, func(given *ast.Ident) bool { return given != nil && given.Name == dot }))
}

// importsAround are the paths that the file of a name imports, of those whose own name, nil where the file gives none, is as wanted.
func (f *formulas) importsAround(name *ast.Ident, isWanted func(given *ast.Ident) bool) []string {
	var paths []string
	for _, file := range f.files {
		if file.tree.FileStart <= name.Pos() && name.Pos() < file.tree.FileEnd {
			for _, spec := range file.tree.Imports {
				if importPath, err := strconv.Unquote(spec.Path.Value); err == nil && isWanted(spec.Name) {
					paths = append(paths, importPath)
				}
			}
		}
	}
	return paths
}

// parts writes a node by what it is and by each node that is in it.
func (f *formulas) parts(node ast.Node, place int) string {
	var text strings.Builder
	_, _ = fmt.Fprintf(&text, "%T", node)
	switch node := node.(type) {
	case *ast.BinaryExpr:
		text.WriteString(node.Op.String())
	case *ast.UnaryExpr:
		text.WriteString(node.Op.String())
	case *ast.SelectorExpr:
		f.members[node.Sel] = true
	case *ast.CompositeLit:
		f.keepMembers(node)
	}
	text.WriteString("(")
	ast.Inspect(node, func(part ast.Node) bool {
		if _, isComment := part.(*ast.CommentGroup); part != nil && part != node && !isComment {
			text.WriteString(f.text(part, place) + ",")
		}
		return part == node
	})
	text.WriteString(")")
	return text.String()
}

// keepMembers keeps the keys of a literal that may be fields: those of one that is known to be no array, slice or map, or is not known.
func (f *formulas) keepMembers(literal *ast.CompositeLit) {
	switch underlying(pointedBy(f.info.TypeOf(literal))).(type) {
	case *types.Array, *types.Slice, *types.Map:
		return
	}
	for _, key := range keysOf(literal) {
		if name, ok := key.(*ast.Ident); ok {
			f.members[name] = true
		}
	}
}

// objectOf is what a name stands for, nil when nothing in what was read declares it. The check of Go does not look at what a type that is not
// known is given, as at T in kit.G[T], and each name in it is then the one that its file or its package has.
func (f *formulas) objectOf(name *ast.Ident) types.Object {
	if f.members[name] {
		return f.info.Uses[name]
	}
	return meaning{Info: f.info, pkg: f.pkg.types}.meaningOf(name)
}

func (f *formulas) named(name *ast.Ident, place int) string {
	object := f.objectOf(name)
	switch {
	case object == nil:
		if declared := f.info.Defs[name]; declared == nil || isEmbedded(declared) { // which has the name of the type that it uses
			f.unknown++
			if from := f.dotted(name); from != "" && !f.members[name] {
				return from + "." + name.Name
			}
		}
		return name.Name
	case object == types.Universe.Lookup("iota"):
		return strconv.Itoa(place)
	default:
		return f.object(object)
	}
}

// object writes what a name stands for.
func (f *formulas) object(object types.Object) string {
	told, isTold := f.told[object]
	if !isTold {
		f.told[object] = formula{f.whole(object), true} // for one that is wrong and rests on itself
		before := f.unknown
		told.text = f.meaning(object)
		told.isUnknown, f.unknown = f.unknown > before, before
		f.told[object] = told
	}
	if told.isUnknown {
		f.unknown++
	}
	return told.text
}

// whole is a name with the package that it is of, for what a package has at its top.
func (f *formulas) whole(object types.Object) string {
	if object.Pkg() != nil && object.Parent() == object.Pkg().Scope() {
		return strconv.Quote(f.inTexts(object.Pkg().Path())) + "." + object.Name()
	}
	return object.Name()
}

func (f *formulas) meaning(object types.Object) string {
	written, isWritten := f.written[object]
	switch object := object.(type) {
	case *types.Const:
		return f.constant(object)
	case *types.TypeName:
		switch {
		case isWritten:
			return f.whole(object) + "=" + f.allOf(written)
		case object.Pkg() != nil:
			f.unknown++
			// The formula may call what it names, so an interface or a function is told whole here, as typed does not.
			return f.whole(object) + "=" + f.textOf(object.Type().Underlying()) + "," + f.typed(object.Type())
		}
	case *types.Var:
		if isWritten {
			return f.allOf(written)
		}
		f.unknown++
		return f.typed(object.Type())
	}
	return f.whole(object)
}

// constant writes the value of one or, when that is not known, what it comes from.
func (f *formulas) constant(object *types.Const) string {
	isComputed := object.Val().Kind() != constant.Unknown
	if !f.unsureConstants[object] && isComputed {
		return f.value(object.Type(), object.Val())
	}
	if written, isWritten := f.written[object]; isWritten {
		before := f.unknown
		text := f.allOf(written)
		if f.unknown == before && isComputed {
			return f.value(object.Type(), object.Val())
		}
		return text
	}
	f.unknown++
	if pkg := f.byPath[object.Pkg().Path()]; pkg != nil && f.formulas[TypeName{pkg.Identity(), object.Name()}] != "" {
		return f.formulas[TypeName{pkg.Identity(), object.Name()}]
	}
	return f.whole(object)
}

// most is how long a formula may be. The constants of a few lines, each of them twice the one before it, would be one with no end.
const most = 4096

func (f *formulas) allOf(written writtenValue) string {
	var text strings.Builder
	for _, each := range written.parts {
		text.WriteString(f.text(each, written.place) + ";")
	}
	if text.Len() > most {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(text.String())))
	}
	return text.String()
}
