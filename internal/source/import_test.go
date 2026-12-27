package source_test

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// importCases checks, by its name, what a file refers to: its kind, its import path and its name, separated by commas.
// The file is in a project whose package kit is named tools.
func importCases(t *testing.T, cases map[string][2]string) {
	t.Helper()
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod":     "module example.com/a\n",
				"kit/kit.go": "package tools\n\nfunc F() {}\n",
				"use/use.go": "package use\n\n" + test[0],
				"use/own.go": "package use\n\ntype declared struct{ F int }\n\nvar own declared\n",
			})
			got := usedBy(t, root)
			want := strings.Split(test[1], ", ")
			slices.Sort(want)
			if test[1] == "" {
				want = nil
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s\nrefers to\n\t%s\nwant\n\t%s", test[0], strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
		})
	}
}

// usedBy lists every reference of a project, in alphabetical order.
func usedBy(t *testing.T, root string) []string {
	t.Helper()
	return usedIn(t, source.Read(find(t, root)).Project)
}

func usedIn(t *testing.T, project *coupling.Project) []string {
	t.Helper()
	for _, each := range undeclared(project) {
		t.Errorf("no declaration of its package has the name of the reference %s", each)
	}
	var lines []string
	for _, each := range project.Couplings() {
		for _, reference := range each.References {
			lines = append(lines, strings.TrimSpace(string(reference.Kind)+" "+each.Target.ImportPath+" "+reference.Name))
		}
	}
	slices.Sort(lines)
	return lines
}

func TestANameOfAPackageOutsideTheProjectIsAReferenceToIt(t *testing.T) {
	const http = "import \"net/http\"\n\n"
	importCases(t, map[string][2]string{
		"called":                    {http + "var x = http.Get(\"\")", "Call net/http Get"},
		"called with a type":        {"import \"slices\"\n\nvar x = (slices.Collect[int])(nil)", "Call slices Collect"},
		"assigned":                  {http + "func f() { http.DefaultClient = nil }", "VariableWrite net/http DefaultClient"},
		"assigned in part":          {http + "func f() { http.DefaultClient.Timeout = 1 }", "VariableWrite net/http DefaultClient"},
		"used in any other way":     {http + "type T struct{ http.Client; x *http.Server }\n\nvar y = http.MethodGet", "TypeUse net/http Client, TypeUse net/http Server, TypeUse net/http MethodGet"},
		"where the check stops":     {http + "var x = http.F().(http.Handler)", "Call net/http F, TypeUse net/http Handler"},
		"of unsafe":                 {"import \"unsafe\"\n\nvar x unsafe.Pointer\n\nconst y = unsafe.Sizeof(1)", "TypeUse unsafe Pointer, Call unsafe Sizeof"},
		"through a value, unknown":  {http + "func f(c http.Client) { c.Do(nil) }", "TypeUse net/http Client"},
		"of cgo, which is not one":  {"import \"C\"\n\nvar x C.int", ""},
		"not when hidden":           {http + "func f(http struct{ Get int }) int { return http.Get }", "BareImport net/http"},
		"a package that is missing": {"import \"example.com/a/generated\"\n\nvar x generated.T", "TypeUse example.com/a/generated T"},
	})
}

