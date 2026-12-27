package source

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"iter"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Resolved is what a declaration is to another package, given the texts that Exports gave of each declaration of its package by
// its name, more than one when files for different systems declare it. The names in what others see of the declaration are in the
// place of what they stand for: the target of an alias, what a type is defined as, what is embedded, the type of an exported field,
// of a parameter or of a result, and the value of a constant. So two versions are the same when others see the same, however it is
// written, and are not when what one of these names stands for changed.
//
// The import paths of the module, which this one starts, are written without it, so that another path for the whole of it changes none.
//
// A struct that is the type of something else stays a name: others reach what it has by the names of its fields, and each of
// these is a use of the struct by itself.
func Resolved(name, module string, textsOf func(name string) []string) []string {
	r := &resolver{textsOf: textsOf, module: module, places: map[use]int{{name: name}: 0}, known: map[use]string{}, open: map[use]int{}, lengths: lengthsOf(textsOf)}
	return r.each(name, func(declaration ast.Decl) string {
		if group, ok := declaration.(*ast.GenDecl); ok {
			return group.Tok.String() + " " + r.whole(declaration)
		}
		return r.whole(declaration)
	})
}

// NamesIn are the words of a text that Exports gave, each once: the names that Resolved may follow are among them, that of a method
// without its type.
func NamesIn(text string) []string {
	names := word.FindAllString(text, -1)
	slices.Sort(names)
	return slices.Clip(slices.Compact(names))
}

// NamesOfGo are those that every package has, and to which one may give a meaning of its own.
func NamesOfGo() []string { return types.Universe.Names() }

var word = regexp.MustCompile(`[\pL_][\pL\pN_]*`)

// resolver writes a declaration with what its names stand for.
type resolver struct {
	module  string
	textsOf func(name string) []string
	// known are the texts of what the names stand for, but for one that can still be another: the first time it has the text of each
	// type that was not written before, and the place of that type after it.
	known map[use]string
	// open are the names that are being written, with how many places there were.
	open map[use]int
	// places are the names that are written out once, by the order in which they were, and after that by their places: the types, which
	// may be in themselves, and what is not the same on each system. Where these are written out shows in the text, by "_", by "|" or
	// by the name that others know, so the text tells which one has a place. All else that has a name has none, as nothing in the text
	// would tell that it took one: two texts would then be the same with another type at that place.
	places  map[use]int
	lengths lengths
	// imports are those of the text that is written, by their names, as they are written.
	imports map[string]string
}

// use is a name as what it is to the declaration that has it.
type use struct {
	name string
	as   placeOfName
}

const (
	typeKeyword, functionKeyword = "type ", "func "
	iotaText                     = " with iota = "
	// placeSign is before the place of a type parameter, which a text has as "$1": this one can be in a name of Go.
	placeSign = "ǃ"
)

func (r *resolver) each(name string, write func(ast.Decl) string) []string {
	var written []string
	defer func(before map[string]string) { r.imports = before }(r.imports)
	for _, text := range slices.Compact(slices.Sorted(slices.Values(r.textsOf(name)))) { // the second of two would have only the places
		var declaration ast.Decl
		if declaration, r.imports = r.parsed(text); declaration != nil {
			text = write(declaration)
		}
		written = append(written, text)
	}
	slices.Sort(written)
	return slices.Compact(written)
}

// parsed is the declaration that a text has, with its types written in one way, and how to write each package that its file imports.
func (r *resolver) parsed(text string) (ast.Decl, map[string]string) {
	declaration, imports := parsedText(text)
	for name, importPath := range imports {
		imports[name] = r.packageNamed(name, importPath)
	}
	way := oneWay{isOwn: func(name string) bool { return len(r.textsOf(name)) > 0 }, imports: imports}
	switch declaration := declaration.(type) {
	case *ast.FuncDecl:
		way.declaration(declaration)
	case *ast.GenDecl:
		way.declaration(declaration.Specs[0])
		if spec, ok := declaration.Specs[0].(*ast.ValueSpec); ok {
			for _, each := range spec.Values {
				way.value(each)
			}
		}
	}
	return declaration, imports
}

