package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

// What a function declares is no package that the file imports, also where the check had the function without its body.
func TestANameThatAFunctionWithNoCheckedBodyDeclaresIsItsOwn(t *testing.T) {
	files := token.NewFileSet()
	tree, err := parser.ParseFile(files, "a.go", "package a\n\nimport \"b\"\n\nfunc f() { b := g(); b.X = 1 }\n\nfunc h() { b.X = 1 }\n", parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, each := range []struct {
		declaration ast.Decl
		isShortened bool
		want        bool
	}{{tree.Decls[1], true, true}, {tree.Decls[1], false, false}, {tree.Decls[2], true, false}} {
		u := &user{info: &types.Info{}, pkg: &unit{shortened: map[ast.Node]bool{each.declaration: each.isShortened}}}

		if got := u.isOfSkippedFunction("b", []ast.Node{tree, each.declaration}); got != each.want {
			t.Errorf("in %s, shortened: %v, the name is of the function: %v, want %v", each.declaration.(*ast.FuncDecl).Name, each.isShortened, got, each.want)
		}
	}
}