// What is left with no name is told as an import and nothing more: no name is put in a package that may not be its own.
func TestTheImportOfANameIsFoundAndNeverGuessed(t *testing.T) {
	importCases(t, map[string][2]string{
		"by the name it is given":                                        {"import h \"net/http\"\n\nvar x h.Client", "TypeUse net/http Client"},
		"by its path without the version":                                {"import (\n\"example.org/client/v2\"\n\"gopkg.in/yaml.v3\"\n)\n\nvar x client.T\n\nvar y yaml.Node", "TypeUse example.org/client/v2 T, TypeUse gopkg.in/yaml.v3 Node"},
		"by being the only one left":                                     {"import (\n\"net/http\"\n\"example.org/go-foo\"\n)\n\nvar x http.Client\n\nvar y, z foo.T", "TypeUse net/http Client, TypeUse example.org/go-foo T"},
		"by its version, when that is the name":                          {"import (\n\"example.org/core/v1\"\n\"example.org/go-x\"\n)\n\nvar x v1.T\n\nvar y x_.T", "TypeUse example.org/core/v1 T, TypeUse example.org/go-x T"},
		"not by its path nor by its version when both are names":         {"import (\n\"example.org/core/v1\"\n\"example.org/go-x\"\n)\n\nvar x v1.T\n\nvar y core.T", "BareImport example.org/core/v1, BareImport example.org/go-x"},
		"not by a part of its path, which may be of the other":           {"import (\n\"example.org/kit-tools\"\n\"example.org/go-x\"\n)\n\nvar x kit.T\n\nvar y odd.T", "BareImport example.org/kit-tools, BareImport example.org/go-x"},
		"nor when each has the name of one":                              {"import (\n\"github.com/mattn/go-isatty\"\n\"github.com/mattn/go-colorable\"\n)\n\nvar x isatty.T\n\nvar y colorable.T", "BareImport github.com/mattn/go-isatty, BareImport github.com/mattn/go-colorable"},
		"nor by an element before the last":                              {"import (\n\"example.org/one/image.specs_go/x-y\"\n\"oras.land/oras-go/v2\"\n)\n\nvar x specs.T\n\nvar y oras.T", "BareImport example.org/one/image.specs_go/x-y, BareImport oras.land/oras-go/v2"},
		"nor by a part that is the name of the project":                  {"import (\n\"example.org/go-tools\"\n\"example.org/tools-x\"\n\"example.com/a/kit\"\n)\n\nfunc f() { tools.F(); x.F(); go_.F() }", "Call example.com/a/kit F, BareImport example.org/tools-x, BareImport example.org/go-tools"},
		"not when two are left":                                          {"import (\n\"example.org/one\"\n\"example.org/two\"\n)\n\nvar x foo.T\n\nvar y bar.T", "BareImport example.org/one, BareImport example.org/two"},
		"not when two names are left":                                    {"import \"example.org/one\"\n\nvar x foo.T\n\nvar y bar.T", "BareImport example.org/one"},
		"not when two paths give it":                                     {"import (\n\"example.org/foo\"\n\"example.com/foo\"\n)\n\nvar x foo.T", "BareImport example.org/foo, BareImport example.com/foo"},
		"not for what the package declares":                              {"import \"example.org/go-foo\"\n\nvar x = own.F + foo.F()", "Call example.org/go-foo F"},
		"nor for what the file declares":                                 {"import \"example.org/go-foo\"\n\nfunc f(own declared) { var v declared; _ = foo.M{own.F: v.F} }", "TypeUse example.org/go-foo M"},
		"nor for what the project imports":                               {"import (\n\"example.org/go-foo\"\n\"example.com/a/kit\"\n)\n\nfunc f() { tools.F(); foo.F() }", "Call example.com/a/kit F, Call example.org/go-foo F"},
		"nor for what a function declares where the check does not look": {"import \"example.org/foo\"\n\nvar x = map[string]foo.F{foo.K: func(own any) {\nvar v declared\nfor k, foo := range own.M {\nw := v.F + k.F + foo.F\n_ = w.F\n}\n}}", "TypeUse example.org/foo F, TypeUse example.org/foo K"},
		"but for what is declared only after it is used":                 {"import \"example.org/foo\"\n\nvar x = func() {\nfoo.G()\nfoo := 1\n_ = foo\n}", "Call example.org/foo G"},
		"but for what it uses there":                                     {"import \"example.org/foo\"\n\nvar x = map[string]foo.F{foo.K: func() { foo.G() }}", "TypeUse example.org/foo F, TypeUse example.org/foo K, Call example.org/foo G"},
		"also with a name of Go":                                         {"import \"example.org/max\"\n\nvar x max.T", "TypeUse example.org/max T"},
		"also with the name of the project":                              {"import (\n\"example.org/tools\"\n\"example.com/a/kit\"\n)\n\nfunc f() { tools.F() }", "Call example.com/a/kit F, BareImport example.org/tools"},
	})
}

