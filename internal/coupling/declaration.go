package coupling

import (
	"cmp"
	"slices"
	"strings"
)

// Declaration is something that a package declares and that another package can name.
type Declaration struct {
	// Name is the one of the references to it, as Reference says: "Func", "Type.Method", "Type.Field" or "Type.Field.Field".
	Name string
	Kind DeclarationKind
	// File and Line are where it is declared. The file is told by its path from the analyzed directory, with "/".
	File string
	Line int
	// Depth is 0 for a top-level declaration, a method of a type among them. For what is declared inside one, a field or a
	// method of an interface, it is how many names there are after the one of that declaration: 1 for "Type.Field", 2 for
	// "Type.Field.Field", and 1 for the field of what a method gives, "Type.Method.Field".
	Depth uint8
	// Generated says that a tool wrote the file, so that what the declaration uses was not read.
	Generated bool
}

// IsPart says whether it is declared inside another declaration.
func (d Declaration) IsPart() bool { return d.Depth > 0 }

// Whole is the name of the top-level declaration that it is a part of, or its own when it is one.
func (d Declaration) Whole() string {
	names := strings.Split(d.Name, ".")
	return strings.Join(names[:len(names)-int(d.Depth)], ".")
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

// Count keeps the functions and the types that the size of a package counts, those that no other package can name among them.
func (p *Project) Count(pkg Package, counted []Declaration) { p.counted[pkg] = slices.Clone(counted) }

// Counted lists what the size of a package counts, as Count was given it.
func (p *Project) Counted(pkg Package) []Declaration { return p.counted[pkg] }
