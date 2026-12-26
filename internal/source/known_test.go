package source_test

import (
	"go/constant"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// The text of a declaration has the import path of a package in place of the name that the file gives to it, which each file may
// choose, and says whose a name is that Go has too.
func TestTheNamesInTheTextsAreOfTheirPackages(t *testing.T) {
	known := source.Known{Own: "m/shop", Packages: map[string]source.KnownPackage{
		"m/shop":   {Name: "shop", As: "m/shop", Constants: map[string]constant.Value{"three": constant.MakeInt64(3), "word": constant.MakeString("four"), "half": constant.MakeFloat64(0.5)}},
		"m/odd-go": {Name: "kit", As: "m/v2/odd-go", Constants: map[string]constant.Value{"Five": constant.MakeInt64(5)}},
	}}
	const beside = "package shop\n\ntype error struct{}\n\ntype Own int\n\nconst (\n\tthree = 3\n\tword = \"four\"\n\thalf = 0.5\n)\n"
	for name, test := range map[string]struct{ imports, file, want string }{
		"the name of a package that was read":             {`"m/odd-go"; "example.org/other"`, "func F(kit.T, some.T)", `func F("m/v2/odd-go".T, "example.org/other".T)`},
		"one that the file gives":                         {`k "m/odd-go"`, "func F(k.T)", `func F("m/v2/odd-go".T)`},
		"the end of a path":                               {`"example.org/ptrace"; "example.org/some"`, "func F(ptrace.T)", `func F("example.org/ptrace".T)`},
		"a path with a version":                           {`"example.org/yaml.v3"; "example.org/text/v2"`, "func F(yaml.T, text.T)", `func F("example.org/yaml.v3".T, "example.org/text/v2".T)`},
		"a name that is the version":                      {`"example.org/core/v1"; "example.org/some"`, "func F(v1.T)", `func F("example.org/core/v1".T)`},
		"a part of a path, which tells nothing":           {`"example.org/go-click"; "example.org/some"`, "func F(click.T, odd.T)", `func F("example.org/go-click" or "example.org/some".click.T, "example.org/go-click" or "example.org/some".odd.T)`},
		"the only one that no other path tells":           {`"example.org/go-click"; "example.org/some"`, "func F(click.T, some.T)", `func F("example.org/go-click".T, "example.org/some".T)`},
		"a name that may be the version or stand before":  {`"example.org/core/v1"; "example.org/go-x"`, "func F(v1.T, core.T)", `func F("example.org/core/v1" or "example.org/go-x".v1.T, "example.org/core/v1" or "example.org/go-x".core.T)`},
		"the only one that is left":                       {`"example.org/some"; "context"`, "func F(context.Context, odd.T)", `func F("context".Context, "example.org/some".T)`},
		"one of two that no path tells":                   {`"example.org/two"; "example.org/one"`, "func F(odd.T)", `func F("example.org/one" or "example.org/two".odd.T)`},
		"one in a type that is not known":                 {`"iter"; "example.org/ptrace"; "example.org/some"`, "func F(iter.Seq[ptrace.T])", `func F("iter".Seq["example.org/ptrace".T])`},
		"a parameter with the name, which is of the body": {`k "m/odd-go"`, "func F(k k.T) (l [len(k.A)]k.T)", `func F("m/v2/odd-go".T) [len("m/v2/odd-go".A)]"m/v2/odd-go".T`},
		"one of an import with a dot":                     {`. "m/odd-go"`, "func F(T, own, Own, int)", `func F("m/v2/odd-go".T, own, Own, int)`},
		"one that is embedded":                            {`. "m/odd-go"`, "var V struct{ T }", `V struct { "m/v2/odd-go".T }`},
		"a constant of it":                                {`. "m/odd-go"`, "const C = Five + three", `C = "m/v2/odd-go".Five + three`},
		"the parts of a type beside it":                   {`. "m/odd-go"`, "func F(iter[struct{ K int }])", `func F(iter[struct { K int }])`},
		"a name of Go that the package has":               {"", "func F(error, iter[error], string)", `func F("".error, iter["".error], string)`},
		"a length":                                        {`k "m/odd-go"`, "func F([three / 2]T, [k.Five + three]T, [len(word)]T, iter[[three]T], [outside]T)", "func F([1]T, [8]T, [4]T, iter[[3]T], [outside]T)"},
	} {
		t.Run(name, func(t *testing.T) {
			text := "package shop\n\nimport (\n\t" + strings.ReplaceAll(test.imports, "; ", "\n\t") + "\n)\n\n" + test.file + "\n"
			all, err := source.AroundOf([]string{text, beside}, nil).Knowing(known).DeclaredIn(text)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(strings.Fields(all[0].Seen), " "); got != test.want {
				t.Errorf("of\n%s\nothers see\n%s\nwant\n%s", text, got, test.want)
			}
		})
	}
}

// A literal with keys and the receiver of a method have names that are not of the import, whatever is called so.
func TestAKeyAndAReceiverAreOfThePackageItself(t *testing.T) {
	const text = "package shop\n\nimport . \"example.org/kit\"\n\ntype error struct{ T int }\n\nfunc (error) M() { use(Unknown{K: 1}.L) }\n"
	all, err := source.AroundOf([]string{text}, nil).DeclaredIn(text)
	if err != nil {
		t.Fatal(err)
	}
	last := all[len(all)-1]
	if last.Name != "error.M" || !strings.Contains(last.Whole, `"example.org/kit".Unknown{K: 1}.L`) {
		t.Errorf("the method is %s, with the text\n%s\nwant error.M, and K and L as they are written", last.Name, last.Whole)
	}
}
