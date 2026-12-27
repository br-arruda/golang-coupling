package source_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// readInTime reads a project, and ends the tests when the reading does not end: one that goes on takes all the memory of the
// machine. The limit is only of the test: a reading takes some milliseconds.
func readInTime(t *testing.T, files map[string]string) *source.Reading {
	t.Helper()
	found := find(t, write(t, files))
	limit := time.AfterFunc(20*time.Second, func() { panic("the reading of " + t.Name() + " does not end") })
	defer limit.Stop()
	return source.Read(found)
}

func TestATypeThatEmbedsAnEverLargerInstanceOfItselfIsRead(t *testing.T) {
	const (
		do     = "func f(a A[int]) { a.Do() }"
		result = "type I interface{ Do() }\n\n"
	)
	for name, kit := range map[string]string{
		"through a pointer":                    "type A[T any] struct{ *A[[]T] }",
		"beside a member":                      "type A[T any] struct{\n*A[[]T]\nBase\n}\n\ntype Base struct{}",
		"through another type":                 "type A[T any] struct{ *B[[]T] }\n\ntype B[T any] struct{ *A[T] }",
		"through an alias":                     "type P[T any] = *A[[]T]\n\ntype A[T any] struct{ P[T] }",
		"through a pointer to an alias":        "type P[T any] = A[[]T]\n\ntype A[T any] struct{ *P[T] }",
		"through an alias of what it is given": "type P[E any] = *E\n\ntype A[T any] struct{ P[A[[]T]] }",
		"through the definition of a type":     "type A[T any] B[[]T]\n\ntype B[T any] struct{ *A[T] }",
		"by one of two arguments":              "type A[K comparable, V any] struct{ *A[K, map[K]V] }\n\nvar X A[int, int]",
		"in the place of the other argument":   "type A[K, V any] struct{ *A[V, []K] }\n\nvar X A[int, int]",
		"beside what was not read":             "import \"net/http\"\n\ntype A[T any] struct{\n*A[[]T]\nClient *http.Client\n}",
		"used where it is declared":            "type A[T any] struct{ *A[[]T] }\n\n" + do,
		"given to an interface":                result + "type A[T any] struct{ *A[[]T] }\n\nvar _ I = A[int]{}",
		"given to what has a limit":            result + "type A[T any] struct{ *A[[]T] }\n\ntype C[T I] struct{}\n\ntype D struct{ C[A[int]] }",
		"declared in a function":               "func f() {\ntype A[T any] struct{ *A[[]T] }\nvar a A[int]\na.Do()\n}\n\ntype A[T any] struct{}",
		"after another error":                  "var _ = gone\n\ntype A[T any] struct{ *A[[]T] }\n\n" + do,
	} {
		t.Run(name, func(t *testing.T) {
			use := "func f(a kit.A[int]) { a.Do() }\n"
			if name == "by one of two arguments" || name == "in the place of the other argument" {
				use = "func f() { kit.X.Do() }\n"
			}

			reading := readInTime(t, map[string]string{
				"go.mod": "module m\n", "kit/kit.go": "package kit\n\n" + kit + "\n",
				"use/use.go": "package use\n\nimport \"m/kit\"\n\n" + use, "far/far.go": "package far\n\nimport _ \"m/use\"\n",
			})

			if !slices.ContainsFunc(reading.TypeErrors, func(each source.TypeErrors) bool { return each.Package == "m/kit" }) {
				t.Errorf("the packages with errors of types are %+v, want m/kit among them", reading.TypeErrors)
			}
			if count := len(reading.Project.Couplings()); count < 2 {
				t.Errorf("there are %d couplings, want those of use and of far", count)
			}
		})
	}
}

