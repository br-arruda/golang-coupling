package analysis_test

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
)

// changeOf is a package before and after a change, with what a review has to tell of it.
type changeOf struct {
	was, is string
	// beside are other files that both sides have, by their paths, and moved those that the second side has in another form.
	beside, moved map[string]string
	// want has each declaration that changed with its change, in the order of a review.
	want string
}

func wantToldAs(t *testing.T, changes map[string]changeOf) {
	t.Helper()
	cases := map[string]became{}
	for name, change := range changes {
		before := together(map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n"}, change.beside, map[string]string{"a/a.go": "package a\n\n" + change.was + "\n"})
		cases[name] = became{before, together(before, map[string]string{"a/a.go": "package a\n\n" + change.is + "\n"}, change.moved)}
	}
	in, repository := repositoryByCase(t, "", nil, cases)
	told := map[string][]string{} // by the directory of the package
	for _, pkg := range reviewOf(t, repository, "HEAD").Packages {
		for _, each := range pkg.Declarations {
			told[pkg.Directory] = append(told[pkg.Directory], fmt.Sprintf("%s %s", each.Name, each.Change))
		}
	}

	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			if got := strings.Join(told[in[name]+"/a"], ", "); got != change.want {
				t.Errorf("from\n%s\nto\n%s\nthe review tells %q, want %q", change.was, change.is, got, change.want)
			}
		})
	}
}

const (
	others  = " " + string(review.Visible)
	inside  = " " + string(review.Inside)
	unsure  = " " + string(review.Unsure)
	added   = " " + string(review.Added)
	removed = " " + string(review.Removed)
)

// Only a constant is a length or a constant of another, only a variable has an address, and only a type is a type.
func TestADeclarationThatBecomesOneOfAnotherKindChangedForOthers(t *testing.T) {
	t.Parallel()
	wantToldAs(t, map[string]changeOf{
		"a constant with no type":         {was: "const X = 5", is: "var X = 5", want: "X" + others},
		"a constant with a type":          {was: "const X int = 5", is: "var X int = 5", want: "X" + others},
		"a constant from outside":         {was: "import \"time\"\n\nconst D = 5 * time.Second", is: "import \"time\"\n\nvar D = 5 * time.Second", want: "D" + others},
		"a group of constants":            {was: "const (\n\tA = 1\n\tb = 2\n)", is: "var (\n\tA = 1\n\tb = 2\n)", want: "A" + others + ", b" + inside},
		"a variable to a constant":        {was: `var X = "a"`, is: `const X = "a"`, want: "X" + others},
		"a type to a variable":            {was: "type X int", is: "var X int", want: "X" + others},
		"a variable to a type":            {was: "var X int", is: "type X int", want: "X" + others},
		"a type to a variable of a value": {was: "type X int", is: "var X int = 3", want: "X" + others},
		"a value to a type":               {was: "var X = 5", is: "type X int", want: "X" + others},
		"a constant to an unknown value":  {was: "import \"os\"\n\nconst X = 5\n\nvar _ = os.Args", is: "import \"os\"\n\nvar X = os.Getpid()\n\nvar _ = os.Args", want: "X" + others},
		"a function to a variable":        {was: "func X() {}", is: "var X = func() {}", want: "X" + others},
		"a method to a field":             {was: "type T struct{}\n\nfunc (T) M() {}", is: "type T struct{ M func() }", want: "T.M" + others},
	})
}

const (
	oneT = "package t\n\ntype T struct{}\n\nconst N = 3\n\nfunc New() T { return T{} }\n"
	both = "\n\nvar _ = t.New"
)

// A name of another package is of the package that the file imports, whatever that is called in the file.
func TestANameOfAnotherPackageIsOfTheOneThatIsImported(t *testing.T) {
	t.Parallel()
	beside := map[string]string{"v1/t/t.go": oneT, "v2/t/t.go": oneT, "v2/u/u.go": strings.Replace(oneT, "package t", "package u", 1)}
	const v1, v2 = "import \"example.com/m/v1/t\"\n\n", "import \"example.com/m/v2/t\"\n\n"
	wantToldAs(t, map[string]changeOf{
		"the result, with another body":          {was: v1 + "func F() t.T { return t.T{} }", is: v2 + "func F() t.T { x := t.T{}; return x }", beside: beside, want: "F" + others},
		"the result, with the same text":         {was: v1 + "func F() t.T { return t.T{} }", is: v2 + "func F() t.T { return t.T{} }", beside: beside, want: "F" + others},
		"a parameter of a method":                {was: v1 + "type A struct{}\n\nfunc (A) M(t.T) {}", is: v2 + "type A struct{}\n\nfunc (A) M(t.T) {}", beside: beside, want: "A.M" + others},
		"the body alone":                         {was: v1 + "func F() { t.New() }", is: v2 + "func F() { t.New() }", beside: beside, want: "F" + inside},
		"a variable with a type":                 {was: v1 + "var V t.T", is: v2 + "var V t.T", beside: beside, want: "V" + others},
		"a variable with a value":                {was: v1 + "var V = t.New()", is: v2 + "var V = t.New()", beside: beside, want: "V" + others},
		"a field":                                {was: v1 + "type A struct{ F t.T }", is: v2 + "type A struct{ F t.T }", beside: beside, want: "A.F" + others},
		"an embedded field":                      {was: v1 + "type A struct{ t.T }", is: v2 + "type A struct{ t.T }", beside: beside, want: "A.T" + others},
		"an alias":                               {was: v1 + "type A = t.T", is: v2 + "type A = t.T", beside: beside, want: "A" + others},
		"what an interface embeds":               {was: "import t \"io\"\n\ntype A interface{ t.Reader }", is: "import t \"go/types\"\n\ntype A interface{ t.Reader }", want: "A" + others},
		"a method of an interface":               {was: v1 + "type A interface{ M() t.T }", is: v2 + "type A interface{ M() t.T }", beside: beside, want: "A.M" + others},
		"a constraint":                           {was: v1 + "func F[P interface{ t.T }](P) {}", is: v2 + "func F[P interface{ t.T }](P) {}", beside: beside, want: "F" + others},
		"another name for the import":            {was: v1 + "func F() t.T { return t.T{} }\n\nvar V = t.New()", is: "import u \"example.com/m/v1/t\"\n\nfunc F() u.T { return u.T{} }\n\nvar V = u.New()", beside: beside},
		"an import with a dot":                   {was: "import . \"example.com/m/v1/t\"\n\nfunc F() T { return New() }\n\nvar V = New()\n\ntype A struct{ *T }", is: "import . \"example.com/m/v2/t\"\n\nfunc F() T { return New() }\n\nvar V = New()\n\ntype A struct{ *T }", beside: beside, want: "A.T" + others + ", F" + others + ", V" + others},
		"a dot in place of a name":               {was: v1 + "func F() t.T { return t.New() }", is: "import . \"example.com/m/v1/t\"\n\nfunc F() T { return New() }", beside: beside},
		"a type of another from outside":         {was: "import (\n\t\"iter\"\n\n\t\"example.org/ptrace\"\n)\n\nfunc F() iter.Seq[ptrace.T] { return nil }", is: "import (\n\t\"iter\"\n\n\t\"example.org/ptrace\"\n\t\"example.org/click-go\"\n)\n\nfunc F() iter.Seq[ptrace.T] { click.Do(); return nil }", want: "F" + inside},
		"another package in one from outside":    {was: "import (\n\t\"iter\"\n\n\t\"example.org/ptrace\"\n)\n\nfunc F() iter.Seq[ptrace.T] { return nil }", is: "import (\n\t\"iter\"\n\n\t\"example.org/v2/ptrace\"\n)\n\nfunc F() iter.Seq[ptrace.T] { return nil }", want: "F" + others},
		"packages from outside":                  {was: "import \"text/template\"\n\nvar V = template.Template{}\n\nfunc F() *template.Template { return nil }", is: "import \"html/template\"\n\nvar V = template.Template{}\n\nfunc F() *template.Template { return nil }", want: "F" + others + ", V" + others},
		"a struct with a hidden field too":       {was: "import \"text/template\"\n\ntype A struct{ T *template.Template }", is: "import \"html/template\"\n\ntype A struct {\n\tT *template.Template\n\tb int\n}", want: "A.T" + others + ", A" + inside},
		"a value from outside":                   {was: "import \"text/template\"\n\nvar V = template.New(\"a\")", is: "import \"html/template\"\n\nvar V = template.New(\"a\")", want: "V" + unsure},
		"a path that does not tell the name":     {was: "import \"gopkg.in/yaml.v2\"\n\nfunc F() yaml.Node { return yaml.Node{} }", is: "import \"gopkg.in/yaml.v3\"\n\nfunc F() yaml.Node { return yaml.Node{} }", want: "F" + others},
		"another import that is not used in it":  {was: v1 + "import \"io\"\n\nvar R io.Reader\n\nfunc F() t.T { return t.T{} }", is: v2 + "import \"io\"\n\nvar R io.Reader\n\nfunc F() t.T { return t.T{} }", beside: beside, want: "F" + others},
		"a parameter with the name of an import": {was: v1 + both + "\n\ntype A struct{ N int }\n\nfunc F(t A) int { return t.N }", is: v2 + both + "\n\ntype A struct{ N int }\n\nfunc F(t A) int { return t.N }", beside: beside, want: "_" + inside},
	})
}

// Of the module that has another path, each package is the one of the same directory.
func TestAModuleWithAnotherPathChangesNoNameOfItsPackages(t *testing.T) {
	t.Parallel()
	const start, end = "import \"example.com/m", "/v1/t\"\n\nfunc F() t.T { return t.T{} }\n\nvar V = t.New()\n\nvar W = []t.T{}"
	wantToldAs(t, map[string]changeOf{
		"the same text": {was: start + end, is: start + "/v2" + end, beside: map[string]string{"v1/t/t.go": oneT}, moved: map[string]string{"go.mod": "module example.com/m/v2\n"}},
		"another module gets the path": {
			was: "import \"example.com/one/t\"\n\nfunc F() t.T { return t.T{} }", is: "import \"example.com/one/t\"\n\nfunc F() t.T { return t.New() }",
			beside: map[string]string{"one/go.mod": "module example.com/one\n", "one/t/t.go": oneT, "two/go.mod": "module example.com/two\n", "two/t/t.go": oneT},
			moved:  map[string]string{"one/go.mod": "module example.com/two\n", "two/go.mod": "module example.com/one\n"}, want: "F" + inside,
		},
		"with other values": {was: start + end, is: start + "/v2" + strings.Replace(end, "[]t.T{}", "[]t.T{{}}", 1), beside: map[string]string{"v1/t/t.go": oneT}, moved: map[string]string{"go.mod": "module example.com/m/v2\n"}, want: "W" + inside},
	})
}

// The parts of an interface and what a long text is cut to have an order and a name of their own, which no path of a module may decide.
func TestNoPathOfAModuleChangesWhatADeclarationIs(t *testing.T) {
	t.Parallel()
	sharing := "" // methods that two interfaces have before those by which they differ, longer than any text that is written whole
	for i := range 100 {
		sharing += fmt.Sprintf("\tDescribe%02dResource(in *t.T, options ...func(*t.T) error) (out *t.T, failure error)\n", i)
	}
	twice := "\n\nconst c0 = t.Size(math.MaxInt8)\n"
	for i := range 12 {
		twice += fmt.Sprintf("\nconst c%d = c%d - c%d\n", i+1, i, i)
	}
	const imports = "import \"example.com/m/t\"\n\n"
	texts := map[string]string{
		"two parts that are the same up to their end": imports + "type reader = interface {\n" + sharing + "\tReadAll() error\n}\n\ntype writer = interface {\n" + sharing + "\tWriteAll() error\n}\n\nvar V interface{ reader; writer }",
		"a part with others in it":                    imports + "type reader = interface {\n" + sharing + "\tReadAll() error\n}\n\nvar V interface{ interface{ reader; A() }; interface{ reader; B() } }",
		"a long formula":                              "import (\n\t\"math\"\n\n\t\"example.com/m/t\"\n)\n\nconst N = c12" + twice,
		"a name that was not found":                   imports + "const N = t.Behind * 2",
		"a name by one of two imports":                "import (\n\t. \"example.com/m/t\"\n\t. \"example.com/n/t2\"\n)\n\nvar _ T\n\nvar _ J\n\nconst N = Behind * 2",
		"a short part of another module":              "import (\n\t\"example.com/m/t\"\n\t\"example.com/n/t2\"\n)\n\nvar V interface{ t.I; t2.I }",
	}
	cases := map[string]became{}
	for name, was := range texts {
		files := map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n", "a/a.go": "package a\n\n" + was + "\n", "t/t.go": oneT + "\ntype Size int8\n\ntype I interface{ M() }\n", "t/b.go": "//go:build some\n\npackage t\n\nconst Behind = 3\n",
			"n/go.mod": "module example.com/n\n\ngo 1.24\n", "n/t2/t.go": "package t2\n\ntype I interface{ N() }\n\ntype J int\n"}
		cases[name] = became{files, files}
	}
	in, root := repositoryByCase(t, "", nil, cases)

	for i := range 12 {
		start := fmt.Sprintf("%c%d.org/x/", 'a'+2*i, i) // of the paths of the modules, one for each case
		for name, directory := range in {
			write(t, filepath.Join(root, directory, "go.mod"), "module "+start+directory+"\n\ngo 1.24\n")
			text := below(directory, cases[name].now)[directory+"/a/a.go"]
			write(t, filepath.Join(root, directory, "a", "a.go"), strings.Replace(text, "example.com/"+directory+"/m/", start+directory+"/", 1))
		}

		for _, pkg := range reviewOf(t, root, "HEAD").Packages {
			for _, each := range pkg.Declarations {
				t.Errorf("with a path of the module that starts with %s, the review tells %s.%s %s, want nothing; the cases are in %v", start, pkg.Directory, each.Name, each.Change, in)
			}
		}
	}
}