// parsedText is the declaration that a text of Exports has, nil when it cannot be parsed again, with what its file imports by the
// names in it.
func parsedText(text string) (ast.Decl, map[string]string) {
	imports, text := splitImports(text)
	place := ""
	if at := strings.LastIndex(text, iotaText); at >= 0 {
		if _, err := strconv.Atoi(text[at+len(iotaText):]); err == nil {
			text, place = text[:at], text[at+len(iotaText):]
		}
	}
	tree, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+strings.ReplaceAll(text, "$", placeSign), parser.SkipObjectResolution)
	if err != nil || len(tree.Decls) != 1 {
		return nil, imports
	}
	if place != "" {
		ast.Inspect(tree, func(node ast.Node) bool {
			if name, ok := node.(*ast.Ident); ok && name.Name == "iota" {
				name.Name = place
			}
			return true
		})
	}
	return tree.Decls[0], imports
}

// whole writes all that others see of a declaration, but for its name.
func (r *resolver) whole(declaration ast.Decl) string {
	switch declaration := declaration.(type) {
	case *ast.FuncDecl:
		r.followParts(declaration.Type, ofValue)
		if declaration.Recv != nil {
			if _, isPointer := declaration.Recv.List[0].Type.(*ast.StarExpr); isPointer {
				return "*" + inOneLine(declaration.Type) // it is of the pointer alone
			}
		}
		return inOneLine(declaration.Type)
	case *ast.GenDecl:
		switch spec := declaration.Specs[0].(type) {
		case *ast.TypeSpec:
			if spec.TypeParams != nil {
				r.followFields(spec.TypeParams, ofValue)
			}
			spec.Type = r.follow(spec.Type, itself)
			spec.Name = ast.NewIdent("_")
			return inOneLine(spec)
		case *ast.ValueSpec:
			return r.value(spec)
		}
	}
	return ""
}

// value writes a constant or a variable as the value alone where it says no type.
func (r *resolver) value(spec *ast.ValueSpec) string {
	spec.Type = r.follow(spec.Type, ofValue)
	var values []string
	for _, each := range spec.Values {
		r.followParts(each, inValue)
		if _, isWord := each.(*ast.Ident); isWord {
			values = append(values, inOneLine(each))
			continue
		}
		if _, isLiteral := each.(*ast.BasicLit); isLiteral {
			values = append(values, inOneLine(each))
			continue
		}
		values = append(values, "("+inOneLine(&ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("_")}, Values: []ast.Expr{each}})+")")
	}
	value := strings.Join(values, ", ")
	if spec.Type == nil {
		return value
	}
	return "(" + inOneLine(spec.Type) + " = " + value + ")"
}

// place says what a name is to the declaration that has it.
type placeOfName int

const (
	// itself is the type that the declaration is, or that an interface embeds.
	itself placeOfName = iota
	// ofField is a type that a struct embeds, whose name is the one of a field.
	ofField
	// ofValue is the type of a value that others get or give.
	ofValue
	// inValue is a part of a value.
	inValue
	// called is what a value calls, of which it has what that gives.
	called
)

// follow puts what the names in an expression stand for in their place, and gives what to write for it.
func (r *resolver) follow(expression ast.Expr, as placeOfName) ast.Expr {
	if expression == nil {
		return nil
	}
	r.followParts(expression, as)
	if name, isName := expression.(*ast.Ident); isName { // which is the text of what it stands for
		name.Name = short(name.Name)
		return name
	}
	if text := inOneLine(expression); isLong(text) {
		return ast.NewIdent(short(text))
	}
	return expression
}

// mostOfText is how long the text of a part may be in the text of what it is a part of. A few lines of aliases, each of them twice the
// one before it, would be one with no end.
const mostOfText = 4096

func isLong(text string) bool { return len(text) > mostOfText }

// short is a text or, for a long one, what no other text has. It comes from the text alone, so that a part is the same wherever it is
// and by whatever name.
func short(text string) string {
	if !isLong(text) {
		return text
	}
	return fmt.Sprintf("#%x", sha256.Sum256([]byte(text)))
}

