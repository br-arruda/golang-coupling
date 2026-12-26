package source

import (
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"sort"
)

// form is how much of a declaration a check gets.
type form int

const (
	whole form = iota
	// withoutOwnTypes has nothing in the place of each type that is declared within the declaration, as in the body of a function.
	withoutOwnTypes
	withoutBody
	// withoutResults has the body again, as each of the next two, and the results have no types that are known.
	withoutResults
	withoutParameters
	// withoutSignature has none of the types of both.
	withoutSignature
	// plainMembers has the types of only those fields and methods that name others, and compute and declare nothing.
	plainMembers
	namesOnly
	leftOut
)

// after is the next shorter one of a declaration that has it.
func (f form) after(declaration ast.Node) form {
	function, isFunction := declaration.(*ast.FuncDecl)
	spec, isType := declaration.(*ast.TypeSpec)
	switch {
	case f == whole && len(typesWithin(declaration)) > 0:
		return withoutOwnTypes
	case f < withoutBody && isFunction && function.Body != nil:
		return withoutBody
	case f < withoutSignature && isFunction && function.Body != nil:
		return f + 1
	case f < plainMembers && isType && isWrittenOut(spec.Type):
		return plainMembers
	case f < namesOnly:
		return namesOnly
	default:
		return leftOut
	}
}

// shortening looks for how much of each declaration of some files a check ends with.
type shortening struct {
	files []*ast.File
	// ends runs the check, and says whether it came to its end.
	ends func(files []*ast.File) bool
	all  []ast.Node
	// forms has each declaration that is not whole.
	forms map[ast.Node]form
}

// checkShortened runs a check of some files, which is told whether it came to its end. When it did not, it runs it again with a shorter
// form of a declaration that it does not end with, until it ends. So the last one that ran ended, and what this gives are the
// declarations that it did not have whole: the functions, and the specs of the others.
func checkShortened(files []*ast.File, ends func(files []*ast.File) bool) map[ast.Node]bool {
	s := &shortening{files, ends, declarationsIn(files), map[ast.Node]form{}}
	if s.endsUpTo(len(s.all)-1, s.all) {
		return nil
	}
	s.shorten()
	s.giveBack()
	if !s.endsUpTo(len(s.all)-1, s.all) {
		ends(nil)
	}
	shortened := map[ast.Node]bool{}
	for each := range s.forms {
		shortened[each] = true
	}
	return shortened
}

// endsUpTo runs the check with no declaration after this one.
func (s *shortening) endsUpTo(last int, declarations []ast.Node) bool {
	some := maps.Clone(s.forms)
	for _, each := range declarations[last+1:] {
		some[each] = leftOut
	}
	defer hideTypesWithin(some)()
	return s.ends(inForms(s.files, func(each ast.Node) form { return some[each] }))
}

// shorten finds forms that the check ends with, if there are any.
func (s *shortening) shorten() {
	for found := 0; ; found++ {
		left := slices.DeleteFunc(slices.Clone(s.all), func(each ast.Node) bool { return s.forms[each] == leftOut })
		if len(left) == 0 {
			return
		}
		// The check ends with those before this one alone, and not with it.
		first := sort.Search(len(left)-1, func(at int) bool { return !s.endsUpTo(at, left) })
		for isEnded := false; !isEnded && s.forms[left[first]] != leftOut; isEnded = s.endsUpTo(first, left) {
			s.forms[left[first]] = s.forms[left[first]].after(left[first])
		}
		// A file with this many of them may have a lot, and is not worth a search of each: twice as many go with it each time.
		const few = 4
		if found >= few {
			for _, each := range left[first+1 : min(first+1<<(found-few+1), len(left))] {
				s.forms[each] = s.forms[each].after(each)
			}
		}
		if s.endsUpTo(len(s.all)-1, s.all) {
			return
		}
	}
}

// giveBack makes whole again those that were shortened only with another: all that the check ends with by themselves, or each half of them
// where it does not end with all, and so on. The runs have a limit, so in a file with many that it does not end with some may stay short.
func (s *shortening) giveBack() {
	isSound := func(declaration ast.Node) bool {
		return s.forms[declaration] != whole && s.ends(inForms(s.files, func(each ast.Node) form {
			if each == declaration {
				return whole
			}
			return leftOut
		}))
	}
	groups := [][]ast.Node{slices.DeleteFunc(slices.Clone(s.all), func(each ast.Node) bool { return !isSound(each) })}
	const most = 128
	for at := 0; at < min(len(groups), most); at++ {
		group, short := groups[at], maps.Clone(s.forms)
		for _, each := range group {
			delete(s.forms, each)
		}
		if s.endsUpTo(len(s.all)-1, s.all) {
			continue
		}
		s.forms = short
		if half := len(group) / 2; half > 0 {
			groups = append(groups, group[:half], group[half:])
		}
	}
}

// declarationsIn are those at the top of the files, but for the imports: each function, and each spec of the others.
func declarationsIn(files []*ast.File) []ast.Node {
	var all []ast.Node
	for _, file := range files {
		for _, each := range file.Decls {
			group, isGroup := each.(*ast.GenDecl)
			if !isGroup {
				all = append(all, each)
				continue
			}
			for _, spec := range group.Specs {
				if group.Tok != token.IMPORT {
					all = append(all, spec)
				}
			}
		}
	}
	return all
}