// A package of the module may be on neither side, as one that a tool writes and git ignores. It is the same under the path that the module
// has now.
func TestAModuleWithAnotherPathChangesNothingOfAPackageThatIsNotThere(t *testing.T) {
	t.Parallel()
	const goMod, uses = "\n\ngo 1.24\n\nrequire example.org/x v0.0.0\n", "\n\nconst N = V.Size + Kit.Size\n\nconst n = Max\n\nvar A [n]int\n"
	for name, test := range map[string]struct{ was, is, want string }{
		"a dot, before a package whose name is not known": {was: "import (\n\t. \"example.com/old/o\"\n\t\"example.org/x\"\n)" + uses},
		"a dot, after it":                        {was: "import (\n\t\"example.org/x\"\n\t. \"example.com/old/o\"\n)" + uses},
		"a dot alone":                            {was: "import . \"example.com/old/o\"\n\nconst N = V.Size\n\nfunc F(T) {}"},
		"the end of its path":                    {was: "import \"example.com/old/o\"\n\nconst N = o.Size\n\nfunc F(o.T) [o.Size]int { return nil }"},
		"a name in its import":                   {was: "import k \"example.com/old/o\"\n\nconst N = k.Size\n\nfunc F(k.T) {}"},
		"a name that is not known":               {was: "import (\n\t\"example.com/old/go-o\"\n\t\"example.org/x\"\n)\n\nconst N = o.Size + kit.Size\n\nfunc F(o.T) {}"},
		"a name that is not known, beside a dot": {was: "import (\n\t. \"example.org/x\"\n\t\"example.com/old/go-o\"\n)\n\nconst n = Kit.V.Size\n\nconst N = n\n\nvar A [n]int"},
		"the path of another package that is not there": {
			was: "import (\n\t. \"example.com/old/o\"\n\t\"example.org/x\"\n)" + uses, is: "import (\n\t. \"example.com/new/o2\"\n\t\"example.org/x\"\n)" + uses,
			want: "N" + others + ", A" + unsure + ", n" + inside,
		},
		"the path of the one from outside": {
			was: "import (\n\t. \"example.com/old/o\"\n\t\"example.org/x\"\n)" + uses, is: "import (\n\t. \"example.com/new/o\"\n\t\"example.org/v2/x\"\n)" + uses, want: "N" + others,
		},
		"a package of the module that had the path": {
			was: "import \"example.com/old/o\"\n\nconst N = o.Size", is: "import \"example.com/old/o\"\n\nconst N = o.Size // of another module now", want: "N" + others,
		},
		"another module below its path": {was: "import \"example.com/old/api\"\n\nconst N = api.Size", is: "import \"example.com/old/api\"\n\nconst N = api.Size // too"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			required := goMod + "\nrequire example.com/old/api v0.0.0\n"
			root := repositoryOf(t, map[string]string{"go.mod": "module example.com/old" + required, "a/a.go": "package a\n\n" + test.was + "\n"})
			write(t, filepath.Join(root, "go.mod"), "module example.com/new"+required)
			write(t, filepath.Join(root, "a", "a.go"), "package a\n\n"+cmp.Or(test.is, strings.Replace(test.was, "example.com/old/", "example.com/new/", 1))+"\n")

			var told []string
			for _, pkg := range reviewOf(t, root, "HEAD").Packages {
				for _, each := range pkg.Declarations {
					told = append(told, fmt.Sprintf("%s %s", each.Name, each.Change))
				}
			}

			if got := strings.Join(told, ", "); got != test.want {
				t.Errorf("the review tells %q, want %q", got, test.want)
			}
		})
	}
}

// Two modules may share a path. Of a package that neither has, only the build of the one that imports it may tell of which it is.
func TestAPackageThatIsNotThereIsOfNoCertainModuleWhenTwoShareThePath(t *testing.T) {
	t.Parallel()
	const uses = "\n\nconst n = gen.Size\n\nconst N = n\n"
	const told = "N" + unsure + ", n" + inside
	workOf := func(module string) string { return "go 1.24\n\nuse (\n\t.\n\t./" + module + "\n)\n" }
	goMod := func(path string) string { return "module " + path + "\n\ngo 1.24\n" }
	for _, c := range []struct{ goWork, renamed, want string }{
		{"", "t1", told}, {"", "t2", told}, {workOf("t1"), "t1", ""}, {workOf("t1"), "t2", told}, {workOf("t2"), "t1", told}, {workOf("t2"), "t2", ""},
	} {
		files := map[string]string{
			"go.mod": goMod("example.com/m"), "a/a.go": "package a\n\nimport \"example.com/t/gen\"" + uses,
			"t1/go.mod": goMod("example.com/t"), "t1/p/p.go": "package p\n", "t2/go.mod": goMod("example.com/t"), "t2/q/q.go": "package q\n",
		}
		if c.goWork != "" {
			files["go.work"] = c.goWork
		}
		root := repositoryOf(t, files)
		write(t, filepath.Join(root, c.renamed, "go.mod"), goMod("example.com/u"))
		write(t, filepath.Join(root, "a", "a.go"), "package a\n\nimport \"example.com/u/gen\""+uses)

		var all []string
		for _, pkg := range reviewOf(t, root, "HEAD").Packages {
			for _, each := range pkg.Declarations {
				all = append(all, fmt.Sprintf("%s %s", each.Name, each.Change))
			}
		}

		if got := strings.Join(all, ", "); got != c.want {
			t.Errorf("with another path for %s and the go.work %q the review tells %q, want %q", c.renamed, c.goWork, got, c.want)
		}
	}
}

// One that the revision has and that is gone now is another matter: what the file names now is not what it named, by whatever path.
func TestAPackageThatIsGoneIsNotTheOneOfItsPathInTheModuleOfNow(t *testing.T) {
	t.Parallel()
	const uses = "\n\nconst n = o.Behind\n\nconst N = n\n"
	root := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/old\n\ngo 1.24\n", "a/a.go": "package a\n\nimport \"example.com/old/o\"" + uses,
		"o/o.go": "package o\n", "o/b.go": "//go:build some\n\npackage o\n\nconst Behind = 3\n",
	})
	write(t, filepath.Join(root, "go.mod"), "module example.com/new\n\ngo 1.24\n")
	write(t, filepath.Join(root, "a", "a.go"), "package a\n\nimport \"example.com/new/o\""+uses)
	if err := os.RemoveAll(filepath.Join(root, "o")); err != nil {
		t.Fatal(err)
	}

	var told []string
	for _, pkg := range reviewOf(t, root, "HEAD").Packages {
		if pkg.Directory == "a" {
			for _, each := range pkg.Declarations {
				told = append(told, fmt.Sprintf("%s %s", each.Name, each.Change))
			}
		}
	}

	if got, want := strings.Join(told, ", "), "N"+unsure+", n"+inside; got != want {
		t.Errorf("the review tells %q, want %q", got, want)
	}
}

// A word of Go has 32 bits on some systems and 64 on others, and what a user builds with changes when it does on any.
func TestWhatRestsOnTheSizeOfAWordIsToldWhenItChangesWithEitherSize(t *testing.T) {
	t.Parallel()
	const word, same, sixtyFour = "const w = 32 << (^uint(0) >> 63)\n\n", "const w = 32 * (1 + ^uintptr(0)>>63)\n\n", "const w = 64\n\n"
	atop := func(uses string) changeOf { return changeOf{was: word + uses, is: sixtyFour + uses} }
	changes := map[string]changeOf{
		"another formula of the same":     {was: word + "func F([w]byte) {}", is: same + "func F([w]byte) {}", want: "w" + inside},
		"what is the same with each size": {was: word + "func F([w / w * 3]byte) {}\n\nfunc G([w / w * 3]byte) {}", is: word + "func F([3]byte) {}\n\nfunc G([len([w]int{}) - w + 3]byte) {}", want: "F" + inside + ", G" + inside},
		"in a file with no change":        {was: "const w = 32 << (^uint(0) >> 63)", is: "const w = 64", beside: map[string]string{"a/f.go": "package a\n\nfunc F() (a [w]int) { return }\n"}, want: "F" + others + ", w" + inside},
		"the size of a type":              {was: "import \"unsafe\"\n\nfunc F([unsafe.Sizeof(uint(0))]byte) {}", is: "func F([8]byte) {}", want: "F" + others},
		"in the body of a function":       {was: word + "func F() { var a [w]int; _ = a }", is: sixtyFour + "func F() { var a [w]int; _ = a }", want: "w" + inside},
		"from another package": {
			was: "import \"example.com/m/kit\"\n\nfunc F([kit.N / 8]byte) {}\n\nvar V [kit.N]int", is: "import \"example.com/m/kit\"\n\nfunc F([kit.N / 8]byte) {}\n\nvar V [kit.N]int\n\nfunc g() {}",
			beside: map[string]string{"kit/kit.go": "package kit\n\nconst N = 32 << (^uint(0) >> 63)\n"}, moved: map[string]string{"kit/kit.go": "package kit\n\nconst N = 64\n"},
			want: "g" + added + ", F" + others + ", V" + others,
		},
		"beside what is not known": {
			was: "import \"example.org/odd\"\n\n" + word + "func F([odd.N + w]byte) {}\n\nconst C = odd.N + w", is: "import \"example.org/odd\"\n\n" + sixtyFour + "func F([odd.N + w]byte) {}\n\nconst C = odd.N + w",
			want: "C" + unsure + ", F" + unsure + ", w" + inside,
		},
		"what one of them has no place for": {was: "const n int = 1 << 40\n\nfunc F([n >> 38]byte) {}\n\nvar V [n >> 38]byte", is: "const n = 4\n\nfunc F([n]byte) {}\n\nvar V [n]byte", want: "F" + inside + ", V" + inside + ", n" + inside},
	}
	for uses, want := range map[string]string{
		"func F([w]byte) {}": "F" + others + ", w" + inside, "func F([w / w * 3]byte) {}": "w" + inside, "type A struct{ F [w / 8]byte }": "A.F" + others + ", w" + inside,
		"import \"iter\"\n\nfunc F() iter.Seq[[w]byte] { return nil }": "F" + others + ", w" + inside,
		"var V [w]byte": "V" + others + ", w" + inside, "var V = map[string][w]byte{}": "V" + others + ", w" + inside, "const W = w / 8": "W" + others + ", w" + inside,
	} {
		change := atop(uses)
		if declarations, isAfter := strings.CutPrefix(uses, "import \"iter\"\n\n"); isAfter {
			change = changeOf{was: "import \"iter\"\n\n" + word + declarations, is: "import \"iter\"\n\n" + sixtyFour + declarations}
		}
		change.want = want
		changes[uses] = change
	}
	wantToldAs(t, changes)
}

