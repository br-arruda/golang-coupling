package source

import (
	"go/ast"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// TypeName is a type at the top of a package of the project, or a variable.
type TypeName struct {
	Package coupling.Package
	Name    string
}

// addEmbedded keeps what a struct or an interface embeds, by each name of it, and the type that is written as that struct.
func (u *user) addEmbedded(fields *ast.FieldList, isStruct bool, around []ast.Node) {
	embeds := false
	for _, field := range fields.List {
		if len(field.Names) > 0 {
			continue
		}
		embeds = true
		for _, name := range u.namesBehind(u.info.TypeOf(field.Type)) {
			if pkg := name.Pkg(); pkg != nil && u.byPath[pkg.Path()] != nil && name.Parent() == pkg.Scope() {
				u.embedded[TypeName{u.byPath[pkg.Path()].identity(), name.Name()}] = true
			}
		}
	}
	if spec, ok := around[len(around)-1].(*ast.TypeSpec); ok && isStruct && embeds {
		u.embedding[TypeName{u.pkg.identity(), spec.Name.Name}] = true
	}
}