// A type that Go accepts gives the members of what it embeds, however close it is to one that grows.
func TestATypeThatEmbedsAnInstanceThatDoesNotGrowGivesItsMembers(t *testing.T) {
	const base = "\n\ntype Base struct{}\n\nfunc (Base) Do() {}\n\n"
	for name, kit := range map[string]string{
		"itself":                           "type A[T any] struct{\n*A[T]\nBase\n}",
		"with the arguments changed":       "type A[T any] struct{ *B[T, int] }\n\ntype B[K, V any] struct{\n*B[V, K]\nBase\n}",
		"with a larger one of another":     "type A[T any] struct{ *B[[]T] }\n\ntype B[T any] struct{\n*A[int]\nBase\n}",
		"with the same larger one":         "type A[T any] struct{\n*A[[]int]\nBase\n}",
		"with an alias that leaves it out": "type Z[T any] = int\n\ntype A[T any] struct{\n*A[Z[T]]\nBase\n}",
		"with a type that names its own":   "type Box[T any] struct{ *Box[T] }\n\ntype A[T any] struct{\n*A[int]\n*Box[[]T]\nBase\n}",
		"with a larger one in a function":  "type A[T any] struct{\n*A[T]\nBase\n}\n\nfunc f[T any]() { var _ A[[]T] }",
	} {
		t.Run(name, func(t *testing.T) {
			reading := readInTime(t, map[string]string{
				"go.mod": "module m\n", "kit/kit.go": "package kit\n\n" + kit + base,
				"use/use.go": "package use\n\nimport \"m/kit\"\n\nfunc f(a kit.A[int]) { a.Do() }\n",
			})

			if len(reading.TypeErrors) > 0 {
				t.Errorf("the packages with errors of types are %+v, want none", reading.TypeErrors)
			}
			if tied := namesTied(reading.Project); !slices.Contains(tied, "Base.Do") {
				t.Errorf("the references are of %q, want Base.Do among them", tied)
			}
		})
	}
}

// What the declaration of such a type names is still read, and the field that it embeds is still there by its name.
func TestATypeThatEmbedsAnEverLargerInstanceOfItselfKeepsWhatItNames(t *testing.T) {
	reading := readInTime(t, map[string]string{
		"go.mod": "module m\n", "far/far.go": "package far\n\ntype Key int\n",
		"kit/kit.go": "package kit\n\nimport \"m/far\"\n\ntype A[T any] struct{\n*A[map[far.Key]T]\nSize int\n}\n",
		"use/use.go": "package use\n\nimport \"m/kit\"\n\nfunc f(a kit.A[int]) { _ = a.A.A.Size }\n",
	})

	if tied, want := namesTied(reading.Project), []string{"A", "A.A", "A.A", "A.Size", "Key"}; !slices.Equal(tied, want) {
		t.Errorf("the references are of %q, want %q", tied, want)
	}
}

func TestATypeThatEmbedsAnEverLargerInstanceOfItselfIsOneErrorOfItsPackage(t *testing.T) {
	const grows = "type A[T any] struct{ *A[[]T] }\n"
	for name, test := range map[string]struct {
		kit  string
		want int
	}{
		"alone":                      {grows, 1},
		"beside another error":       {grows + "var _ = gone\n", 2},
		"beside what was not read":   {"import \"net/http\"\n\n" + grows + "var _ http.Client\n", 1},
		"in a file that has another": {grows + "var = 1\n", 1},
	} {
		t.Run(name, func(t *testing.T) {
			reading := readInTime(t, map[string]string{"go.mod": "module m\n", "kit/kit.go": "package kit\n\n" + test.kit})

			if want := []source.TypeErrors{{Package: "m/kit", Count: test.want}}; !slices.Equal(reading.TypeErrors, want) {
				t.Errorf("the errors of types are %+v, want %+v", reading.TypeErrors, want)
			}
		})
	}
}

func TestACycleOfImportsIsToldOnceBesideATypeWithInstancesOfOthers(t *testing.T) {
	reading := readInTime(t, map[string]string{
		"go.mod": "module m\n",
		"a/a.go": "package a\n\nimport \"m/b\"\n\ntype A[T any] struct{ *b.B[[]T] }\n",
		"b/b.go": "package b\n\nimport \"m/a\"\n\ntype B[T any] struct{ *a.A[[]T] }\n\nfunc f(b B[int]) { b.Do() }\n",
	})

	if want := [][]string{{"m/a", "m/b"}}; !reflect.DeepEqual(reading.Cycles, want) {
		t.Errorf("the cycles of imports are %q, want %q", reading.Cycles, want)
	}
}

func namesTied(project *coupling.Project) []string {
	var tied []string
	for _, each := range project.Couplings() {
		for _, reference := range each.References {
			tied = append(tied, reference.Name)
		}
	}
	slices.Sort(tied)
	return tied
}