// inForms are the files with each declaration in its form. The names are those of the files themselves, so that what a check tells of
// one is found by it.
func inForms(files []*ast.File, formOf func(ast.Node) form) []*ast.File {
	made := make([]*ast.File, len(files))
	for i, file := range files {
		short := *file
		short.Decls = nil
		for _, each := range file.Decls {
			switch each := each.(type) {
			case *ast.GenDecl:
				group := *each
				group.Specs = nil
				for _, spec := range each.Specs {
					if formOf(spec) != leftOut {
						group.Specs = append(group.Specs, specIn(spec, formOf(spec)))
					}
				}
				if len(group.Specs) > 0 || len(each.Specs) == 0 {
					short.Decls = append(short.Decls, &group)
				}
			case *ast.FuncDecl:
				if formOf(each) != leftOut {
					short.Decls = append(short.Decls, functionIn(each, formOf(each)))
				}
			default:
				short.Decls = append(short.Decls, each)
			}
		}
		made[i] = &short
	}
	return made
}

// typesWithin are the types that are declared inside a declaration, wherever a function has them.
func typesWithin(declaration ast.Node) []*ast.TypeSpec {
	var within []*ast.TypeSpec
	ast.Inspect(declaration, func(node ast.Node) bool {
		if spec, ok := node.(*ast.TypeSpec); ok && node != declaration {
			within = append(within, spec)
		}
		return true
	})
	return within
}

// hideTypesWithin puts nothing in the place of the types that are declared inside the declarations of these forms, in the files
// themselves, so that all that is around them stays the same for who reads what the check tells of it. What it gives puts them back.
func hideTypesWithin(forms map[ast.Node]form) (restore func()) {
	hidden := map[*ast.TypeSpec]ast.Expr{}
	for declaration, in := range forms {
		if in == whole {
			continue
		}
		for _, spec := range typesWithin(declaration) {
			hidden[spec] = spec.Type
		}
	}
	for spec, written := range hidden {
		spec.Type = unknownAt(written)
	}
	return func() {
		for spec, written := range hidden {
			spec.Type = written
		}
	}
}

func functionIn(function *ast.FuncDecl, in form) *ast.FuncDecl {
	short, signature := *function, *function.Type
	if in == withoutBody || in >= namesOnly {
		short.Body = nil
	}
	if in == withoutResults || in == withoutSignature {
		signature.Results = withTypes(signature.Results, unknownAt(function))
	}
	if in == withoutParameters || in == withoutSignature {
		signature.Params = withTypes(signature.Params, unknownAt(function))
	}
	if in >= withoutSignature {
		signature.TypeParams = onlyNamesOfTypes(signature.TypeParams)
	}
	if in >= namesOnly {
		signature.Params, signature.Results = &ast.FieldList{}, nil
	}
	short.Type = &signature
	return &short
}

// specIn keeps in every form the names of what others may use of it: also those of the fields and of the methods, whose types may then
// be not known.
func specIn(spec ast.Spec, in form) ast.Spec {
	if in < plainMembers {
		return spec
	}
	unknown := unknownAt(spec)
	switch spec := spec.(type) {
	case *ast.ValueSpec:
		short := *spec
		short.Type, short.Values = nil, make([]ast.Expr, len(spec.Names))
		for i := range short.Values {
			short.Values[i] = unknown
		}
		return &short
	case *ast.TypeSpec:
		short := *spec
		short.Type = unknown
		if in > plainMembers {
			short.TypeParams = onlyNamesOfTypes(spec.TypeParams)
		}
		switch of := ast.Unparen(spec.Type).(type) {
		case *ast.StructType:
			short.Type = &ast.StructType{Struct: of.Struct, Fields: membersIn(of.Fields, in, unknown), Incomplete: of.Incomplete}
		case *ast.InterfaceType:
			short.Type = &ast.InterfaceType{Interface: of.Interface, Methods: membersIn(of.Methods, in, unknown), Incomplete: of.Incomplete}
		}
		return &short
	default:
		return spec
	}
}

func membersIn(members *ast.FieldList, in form, unknown ast.Expr) *ast.FieldList {
	named := &ast.FieldList{Opening: members.Opening, Closing: members.Closing}
	for _, each := range members.List {
		if in == plainMembers && isPlain(each.Type) {
			named.List = append(named.List, each)
			continue
		}
		short := &ast.Field{Names: each.Names, Type: unknown}
		if of, isMethod := each.Type.(*ast.FuncType); isMethod {
			short.Type = &ast.FuncType{Func: of.Func, Params: &ast.FieldList{}}
		}
		named.List = append(named.List, short)
	}
	return named
}

// isPlain says whether a type only names others: nothing in it is computed, as a length is, nor declared, as a struct in it is.
func isPlain(written ast.Expr) bool {
	plain := true
	ast.Inspect(written, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.StructType, *ast.InterfaceType:
			plain = false
		case *ast.ArrayType:
			_, isNumber := node.Len.(*ast.BasicLit)
			plain = plain && (node.Len == nil || isNumber)
		}
		return plain
	})
	return plain
}

func unknownAt(node ast.Node) ast.Expr { return &ast.BadExpr{From: node.Pos(), To: node.End()} }

func onlyNamesOfTypes(parameters *ast.FieldList) *ast.FieldList {
	return withTypes(parameters, &ast.InterfaceType{Methods: &ast.FieldList{}})
}

// withTypes are the same names, each with this type.
func withTypes(fields *ast.FieldList, written ast.Expr) *ast.FieldList {
	if fields == nil {
		return nil
	}
	named := &ast.FieldList{Opening: fields.Opening, Closing: fields.Closing}
	for _, each := range fields.List {
		named.List = append(named.List, &ast.Field{Names: each.Names, Type: written})
	}
	return named
}