// A package has one name, so the file that proves it, as the count of its own names leaves one import for one name, tells it to the others
// of its module that cannot. The first file of each case is the one that proves nothing by itself.
func TestTheNameOfAPackageThatOneFileProvesIsKnownInTheOthersOfItsModule(t *testing.T) {
	const (
		x, tools = "\"example.org/go-x\"\n", "\"example.org/kit-tools\"\n"
		both     = "import (\n" + x + tools + ")\n\nvar a, b = kit.F(), odd.F()\n"
		open     = "BareImport example.org/go-x, BareImport example.org/kit-tools"
		told     = "Call example.org/go-x F, Call example.org/kit-tools F"
	)
	for name, test := range map[string]struct {
		files map[string]string
		want  string
	}{
		"in the same package":                 {map[string]string{"p/a.go": both, "p/b.go": "import " + x + "\nvar c odd.T"}, told + ", TypeUse example.org/go-x T"},
		"by the first of its files":           {map[string]string{"p/b.go": both, "p/a.go": "import " + x + "\nvar c odd.T"}, told + ", TypeUse example.org/go-x T"},
		"whatever its path says":              {map[string]string{"p/a.go": both, "p/b.go": "import " + x + "\nvar c kit.T"}, told + ", TypeUse example.org/go-x T"},
		"in a package that is read before":    {map[string]string{"a/a.go": both, "z/z.go": "import " + x + "\nvar c odd.T"}, told + ", TypeUse example.org/go-x T"},
		"in a package that is read after":     {map[string]string{"z/a.go": both, "a/z.go": "import " + x + "\nvar c odd.T"}, told + ", TypeUse example.org/go-x T"},
		"in a generated file":                 {map[string]string{"p/a.go": both, "p/b.go": "// Code generated by a tool. DO NOT EDIT.\n\nimport " + x + "\nvar c odd.T"}, told},
		"when two files prove the same":       {map[string]string{"p/a.go": both, "p/b.go": "import " + x + "\nvar c odd.T", "p/c.go": "import " + x + "\nvar d odd.T"}, told + ", TypeUse example.org/go-x T, TypeUse example.org/go-x T"},
		"with one more that the first leaves": {map[string]string{"p/a.go": "import (\n\"example.org/one\"\n\"example.org/two\"\n" + x + ")\n\nvar a, b, c = kit.F(), odd.F(), more.F()", "p/b.go": "import " + x + "\nvar d odd.T"}, "Call example.org/go-x F, BareImport example.org/one, BareImport example.org/two, TypeUse example.org/go-x T"},
		"by one that another one makes a proof": {map[string]string{
			"p/a.go": both, "p/b.go": "import (\n" + x + "\"example.org/go-y\"\n)\n\nvar c, d = odd.F(), more.F()", "p/c.go": "import \"example.org/go-y\"\n\nvar e more.T",
		}, told + ", Call example.org/go-x F, Call example.org/go-y F, TypeUse example.org/go-y T"},
		"by one that two others make a proof, the last of them first": {map[string]string{
			"p/a.go": both, "p/b.go": "import (\n" + x + "\"example.org/go-y\"\n)\n\nvar c, d = odd.F(), more.F()", "p/c.go": "import (\n\"example.org/go-y\"\n\"example.org/go-z\"\n)\n\nvar e, f = more.F(), last.F()",
			"p/d.go": "import \"example.org/go-z\"\n\nvar g last.T",
		}, told + ", Call example.org/go-x F, Call example.org/go-y F, Call example.org/go-y F, Call example.org/go-z F, TypeUse example.org/go-z T"},
		"not by one that is cut and that another one leaves with one name": {map[string]string{
			"p/a.go": both, "p/b.go": "import (\n" + x + "\"example.org/go-y\"\n)\n\nvar c, d = odd.F(), more.F()\n\nvar = 1", "p/c.go": "import \"example.org/go-y\"\n\nvar e more.T",
		}, open + ", Call example.org/go-x F, Call example.org/go-y F, TypeUse example.org/go-y T"},
		"not when two files prove two names":   {map[string]string{"p/a.go": both, "p/b.go": "import " + x + "\nvar c odd.T", "p/c.go": "import " + x + "\nvar d kit.T"}, open + ", TypeUse example.org/go-x T, TypeUse example.org/go-x T"},
		"not when two paths have it":           {map[string]string{"p/a.go": both, "p/b.go": "import " + x + "\nvar c odd.T", "p/c.go": "import " + tools + "\nvar d odd.T"}, open + ", TypeUse example.org/go-x T, TypeUse example.org/kit-tools T"},
		"not by a name that a file gives":      {map[string]string{"p/a.go": both, "p/b.go": "import odd " + x + "\nvar c odd.T"}, open + ", TypeUse example.org/go-x T"},
		"not by a file that is open too":       {map[string]string{"p/a.go": both, "p/b.go": both[:strings.Index(both, "var")] + "var c, d = kit.F(), odd.F()"}, open + ", " + open},
		"not by a file of which a part is cut": {map[string]string{"p/a.go": both, "p/b.go": "import " + x + "\nvar c odd.T\n\nvar = 1"}, open + ", TypeUse example.org/go-x T"},
		"not by a file of another module":      {map[string]string{"p/a.go": both, "other/go.mod": "module other\n", "other/o.go": "import " + x + "\nvar c odd.T"}, open + ", TypeUse example.org/go-x T"},
		"when the file does not have the name": {map[string]string{"p/a.go": "import (\n" + x + tools + ")\n\nvar a, b = kit.F(), less.F()\n", "p/b.go": "import " + x + "\nvar c odd.T"}, open + ", TypeUse example.org/go-x T"},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"go.mod": "module example.com/a\n"}
			for file, code := range test.files {
				if strings.HasSuffix(file, ".go") {
					clause := "package " + path.Dir(file) + "\n\n"
					if comment, rest, isGenerated := strings.Cut(code, "EDIT.\n"); isGenerated {
						code, clause = clause+rest, comment+"EDIT.\n"
					}
					code = clause + code
				}
				files[file] = code
			}

			got := usedBy(t, write(t, files))

			want := strings.Split(test.want, ", ")
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("the references are\n\t%s\nwant\n\t%s", strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
		})
	}
}

