package source

import (
	"go/parser"
	"go/token"
)

// readTestImports puts in the model what the test files of the package import, and nothing else of them. It shows a tie that
// no reference of the package does, so the files for another platform count too. One that cannot be parsed is passed over.
func (r *reader) readTestImports(pkg *unit) {
	positions := token.NewFileSet() // apart from the one of the source files, which stays in memory
	for _, file := range pkg.tests {
		tree, err := parser.ParseFile(positions, file, nil, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, each := range r.importsOf(tree) {
			r.project.AddTestImport(pkg.identity(), r.target(each.path))
			if _, isFound := r.byPath[each.path]; !isFound {
				r.notFound[each.path] = true
			}
		}
	}
}