// The check does not look at what is given to a generic type of a package that was not read, so its lengths are worked out apart.
func TestALengthInATypeThatWasNotReadIsToldWhenItChangesWithEitherSizeOfAWord(t *testing.T) {
	t.Parallel()
	given := func(before, length string) string {
		return "import (\n\t\"example.com/m/kit\"\n\t\"iter\"\n\t\"unsafe\"\n)\n\n" + before + "\n\nvar _ = kit.N + unsafe.Sizeof(0)\n\nfunc F() iter.Seq[[" + length + "]byte] { return nil }"
	}
	changes := map[string]changeOf{}
	for name, test := range map[string]struct{ before, was, is, want string }{
		"with no constant":                {"", "32 << (^uint(0) >> 63)", "64", others},
		"with one that is the same":       {"const k = 1", "32 << (^uint(0) >> 63) * k", "64 * k", others},
		"with one of another package":     {"", "32 << (^uint(0) >> 63) * kit.N", "64 * kit.N", others},
		"the size of a type":              {"type word uint", "unsafe.Sizeof(word(0))", "8", others},
		"the same with each size":         {"const k = 1", "(32 << (^uint(0) >> 63)) / (32 << (^uint(0) >> 63)) * k", "1", inside},
		"of what one of them has none of": {"", "int(1 << 40) >> 38", "4", inside},
	} {
		changes[name] = changeOf{was: given(test.before, test.was), is: given(test.before, test.is), beside: map[string]string{"kit/kit.go": "package kit\n\nconst N = 1\n"}, want: "F" + test.want}
	}
	wantToldAs(t, changes)
}

// The check does not look at the names in such a length either: one that rests on a value that was not read is not known there, as anywhere.
func TestALengthInATypeThatWasNotReadRestsOnWhatItsNamesDo(t *testing.T) {
	t.Parallel()
	changes := map[string]changeOf{}
	add := func(name, uses, was, is, want string) {
		const imports = "import (\n\t\"example.com/m/kit\"\n\t\"example.org/ext\"\n)\n\nvar _, _ = kit.N, ext.N\n\n"
		changes[name] = changeOf{
			was: imports + "const a = " + was + "\n\n" + uses, is: imports + "const a = " + is + "\n\n" + uses,
			beside: map[string]string{"kit/kit.go": "package kit\n\nimport \"example.org/ext\"\n\nconst N = 2\n\nconst Odd = ext.N\n"}, want: want,
		}
	}
	for uses, told := range map[string]string{
		"func F(ext.G[[a]int]) {}":                        "F",
		"func F() (_ ext.G[[a]int]) { return }":           "F",
		"func F(ext.G[ext.G[[a]int]]) {}":                 "F",
		"func F(map[string]ext.G[*[a]int]) {}":            "F",
		"func F(ext.G[[a + 1]int]) {}":                    "F",
		"func F(ext.G[[len([a]int{})]int]) {}":            "F",
		"func F[T ext.G[[a]int]](T) {}":                   "F",
		"type T struct{}\n\nfunc (T) M(ext.G[[a]int]) {}": "T.M",
		"type T struct{ F ext.G[[a]int] }":                "T.F",
		"type T struct{ ext.G[[a]int] }":                  "T.G",
		"type T interface{ M(ext.G[[a]int]) }":            "T.M",
		"type T ext.G[[a]int]":                            "T",
		"type C interface{ ext.G[[a]int] | ~int }":        "C",
		"var V ext.G[[a]int]":                             "V",
	} {
		add(uses+", of what was not read", uses, "ext.N * 2", "ext.N * 3", told+unsure+", a"+inside)
		add(uses+", of what is known", uses, "6", "7", told+others+", a"+inside)
		add(uses+", of the same in another form", uses, "6", "2 * 3", "a"+inside)
		add(uses+", of another package", uses, "kit.N", "kit.N + 1", told+others+", a"+inside)
		add(uses+", of another package that rests on what was not read", uses, "kit.Odd", "kit.Odd + 1", told+unsure+", a"+inside)
	}
	add("the constant of another package there", "func F(ext.G[[a * kit.N]int]) {}", "3", "4", "F"+others+", a"+inside)
	add("what was not read there", "func F(ext.G[[a * ext.N]int]) {}", "3", "4", "F"+unsure+", a"+inside)
	add("in the body of a function", "func F() { var _ ext.G[[a]int] }", "ext.N * 2", "ext.N * 3", "a"+inside)
	wantToldAs(t, changes)
}

// The text of a variable does not name its type when its value is of a package that was not read. The type then rests on the lengths and the
// names in the value, and one of them may be another while the text is the same.
func TestAVariableOfWhatWasNotReadRestsOnTheLengthsInItsValue(t *testing.T) {
	t.Parallel()
	changes := map[string]changeOf{}
	add := func(name, value, was, is, want string) {
		const imports = "import (\n\t\"example.com/m/kit\"\n\t\"example.org/ext\"\n)\n\nvar _, _ = kit.N, ext.N\n\n"
		changes[name] = changeOf{
			was: imports + "const a = " + was + "\n\nvar V = " + value, is: imports + "const a = " + is + "\n\nvar V = " + value,
			beside: map[string]string{"kit/kit.go": "package kit\n\nimport \"example.org/ext\"\n\nconst N = 2\n\nconst Odd = ext.N\n"}, want: want,
		}
	}
	const told = "V" + unsure + ", a" + inside
	for _, value := range []string{
		"ext.New[[a]int]()", "ext.New([a]int{})", "ext.New(map[string]*[a + 1]int{})", "ext.New([...]int{a: 1})", "ext.New([a]int{}).F", "ext.New(func([a]int) {})", "(*[a]int)(ext.P)",
		"ext.New([][]ext.T[[a]int]{})", "ext.New(new([a]int))", "new(ext.G[[a]int])", "(*ext.G[[a]int])(nil)", "ext.G[[a]int]{}.V",
	} {
		add(value+", of what is known", value, "3", "4", told)
		add(value+", of the same in another form", value, "3", "1 + 2", "a"+inside)
		add(value+", of the same with a type", value, "3", "int8(3)", "a"+inside)
		add(value+", of another package", value, "kit.N", "kit.N + 1", told)
		add(value+", of what was not read", value, "ext.N * 2", "ext.N * 3", told)
		add(value+", of another package that rests on what was not read", value, "kit.Odd", "kit.Odd + 1", told)
	}
	add("a length that a text gives, of what was not read", "ext.New([len(a)]int{})", "ext.A", "ext.B", told)
	for _, value := range []string{"ext.New(a)", "ext.New([]int{a})", "ext.New([]int{a: 1})", "ext.New(func() { _ = [a]int{} })", "[]any{[a]int{}}[0]", "ext.T{F: [a]int{}}"} {
		add(value+", where no length of the type is", value, "3", "4", "a"+inside)
	}
	wantToldAs(t, changes)
}

func TestAVariableOfWhatWasNotReadRestsOnTheTypesOfTheNamesInItsValue(t *testing.T) {
	t.Parallel()
	changes := map[string]changeOf{}
	add := func(name, uses, was, is, want string) {
		const imports = "import (\n\t\"example.com/m/kit\"\n\t\"example.org/ext\"\n)\n\nvar _, _ = kit.V, ext.N\n\n"
		changes[name] = changeOf{was: imports + was + "\n\n" + uses, is: imports + is + "\n\n" + uses, beside: map[string]string{"kit/kit.go": "package kit\n\nvar V int\n"}, want: want}
	}
	const one, other = " { panic(0) }", " { panic(1) }"
	for name, test := range map[string]struct{ uses, was, is, want string }{
		"a function": {"var V = ext.New(f())", "func f() int" + one, "func f() string" + one, "V" + unsure + ", f" + inside},
		"a function that gives what was not read":      {"var V = f()", "func f() ext.A" + one, "func f() ext.B" + one, "V" + unsure + ", f" + inside},
		"a function that gives now what was not read":  {"var V = f()", "func f() int" + one, "func f() ext.A" + one, "V" + unsure + ", f" + inside},
		"what a function takes":                        {"var V = f", "func f(ext.A) {}", "func f(ext.B) {}", "V" + unsure + ", f" + inside},
		"a function that takes its type":               {"var V = ext.New(f(0))", "func f[T interface{ M(T) }](T) (_ T)" + one, "func f[T interface{ M(T) }](T) (_ []T)" + one, "V" + unsure + ", f" + inside},
		"what a function that takes its type is given": {"var V = f(v)", "var v int\n\nfunc f[T any](T) (_ ext.G[T])" + one, "var v string\n\nfunc f[T any](T) (_ ext.G[T])" + one, "V" + unsure + ", v" + inside},
		"what another function is given":               {"var V = f(v)", "var v any = 1\n\nfunc f(any) ext.A" + one, "var v = 1\n\nfunc f(any) ext.A" + one, "v" + inside},
		"a parameter of a function":                    {"var V = f(1)", "func f(int) ext.A" + one, "func f(int64) ext.A" + one, "f" + inside},
		"a parameter more":                             {"var V = f(1)", "func f(int) ext.A" + one, "func f(int, ...int) ext.A" + one, "f" + inside},
		"a parameter of what was not read":             {"var V = f(ext.N)", "func f(ext.A) ext.A" + one, "func f(ext.B) ext.A" + one, "f" + inside},
		"a parameter where the result is known":        {"var V = ext.New(f(1))", "func f(int) string" + one, "func f(int64) string" + one, "f" + inside},
		"a parameter of a method with a known result":  {"var V = ext.New(c{}.m(1))\n\ntype c struct{}", "func (c) m(int) string" + one, "func (c) m(int64) string" + one, "c.m" + inside},
		"a function that is called now":                {"func f() ext.A" + one, "var V = f", "var V = f()", "V" + unsure},
		"what a generic function gives by its type":    {"var V = f[int](1)", "func f[T any](T) ext.G[T]" + one, "func f[T any](T) ext.G[[]T]" + one, "V" + unsure + ", f" + inside},
		"a hidden field":                               {"var V = v.f\n\nvar v c", "type c struct{ f ext.A }", "type c struct{ f ext.B }", "V" + unsure + ", c" + inside},
		"a hidden field that is known":                 {"var V = ext.New(v.f)\n\nvar v c", "type c struct{ f int }", "type c struct{ f string }", "V" + unsure + ", c" + inside},
		"a hidden method":                              {"var V = c{}.m()\n\ntype c struct{}", "func (c) m() ext.A" + one, "func (c) m() ext.B" + one, "V" + unsure + ", c.m" + inside},
		"a function with a result more":                {"var V, W = f()", "func f() (_, _ ext.A)" + one, "func f() (_ ext.A, _ *ext.A)" + one, "V" + unsure + ", W" + unsure + ", f" + inside},
		"the body of a function":                       {"var V = f()", "func f() ext.A" + one, "func f() ext.A" + other, "f" + inside},
		"the name of a parameter":                      {"var V = f()", "func f(a, b ext.A) (c ext.A)" + one, "func f(x ext.A, y ext.A) ext.A" + one, "f" + inside},
		"a length in a function":                       {"var V = f()", "const a = 3\n\nfunc f() ext.G[[a]int]" + one, "const a = 4\n\nfunc f() ext.G[[a]int]" + one, "V" + unsure + ", a" + inside},
		"a variable":                                   {"var V = ext.New(v)", "var v int", "var v string", "V" + unsure + ", v" + inside},
		"a variable by its value":                      {"var V = ext.New(v)", "var v = 1", "var v = 1.5", "V" + unsure + ", v" + inside},
		"a variable with another value of its type":    {"var V = ext.New(v)", "var v = 1", "var v = 2", "v" + inside},
		"a variable of what was not read":              {"var V = v", "var v ext.A", "var v ext.B", "V" + unsure + ", v" + inside},
		"a variable by a value that was not read":      {"var V = v", "var v = ext.A()", "var v = ext.B()", "V" + unsure + ", v" + inside},
		"a variable through another":                   {"var V = &v\n\nvar v = w", "var w = ext.A()", "var w = ext.B()", "V" + unsure + ", w" + inside},
		"a variable with another text":                 {"var V = v", "var v = ext.A(\"a\")", "var v = ext.A(\"b\")", "v" + inside},
		"a constant":                                   {"var V = ext.New(a)", "const a = 3", "const a = \"\"", "V" + unsure + ", a" + inside},
		"a constant of what was not read":              {"var V = ext.New(a)", "const a = ext.A", "const a = ext.B", "V" + unsure + ", a" + inside},
		"a variable of another package":                {"var V = ext.New(v)", "var v = kit.V", "var v = &kit.V", "V" + unsure + ", v" + inside},
		"a type, which is told by itself":              {"var V = ext.New[t]()", "type t struct{ F int }", "type t struct{ F string }", "t.F" + others},
		"a function whose parameter has another field": {"var V = f(t{})", "type t struct{ F int }\n\nfunc f(t) ext.A" + one, "type t struct{ F string }\n\nfunc f(t) ext.A" + one, "t" + inside},
		"what a function that is written there does":   {"var V = ext.New(func() { _ = v })", "var v int", "var v string", "v" + inside},
		"a type that is found and does not rest on it": {"var V = []any{v}[0]", "var v ext.A", "var v ext.B", "v" + inside},
		"what has the name of a field":                 {"var V = ext.New(kit.V).v", "var v int", "var v string", "v" + inside},
		"what a literal with a type has":               {"var V = ext.New(ext.T{F: v})", "var v int", "var v string", "v" + inside},
		"two variables that rest on each other":        {"var V = ext.New(v)\n\nvar v = ext.New(V, w)", "var w int", "var w string", "V" + unsure + ", w" + inside},
		"a variable of a value in parentheses":         {"var V = v", "var v = ext.A()", "var v = (ext.A())", "v" + inside},
		"a variable by what a function is given":       {"var V = v", "var v = ext.A(1)", "var v = ext.A(\"\")", "V" + unsure + ", v" + inside},
		"a variable of what a channel gives":           {"var V = v", "var v = &ext.A", "var v = <-ext.A", "V" + unsure + ", v" + inside},
		"a hidden field of a generic type":             {"var V = v.f\n\nvar v c[int]", "type c[T any] struct{ f func(T) ext.A }", "type c[T any] struct{ f func(T) ext.B }", "V" + unsure + ", c" + inside},
		"what a hidden field of a generic type is of":  {"var V = v.f\n\ntype c[T any] struct{ f ext.G[T] }", "var v c[int]", "var v c[string]", "V" + unsure + ", v" + inside},
		"the same hidden field of another type":        {"var V = ext.New(v.f)\n\ntype c struct{ f int }\n\ntype d struct{ f int }", "var v c", "var v d", "v" + inside},
	} {
		add(name, test.uses, test.was, test.is, test.want)
	}
	outside := "package kit\n\nimport \"example.org/ext\"\n\n"
	for name, test := range map[string]struct{ value, was, is string }{
		"what a function of another package gives": {"kit.New()", "func New() ext.A" + one, "func New() ext.B" + one},
		"a variable of another package":            {"kit.V", "var V = ext.A()", "var V = ext.B()"},
		"a typed variable of another package":      {"kit.V", "var V ext.A", "var V ext.B"},
		"a variable of it by its value":            {"ext.New(kit.V)", "var V = 1", "var V = 1.5"},
	} {
		text := "import (\n\t\"example.com/m/kit\"\n\t\"example.org/ext\"\n)\n\nvar _ = ext.N\n\nvar V = " + test.value + "\n\n"
		changes[name+", from there"] = changeOf{was: text, is: text + "var w int", beside: map[string]string{"kit/kit.go": outside + test.was + "\n"}, moved: map[string]string{"kit/kit.go": outside + test.is + "\n"}, want: "w" + added + ", V" + unsure}
	}
	for name, by := range map[string][2]string{"": {"", ""}, " by a name": {"e ", "e "}, " by another name": {"e ", "o "}} {
		text := func(path, by string) string {
			return "package a\n\nimport " + by + "\"" + path + "\"\n\nfunc f() " + cmp.Or(strings.TrimSpace(by), "ext") + ".A" + one + "\n"
		}
		changes["the path of the package of what a function gives"+name] = changeOf{
			was: "var V = f()", is: "var V = f()\n\nvar w int", beside: map[string]string{"a/f.go": text("example.org/ext", by[0])},
			moved: map[string]string{"a/f.go": text("example.org/v2/ext", by[1])}, want: "w" + added + ", V" + unsure + ", f" + inside,
		}
	}
	changes["another name for the import of what a function gives"] = changeOf{
		was: "import a \"example.org/ext\"\n\nvar V = f()\n\nfunc f() a.A" + one, is: "import b \"example.org/ext\"\n\nvar V = f()\n\nfunc f() b.A" + one,
	}
	field := outside + "type T struct{ F ext.A }\n\nvar W T\n\n"
	changes["a field of another package with the name of a function there"] = changeOf{
		was: "import \"example.com/m/kit\"\n\nvar V = kit.W.F", is: "import \"example.com/m/kit\"\n\nvar V = kit.W.F\n\nvar w int",
		beside: map[string]string{"kit/kit.go": field + "func F() ext.A" + one + "\n"}, moved: map[string]string{"kit/kit.go": field + "func F() ext.B" + one + "\n"}, want: "w" + added,
	}
	changes["a variable that a linkname of another package reaches"] = changeOf{
		was: "func f() int" + one + "\n\nvar v = f()", is: "func f() string" + one + "\n\nvar v = f()",
		beside: map[string]string{"b/b.go": "package b\n\nimport _ \"unsafe\"\n\n//go:linkname own example.com/m/a.v\nvar own int\n"}, want: "v" + unsure + ", f" + inside,
	}
	doubled := func(first string) string {
		text := "import \"example.org/ext\"\n\nvar v0 = " + first + "\n\n"
		for i := range 60 {
			text += fmt.Sprintf("var v%d = ext.New(v%d, v%d)\n\n", i+1, i, i)
		}
		return text + "var V = v60"
	}
	changes["a chain of variables, each twice the one before it"] = changeOf{was: doubled("ext.A"), is: doubled("ext.B"), want: "V" + unsure + ", v0" + inside}
	wantToldAs(t, changes)
}

