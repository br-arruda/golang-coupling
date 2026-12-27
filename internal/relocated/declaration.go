package relocated

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"path"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// declaration is what stands at the top of a file, as far as it tells one package from another.
type declaration struct {
	// name has its kind before it, and that of a method its type.
	name string
	// text is all of it, with neither the comments nor how it is laid out. A package that the file imports with a name of its own has there the
	// end of its import path.
	text string
	// words are the names and the values in it, with how many times each is there, but for those that Go declares. All together they are its size.
	words map[string]int
	size  int
}

// alike is how many words the two have in common.
func (d *declaration) alike(other *declaration) int {
	if d.text == other.text {
		return d.size
	}
	common := 0
	for word, times := range d.words {
		common += min(times, other.words[word])
	}
	return common
}

// declaredIn reads what a file declares. One that cannot be read, or that has an error of syntax, declares nothing here: the analysis tells
// it.
func declaredIn(file string) []*declaration {
	text, err := regular.Read(file)
	if err != nil {
		return nil
	}
	files := token.NewFileSet()
	tree, err := parser.ParseFile(files, "", text, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	if bytes.Contains(text[:tree.Package-tree.FileStart], []byte("DO NOT EDIT")) {
		return nil // a tool wrote it, and does not say so as Go asks for
	}
	of := reader{text: text, start: tree.FileStart, imported: map[string]string{}}
	for _, each := range tree.Imports {
		if importPath, err := strconv.Unquote(each.Path.Value); err == nil && each.Name != nil {
			of.imported[each.Name.Name] = path.Base(importPath)
		}
	}
	for _, each := range tree.Decls {
		switch each := each.(type) {
		case *ast.FuncDecl:
			name := each.Name.Name
			if each.Recv != nil && len(each.Recv.List) > 0 {
				name = receiver(each.Recv.List[0].Type) + "." + name
			}
			of.add(token.FUNC, name, each.Type.Pos(), each.End())
		case *ast.GenDecl:
			of.addGroup(each)
		}
	}
	return of.found
}

// receiver is the name of the type that a method is of.
func receiver(written ast.Expr) string {
	name := ""
	ast.Inspect(written, func(node ast.Node) bool {
		if found, ok := node.(*ast.Ident); ok && name == "" {
			name = found.Name
		}
		return name == ""
	})
	return name
}

// reader gathers what a file declares.
type reader struct {
	text  []byte
	start token.Pos
	// imported are the ends of the import paths, by the names that the file gives to what it imports.
	imported map[string]string
	found    []*declaration
}

func (r *reader) addGroup(group *ast.GenDecl) {
	for _, spec := range group.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			r.add(token.TYPE, spec.Name.Name, spec.Name.Pos(), spec.End())
		case *ast.ValueSpec:
			for _, name := range spec.Names {
				r.add(group.Tok, name.Name, spec.Names[0].Pos(), spec.End())
			}
		}
	}
}

func (r *reader) add(kind token.Token, name string, from, to token.Pos) {
	declared := &declaration{name: kind.String() + " " + name, words: map[string]int{}}
	var scanned scanner.Scanner
	files := token.NewFileSet()
	text := r.text[from-r.start : to-r.start]
	scanned.Init(files.AddFile("", files.Base(), len(text)), text, nil, 0)
	var parts []string
	for {
		_, kind, literal := scanned.Scan()
		if end := r.imported[literal]; end != "" && kind == token.IDENT {
			literal = end
		}
		switch {
		case kind == token.EOF:
			declared.text = strings.Join(parts, " ")
			r.found = append(r.found, declared)
			return
		case kind == token.SEMICOLON || kind == token.COMMA:
			continue // a line that ends may stand for the one, and may ask for the other
		case (kind == token.IDENT || kind.IsLiteral()) && types.Universe.Lookup(literal) == nil:
			declared.words[literal]++
			declared.size++
		}
		if literal == "" {
			literal = kind.String()
		}
		parts = append(parts, literal)
	}
}