func TestAnImportOfWhichNoNameIsUsedIsABareImport(t *testing.T) {
	importCases(t, map[string][2]string{
		"outside the project":          {"import _ \"embed\"", "BareImport embed"},
		"of the project":               {"import _ \"example.com/a/kit\"", "BareImport example.com/a/kit"},
		"with a name that is not used": {"import h \"net/http\"", "BareImport net/http"},
		"with no name, not used":       {"import (\n\"net/http\"\n\"example.com/a/kit\"\n)", "BareImport net/http, BareImport example.com/a/kit"},
		"beside one that is used":      {"import (\n\"net/http\"\n_ \"net/http/pprof\"\n)\n\nvar x http.Client", "TypeUse net/http Client, BareImport net/http/pprof"},
		"nor cgo":                      {"import \"C\"", ""},
	})
}

func TestAnImportIsForItsEffectOnlyWhenItIsWrittenSo(t *testing.T) {
	const kit = "package kit\n\nfunc Kept() {}\n\nvar = 1\n"
	for name, test := range map[string]struct {
		use  string
		want bool
	}{
		"with the blank name":               {"import _ \"m/kit\"", true},
		"of a name that was not found":      {"import \"m/kit\"\n\nvar _ = kit.Gone", false},
		"with a dot":                        {"import . \"m/kit\"\n\nvar _ = Gone", false},
		"in a file that was not read whole": {"import \"m/kit\"\n\nvar = 1", false},
		"with a name that is not used":      {"import other \"m/kit\"", false},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{"go.mod": "module m\n", "kit/kit.go": kit, "use/use.go": "package use\n\n" + test.use + "\n"})

			tied := source.Read(find(t, root)).Project.Couplings()

			if len(tied) != 1 || len(tied[0].References) != 1 || tied[0].References[0].Kind != coupling.BareImport || tied[0].References[0].ForEffect != test.want {
				t.Errorf("the couplings are %+v, want an import that is for its effect: %t", tied, test.want)
			}
		})
	}
}