// These are limits, and not what is wanted: the check with words of 32 bits reads the files of the platform of the reading, so what it cannot
// work out there, as in a file for amd64, is compared with words of 64 bits alone; and a formula with a function in it, of which it does not
// read the body, is too. A length that only words of 32 bits give is not known, and its package has errors of types.
func TestTheLimitsOfTheComparisonWithEitherSizeOfAWord(t *testing.T) {
	t.Parallel()
	const word, sixtyFour = "const w = 32 << (^uint(0) >> 63)\n\n", "const w = 64\n\n"
	const imports = "import (\n\t\"example.org/ext\"\n\t\"unsafe\"\n)\n\n"
	wantToldAs(t, map[string]changeOf{
		"a constant with a file for each system": {
			was: word + "const limit = maxInt - maxInt + w\n\nfunc F(v [limit]byte) {}", is: sixtyFour + "const limit = maxInt - maxInt + w\n\nfunc F(v [limit]byte) {}",
			beside: map[string]string{"a/int_amd64.go": "package a\n\nconst maxInt int = 1<<63 - 1\n", "a/int_386.go": "package a\n\nconst maxInt int = 1<<31 - 1\n"}, want: "w" + inside,
		},
		"a formula with a function in it": {
			was: imports + word + "func F([ext.N + w + unsafe.Sizeof(func() { _ = 1 })]byte) {}", is: imports + sixtyFour + "func F([ext.N + w + unsafe.Sizeof(func() { _ = 1 })]byte) {}", want: "w" + inside,
		},
		"a length that only words of 32 bits give": {
			was: word + "const c int8 = 1 << (w - 26)\n\nfunc F([c]byte) {}", is: sixtyFour + "const c int8 = 1 << (w - 26)\n\nfunc F([c]byte) {}", want: "w" + inside,
		},
	})
}

// What stands behind a name of the package itself is told with the declaration that rests on it, where the reading knows it.
func TestWhatADeclarationRestsOnIsPartOfItWhereItIsNotToldByItself(t *testing.T) {
	t.Parallel()
	kit := map[string]string{"kit/kit.go": "package kit\n\nconst N = 3\n"}
	wantToldAs(t, map[string]changeOf{
		"the length of an array":        {was: "const n = 3\n\nfunc F() (a [n]int) { return }", is: "const n = 4\n\nfunc F() (a [n]int) { return }", want: "F" + others + ", n" + inside},
		"a length from another file":    {was: "func F() (a [n]int) { return }", is: "func F() (a [n]int) { _ = a; return }", beside: map[string]string{"a/n.go": "package a\n\nconst n = 3\n"}, moved: map[string]string{"a/n.go": "package a\n\nconst n = 4\n"}, want: "F" + others + ", n" + inside},
		"a length from another package": {was: "import \"example.com/m/kit\"\n\nvar _ = kit.N\n\ntype A struct{ F [kit.N + 1]int }", is: "import \"example.com/m/kit\"\n\nvar _ = kit.N\n\ntype A struct{ F [kit.N + 1]int }\n\nfunc G() {}", beside: kit, moved: map[string]string{"kit/kit.go": "package kit\n\nconst N = 5\n"}, want: "G" + added + ", A.F" + others},
		"a length of what another file declares": {
			was: "func F([len(t{}.F)]byte) {}\n\nfunc G([len(v)]byte) {}", is: "func F([len(t{}.F)]byte) {}\n\nfunc G([len(v)]byte) {}",
			beside: map[string]string{"a/t.go": "package a\n\ntype t struct{ F [3]int }\n\nvar v [3]int\n"}, moved: map[string]string{"a/t.go": "package a\n\ntype t struct{ F [4]int }\n\nvar v [4]int\n"},
			want: "F" + others + ", G" + others + ", t" + inside + ", v" + inside,
		},
		"a length of another file by another way": {
			was: "func F([len(t{}.F)]byte) {}", is: "func F([3]byte) {}", beside: map[string]string{"a/t.go": "package a\n\ntype t struct{ F [3]int }\n"}, want: "F" + inside,
		},
		"a length in a file with no change": {was: "const n = 3", is: "const n = 4", beside: map[string]string{"a/f.go": "package a\n\nfunc F() (a [n]int) { return }\n"}, want: "F" + others + ", n" + inside},
		"a value in a file with no change":  {was: "func f() int { return 1 }", is: "func f() string { return \"\" }", beside: map[string]string{"a/f.go": "package a\n\nvar V = f()\n\nvar W = 1\n"}, want: "V" + others + ", f" + inside},
		"a length in a type from outside":   {was: "import \"iter\"\n\nconst n = 3\n\nfunc F() iter.Seq[[n]int] { return nil }", is: "import \"iter\"\n\nconst n = 4\n\nfunc F() iter.Seq[[n]int] { return nil }", want: "F" + others + ", n" + inside},
		"a name of Go in one":               {was: "import \"iter\"\n\nfunc F() iter.Seq[error] { return nil }", is: "import \"iter\"\n\ntype error struct{}\n\nfunc F() iter.Seq[error] { return nil }", want: "error" + added + ", F" + others},
		"a length in parentheses":           {was: "import \"example.org/ext\"\n\nfunc F() (a [ext.N]int) { return }", is: "import \"example.org/ext\"\n\nfunc F() (a [((ext.N))]int) { return }", want: "F" + inside},
		"a length written in another way":   {was: "const n = 3\n\nfunc F() (a [n + 1]int) { return }", is: "const n = 2\n\nfunc F() (a [2 * n]int) { return }", want: "F" + inside + ", n" + inside},
		"the value of a constant":           {was: "const n = 3\n\nconst N = n * 2", is: "const n = 4\n\nconst N = n * 2", want: "N" + others + ", n" + inside},
		"a constant before it in a group":   {was: "const (\n\tA = iota\n\tB\n\tC\n)", is: "const (\n\tA = iota\n\tz\n\tB\n\tC\n)", want: "z" + added + ", B" + others + ", C" + others},
		"the value of a function":           {was: "func f() int { return 1 }\n\nvar V = f()", is: "func f() string { return \"\" }\n\nvar V = f()", want: "V" + others + ", f" + inside},
		"a name of Go":                      {was: "func F() error { return nil }", is: "func F() error { return error{} }", moved: map[string]string{"a/error.go": "package a\n\ntype error struct{}\n"}, want: "error" + added + ", F" + others},
		"a hidden interface":                {was: "type doer interface{ Do() }\n\nfunc F(doer) {}", is: "type doer interface{ Do(); More() }\n\nfunc F(doer) {}", want: "doer.More" + added},
		"a hidden constraint":               {was: "type number interface{ ~int | ~string }\n\nfunc F[T number](T) {}", is: "type number interface{ ~int }\n\nfunc F[T number](T) {}", want: "number" + others},
		"a hidden function type":            {was: "type handler func(int)\n\nfunc F(handler) {}", is: "type handler func(string)\n\nfunc F(handler) {}", want: "handler" + others},
		"a hidden alias":                    {was: "type b = int\n\nfunc F() (a b) { return }", is: "type b = string\n\nfunc F() (a b) { return }", want: "b" + others},
		"a type that becomes an alias":      {was: "type T int", is: "type T = int", want: "T" + others},
	})
}

