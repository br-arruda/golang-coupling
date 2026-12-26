package source

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

func TestOnlyAPanicOfTheCheckerOfGoItselfIsHeld(t *testing.T) {
	const imports = "package a\n\nimport \"b\"\n\nvar _ b.T\n"
	mistake := func() { panic("a mistake of this program") }
	nothing := importing(func(string) (*types.Package, error) { return nil, errors.New("nothing") })
	for name, test := range map[string]struct {
		code         string
		config       types.Config
		isEnded, own bool
	}{
		"code that is right":      {code: "package a\n", isEnded: true},
		"code that is wrong":      {code: imports, config: types.Config{Importer: nothing, Error: func(error) {}}, isEnded: true},
		"code that Go fails on":   {code: "package a\n\ntype T [len([]T{{}})]int\n"},
		"it after an import":      {code: imports + "\ntype T [len([]T{{}})]int\n", config: types.Config{Importer: nothing, Error: func(error) {}}},
		"a mistake in an import":  {code: imports, config: types.Config{Importer: importing(func(string) (*types.Package, error) { mistake(); return nil, nil })}, own: true},
		"a mistake with an error": {code: imports, config: types.Config{Importer: nothing, Error: func(error) { mistake() }}, own: true},
	} {
		t.Run(name, func(t *testing.T) {
			files := token.NewFileSet()
			tree, err := parser.ParseFile(files, "a.go", test.code, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if got := recover(); (got != nil) != test.own {
					t.Errorf("the panic that goes on is %v, want one: %v", got, test.own)
				}
			}()
			isEnded := checkerWith(test.config).ends(func(config *types.Config) { _, _ = config.Check("a", files, []*ast.File{tree}, nil) })
			if isEnded != test.isEnded {
				t.Errorf("the check ended: %v, want %v", isEnded, test.isEnded)
			}
		})
	}
}
