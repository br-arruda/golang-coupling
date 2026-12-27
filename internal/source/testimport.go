package source

import (
	"go/parser"
	"go/token"

	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// readTestImports puts in the model what the test files of the package import, and nothing else of them. It shows a tie that
// no reference of the package does, so the files for another platform count too. One that cannot be parsed is passed over.
func (r *reader) readTestImports(pkg *unit) {
	positions := token.NewFileSet() // apart from the one of the source files, which stays in memory
	for _, file := range pkg.tests {
		tree, err := discovery.ParseFile(positions, file, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, each := range r.importsOf(tree, pkg) {
			r.project.AddTestImport(pkg.Identity(), r.target(each.path))
		}
	}
}