// A file may use a package that was not read by a name with a capital that its path does not tell, as "Kit" of "go-kit". Beside an
// import with a dot, nothing written there says whether such a name is of the package or of a value that the dot gives.
func TestAQualifierBesideADotIsOfAnyImportThatMayGiveIt(t *testing.T) {
	t.Parallel()
	file := func(imports, rest string) string {
		return "import (\n\t" + strings.ReplaceAll(imports, "; ", "\n\t") + "\n)\n\n" + rest + "\n\nconst N = n\n\nvar A [n]int"
	}
	const goKit, goKit2 = `"example.org/ext/go-kit"`, `"example.org/ext/v2/go-kit"`
	const ofKit, ofV = "var _ = Pi\n\nconst n = len(Kit.V.Names)", "var _ = Pi\n\nvar _ = kit.F()\n\nconst n = len(V.Names)"
	const ofBoth = "var _ = Kit.W\n\nconst n = len(V.Names)"
	const maybe = "A" + unsure + ", N" + unsure
	unread := map[string]string{"a/z.go": "//go:build extra\n\npackage a\n"}
	// The text of n gives a name to the only import whose name is not known, whatever else may give it, so n itself is told in more cases.
	wantToldAs(t, map[string]changeOf{
		"the path of the package":  {was: file(`. "math"; `+goKit, ofKit), is: file(`. "math"; `+goKit2, ofKit), want: maybe + ", n" + inside},
		"its name written":         {was: file(`. "math"; `+goKit, ofKit), is: file(`. "math"; Kit `+goKit, ofKit)},
		"its name no more written": {was: file(`. "math"; Kit `+goKit, ofKit), is: file(`. "math"; `+goKit, ofKit)},
		"its name written, beside one of Go": {
			was: file(`. "math"; "strings"; `+goKit, "var _ = strings.ToUpper\n\n"+ofKit), is: file(`. "math"; "strings"; Kit `+goKit, "var _ = strings.ToUpper\n\n"+ofKit),
		},
		"the dot of the other import": {
			was: file(`"math"; `+goKit, "var _ = math.Pi\n\nconst n = len(Kit.V.Names)"), is: file(`. "math"; `+goKit, ofKit),
		},
		"the path of another package that may be it": {
			was: file(`. "math"; `+goKit+`; "example.org/tools"`, "var _ = tools.F\n\n"+ofKit), is: file(`. "math"; `+goKit+`; "example.org/v2/tools"`, "var _ = tools.F\n\n"+ofKit), want: maybe + ", _" + inside,
		},
		"a value of the dot": {
			was: file(`m "math"; "example.org/v"; `+goKit, "var _ = m.Pi\n\nvar _ = kit.F()\n\nconst n = len(v.V.Names)"),
			is:  file(`m "math"; . "example.org/v"; `+goKit, "var _ = m.Pi\n\nvar _ = kit.F()\n\nconst n = len(V.Names)"), want: "n" + inside,
		},
		"a package that the value of the dot is not of": {was: file(`. "math"; `+goKit, ofV), is: file(`. "math"; `+goKit2, ofV), want: "_" + inside + ", n" + inside},
		"the path of the dot":                           {was: file(`. "example.org/v"; `+goKit, ofV), is: file(`. "example.org/v2/v"; `+goKit, ofV), want: maybe + ", _" + inside + ", n" + inside},
		"a package that it may be of":                   {was: file(`. "example.org/v"; `+goKit, ofBoth), is: file(`. "example.org/v"; `+goKit2, ofBoth), want: maybe + ", _" + inside + ", n" + inside},
		"the dot that it may be of":                     {was: file(`. "example.org/v"; `+goKit, ofBoth), is: file(`. "example.org/v2/v"; `+goKit, ofBoth), want: maybe + ", _" + inside + ", n" + inside},
		"a package with a file that was not read": {
			was: file(`. "math"; `+goKit, ofV), is: file(`. "math"; `+goKit2, ofV), beside: unread, want: maybe + ", _" + inside + ", n" + inside,
		},
		"a path with no dot whose end is no name of the file": {was: file(`. "math"; "lib/go-kit"`, ofKit), is: file(`. "math"; "lib/v2/go-kit"`, ofKit), want: maybe + ", n" + inside},
		"another package beside a name with no capital": {
			was: file(`. "math"; `+goKit+`; "example.org/tools"`, "var _ = Pi\n\nvar _ = tools.F\n\nconst n = len(kit.V.Names)"),
			is:  file(`. "math"; `+goKit+`; "example.org/v2/tools"`, "var _ = Pi\n\nvar _ = tools.F\n\nconst n = len(kit.V.Names)"), want: "_" + inside,
		},
		"another package where the path tells the name and there is no dot": {
			was: file(`"example.org/Kit"; "example.org/tools"`, "var _ = tools.F\n\nconst n = len(Kit.V.Names)"), is: file(`"example.org/Kit"; "example.org/v2/tools"`, "var _ = tools.F\n\nconst n = len(Kit.V.Names)"), want: "_" + inside,
		},
		"a name in what the check of Go leaves out": {
			was: "import (\n\t. \"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = Pi\n\nvar V struct{ F [3]int }\n\nvar W struct{ F [4]int }\n\nconst n = len([1]k.L[[len(V.F)]int]{}[0].X)\n\nconst N = n",
			is:  "import (\n\t. \"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = Pi\n\nvar V struct{ F [3]int }\n\nvar W struct{ F [4]int }\n\nconst n = len([1]k.L[[len(W.F)]int]{}[0].X)\n\nconst N = n", want: "N" + unsure + ", n" + inside,
		},
		"a path with no dot that is of no package of Go": {
			was: file(`. "math"; "lib/strings"; "example.org/go-strings"`, "var _ = strings.F\n\n"+ofKit), is: file(`. "math"; "lib/v2/strings"; "example.org/go-strings"`, "var _ = strings.F\n\n"+ofKit),
			beside: map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n\nrequire lib v0.0.0\n\nreplace lib => ../lib\n"}, want: maybe + ", _" + inside,
		},
	})
}

// The path of an import may have the name of another package in it, so a part of a path tells no name.
func TestANameIsOfAnyImportWhoseOwnNameIsNotKnown(t *testing.T) {
	t.Parallel()
	file := func(imports, rest string) string {
		return "import (\n\t" + strings.ReplaceAll(imports, "; ", "\n\t") + "\n)\n\n" + rest
	}
	const goX, goX2, kitTools = `"example.org/ext/go-x"`, `"example.org/ext/v2/go-x"`, `"example.org/ext/kit-tools"`
	const size = "\n\nconst n = len(kit.V.Names)\n\nconst N = n\n\nvar A [n]int"
	const both = "var _ = tools.F" + size
	const values = "var _ = tools.F\n\nfunc F(kit.T) {}\n\nvar V = kit.V\n\nfunc g() { kit.F() }"
	const maybe = "A" + unsure + ", N" + unsure
	wantToldAs(t, map[string]changeOf{
		"the path of the one that it is of": {was: file(goX+"; "+kitTools, both), is: file(goX2+"; "+kitTools, both), want: maybe + ", _" + inside + ", n" + inside},
		"in a signature, a value and a body": {
			was: file(goX+"; "+kitTools, values), is: file(goX2+"; "+kitTools, values), want: "F" + others + ", V" + unsure + ", _" + inside + ", g" + inside,
		},
		"the name of the one that it is of, written": {
			was: file(goX+"; "+kitTools, both), is: file("kit "+goX+"; "+kitTools, both), want: maybe + ", _" + inside + ", n" + inside,
		},
		"the name of the only one, written":     {was: file(goX, "var _ = kit.F"+size), is: file("kit "+goX, "var _ = kit.F"+size)},
		"the path of the only one":              {was: file(goX, "var _ = kit.F"+size), is: file(goX2, "var _ = kit.F"+size), want: maybe + ", _" + inside + ", n" + inside},
		"the name of the only one that is left": {was: file(goX+`; "example.org/tools"`, both), is: file("kit "+goX+`; "example.org/tools"`, both)},
		"the path of one that has the other name at its end": {
			was: file(goX+`; "example.org/tools"`, both), is: file(goX+`; "example.org/v2/tools"`, both), want: "_" + inside,
		},
		"the path of one of two that have the name at their end": {
			was: file(`"example.org/a/kit"; "example.org/b/kit"`, both), is: file(`"example.org/a/kit"; "example.org/b/v2/kit"`, both), want: maybe + ", _" + inside + ", n" + inside,
		},
		"a package of Go beside": {
			was: file(goX+`; "strings"`, "var _ = strings.ToUpper"+size), is: file(goX, "var _ = kit.F"+size), want: "_" + inside,
		},
		"a name that the end of a path tells, by the path of a dot beside it": {
			was: file(`. "example.org/v"; "example.org/Kit"`, "func F(Kit.T) {}\n\nfunc G(V.T) {}"), is: file(`. "example.org/v2/v"; "example.org/Kit"`, "func F(Kit.T) {}\n\nfunc G(V.T) {}"), want: "G" + others,
		},
		"a parameter with the name of an import": {
			was: file("kit "+goX, "func F(kit.T) {}\n\nfunc G(kit int) { kit.Do() }"), is: file("kit "+goX2, "func F(kit.T) {}\n\nfunc G(kit int) { kit.Do() }"), want: "F" + others,
		},
		"a name of a file that is not there, by the path of a dot": {
			was: file(`. "example.org/v"; `+goX, "var _ = kit.F\n\nfunc F([len(one.V)]int) {}\n\nfunc G(T) {}"),
			is:  file(`. "example.org/v2/v"; `+goX, "var _ = kit.F\n\nfunc F([len(one.V)]int) {}\n\nfunc G(T) {}"), want: "G" + others,
		},
		"another name of a file that is not there": {
			was: file(goX, "var _ = kit.F\n\nfunc F([len(one.V)]int) {}"), is: file(goX, "var _ = kit.F\n\nfunc F([len(two.V)]int) {}"), want: "F" + others,
		},
		"another name of a file that was not read": {
			was: file(goX, "var _ = kit.F\n\nconst n = len(one.V)\n\nconst N = n"), is: file(goX, "var _ = kit.F\n\nconst n = len(two.V)\n\nconst N = n"),
			beside: map[string]string{"a/z.go": "//go:build extra\n\npackage a\n\nvar one, two struct{ V [3]int }\n"}, want: "N" + unsure + ", n" + inside,
		},
		"a value of a dot beside two that have the name at their end": {
			was: file(`. "example.org/v"; "example.org/a/kit"; "example.org/b/kit"`, "var _ = kit.F\n\nvar _ = tools.F\n\nfunc F(V.T) {}"),
			is:  file(`. "example.org/v2/v"; "example.org/a/kit"; "example.org/b/kit"`, "var _ = kit.F\n\nvar _ = tools.F\n\nfunc F(V.T) {}"), want: "F" + others,
		},
		"a value of a dot, by the path of the dot": {
			was: file(`. "example.org/v"; `+goX, "var _ = kit.F\n\nfunc F(V.T) {}"), is: file(`. "example.org/v2/v"; `+goX, "var _ = kit.F\n\nfunc F(V.T) {}"), want: "F" + others,
		},
	})
}

// Where the paths of two imports or more do not tell their names, neither do they tell one of these names from another.
func TestOneNameInThePlaceOfAnotherIsAChangeWhereverNothingTellsWhichImportsTheyAreOf(t *testing.T) {
	t.Parallel()
	const goX, goY, goZ = `"example.org/ext/go-x"`, `"example.org/ext/go-y"`, `"example.org/ext/go-z"`
	file := func(imports, uses, rest string) string {
		return "import (\n\t" + strings.ReplaceAll(imports, "; ", "\n\t") + "\n)\n\nvar _ = " + uses + "\n\n" + rest
	}
	two := func(rest string) string { return file(goX+"; "+goY, "x.A + y.A", rest) }
	three := func(rest string) string { return file(goX+"; "+goY+"; "+goZ, "x.A + y.A + z.A", rest) }
	capitals := func(rest string) string { return file(`. "math"; `+goX+"; "+goY, "Pi + X.A + Y.A", rest) }
	const lengths = "\n\nconst N = n\n\nvar L [n]int"
	const told = "L" + unsure + ", N" + unsure + ", n" + inside
	wantToldAs(t, map[string]changeOf{
		"a parameter":               {was: two("func F(t x.T) {}"), is: two("func F(t y.T) {}"), want: "F" + others},
		"a result of a method":      {was: two("type T struct{}\n\nfunc (T) M() (a x.T) { return }"), is: two("type T struct{}\n\nfunc (T) M() (a y.T) { return }"), want: "T.M" + others},
		"a field":                   {was: two("type T struct{ F x.T }"), is: two("type T struct{ F y.T }"), want: "T.F" + others},
		"what a struct embeds":      {was: two("type T struct{ x.T }"), is: two("type T struct{ y.T }"), want: "T.T" + others},
		"the type of a variable":    {was: two("var V x.T"), is: two("var V y.T"), want: "V" + others},
		"the value of a variable":   {was: two("var V = x.V"), is: two("var V = y.V"), want: "V" + unsure},
		"a constant":                {was: two("const N = x.K"), is: two("const N = y.K"), want: "N" + others},
		"a constant behind another": {was: two("const n = x.K" + lengths), is: two("const n = y.K" + lengths), want: told},
		"the order of two":          {was: two("const n = x.K - y.K" + lengths), is: two("const n = y.K - x.K" + lengths), want: told},
		"the length of an array":    {was: two("func F([x.K]int) {}"), is: two("func F([y.K]int) {}"), want: "F" + others},
		"a body":                    {was: two("func F() { x.Do() }"), is: two("func F() { y.Do() }"), want: "F" + inside},
		"with three imports":        {was: three("func F(t x.T) {}\n\nconst n = x.K" + lengths), is: three("func F(t z.T) {}\n\nconst n = z.K" + lengths), want: "F" + others + ", " + told},
		"with capitals and a dot":   {was: capitals("func F(t X.T) {}\n\nconst n = X.K" + lengths), is: capitals("func F(t Y.T) {}\n\nconst n = Y.K" + lengths), want: "F" + others + ", " + told},
		"none, for one import": {
			was: file(goX, "x.A", "func F(t x.T) {}\n\nconst N = x.K"), is: file("x "+goX, "x.A", "func F(t x.T) {}\n\nconst N = x.K"),
		},
	})
}

