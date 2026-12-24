package coupling

import (
	"fmt"
	"testing"
)

func TestEachLevelOfADimensionHasTheNameAndTheValueOfTheModel(t *testing.T) {
	for _, test := range []struct {
		level interface{ Value() float64 }
		name  string
		value float64
	}{
		{Intrusive, "Intrusive", 1.0},
		{Functional, "Functional", 0.75},
		{Model, "Model", 0.5},
		{Contract, "Contract", 0.25},
		{SameFunction, "SameFunction", 0.0},
		{AdjacentPackage, "AdjacentPackage", 0.25},
		{DifferentPackage, "DifferentPackage", 0.5},
		{ExternalModule, "ExternalModule", 1.0},
		{LowVolatility, "Low", 0.0},
		{MediumVolatility, "Medium", 0.5},
		{HighVolatility, "High", 1.0},
	} {
		if name := fmt.Sprint(test.level); name != test.name {
			t.Errorf("the level %s of %T is named %q", test.name, test.level, name)
		}
		if value := test.level.Value(); value != test.value {
			t.Errorf("the value of %T %s is %v, want %v", test.level, test.name, value, test.value)
		}
	}
}

func TestACouplingIsInternalUnlessItsTargetIsInAnExternalModule(t *testing.T) {
	for distance, want := range map[Distance]bool{
		SameFunction:     true,
		AdjacentPackage:  true,
		DifferentPackage: true,
		ExternalModule:   false,
	} {
		if got := (Coupling{Distance: distance}).Internal(); got != want {
			t.Errorf("a coupling at %s is internal: %t, want %t", distance, got, want)
		}
	}
}