func (r *resolver) followParts(expression ast.Expr, as placeOfName) {
	switch expression := expression.(type) {
	case *ast.Ident:
		r.followName(expression, as)
	case *ast.BasicLit:
		expression.Value = sameLiteral(expression)
	case *ast.ParenExpr:
		expression.X = r.follow(expression.X, as)
	case *ast.StarExpr:
		expression.X = r.follow(expression.X, as)
	case *ast.UnaryExpr:
		expression.X = r.follow(expression.X, as)
	case *ast.BinaryExpr:
		expression.X = r.follow(expression.X, as)
		expression.Y = r.follow(expression.Y, as)
	case *ast.ArrayType:
		if number, isKnown := r.lengths.in(expression.Len); isKnown {
			expression.Len = number
		} else {
			expression.Len = r.follow(expression.Len, inValue)
		}
		expression.Elt = r.follow(expression.Elt, ofValue)
	case *ast.Ellipsis:
		expression.Elt = r.follow(expression.Elt, ofValue)
	case *ast.MapType:
		expression.Key = r.follow(expression.Key, ofValue)
		expression.Value = r.follow(expression.Value, ofValue)
	case *ast.ChanType:
		expression.Value = r.follow(expression.Value, ofValue)
	case *ast.FuncType:
		r.followFields(expression.TypeParams, ofValue)
		r.followFields(expression.Params, ofValue)
		r.followFields(expression.Results, ofValue)
	case *ast.StructType:
		r.followFields(expression.Fields, ofField)
	case *ast.InterfaceType:
		r.followFields(expression.Methods, itself)
	case *ast.IndexExpr:
		expression.X = r.follow(expression.X, as)
		expression.Index = r.follow(expression.Index, asArgument(as))
	case *ast.IndexListExpr:
		expression.X = r.follow(expression.X, as)
		for i, each := range expression.Indices {
			expression.Indices[i] = r.follow(each, asArgument(as))
		}
	case *ast.SelectorExpr:
		r.followSelector(expression, as)
	case *ast.SliceExpr:
		expression.X = r.follow(expression.X, as)
	case *ast.TypeAssertExpr:
		expression.Type = r.follow(expression.Type, ofValue)
	case *ast.CallExpr:
		expression.Fun = r.follow(expression.Fun, called)
		for i, each := range expression.Args {
			expression.Args[i] = r.follow(each, inValue)
		}
	case *ast.FuncLit:
		r.followParts(expression.Type, ofValue)
	case *ast.KeyValueExpr:
		expression.Value = r.follow(expression.Value, as)
	case *ast.CompositeLit:
		hasFields := mayBeStruct(expression.Type)
		expression.Type = r.follow(expression.Type, ofValue)
		for i, each := range expression.Elts {
			if pair, ok := each.(*ast.KeyValueExpr); ok && !hasFields {
				pair.Key = r.follow(pair.Key, inValue)
			}
			expression.Elts[i] = r.follow(each, inValue)
		}
	}
}

// mayBeStruct says whether the keys of a literal of a type may be the names of fields.
func mayBeStruct(written ast.Expr) bool {
	switch written.(type) {
	case *ast.ArrayType, *ast.MapType:
		return false
	default:
		return true
	}
}

// asArgument is what a type argument is to what has the type that it is given to.
func asArgument(as placeOfName) placeOfName { return min(max(as, ofValue), inValue) }

// followFields follows the types of parameters, of results or of members. One that is embedded has no name.
func (r *resolver) followFields(fields *ast.FieldList, embedded placeOfName) {
	if fields == nil {
		return
	}
	for _, each := range fields.List {
		if len(each.Names) == 0 {
			each.Type = r.follow(each.Type, embedded)
		} else if signature, isMethod := each.Type.(*ast.FuncType); isMethod && embedded == itself {
			r.followParts(signature, ofValue) // a method is written by its signature
		} else {
			each.Type = r.follow(each.Type, ofValue)
		}
	}
}

func (r *resolver) followName(name *ast.Ident, as placeOfName) {
	texts := r.textsOf(name.Name)
	if len(texts) == 0 {
		if stands, isAlias := goNames[name.Name]; isAlias { // in a value, or embedded
			name.Name = stands
		} else if dotted := r.imports[dot]; dotted != "" && name.IsExported() {
			name.Name = dotted + "." + name.Name
		}
		return
	}
	_, declaration := splitImports(texts[0])
	isType, isFunction := strings.HasPrefix(declaration, typeKeyword), strings.HasPrefix(declaration, functionKeyword)
	if isType && as != ofField && r.isAlias(texts) {
		r.putInPlace(name, use{name.Name, as}, func(declaration ast.Decl) string { return r.target(declaration, as) })
		return
	}
	if isType && as >= ofValue && r.isStruct(name.Name, map[string]bool{}) {
		if types.Universe.Lookup(name.Name) != nil { // without the struct the same text would be the type of Go
			name.Name = "own." + name.Name
		}
		return
	}
	shown := ""
	if name.IsExported() && (isType || isFunction) {
		shown = name.Name
	}
	switch {
	case isType:
		r.putOnce(name)
	case isFunction && as == called:
		r.putInPlace(name, use{name: name.Name + "()"}, r.given)
	default:
		r.putInPlace(name, use{name: name.Name}, r.whole)
	}
	name.Name = shown + name.Name
}

