package source_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// chained are the files of a project with an exported variable of a type that is written with the next one more than once, for so many
// levels, and that ends with this one.
func chained(level string, levels int, last string) map[string]string {
	text := "package kit\n\nvar X A0\n\nfunc F(A0) (_ A0) { return }\n"
	for i := range levels {
		text += fmt.Sprintf("\ntype A%d = %s\n", i, strings.ReplaceAll(level, "NEXT", fmt.Sprintf("A%d", i+1)))
	}
	return map[string]string{
		"go.mod":     "module m\n",
		"kit/kit.go": text + fmt.Sprintf("\ntype A%d = %s\n", levels, last),
		"use/use.go": "package use\n\nimport \"m/kit\"\n\nvar x = kit.X\n",
	}
}

// Each level was read twice as many times as the one before it. What is read once takes some thousandths of a second.
func TestATypeOfManyLevelsIsReadInATimeThatGrowsWithTheirNumber(t *testing.T) {
	const levels, limit = 60, 10 * time.Second
	for name, level := range map[string]string{
		"a struct":                     "struct{ L, R NEXT }",
		"a struct with pointers":       "struct{ L, R *NEXT }",
		"a list of structs":            "[2]struct{ L, R []NEXT }",
		"a map":                        "map[[1]NEXT]NEXT",
		"a function":                   "func(NEXT) NEXT",
		"an interface":                 "interface{ L() NEXT; R(NEXT) }",
		"a channel of two in a struct": "chan struct{ L, r NEXT; R NEXT }",
	} {
		t.Run(name, func(t *testing.T) {
			read := func(last string) map[source.TypeName]string {
				found := find(t, write(t, chained(level, levels, last)))
				answer := make(chan map[source.TypeName]string, 1)
				go func() { answer <- source.Read(found).Variables }()
				select {
				case variables := <-answer:
					return variables
				case <-time.After(limit):
					t.Fatalf("%d levels of it are not read in %s", levels, limit)
					return nil
				}
			}
			x := source.TypeName{Package: coupling.Package{ImportPath: "m/kit", ModulePath: "m"}, Name: "X"}
			before, same, after := read("int")[x], read("int")[x], read("string")[x]
			if before == "" || before != same || before == after {
				t.Errorf("the type is %.200q, %.200q when read again, and %.200q with another at its end", before, same, after)
			}
		})
	}
}