// A value of a package outside the project is not read, so what rests on it through the declarations of the package has no value that
// can be compared: when one of these changed, it may be another.
func TestAValueThatIsNotKnownMayBeAnotherWhenWhatItRestsOnChanged(t *testing.T) {
	t.Parallel()
	const m = "import \"math\"\n\n"
	const eight, sixteen = m + "const n = math.MaxInt8\n\n", m + "const n = math.MaxInt16\n\n"
	const separated = "import \"path/filepath\"\n\nconst sep = string(filepath.Separator)\n\nconst Tests = dir + sep + \"tests\"\n\n"
	beside := map[string]string{"a/u.go": "package a\n\nconst N = n * 2\n\ntype T struct{ A [n]int }\n"}
	kit := func(n string) map[string]string {
		return map[string]string{"kit/kit.go": "package kit\n\n" + m + "const N = math.MaxInt" + n + "\n\ntype T [N]int\n\nvar V T\n"}
	}
	twice := "const N = c60\n\nconst c0 = n\n"
	for i := range 60 {
		twice += fmt.Sprintf("\nconst c%d = c%d - c%d\n", i+1, i, i)
	}
	const ofKit = "import \"example.com/m/kit\"\n\nconst N = kit.N\n\ntype T struct{ A [kit.N]int }\n\n"
	wantToldAs(t, map[string]changeOf{
		"a known part":                    {was: separated + "const dir = \"templates\"", is: separated + "const dir = \"tmpl\"", want: "Tests" + unsure + ", dir" + inside},
		"the part that is not known":      {was: eight + "const N = n", is: sixteen + "const N = n", want: "N" + unsure + ", n" + inside},
		"through more than one":           {was: eight + "const o = -n\n\nconst N = o", is: sixteen + "const o = -n\n\nconst N = o", want: "N" + unsure + ", n" + inside},
		"in files with no change":         {was: eight, is: sixteen, beside: beside, want: "N" + unsure + ", T.A" + unsure + ", n" + inside},
		"a group":                         {was: eight + "const (\n\tA = iota + n\n\tB\n)", is: sixteen + "const (\n\tA = iota + n\n\tB\n)", want: "A" + unsure + ", B" + unsure + ", n" + inside},
		"the place in a group":            {was: m + "const (\n\tn = iota + math.MaxInt8\n)\n\nconst N = n", is: m + "const (\n\t_ = iota\n\tn = iota + math.MaxInt8\n)\n\nconst N = n", want: "_" + added + ", N" + unsure + ", n" + inside},
		"a type of the package":           {was: m + "type size int8\n\nconst n = size(math.MaxInt8)\n\nconst N = n", is: m + "type size int16\n\nconst n = size(math.MaxInt8)\n\nconst N = n", want: "size" + others + ", N" + unsure},
		"one that was known":              {was: m + "const n = 5\n\nconst N = n", is: sixteen + "const N = n", want: "N" + unsure + ", n" + inside},
		"a field":                         {was: eight + "type T struct{ A [n]int }", is: sixteen + "type T struct{ A [n]int }", want: "T.A" + unsure + ", n" + inside},
		"a type":                          {was: eight + "type T [][n]int", is: sixteen + "type T [][n]int", want: "T" + unsure + ", n" + inside},
		"a signature":                     {was: eight + "type T struct{}\n\nfunc (T) M(*[n]int) {}\n\nfunc F[P ~[n]int](P) {}", is: sixteen + "type T struct{}\n\nfunc (T) M(*[n]int) {}\n\nfunc F[P ~[n]int](P) {}", want: "F" + unsure + ", T.M" + unsure + ", n" + inside},
		"variables":                       {was: eight + "var A [n]int\n\nvar B = &[n]int{}\n\nvar C = [...]int{n: 1}\n\nvar D = [...]int{n}\n\nvar E = (&[...]int{n: 1})", is: sixteen + "var A [n]int\n\nvar B = &[n]int{}\n\nvar C = [...]int{n: 1}\n\nvar D = [...]int{n}\n\nvar E = (&[...]int{n: 1})", want: "A" + unsure + ", B" + unsure + ", C" + unsure + ", E" + unsure + ", n" + inside},
		"a known part of a length":        {was: m + "const n = 1\n\nfunc F([n + math.MaxInt8]int) {}", is: m + "const n = 2\n\nfunc F([n + math.MaxInt8]int) {}", want: "F" + unsure + ", n" + inside},
		"the length of a variable":        {was: eight + "var v [n]int\n\nconst N = len(v)", is: sixteen + "var v [n]int\n\nconst N = len(v)", want: "N" + unsure + ", n" + inside},
		"the size of a type":              {was: "import \"unsafe\"\n\n" + eight + "type t struct{ a u }\n\ntype u [n]int\n\nconst N = unsafe.Sizeof(t{})", is: "import \"unsafe\"\n\n" + sixteen + "type t struct{ a u }\n\ntype u [n]int\n\nconst N = unsafe.Sizeof(t{})", want: "N" + unsure + ", n" + inside},
		"another package that changed":    {was: ofKit, is: ofKit + "func F() {}", beside: kit("8"), moved: kit("16"), want: "F" + added + ", N" + unsure + ", T.A" + unsure},
		"what no other sees rests on it":  {was: eight + "const o = n\n\ntype T struct{ a [n]int }\n\nfunc F() { _ = [n]int{} }", is: sixteen + "const o = n\n\ntype T struct{ a [n]int }\n\nfunc F() { _ = [n]int{} }", want: "n" + inside},
		"another name for the import":     {was: eight + "const N = n\n\nvar V [n]int", is: "import kit \"math\"\n\nconst n = kit.MaxInt8\n\nconst N = n\n\nvar V [n]int"},
		"another way to write it":         {was: m + "const n = math.MaxInt8 + 1000\n\nconst N = n", is: m + "const k = 500 * 2\n\nconst n = (math.MaxInt8) + k // as before\n\nconst N = n", want: "k" + added + ", n" + inside},
		"a known one with the same value": {was: m + "const n = 4\n\nconst N = n + math.MaxInt8\n\nvar V [n]int", is: m + "const n = 2 * 2\n\nconst N = n + math.MaxInt8\n\nvar V [n]int", want: "n" + inside},
		"a value of a package with a file that was not read": {
			was: "const n, m = 1, 3\n\nconst N = n + m\n\ntype T struct{ A [n + m]int }", is: "const n, m = 2, 2\n\nconst N = n + m\n\ntype T struct{ A [n + m]int }",
			beside: map[string]string{"a/z.go": "//go:build extra\n\npackage a\n"}, want: "m" + inside + ", n" + inside,
		},
		"another value of such a package": {
			was: "const n, m = 1, 3\n\nconst N = n + m\n\ntype T struct{ A [n + m]int }", is: "const n, m = 2, 3\n\nconst N = n + m\n\ntype T struct{ A [n + m]int }",
			beside: map[string]string{"a/z.go": "//go:build extra\n\npackage a\n"}, want: "T.A" + others + ", N" + unsure + ", n" + inside,
		},
		"another operation":           {was: m + "const n = math.MaxInt8 - 1\n\nconst N = n", is: m + "const n = math.MaxInt8 + 1\n\nconst N = n", want: "N" + unsure + ", n" + inside},
		"another kind of type":        {was: "import \"unsafe\"\n\n" + eight + "type t struct {\n\ta [n]int\n\tb []byte\n}\n\nconst N = unsafe.Sizeof(t{})", is: "import \"unsafe\"\n\n" + eight + "type t struct {\n\ta [n]int\n\tb *byte\n}\n\nconst N = unsafe.Sizeof(t{})", want: "N" + unsure + ", t" + inside},
		"a comment in a type":         {was: "import \"unsafe\"\n\n" + eight + "type t struct {\n\ta [n]int\n}\n\nconst N = unsafe.Sizeof(t{})", is: "import \"unsafe\"\n\n" + eight + "type t struct {\n\t// a is new.\n\ta [n]int // of n\n}\n\nconst N = unsafe.Sizeof(t{})"},
		"another value of a variable": {was: eight + "var v [n]int = [n]int{1}\n\nconst N = len(v)", is: eight + "var v [n]int = [n]int{2}\n\nconst N = len(v)", want: "v" + inside},
		"another place, in a part":    {was: m + "const (\n\ta = (iota + 1) * math.MaxInt8\n\tn\n\tb\n)\n\nconst N = n", is: m + "const (\n\ta = (iota + 1) * math.MaxInt8\n\tb\n\tn\n)\n\nconst N = n", want: "N" + unsure + ", b" + inside + ", n" + inside},
		"an import beside the one that has its name": {
			was: "import (\n\t\"example.org/kit\"\n\t\"example.org/kit-tools\"\n)\n\nvar _ = tools.A\n\nconst n = kit.N\n\nconst N = n",
			is:  "import (\n\t\"example.org/kit\"\n\t\"example.org/v2/kit-tools\"\n)\n\nvar _ = tools.A\n\nconst n = kit.N\n\nconst N = n", want: "_" + inside,
		},
		"an import beside the one that has it as a part": {
			was: "import \"example.org/go-kit\"\n\nconst n = kit.N\n\nconst N = n", is: "import (\n\t\"example.org/go-kit\"\n\t\"io\"\n)\n\nvar _ io.Reader\n\nconst n = kit.N\n\nconst N = n", want: "_" + added,
		},
		"many lines, each twice the one before it": {was: eight + twice, is: sixteen + twice, want: "N" + unsure + ", n" + inside},
		"a module with another path": {
			was: m + "type size int8\n\nconst n = size(math.MaxInt8)\n\nconst N = n\n\nvar V [n]int", is: m + "type size int8\n\nconst n = size(math.MaxInt8)\n\nconst N = n\n\nvar V [n]int\n\nfunc f() {}",
			moved: map[string]string{"go.mod": "module example.com/m/v2\n\ngo 1.24\n"}, want: "f" + added,
		},
		"another package whose path has the name as a part": {
			was: "import \"example.org/go-kit\"\n\nconst n = kit.N\n\nconst N = n", is: "import \"example.org/v3/go-kit\"\n\nconst n = kit.N\n\nconst N = n", want: "N" + unsure + ", n" + inside,
		},
		"a place in a group of such a package": {
			was: "const m = 1\n\nconst (\n\ta = iota\n\tn = iota + m\n)\n\nconst N = n", is: "const m = 2\n\nconst (\n\tn = iota + m\n\ta = iota\n)\n\nconst N = n",
			beside: map[string]string{"a/z.go": "//go:build extra\n\npackage a\n"}, want: "a" + inside + ", m" + inside + ", n" + inside,
		},
		"a dot in place of the name of an import": {was: eight + "const N = n\n\nvar V [n]int", is: "import . \"math\"\n\nconst n = MaxInt8\n\nconst N = n\n\nvar V [n]int"},
		"a dot for another package": {
			was: "import . \"math\"\n\nconst n = MaxInt8\n\nconst N = n", is: "import . \"example.org/math\"\n\nconst n = MaxInt8\n\nconst N = n", want: "N" + unsure + ", n" + inside,
		},
		"a dot beside what the package declares": {
			was: m + "const X = math.MaxInt8\n\nconst n = X\n\nconst N = n", is: "import . \"math\"\n\nconst X = MaxInt8\n\nconst n = X\n\nconst N = n",
		},
		"an import with a name beside the one with a dot": {
			was: "import (\n\t. \"math\"\n\tk \"example.org/kit\"\n)\n\nvar _ = k.A\n\nconst n = MaxInt8\n\nconst N = n",
			is:  "import (\n\t. \"math\"\n\tk \"example.org/v2/kit\"\n)\n\nvar _ = k.A\n\nconst n = MaxInt8\n\nconst N = n", want: "_" + inside,
		},
		"a dot beside a name of a file that was not read": {
			was: m + "var _ = math.Pi\n\nconst n = other\n\nconst N = n", is: "import . \"math\"\n\nvar _ = Pi\n\nconst n = other\n\nconst N = n",
			beside: map[string]string{"a/z.go": "//go:build extra\n\npackage a\n\nconst other = 1\n"},
		},
		"an import with a name beside one whose path gives none": {
			was: "import (\n\t\"gopkg.in/yaml.v3\"\n\tk \"example.org/yaml\"\n)\n\nvar _ = k.A\n\nconst n = yaml.Max\n\nconst N = n",
			is:  "import (\n\t\"gopkg.in/yaml.v3\"\n\tk \"example.org/v2/yaml\"\n)\n\nvar _ = k.A\n\nconst n = yaml.Max\n\nconst N = n", want: "_" + inside,
		},
		"a key of a literal beside a dot": {
			was: "import (\n\t\"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = math.Pi\n\nconst N = len([...]k.T{{Name: 1}, {Name: 2}})\n\nvar V [len([1]k.T{{Name: 1}})]int\n\nvar W = [...]k.T{{Name: 1}}",
			is:  "import (\n\t. \"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = Pi\n\nconst N = len([...]k.T{{Name: 1}, {Name: 2}})\n\nvar V [len([1]k.T{{Name: 1}})]int\n\nvar W = [...]k.T{{Name: 1}}",
		},
		"a key that may be of an embedded type beside a dot": {
			was: "import (\n\t\"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = math.Pi\n\ntype t struct{ k.E }\n\nconst N = len([...]t{{Name: 1}})\n\nconst O = len([...]*t{{Name: 1}})",
			is:  "import (\n\t. \"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = Pi\n\ntype t struct{ k.E }\n\nconst N = len([...]t{{Name: 1}})\n\nconst O = len([...]*t{{Name: 1}})",
		},
		"a field of what was not read beside a dot": {
			was: "import (\n\t\"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = math.Pi\n\nconst N = len(k.V.Names)\n\nvar V [len(k.V.Of.Names)]int",
			is:  "import (\n\t. \"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = Pi\n\nconst N = len(k.V.Names)\n\nvar V [len(k.V.Of.Names)]int",
		},
		"a member and a label in a function beside a dot": {
			was: "import (\n\t\"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = math.Pi\n\nconst N = len([...]func(){func() {\nEach:\n\tfor {\n\t\tk.F().Do(k.T.Do, func(X int) { type T struct{ F k.T; g interface{ Do() } } })\n\t\tbreak Each\n\t}\n}})",
			is:  "import (\n\t. \"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = Pi\n\nconst N = len([...]func(){func() {\nEach:\n\tfor {\n\t\tk.F().Do(k.T.Do, func(X int) { type T struct{ F k.T; g interface{ Do() } } })\n\t\tbreak Each\n\t}\n}})",
		},
		"a dot for the package of a value that has the field": {
			was: "import \"example.org/kit\"\n\nconst N = len(kit.V.Names)\n\nvar A [len(kit.V.Of.Names)]int",
			is:  "import . \"example.org/kit\"\n\nconst N = len(V.Names)\n\nvar A [len(V.Of.Names)]int",
		},
		"the field of another value of a package with a dot": {
			was: "import . \"example.org/kit\"\n\nconst n = len(V.Names)\n\nconst N = n\n\nvar A [n]int",
			is:  "import . \"example.org/kit\"\n\nconst n = len(W.Names)\n\nconst N = n\n\nvar A [n]int", want: "A" + unsure + ", N" + unsure + ", n" + inside,
		},
		// The key of a literal whose own type is not written may be a field, and is left as it is written, so p is told (ADR-008).
		"an index with a dot": {
			was: "import (\n\t\"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = math.Pi\n\nconst n = len([...]k.T{math.MaxInt8: {Name: 1}})\n\nconst o = len(k.V[map[float64]k.T{math.Pi: {}}[1].Of].Names)\n\nconst p = len(k.V[[]*[4]int{{math.MaxInt8: 1}}[0][1]].Names)\n\nconst N, O, P = n, o, p",
			is:  "import (\n\t. \"math\"\n\n\tk \"example.org/kit\"\n)\n\nvar _ = Pi\n\nconst n = len([...]k.T{MaxInt8: {Name: 1}})\n\nconst o = len(k.V[map[float64]k.T{Pi: {}}[1].Of].Names)\n\nconst p = len(k.V[[]*[4]int{{MaxInt8: 1}}[0][1]].Names)\n\nconst N, O, P = n, o, p", want: "p" + inside,
		},
		"another that changed":           {was: eight + "const N = n\n\nconst o = math.MaxInt8", is: eight + "const N = n\n\nconst o = math.MaxInt16", want: "o" + inside},
		"a type in it that is as it was": {was: m + "type K int\n\nconst n K = math.MaxInt8\n\nconst N = n\n\nvar V [n]K", is: m + "type K int\n\nfunc (K) M() {}\n\nconst n K = math.MaxInt8\n\nconst N = n\n\nvar V [n]K", want: "K.M" + added},
	})
}

