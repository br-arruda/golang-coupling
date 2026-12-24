package coupling

import (
	"cmp"
	"slices"
	"strings"
)

// Declaration is something that a package declares and that another package can name.
type Declaration struct {
	// Name is the one of the references to it, as Reference says: "Func", "Type.Method" or "Type.Field".
	Name string
	Kind DeclarationKind
	// File and Line are where it is declared. The file is told by its path from the analyzed directory, with "/".
	File string
	Line int
	// IsPart says that it is declared inside the type whose name is in front of its own: a field, or a method of an interface.
	IsPart bool
	// Generated says that a tool wrote the file, so that what the declaration uses was not read.
	Generated bool
}

// Owner is the type whose name is in front of the one of a method or of a field, empty for any other declaration.
func (d Declaration) Owner() string {
	owner, _, isMember := strings.Cut(d.Name, ".")
	if !isMember {
		return ""
	}
	return owner
}

// DeclarationKind is what a declaration declares. Its text is the word for it.
type DeclarationKind string

// The kinds of a declaration.
const (
	FunctionDeclaration DeclarationKind = "function"
	MethodDeclaration   DeclarationKind = "method"
	TypeDeclaration     DeclarationKind = "type"
	ConstantDeclaration DeclarationKind = "constant"
	VariableDeclaration DeclarationKind = "variable"
	FieldDeclaration    DeclarationKind = "field"
)

// Declare keeps what a package of the project declares, in place of what the project knew of that.
func (p *Project) Declare(pkg Package, declarations []Declaration) {
	kept := slices.Clone(declarations)
	slices.SortFunc(kept, func(a, b Declaration) int { return cmp.Compare(a.Name, b.Name) })
	p.declarations[pkg] = kept
}

// Declarations lists by name what a package of the project declares and another can name.
func (p *Project) Declarations(pkg Package) []Declaration { return p.declarations[pkg] }