// putOnce puts what a type is in the place of its name the first time that the name is there, and its place after that.
func (r *resolver) putOnce(name *ast.Ident) {
	this := use{name: name.Name}
	if place, isWritten := r.places[this]; isWritten {
		name.Name = "#" + strconv.Itoa(place)
		return
	}
	r.places[this] = len(r.places)
	name.Name = onEachSystem(name.Name, r.each(name.Name, r.whole))
}

// putInPlace puts what a name stands for in its place, each time that it is there. A chain of names that each stand for the one before,
// twice, takes a time that grows with the square of their number, as each of them that others use is written by itself. It is meant: a
// number for one that was written before would be quicker, and would depend on the names and on their order, and not on what they are.
func (r *resolver) putInPlace(name *ast.Ident, this use, write func(ast.Decl) string) {
	before := len(r.places)
	if place, isWritten := r.places[this]; isWritten {
		name.Name = "#" + strconv.Itoa(place)
		return
	}
	if text, isKnown := r.known[this]; isKnown {
		name.Name = text
		return
	}
	if at, isOpen := r.open[this]; isOpen && at == before { // it is wrong, and stands for itself
		return
	}
	r.open[this] = before
	texts := r.each(name.Name, write)
	name.Name = onEachSystem(name.Name, texts)
	if len(texts) > 1 {
		r.places[this] = len(r.places)
	} else if len(r.places) == before {
		r.known[this] = name.Name
	}
	delete(r.open, this)
}

// onEachSystem is what a name stands for. When that is not the same on each system the name is there too, as nothing tells which of the
// texts is that of a system, and another name with the same ones may have them the other way around.
func onEachSystem(name string, texts []string) string {
	if len(texts) == 1 {
		return texts[0]
	}
	return name + "⟨" + strings.Join(texts, "|") + "⟩"
}

// isAlias says whether a name only is another one for a type, on each system.
func (r *resolver) isAlias(texts []string) bool {
	return !slices.ContainsFunc(texts, func(text string) bool {
		declaration, _ := parsedText(text)
		group, ok := declaration.(*ast.GenDecl)
		if !ok || group.Tok != token.TYPE {
			return true
		}
		return !group.Specs[0].(*ast.TypeSpec).Assign.IsValid()
	})
}

// target writes what an alias stands for, with the type parameters that it has.
func (r *resolver) target(alias ast.Decl, as placeOfName) string {
	spec := alias.(*ast.GenDecl).Specs[0].(*ast.TypeSpec)
	r.followFields(spec.TypeParams, ofValue)
	spec.Type = r.follow(spec.Type, as)
	if spec.TypeParams == nil {
		return inOneLine(spec.Type)
	}
	spec.Name = ast.NewIdent("_")
	return "(" + inOneLine(spec) + ")"
}

// followSelector writes a name of another package with the import path of that one, whatever the file calls it. In a value, what is
// before the dot may be of this package.
func (r *resolver) followSelector(selector *ast.SelectorExpr, as placeOfName) {
	if name, ok := selector.X.(*ast.Ident); ok && (as < inValue || len(r.textsOf(name.Name)) == 0) {
		name.Name = cmp.Or(r.imports[name.Name], name.Name)
		return
	}
	r.followMethod(selector, as)
	selector.X = r.follow(selector.X, min(as, inValue))
}

// packageNamed is the package that a file has by a name. Where it may be of more than one, the text has the name too, as another name of the
// file may be of the same ones, and one in the place of the other is a change.
func (r *resolver) packageNamed(name, importPaths string) string {
	paths := strings.Split(importPaths, betweenPaths)
	for i, each := range paths {
		paths[i] = r.written(each)
	}
	if len(paths) > 1 && name != dot {
		paths = append(paths, name)
	}
	return strings.Join(paths, betweenPaths)
}

// written is an import path as no name of Go is, and as no other path is when it is of the module.
func (r *resolver) written(importPath string) string {
	if below, isOfModule := BelowModule(importPath, r.module); isOfModule {
		return strconv.Quote("." + below)
	}
	return strconv.Quote(importPath)
}

// BelowModule is what an import path has after the one of a module, false when it is not of that module.
func BelowModule(importPath, module string) (below string, isOfModule bool) {
	below, isOfModule = strings.CutPrefix(importPath, module)
	return below, isOfModule && module != "" && (below == "" || below[0] == '/')
}

