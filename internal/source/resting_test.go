package source_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// In each project a file of kit is left out, which declares the type Client, the variable shared and the interface Doer, and
// another package uses what the read one declares.
func TestADeclarationThatOthersUseRestsOnATypeThatWasNotFound(t *testing.T) {
	const outer = "\n\ntype Outer struct{ *Client; Named *Client; note Client }\n\nfunc (Outer) Get() *Client { return nil }"
	for name, test := range map[string]struct {
		kit, use string
		want     []string
	}{
		"by the result of a function":                    {"func New() (*Client, error) { return nil, nil }", "kit.New", []string{"New"}},
		"by a list, a map or a channel":                  {"var A []Client\n\nvar B map[string]*Client\n\nvar C chan Client\n\nvar D map[Client]int", "kit.A, kit.B, kit.C, kit.D", []string{"A", "B", "C", "D"}},
		"by a function that gives a function":            {"func New() func(int) Client { return nil }", "kit.New", []string{"New"}},
		"by the type of a constant":                      {"const (\n\tA Client = iota\n\tB\n)", "kit.B", []string{"B"}},
		"by a type argument":                             {"type Box[T any] struct{ Value T }\n\nvar A Box[Client]", "kit.A.Value", []string{"A"}},
		"by an alias":                                    {"type Alias = Client", "kit.Alias{}", []string{"Alias"}},
		"by a type defined from it":                      {"type Defined []Client", "kit.Defined{}", []string{"Defined"}},
		"by a type that it embeds":                       {"type T struct{}" + outer, "kit.Outer{}", []string{"Outer"}},
		"by an interface that it embeds":                 {"type Store interface{ Doer; Close() }", "kit.Store(nil)", []string{"Store"}},
		"by a function that gives a type that embeds it": {"func New() []*Outer { return nil }" + outer, "kit.New", []string{"New"}},
		"by a method, and the type that has it":          {"type T struct{ Named *Client }\n\nfunc (T) Get() *Client { return nil }", "kit.T{}.Get", []string{"T.Get"}},
		"by a field, but not the type that has it":       {"type T struct{ Named *Client }", "kit.T{}.Named", []string{"T.Named"}},
		"by a method of an interface":                    {"type Store interface{ Get() Client }", "kit.Store(nil).Get", []string{"Store.Get"}},
		"by a field inside another":                      {"type T struct{ Inner struct{ Named Client; Count int } }\n\nvar A struct{ Named Client }", "kit.T{}.Inner.Named, kit.T{}.Inner.Count, kit.A.Named", []string{"A.Named", "T.Inner.Named"}},
		"by what a value is made of": {"func New() *Client { return nil }\n\nfunc Must[T any](t T) T { return t }\n\nvar A, B, C, D, E, F, G, H = New(), Client{}, &Client{}, shared, Must(New()), new(Client), func() Client { panic(0) }, Client(1)",
			"kit.A, kit.B, kit.C, kit.D, kit.E, kit.F, kit.G, kit.H", []string{"A", "B", "C", "D", "E", "F", "G", "H"}},
		"by a part of what a value is made of": {"func New() *Client { return nil }\n\nvar list []Client\n\nvar A, B, C, D, E, F = list[0], list[1:], *New(), (New()), New().Field, 1 + shared",
			"kit.A, kit.B, kit.C, kit.D, kit.E, kit.F", []string{"A", "B", "C", "D", "E", "F"}},
		"by a type that a value is converted to": {"var A = []Client(nil)", "kit.A", []string{"A"}},
		"by a generic type":                      {"type Pair[A, B any] struct{}\n\nvar A Pair[int, Client]\n\nvar B Client[int]\n\nvar C Client[int, int]", "kit.A, kit.B, kit.C", []string{"A", "B", "C"}},
		"by a field of what a function gives":    {"func New() struct{ Named Client } { panic(0) }", "kit.New().Named", []string{"New.Named"}},
		"by the type of a field that others use": {"func New() *T { return nil }\n\ntype T struct{ Client; Count int }", "kit.New().Count", []string{"New", "T"}},
		"by a type that nothing declares":        {"func New() Mistake { return nil }", "kit.New", []string{"New"}},
		"by a method of what a value is made of": {"type T struct{}\n\nfunc (T) Get() Client { panic(0) }\n\nvar A, B = T{}.Get(), (any)(nil).(Client)", "kit.A, kit.B", []string{"A", "B"}},

		"not by a parameter, which gives nothing":      {"func Take(c Client, each func(Client)) int { return 0 }\n\ntype Option func(*Client)", "kit.Take, kit.Option(nil)", nil},
		"not by the constraint of a type parameter":    {"func Max[T Client](a, b T) T { return a }", "kit.Max", nil},
		"not by a field with a name, that nobody uses": {"type T struct{ Named Client; note Client }", "kit.T{}", nil},
		"not when nobody uses it":                      {"func New() Client { panic(0) }\n\nfunc Kept() int { return 1 }", "kit.Kept()", nil},
		"not by its body":                              {"func Kept() int { var c Client; _ = c; return 1 }", "kit.Kept()", nil},
		"not by a type of another package":             {"import \"net/http\"\n\nvar A http.Client\n\nvar B = http.DefaultClient", "kit.A, kit.B", nil},
		"not by a type that leads to itself":           {"type T []T\n\ntype U struct{ *V }\n\ntype V struct{ *U }", "kit.T{}, kit.U{}", nil},
		"not by what Go declares":                      {"var A, B = 1 + 2, any(nil)\n\nvar C = map[string]error{\"\": nil}\n\nvar D = make([]int, len(\"a\"))", "kit.A, kit.B, kit.C, kit.D", nil},
		"not by what a call or a comparison gets":      {"func Kept(any) int { return 1 }\n\nvar list []Client\n\nvar A, B, C = Kept(shared), shared == shared, len(list)", "kit.A, kit.B, kit.C", nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod": "module m\n", "kit/kit.go": "package kit\n\n" + test.kit + "\n",
				"kit/client.go": "package kit\n\ntype Client struct{}\n\nvar shared Client\n\ntype Doer interface{ Do() }\n",
				"use/use.go":    "package use\n\nimport \"m/kit\"\n\nvar _ = []any{" + test.use + "}\n",
			})
			for _, isLeftOut := range []bool{true, false} {
				found, err := source.Find(root, func(path string) bool { return isLeftOut && filepath.Base(path) == "client.go" })
				if err != nil {
					t.Fatal(err)
				}
				project := source.Read(found).Project
				want := test.want
				if !isLeftOut {
					want = nil
				}
				for _, pkg := range project.Packages() {
					if traits, _ := project.Traits(pkg); pkg.ImportPath == "m/kit" && !slices.Equal(traits.Unfound.Resting, want) {
						t.Errorf("with the file left out: %t, those that rest on a type that was not found are %q, want %q", isLeftOut, traits.Unfound.Resting, want)
					}
				}
			}
		})
	}
}