// The types of Go give a size and a length also to what rests on a name that nothing in what was read declares, and then a wrong one.
func TestALengthThatRestsOnANameThatNothingDeclaresMayBeAnother(t *testing.T) {
	t.Parallel()
	const sized = "import (\n\t. \"example.org/kit\"\n\t\"unsafe\"\n)\n\n"
	const named = "import (\n\t\"example.org/kit\"\n\t\"unsafe\"\n)\n\n"
	const dotted, math = "import . \"math\"\n\n", "import \"math\"\n\n"
	const uses = "\n\nconst N = n\n\ntype A [n]int\n\nvar V [n]int"
	const all, told = "A" + unsure + ", N" + unsure + ", V" + unsure, "A" + unsure + ", N" + unsure + ", V" + unsure + ", n" + inside
	unread := map[string]string{"a/z.go": "//go:build extra\n\npackage a\n\nconst one, two = 1, 2\n"}
	wantToldAs(t, map[string]changeOf{
		"the size of a type of a dot":                           {was: sized + "const n = unsafe.Sizeof(T{})" + uses, is: sized + "const n = unsafe.Sizeof(E2{})" + uses, want: told},
		"in an array":                                           {was: sized + "const n = unsafe.Sizeof([2]T{})" + uses, is: sized + "const n = unsafe.Sizeof([2]E2{})" + uses, want: told},
		"embedded":                                              {was: sized + "const n = unsafe.Sizeof(struct{ E }{})" + uses, is: sized + "const n = unsafe.Sizeof(struct{ E2 }{})" + uses, want: told},
		"through a type of the package":                         {was: sized + "type t struct{ E }\n\nconst n = unsafe.Sizeof(t{})" + uses, is: sized + "type t struct{ E2 }\n\nconst n = unsafe.Sizeof(t{})" + uses, want: "t.E2" + added + ", t.E" + removed + ", " + all},
		"the index of a literal":                                {was: dotted + "const n = len([...]int{MaxInt8: 1})" + uses, is: dotted + "const n = len([...]int{MaxInt16: 1})" + uses, want: told},
		"the length of a literal, by its index":                 {was: dotted + "var V = [...]int{MaxInt8: 1}", is: dotted + "var V = [...]int{MaxInt16: 1}", want: "V" + unsure},
		"an index of a file that was not read":                  {was: "const n = len([...]int{one: 1})" + uses, is: "const n = len([...]int{two: 1})" + uses, beside: unread, want: told},
		"an embedded one of a file that was not read":           {was: "import \"unsafe\"\n\nconst n = unsafe.Sizeof(struct{ a }{})" + uses, is: "import \"unsafe\"\n\nconst n = unsafe.Sizeof(struct{ b }{})" + uses, beside: map[string]string{"a/z.go": "//go:build extra\n\npackage a\n\ntype a int8\n\ntype b int16\n"}, want: told},
		"none, for a dot in the place of the name in a literal": {was: math + "var V = [...]int{math.MaxInt8: 1}", is: dotted + "var V = [...]int{MaxInt8: 1}"},
		"the path of what a type from outside is given": {
			was: "import (\n\t\"example.org/kit\"\n\tk \"example.org/one\"\n\t\"unsafe\"\n)\n\nconst n = unsafe.Sizeof(kit.G[k.T]{})" + uses,
			is:  "import (\n\t\"example.org/kit\"\n\tk \"example.org/two\"\n\t\"unsafe\"\n)\n\nconst n = unsafe.Sizeof(kit.G[k.T]{})" + uses, want: told,
		},
		"a type of the package that one from outside is given": {
			was: named + "type t int8\n\nconst n = unsafe.Sizeof(kit.G[t]{})" + uses, is: named + "type t int64\n\nconst n = unsafe.Sizeof(kit.G[t]{})" + uses, want: "t" + others + ", " + all,
		},
		"a constant in what one from outside is given": {
			was: named + "const m = 1\n\nconst n = unsafe.Sizeof(kit.G[[m]int]{})" + uses, is: named + "const m = 2\n\nconst n = unsafe.Sizeof(kit.G[[m]int]{})" + uses, want: all + ", m" + inside,
		},
		"none, for another name of the import in what one from outside is given": {
			was: named + "const n = unsafe.Sizeof(kit.G[kit.T]{})" + uses, is: strings.Replace(named, "\"example", "k \"example", 1) + "const n = unsafe.Sizeof(k.G[k.T]{})" + uses,
		},
		"none, for a value of the package with the name of a field from outside": {
			was: named + "const F = 1\n\nconst n = unsafe.Sizeof(kit.G[[len(kit.T{F: 3}.A.F)]int]{})" + uses,
			is:  named + "const F = 2\n\nconst n = unsafe.Sizeof(kit.G[[len(kit.T{F: 3}.A.F)]int]{})" + uses, want: "F" + others,
		},
		"none, for a dot in the place of the name":  {was: math + "const n = len([...]int{math.MaxInt8: 1})" + uses, is: dotted + "const n = len([...]int{MaxInt8: 1})" + uses},
		"none, for a dot in the place of a type":    {was: named + "const n = unsafe.Sizeof(kit.T{})" + uses, is: sized + "const n = unsafe.Sizeof(T{})" + uses},
		"none, for a dot in the place of one in it": {was: named + "const n = unsafe.Sizeof(struct{ kit.E }{})" + uses, is: sized + "const n = unsafe.Sizeof(struct{ E }{})" + uses},
		"none, for a field of a known type":         {was: sized + "var _ T\n\ntype t struct{ F int }\n\nconst n = len([...]t{{F: 1}})" + uses, is: sized + "var _ T\n\ntype t struct{ F int }\n\nconst n = len([...]t{{F: 2}})" + uses, want: "n" + inside},
	})
}

