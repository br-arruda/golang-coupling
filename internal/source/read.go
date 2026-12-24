package source

import (
	"go/ast"
	"go/parser"
	"go/token"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Read puts in the model the packages that the discovery found.
func Read(found *Discovery) *coupling.Project {
	modules := make([]string, len(found.Modules))
	for i, each := range found.Modules {
		modules[i] = each.Path
	}
	project := coupling.NewProject(modules...)
	for _, each := range found.Packages {
		project.AddPackage(each.identity())
		project.Describe(each.identity(), each.traits(parse(token.NewFileSet(), each.Files)))
	}
	return project
}

// identity is the package as the model names it.
func (p Package) identity() coupling.Package {
	return coupling.Package{ImportPath: p.ImportPath, ModulePath: p.Module.Path}
}

// syntax is a file of a package after its parsing.
type syntax struct {
	File
	tree *ast.File
}

// parse reads the whole files. One with errors of syntax keeps the declarations that could be read, and one that can no
// longer be opened is left out.
func parse(positions *token.FileSet, files []File) []syntax {
	var parsed []syntax
	for _, file := range files {
		if tree, _ := parser.ParseFile(positions, file.Path, nil, parser.SkipObjectResolution|parser.AllErrors); tree != nil {
			parsed = append(parsed, syntax{File: file, tree: tree})
		}
	}
	return parsed
}

// traits is what the source files of the package say of it.
func (p Package) traits(files []syntax) coupling.Traits {
	traits := coupling.Traits{Directory: p.Dir, Command: p.Name == "main"}
	for _, file := range files {
		if file.Generated {
			continue
		}
		for _, declaration := range file.tree.Decls {
			traits.Functions += functionsIn(declaration)
			traits.Types += namedTypesIn(declaration)
		}
	}
	return traits
}

// functionsIn counts the functions of a declaration, and no method.
func functionsIn(declaration ast.Decl) int {
	if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil {
		return 1
	}
	return 0
}

// namedTypesIn counts the types of a declaration, and no alias.
func namedTypesIn(declaration ast.Decl) int {
	group, ok := declaration.(*ast.GenDecl)
	if !ok {
		return 0
	}
	count := 0
	for _, each := range group.Specs {
		if spec, ok := each.(*ast.TypeSpec); ok && !spec.Assign.IsValid() {
			count++
		}
	}
	return count
}