// followMethod puts what a method gives, or is where it is not called, beside its name, where the value that has it is written with its type.
func (r *resolver) followMethod(selector *ast.SelectorExpr, as placeOfName) {
	of := typeWrittenIn(selector.X)
	if of == "" {
		return
	}
	method := &ast.Ident{Name: of + "." + selector.Sel.Name}
	if len(r.textsOf(method.Name)) > 0 {
		r.followName(method, as)
		selector.Sel.Name += method.Name
	}
}

// typeWrittenIn is the name of the type of a value that is written out, or of the one that is there itself, empty for any other.
func typeWrittenIn(value ast.Expr) string {
	switch value := value.(type) {
	case *ast.ParenExpr:
		return typeWrittenIn(value.X)
	case *ast.StarExpr:
		return typeWrittenIn(value.X)
	case *ast.UnaryExpr:
		return typeWrittenIn(value.X)
	case *ast.CompositeLit:
		return ownerOf(value.Type)
	case *ast.Ident:
		return value.Name
	default:
		return ""
	}
}

// given writes what a function gives, which is what a value that calls it has of it.
func (r *resolver) given(function ast.Decl) string {
	declared, ok := function.(*ast.FuncDecl)
	if !ok {
		return ""
	}
	r.followFields(declared.Type.Results, ofValue)
	return "(" + inOneLine(&ast.FuncType{Params: &ast.FieldList{}, Results: declared.Type.Results}) + ")"
}

// isStruct says whether a type of the package is one on each system, written there or in what it is defined as. It keeps what it finds,
// where a name that is still looked at is none.
func (r *resolver) isStruct(name string, found map[string]bool) bool {
	if isOne, isKnown := found[name]; isKnown {
		return isOne
	}
	found[name] = false
	texts := r.textsOf(name)
	found[name] = len(texts) > 0 && !slices.ContainsFunc(texts, func(text string) bool {
		declaration, _ := r.parsed(text)
		group, ok := declaration.(*ast.GenDecl)
		if !ok || group.Tok != token.TYPE {
			return true
		}
		of := group.Specs[0].(*ast.TypeSpec).Type
		if _, isWritten := of.(*ast.StructType); isWritten {
			return false
		}
		return !r.isStruct(ownerOf(of), found)
	})
	return found[name]
}

// inOneLine is a node by its words, its signs and its literals, whatever lines and spaces it is printed with: the printer chooses these
// also by how long the text of a part is, and a part is written by its name in one version and written out in the other.
func inOneLine(node ast.Node) string {
	text := printed(node)
	if !strings.ContainsFunc(text, func(each rune) bool { return each != '_' && !unicode.IsLetter(each) && !unicode.IsDigit(each) }) {
		return text // a name, as most
	}
	var line []string
	end := 0
	for at, lexeme := range lexemes(text) {
		last := len(line) - 1
		switch {
		case last >= 0 && line[last] == "chan" && lexeme == "<-" && at == end:
			line[last] = "chan<-" // which only takes, and is no "chan (<-chan T)"
		case last >= 0 && line[last] == ";" && lexeme == "}":
			line[last] = lexeme // as on one line, where nothing comes between the last one and the end
		default:
			line = append(line, lexeme)
		}
		end = at + len(lexeme)
	}
	return strings.TrimSuffix(strings.Join(line, " "), " ;")
}

// lexemes are the words, the signs and the literals of a text, by where they are in it. The end of a line that ends a field or a
// statement is the sign ";", as in one line.
func lexemes(text string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		file := token.NewFileSet().AddFile("", -1, len(text))
		var scan scanner.Scanner
		scan.Init(file, []byte(text), nil, scanner.ScanComments)
		for {
			at, sign, lexeme := scan.Scan()
			if sign == token.EOF {
				return
			}
			if sign.IsOperator() {
				lexeme = sign.String()
			}
			if !yield(file.Offset(at), lexeme) {
				return
			}
		}
	}
}

// sameLiteral writes a number, a character or a text in the one way that all that are the same have.
func sameLiteral(literal *ast.BasicLit) string {
	value := constant.MakeFromLiteral(literal.Value, literal.Kind, 0)
	if value.Kind() == constant.Unknown {
		return literal.Value
	}
	text := value.ExactString()
	if literal.Kind != token.INT && literal.Kind != token.STRING { // each of these has a type of its own
		text += " " + strings.ToLower(literal.Kind.String())
	}
	return text
}