func TestAReferenceOutsideTheProjectSaysWhereItIsAndAddsNoPackage(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod": "module example.com/a\n",
		"a.go":   "package a\n\nimport (\n\t\"fmt\"\n\t_ \"embed\"\n)\n\nfunc f() {\n\tfmt.\n\t\tPrintln()\n}\n",
		"gen.go": "// Code generated by a tool. DO NOT EDIT.\npackage a\n\nimport \"os\"\n\nvar x = os.Args\n",
	})

	got := referencesOf(t, root, func(tied coupling.Coupling, _ coupling.Reference) bool {
		return tied.Distance == coupling.ExternalModule
	})

	if want := []string{"BareImport a.go:5 embed.", "Call a.go:10 fmt.Println"}; !slices.Equal(got, want) {
		t.Errorf("the references are %q, want %q", got, want)
	}
	if listed := source.Read(find(t, root)).Project.Packages(); len(listed) != 1 {
		t.Errorf("the packages are %v, want only the one of the project", listed)
	}
}

func TestANameThatStandsAloneIsOfTheOnlyPackageImportedWithADotThatWasNotRead(t *testing.T) {
	const foo = "import . \"example.org/foo\"\n\n"
	const more = "import (\n. \"example.org/foo\"\n"
	importCases(t, map[string][2]string{
		"called":                        {foo + "var x = New(1)", "Call example.org/foo New"},
		"called with a type":            {foo + "var x = Convert[int](1)", "Call example.org/foo Convert"},
		"used in any other way":         {foo + "type T struct{ Part; x *Item }\n\nvar y = Limit", "TypeUse example.org/foo Part, TypeUse example.org/foo Item, TypeUse example.org/foo Limit"},
		"assigned":                      {foo + "func f() { Limit = 1 }", "VariableWrite example.org/foo Limit"},
		"assigned in part":              {foo + "func f() { Default.Max = 1 }", "VariableWrite example.org/foo Default"},
		"in front of another":           {foo + "var x = Default.Get(Limit)", "TypeUse example.org/foo Default, TypeUse example.org/foo Limit"},
		"where the check stops":         {foo + "var x = New().(Handler)", "Call example.org/foo New, TypeUse example.org/foo Handler"},
		"not the field of a literal":    {foo + "var x = T{Name: Limit}", "TypeUse example.org/foo T, TypeUse example.org/foo Limit"},
		"but the key of a map":          {foo + "var x = map[string]int{Name: 1}", "TypeUse example.org/foo Name"},
		"not what the package declares": {foo + "type Mine int\n\nfunc f(Own Mine) { Kept := Own; New(Kept) }", "Call example.org/foo New"},
		"nor what a function declares where the check does not look": {foo + "var x = map[string]T{Key: func(Own any) { Kept := Own; New(Kept) }}",
			"TypeUse example.org/foo T, TypeUse example.org/foo Key, Call example.org/foo New"},
		"nor a type declared there":         {foo + "var x = map[string]T{Key: func() { type Mine int; New(Mine(1)) }}", "TypeUse example.org/foo T, TypeUse example.org/foo Key, Call example.org/foo New"},
		"nor a label there":                 {foo + "var x = map[string]T{Key: func() { Again: for { New(); break Again } }}", "TypeUse example.org/foo T, TypeUse example.org/foo Key, Call example.org/foo New"},
		"nor a field declared there":        {foo + "var x = New().(struct{ Name Kind })", "Call example.org/foo New, TypeUse example.org/foo Kind"},
		"nor a package with a name like it": {more + "\"example.org/Bar\"\n)\n\nvar x = Bar.F(Limit)", "Call example.org/Bar F, TypeUse example.org/foo Limit"},
		"beside a package that was read":    {more + ". \"example.com/a/kit\"\n)\n\nfunc f() { F(); New() }", "Call example.com/a/kit F, Call example.org/foo New"},
		"beside packages with names":        {more + "\"example.org/go-bar\"\n)\n\nvar x, y = bar.F(), Default.F()", "Call example.org/go-bar F, TypeUse example.org/foo Default"},
	})
}

