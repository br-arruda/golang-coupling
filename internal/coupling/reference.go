package coupling

import "cmp"

// Reference is one place where a package uses another.
type Reference struct {
	Kind Kind
	// File and Line are where the reference is made.
	File string
	Line int
	// Name is what the reference is to, as its package declares it and without the name of that package: "Func", "Type",
	// "Const" or "Var", "Type.Method" or "Type.Field" for a method or a field of a named type, and the names from a top-level
	// declaration to it for a part of a struct or of an interface with no name: "Type.Field.Field", "Var.Field", "Func.Field".
	Name string
	// In is the top-level declaration that the reference is made in, by its name as above. It has the names of all those
	// that share what makes the reference, as "x, y" for the type of "var x, y T", and is empty when none does, as for an
	// import.
	In string
	// ForEffect is of a BareImport that is written with "_", so that the file uses no name through it. Of any other, which
	// names the file uses is not known.
	ForEffect bool
	// OfUnread is of an UnsafeConversion of a value whose type was not read, as a struct of C or of another module.
	OfUnread bool
}

// compareReferences leaves no tie between two references that differ, so that the order in which they were added never
// shows.
func compareReferences(a, b Reference) int {
	return cmp.Or(
		cmp.Compare(a.File, b.File),
		cmp.Compare(a.Line, b.Line),
		cmp.Compare(a.Kind, b.Kind),
		cmp.Compare(a.Name, b.Name),
		cmp.Compare(a.In, b.In),
		compareBools(a.ForEffect, b.ForEffect),
		compareBools(a.OfUnread, b.OfUnread),
	)
}

// compareBools has false first.
func compareBools(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	default:
		return 1
	}
}

// strongest is the greatest strength that the references show.
func strongest(references []Reference) Strength {
	var most Strength
	for _, reference := range references {
		if strength := reference.Kind.Strength(); strength.Value() > most.Value() {
			most = strength
		}
	}
	return most
}

// Kind is how a reference uses the other package, which says what the source knows of it. Its text is its name.
type Kind string

// The kinds that rely only on what the other package offers.
const (
	// Call is a call of a function or of a method.
	Call Kind = "Call"
	// TypeUse names a type.
	TypeUse Kind = "TypeUse"
	// ConstantUse names a constant.
	ConstantUse Kind = "ConstantUse"
	// FunctionValue names a function or a method without calling it.
	FunctionValue Kind = "FunctionValue"
	// VariableRead reads a package-level variable.
	VariableRead Kind = "VariableRead"
	// InterfaceEmbedding embeds an interface.
	InterfaceEmbedding Kind = "InterfaceEmbedding"
	// BareImport is an import to which no name that the file uses is tied: it uses none, or which ones they
	// are is not known. ForEffect tells the two apart.
	BareImport Kind = "BareImport"
)

// The kinds that know the shape of the data of the other package.
const (
	// FieldRead reads a field of a struct.
	FieldRead Kind = "FieldRead"
	// FieldWrite writes a field of a struct.
	FieldWrite Kind = "FieldWrite"
	// FieldAddress takes the address of a field of a struct.
	FieldAddress Kind = "FieldAddress"
	// LiteralField gives a field in a struct literal.
	LiteralField Kind = "LiteralField"
	// StructEmbedding embeds a struct.
	StructEmbedding Kind = "StructEmbedding"
	// StructDefinition defines a type from a struct.
	StructDefinition Kind = "StructDefinition"
)

// VariableWrite writes a package-level variable of the other package: the two share a state.
const VariableWrite Kind = "VariableWrite"

// The kinds that use what the other package did not offer.
const (
	// Linkname is a "//go:linkname" to the other package.
	Linkname Kind = "Linkname"
	// UnsafeConversion is a conversion through unsafe that reads a value of another type as one of the type that it names.
	UnsafeConversion Kind = "UnsafeConversion"
)

var kindStrengths = map[Kind]Strength{
	Call:               Contract,
	TypeUse:            Contract,
	ConstantUse:        Contract,
	FunctionValue:      Contract,
	VariableRead:       Contract,
	InterfaceEmbedding: Contract,
	BareImport:         Contract,
	FieldRead:          Model,
	FieldWrite:         Model,
	FieldAddress:       Model,
	LiteralField:       Model,
	StructEmbedding:    Model,
	StructDefinition:   Model,
	VariableWrite:      Functional,
	Linkname:           Intrusive,
	UnsafeConversion:   Intrusive,
}

// Strength is the integration strength that a reference of this kind shows.
func (k Kind) Strength() Strength { return kindStrengths[k] }