// The value of a part does not say how many bytes it takes, nor how it is divided: that is what its type is defined as.
func TestAKnownPartBesideOneThatIsNotKnownIsOfWhatItsTypeIsDefinedAs(t *testing.T) {
	t.Parallel()
	const named, dotted = "import (\n\t\"example.org/ku\"\n\t\"unsafe\"\n)\n\n", "import (\n\t. \"example.org/ku\"\n\t\"unsafe\"\n)\n\n"
	const uses = "\n\nvar V [N]byte\n\nfunc F(raw [N]byte) {}"
	const small, large = "type kind int8\n\nconst first kind = 1\n\n", "type kind int64\n\nconst first kind = 1\n\n"
	const all, told = "F" + unsure + ", N" + unsure + ", V" + unsure, "kind" + others + ", F" + unsure + ", N" + unsure + ", V" + unsure
	// Only the packages with a file that changed are compared, so this one has a comment that is new.
	const ofKit, again = "import (\n\t\"example.com/m/kit\"\n\t\"example.org/ku\"\n\t\"unsafe\"\n)\n\n", " // as it was"
	kit := func(u, x, w, i string) map[string]string {
		types := fmt.Sprintf("type U %s\n\ntype X %s\n\ntype W %s\n\ntype I %s\n\ntype S = U", u, x, w, i)
		return map[string]string{"kit/kit.go": "package kit\n\n" + types + "\n\nconst K U = 1\n\ntype T struct {\n\tA [2]S\n\tB []X\n\tC func(W) W\n\tD map[string]*T\n\tE I\n}\n\nvar V T\n\nvar P *T\n"}
	}
	was, is, element := kit("int8", "int8", "int8", "interface{ M() }"), kit("int64", "int8", "int8", "interface{ M() }"), kit("int8", "int64", "int8", "interface{ M() }")
	noInterface, behind := kit("int8", "int8", "int8", "func()"), kit("int8", "int8", "int64", "interface{ M(); O() W }")
	wantToldAs(t, map[string]changeOf{
		"a constant":                 {was: named + small + "const N = unsafe.Sizeof(first + ku.Small)" + uses, is: named + large + "const N = unsafe.Sizeof(first + ku.Small)" + uses, want: told},
		"a constant beside a dot":    {was: dotted + small + "const N = unsafe.Sizeof(first + Small)" + uses, is: dotted + large + "const N = unsafe.Sizeof(first + Small)" + uses, want: told},
		"a conversion in a function": {was: named + small + "const N = unsafe.Sizeof(ku.G(kind(0)))" + uses, is: named + large + "const N = unsafe.Sizeof(ku.G(kind(0)))" + uses, want: told},
		"a variable":                 {was: named + small + "var v = first\n\nconst N = unsafe.Sizeof(v) + ku.Small" + uses, is: named + large + "var v = first\n\nconst N = unsafe.Sizeof(v) + ku.Small" + uses, want: told},
		"a division": {
			was: "import \"example.org/ku\"\n\ntype kind int\n\nconst N = int(kind(5) / ku.Small * 2)" + uses, is: "import \"example.org/ku\"\n\ntype kind float64\n\nconst N = int(kind(5) / ku.Small * 2)" + uses, want: told,
		},
		"a constant of another package":           {was: ofKit + "const N = unsafe.Sizeof(kit.K + ku.Small)" + uses, is: ofKit + "const N = unsafe.Sizeof(kit.K + ku.Small)" + uses + again, beside: was, moved: is, want: all},
		"a variable of another package":           {was: ofKit + "const N = unsafe.Sizeof(kit.V) + ku.Small" + uses, is: ofKit + "const N = unsafe.Sizeof(kit.V) + ku.Small" + uses + again, beside: was, moved: is, want: all},
		"a type of another package":               {was: ofKit + "const N = unsafe.Sizeof(kit.T{}) + ku.Small" + uses, is: ofKit + "const N = unsafe.Sizeof(kit.T{}) + ku.Small" + uses + again, beside: was, moved: is, want: all},
		"what a pointer of another package is to": {was: ofKit + "const N = unsafe.Sizeof(*kit.P) + ku.Small" + uses, is: ofKit + "const N = unsafe.Sizeof(*kit.P) + ku.Small" + uses + again, beside: was, moved: is, want: all},
		"an element of what another package has":  {was: ofKit + "const N = unsafe.Sizeof(kit.V.D[\"\"].B[0]) + ku.Small" + uses, is: ofKit + "const N = unsafe.Sizeof(kit.V.D[\"\"].B[0]) + ku.Small" + uses + again, beside: was, moved: element, want: all},
		"what is an interface no more":            {was: ofKit + "const N = unsafe.Sizeof(kit.V) + ku.Small" + uses, is: ofKit + "const N = unsafe.Sizeof(kit.V) + ku.Small" + uses + again, beside: was, moved: noInterface, want: all},
		"none, for what only a call of another package gives": {
			was: ofKit + "const N = unsafe.Sizeof(kit.V) + unsafe.Sizeof(kit.T{}) + ku.Small" + uses, is: ofKit + "const N = unsafe.Sizeof(kit.V) + unsafe.Sizeof(kit.T{}) + ku.Small" + uses + again, beside: was, moved: behind,
		},
		"none, for the same written in another way": {
			was: named + small + "const N = unsafe.Sizeof(first + ku.Small)" + uses,
			is:  named + "type (\n\t// kind is as it was.\n\tkind int8\n)\n\nconst first = kind(2 - 1)\n\nconst N = unsafe.Sizeof(first + ku.Small)" + uses, want: "first" + inside,
		},
	})
}

// A call that the formula itself has gives what the type that it names tells. What a type has inside it is followed only for its size.
func TestACallBesideAPartThatIsNotKnownIsOfTheFunctionTypeThatItNames(t *testing.T) {
	t.Parallel()
	const all = "F" + unsure + ", N" + unsure + ", V" + unsure
	const kit = "package kit\n\ntype Fn func() %[1]s\n\ntype I interface{ M() %[1]s }\n\ntype A = Fn\n\ntype G[E any] func(E) %[1]s\n\ntype Named struct{ F Fn }\n\ntype Written struct{ F func() %[1]s }\n\nvar Do func() %[1]s\n"
	changes := map[string]changeOf{}
	for name, test := range map[string]struct{ call, want string }{
		"a function type":                              {"kit.Fn(nil)()", all},
		"an interface":                                 {"kit.I(nil).M()", all},
		"another name of a function type":              {"kit.A(nil)()", all},
		"a function type with a parameter for a type":  {"kit.G[int](nil)(1)", all},
		"a variable":                                   {"kit.Do()", all},
		"a field with a function type":                 {"kit.Written{}.F()", all},
		"none, for a field with a named function type": {"kit.Named{}.F()", ""},
	} {
		text := "import (\n\t\"example.com/m/kit\"\n\t\"example.org/ku\"\n\t\"unsafe\"\n)\n\nconst N = unsafe.Sizeof(" + test.call + ") + ku.Small\n\nvar V [N]byte\n\nfunc F(raw [N]byte) {}"
		changes[name] = changeOf{
			was: text, is: text + " // as it was", want: test.want,
			beside: map[string]string{"kit/kit.go": fmt.Sprintf(kit, "int8")}, moved: map[string]string{"kit/kit.go": fmt.Sprintf(kit, "int64")},
		}
	}
	wantToldAs(t, changes)
}

// The name of an embedded field is the one that its type is written by, and others select the field by it.
func TestAnEmbeddedFieldWithAnotherNameChangedForOthers(t *testing.T) {
	t.Parallel()
	const types = "type T0 struct{ A int }\n\ntype T1 = T0\n\n"
	const named, dotted = "import \"example.com/m/kit\"\n\n", "import . \"example.com/m/kit\"\n\n"
	kit := map[string]string{"kit/kit.go": "package kit\n\ntype T struct{ A int }\n\ntype G[P any] struct{ A P }\n"}
	wantToldAs(t, map[string]changeOf{
		"of a variable":                        {was: types + "var N struct{ T0 }", is: types + "var N struct{ T1 }", want: "N" + others},
		"by a pointer":                         {was: types + "var N struct{ *T0 }", is: types + "var N struct{ *T1 }", want: "N" + others},
		"in a type inside another":             {was: types + "var N map[string][]struct{ F func() struct{ T0 } }", is: types + "var N map[string][]struct{ F func() struct{ T1 } }", want: "N" + others},
		"of the type of a value":               {was: types + "func f() struct{ T0 } { panic(0) }\n\nvar N = f()", is: types + "func f() struct{ T1 } { panic(0) }\n\nvar N = f()", want: "N" + others + ", f" + inside},
		"of a type of Go":                      {was: "var N struct{ byte }", is: "var N struct{ uint8 }", want: "N" + others},
		"of a function":                        {was: types + "func N() (n struct{ T0 }) { return }", is: types + "func N() (n struct{ T1 }) { return }", want: "N" + others},
		"a field with a name in its place":     {was: types + "var N struct{ T0 }", is: types + "var N struct{ T0 T0 }", want: "N" + others},
		"none, for the same type by a dot":     {was: named + "var N struct{ kit.T; *kit.G[int] }", is: dotted + "var N struct{ T; *G[int] }", beside: kit},
		"none, for the same name of the alias": {was: named + "var N struct{ kit.T }", is: named + "type T = kit.T\n\nvar N struct{ T }", beside: kit, want: "T" + added + ", N" + inside},
	})
}

// Each of these pairs is the same to Go, whoever uses the declaration.
func TestTheSameThingWrittenInAnotherWayIsNoChangeForOthers(t *testing.T) {
	t.Parallel()
	wantToldAs(t, map[string]changeOf{
		"another name of a type of Go":     {was: "func F([]byte, rune) (a any) { return }", is: "func F([]uint8, int32) (a interface{}) { return }", want: "F" + inside},
		"of a variable":                    {was: "var A []byte\n\nvar B = 'a'\n\nvar C any", is: "var A []uint8\n\nvar B int32 = 97\n\nvar C interface{}", want: "A" + inside + ", B" + inside + ", C" + inside},
		"parentheses":                      {was: "func F([](int), *(map[(string)]int)) {}", is: "func F([]int, *map[string]int) {}", want: "F" + inside},
		"the order of a union":             {was: "type A interface{ ~int | ~string }\n\nfunc F[T ~int | ~string](T) {}", is: "type A interface{ ~string | ~int }\n\nfunc F[T ~string | ~int](T) {}", want: "A" + inside + ", F" + inside},
		"the order of what is embedded":    {was: "import \"io\"\n\ntype A interface{ io.Reader; io.Writer; m() }\n\nvar V interface{ A(); B() }", is: "import \"io\"\n\ntype A interface{ m(); io.Writer; io.Reader }\n\nvar V interface{ B(); A() }", want: "A" + inside + ", V" + inside},
		"the form of a number":             {was: "const A = 1000\n\nconst B = 0x10\n\nconst C int = 2 * 3", is: "const A = 1_000\n\nconst B = 16\n\nconst C int = 6", want: "A" + inside + ", B" + inside + ", C" + inside},
		"a pointer that is needed no more": {was: "type T struct{}\n\nfunc (*T) M() {}", is: "type T struct{}\n\nfunc (T) M() {}", want: "T.M" + inside},
		"the quotes of a tag":              {was: "func F(struct {\n\tA int `json:\"a\"`\n}) {}\n\ntype T struct {\n\tA int `json:\"a\"`\n}", is: "func F(struct {\n\tA int \"json:\\\"a\\\"\"\n}) {}\n\ntype T struct {\n\tA int \"json:\\\"a\\\"\"\n}"},
		"an embedded any":                  {was: "type A interface{ M() }\n\nfunc F(interface{ M() }) {}\n\nvar V interface{ M() }", is: "type A interface{ any; M() }\n\nfunc F(interface{ interface{}; M() }) {}\n\nvar V interface{ M(); any }", want: "A" + inside + ", F" + inside + ", V" + inside},
		"a receiver by an alias":           {was: "type T struct{}\n\ntype p = *T\n\nfunc (p) M() {}", is: "type T struct{}\n\ntype p = *T\n\nfunc (T) M() {}", want: "T.M" + inside},
		"an alias that gets a pointer":     {was: "type T struct{}\n\ntype u = v\n\ntype v = T\n\nfunc (u) M() {}", is: "type T struct{}\n\ntype u = v\n\ntype v = *T\n\nfunc (u) M() {}", want: "T.M" + others + ", v" + inside},
		"a pointer that is needed now":     {was: "type T struct{}\n\nfunc (T) M() {}", is: "type T struct{}\n\nfunc (*T) M() {}", want: "T.M" + others},
		"the constraint of a type":         {was: "type G[P interface{ ~int | ~string }] struct{}", is: "type G[P ~string | ~int] struct{}", want: "G" + inside},
		"the arguments of a type":          {was: "type G[P, Q any] struct{}\n\nfunc F(G[byte, []rune]) {}\n\nvar V G[byte, []rune]", is: "type G[P, Q any] struct{}\n\nfunc F(G[uint8, []int32]) {}\n\nvar V G[uint8, []int32]", want: "F" + inside + ", V" + inside},
		"a channel of one":                 {was: "func F(chan byte, ...rune) {}", is: "func F(chan uint8, ...int32) {}", want: "F" + inside},
		"a field named by it":              {was: "func F(struct{ byte }) {}", is: "func F(struct{ uint8 }) {}", want: "F" + others},
		"the order in a variable":          {was: "type a interface{ A() }\n\ntype b interface{ B() }\n\nvar V interface{ a; b }", is: "type a interface{ A() }\n\ntype b interface{ B() }\n\nvar V interface{ b; a }", want: "V" + inside},
		"values that are not known":        {was: "import \"example.org/kit\"\n\nconst a, b string = kit.A, kit.B\n\nconst N = len(a)", is: "import \"example.org/kit\"\n\nconst a, b string = kit.A, kit.B\n\nconst N = len(b)", want: "N" + others},
		"a constant that gets a type":      {was: "const A = 'a'", is: "const A int32 = 97", want: "A" + others},
		"channels in another nesting":      {was: "var A chan (<-chan int)", is: "var A chan<- (chan int)", want: "A" + others},
		"a wider parameter":                {was: "import \"io\"\n\nfunc F(io.ReadWriter) {}", is: "import \"io\"\n\nfunc F(io.Reader) {}", want: "F" + others},
	})
}