func TestAnImportWithADotIsAUseAlsoWhenNoNameIsCertainlyOfIt(t *testing.T) {
	importCases(t, map[string][2]string{
		"when no name stands alone":         {"import . \"example.org/foo\"", "BareImport example.org/foo"},
		"when what does is not exported":    {"import . \"example.org/foo\"\n\nvar x = missing", "BareImport example.org/foo"},
		"when two packages may have it":     {"import (\n. \"example.org/foo\"\n. \"example.org/bar\"\n)\n\nvar x T", "BareImport example.org/foo, BareImport example.org/bar"},
		"when a name may be of a package":   {"import (\n. \"example.org/foo\"\n\"example.org/one\"\n\"example.org/two\"\n)\n\nvar x = Default.F()", "BareImport example.org/foo, BareImport example.org/one, BareImport example.org/two"},
		"of the project, and none is of it": {"import . \"example.com/a/kit\"", "BareImport example.com/a/kit"},
		"of the project, and one is of it":  {"import . \"example.com/a/kit\"\n\nvar x = F", "FunctionValue example.com/a/kit F"},
	})
	files := map[string]string{
		"go.mod":     "module example.com/a\n",
		"use/use.go": "package use\n\nimport . \"example.org/foo\"\n\nvar x = Other()\n",
		"use/cut.go": "package use\n\nfunc New( {\n",
	}
	if got, want := usedBy(t, write(t, files)), []string{"BareImport example.org/foo"}; !slices.Equal(got, want) {
		t.Errorf("in a package that was not read whole the references are %q, want %q", got, want)
	}
}

func TestANameThatStandsAloneIsOfThePackageOfTheProjectThatDeclaresIt(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":     "module example.com/a\n",
		"one/one.go": "package one\n\ntype Item struct{ ID int }\n\nfunc (Item) Label() string { return \"\" }\n\nvar Limit int\n",
		"two/two.go": "package two\n\nimport \"example.com/a/one\"\n\ntype Kind one.Item\n\nconst Max = 1\n\nfunc New() one.Item { return one.Item{} }\n",
		"use/use.go": "package use\n\nimport (\n\t. \"example.com/a/one\"\n\t. \"example.com/a/two\"\n\t. \"example.org/foo\"\n)\n\nvar x = Item{ID: Max}\n\nfunc f() { Limit = 1; _ = New().Label(); _ = Other().(Kind) }\n",
	})

	got := referencesOf(t, root, func(tied coupling.Coupling, _ coupling.Reference) bool {
		return tied.Source.ImportPath == "example.com/a/use"
	})

	want := []string{
		"TypeUse use/use.go:9 one.Item", "LiteralField use/use.go:9 one.Item.ID", "VariableWrite use/use.go:11 one.Limit", "Call use/use.go:11 one.Item.Label",
		"ConstantUse use/use.go:9 two.Max", "Call use/use.go:11 two.New", "Call use/use.go:11 foo.Other", "TypeUse use/use.go:11 two.Kind",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the references are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAnImportOfThePackageThatLacksTheNamesUsedIsStillAUseOfIt(t *testing.T) {
	files := map[string]string{
		"go.mod":      "module example.com/a\n",
		"kit/kit.go":  "package kit\n\nfunc Kept() {}\n",
		"kit/gone.go": "package kit\n\nfunc Gone() {}\n",
		"use/use.go":  "package use\n\nimport \"example.com/a/kit\"\n\n",
	}
	for name, test := range map[string]struct {
		code string
		want []string
	}{
		"all of them":                           {"var x, y = kit.Gone, kit.Gone", []string{"BareImport example.com/a/kit"}},
		"some of them":                          {"func f() { kit.Gone(); kit.Kept() }", []string{"Call example.com/a/kit Kept"}},
		"where the check stops":                 {"var x = missing().(kit.Gone)", []string{"BareImport example.com/a/kit"}},
		"none, where the check stops":           {"var x = missing().(kit.Kept)", []string{"FunctionValue example.com/a/kit Kept"}},
		"none, of a file that does not compile": {"", []string{"BareImport example.com/a/kit"}},
	} {
		t.Run(name, func(t *testing.T) {
			with := maps.Clone(files)
			with["use/use.go"] += test.code + "\n"
			root := write(t, with)
			found, err := discovery.Find(root, func(file string) bool { return strings.HasSuffix(file, "gone.go") })
			if err != nil {
				t.Fatal(err)
			}

			got := usedIn(t, source.Read(found).Project)

			if !slices.Equal(got, test.want) {
				t.Errorf("%s\nrefers to %q, want %q", test.code, got, test.want)
			}
		})
	}
}
