package coupling

import "testing"

func TestTheStrengthOfAReferenceIsWhatItsKindSaysThatIsShared(t *testing.T) {
	for want, kinds := range map[Strength][]Kind{
		Contract: {
			Call, TypeUse, ConstantUse, FunctionValue, VariableRead, InterfaceEmbedding, BareImport,
		},
		Model:      {FieldRead, FieldWrite, FieldAddress, LiteralField, StructEmbedding, StructDefinition},
		Functional: {VariableWrite},
		Intrusive:  {Linkname, UnsafeConversion},
	} {
		for _, kind := range kinds {
			if got := kind.Strength(); got != want {
				t.Errorf("the strength of a %s is %q, want %q", kind, got, want)
			}
		}
	}
}
