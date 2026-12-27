package source_test

import (
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// mistaken checks, by its name, which packages of a project have an error of types that is of the code itself, by their directories.
func mistaken(t *testing.T, cases map[string]struct {
	files map[string]string
	want  string
}) {
	t.Helper()
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"go.mod": "module m\n\ngo 1.27\n"}
			maps.Copy(files, test.files)
			root := write(t, files)

			found := source.Read(find(t, root))

			var got []string
			for _, each := range found.TypeErrors {
				got = append(got, strings.TrimPrefix(each.Package, "m/"))
			}
			slices.Sort(got)
			if strings.Join(got, " ") != test.want {
				t.Errorf("the errors of types are of %q, want %q: %+v", got, test.want, found.TypeErrors)
			}
		})
	}
}

// Go builds each of the first ones, or some system or tag builds it: what is lacking is in a file that was not read, which the note of the
// files that are not built names.
func TestAnErrorThatAFileThatWasNotReadMayExplainIsNotOfTheCode(t *testing.T) {
	t.Parallel()
	const calls, opens = "package a\n\n// F opens.\nfunc F() int { return open() }\n", "package a\n\nfunc open() int { return 1 }\n"
	const uses = "package a\n\nimport \"m/win\"\n\n// F calls.\nfunc F() int { return win.Y() }\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"for another system, by its name":       {files: map[string]string{"a/a.go": calls, "a/b_windows.go": opens}},
		"for another system, by its constraint": {files: map[string]string{"a/a.go": calls, "a/b.go": "//go:build darwin\n\n" + opens}},
		"for another architecture":              {files: map[string]string{"a/a.go": calls, "a/b_arm64.go": opens}},
		"for a browser":                         {files: map[string]string{"a/a.go": calls, "a/b_js.go": opens}},
		"for an older Go":                       {files: map[string]string{"a/a.go": calls, "a/b.go": "//go:build !go1.27\n\n" + opens}},
		"for a newer Go":                        {files: map[string]string{"a/a.go": calls, "a/b.go": "//go:build go1.99\n\n" + opens}},
		"behind a tag":                          {files: map[string]string{"a/a.go": calls, "a/b.go": "//go:build more\n\n" + opens}},
		"through another package":               {files: map[string]string{"a/a.go": uses, "win/doc.go": "package win\n", "win/y_windows.go": "package win\n\n// Y is one.\nfunc Y() int { return 1 }\n"}},
		"a method": {files: map[string]string{
			"a/a.go":         "package a\n\ntype file int\n\n// F closes.\nfunc F(f file) { f.close() }\n",
			"a/b_windows.go": "package a\n\nfunc (file) close() {}\n",
		}},
		"a method that an interface asks for": {files: map[string]string{
			"a/a.go":         "package a\n\ntype file int\n\ntype closer interface{ close() }\n\ntype holds struct{ closer }\n\nvar x = holds{file(1)}\n",
			"a/b_windows.go": "package a\n\nfunc (*file) other() {}\n\nfunc (file) close() {}\n",
		}},
		"a method of a generic type": {files: map[string]string{
			"a/a.go":         "package a\n\ntype file[P any] struct{ p P }\n\n// F closes.\nfunc F(f file[int]) { f.close() }\n",
			"a/b_windows.go": "package a\n\nfunc (f *file[P]) close() {}\n",
		}},
		"another type with the name, as a system has": {files: map[string]string{
			"a/a.go": "package a\n\n// F gives it.\nfunc F(h handle) uintptr { return h.at }\n", "a/h_linux.go": "package a\n\ntype handle int\n",
			"a/h_windows.go": "package a\n\ntype handle struct{ at uintptr }\n",
		}},
		"what another type is made of": {files: map[string]string{
			"a/a.go":         "package a\n\ntype file struct{ handle }\n\ntype all []file\n\nfunc first(a all) file { return a[0] }\n\n// F gives it.\nfunc F() uintptr {\n\tf := first(nil)\n\treturn f.at\n}\n",
			"a/h_linux.go":   "package a\n\ntype handle int\n",
			"a/h_windows.go": "package a\n\ntype handle struct{ at uintptr }\n",
		}},
		"the type that a function gives to a variable": {files: map[string]string{
			"a/a.go":       "package a\n\n// F closes.\nfunc F() {\n\tf := open()\n\tif f != nil {\n\t\tf.close()\n\t}\n}\n",
			"a/h_linux.go": "package a\n\nfunc open() *int { return nil }\n",
			"a/h_other.go": "//go:build !linux\n\npackage a\n\ntype file int\n\nfunc (*file) close() {}\n\nfunc open() *file { return nil }\n",
		}},
		"the type that a function gives to a variable of another package": {files: map[string]string{
			"a/a.go": "package a\n\nimport \"m/win\"\n\n// F closes.\nfunc F() string { return win.Opened }\n", "win/w.go": "package win\n\n// Opened is open.\nvar Opened = open()\n",
			"win/w_linux.go": "package win\n\nfunc open() int { return 0 }\n", "win/w_windows.go": "package win\n\nfunc open() string { return \"\" }\n",
		}},
		"a constant": {files: map[string]string{
			"a/a.go": "package a\n\nconst last = size - 1\n\n// F gives it.\nfunc F() int { return [4]int{}[last] }\n", "a/s_linux.go": "package a\n\nconst size = 8\n",
			"a/s_windows.go": "package a\n\nconst size = 4\n",
		}},
		"what a method takes": {files: map[string]string{
			"a/a.go":         "package a\n\ntype file int\n\nfunc (file) use(handle) {}\n\ntype user interface{ use(int) }\n\nvar x user = file(1)\n",
			"a/h_linux.go":   "package a\n\ntype handle string\n",
			"a/h_windows.go": "package a\n\ntype handle = int\n",
		}},
		"a name of Go": {files: map[string]string{
			"a/a.go": "package a\n\nvar x int = max(1, 2, \"\")\n", "a/m.go": "//go:build !go1.21\n\npackage a\n\nfunc max(a, b int, more string) int { return a }\n",
		}},
		"a type that is made of itself for one system": {files: map[string]string{
			"a/a.go": "package a\n\ntype one struct{ in two }\n\ntype two struct{ in three }\n", "a/t_linux.go": "package a\n\ntype three struct{ in one }\n", "a/t_windows.go": "package a\n\ntype three int\n",
		}},
		"a name before a dot": {files: map[string]string{
			"a/a.go": "package a\n\n// F gives it.\nfunc F() int { return state.n }\n", "a/s_windows.go": "package a\n\nvar state struct{ n int }\n",
		}},
		"one that does not parse": {files: map[string]string{"a/a.go": calls, "a/b_windows.go": "package a\n\nfunc = 1\n"}},

		"a method with another signature": {files: map[string]string{
			"a/a.go":       "package a\n\ntype file int\n\ntype opener interface{ open() string }\n\nvar x opener = file(1)\n\nfunc f(a file) string { return a.open() }\n",
			"a/b_linux.go": "package a\n\nfunc (file) open() int { return 1 }\n", "a/b_windows.go": "package a\n\nfunc (file) open() string { return \"\" }\n",
		}},
		"a method of what another package embeds": {files: map[string]string{
			"a/a.go":   "package a\n\nimport \"m/win\"\n\ntype s struct{ *win.File }\n\ntype closer interface{ Close() }\n\nfunc get() closer { return s{} }\n\nfunc f() { s{}.Close(); g(s{}) }\n\nfunc g[T closer](T) {}\n",
			"win/f.go": "package win\n\n// File is one.\ntype File int\n", "win/f_windows.go": "package win\n\n// Close closes.\nfunc (*File) Close() {}\n",
		}},
		"a signature with the name of another package": {files: map[string]string{
			"a/a.go": "package a\n\nvar x int = open().N\n", "a/b_linux.go": "package a\n\nimport \"m/l/k\"\n\nfunc open() k.T { return k.T{} }\n",
			"a/b_windows.go": "package a\n\nimport \"m/w/k\"\n\nfunc open() k.T { return k.T{} }\n", "l/k/k.go": "package k\n\n// T is one.\ntype T struct{ N string }\n", "w/k/k.go": "package k\n\n// T is one.\ntype T struct{ N int }\n",
		}},

		"but for a method of nothing": {map[string]string{
			"a/a.go": "package a\n\nfunc () open() {}\n\nvar x int = \"\"\n", "a/b_windows.go": "package a\n\nfunc () open() {}\n", "a/a_test.go": "package a\n\nfunc () port() {}\n",
		}, "a"},
		"but for a name that none of them declares":   {map[string]string{"a/a.go": calls, "a/b_windows.go": "package a\n\nfunc close() int { return 1 }\n"}, "a"},
		"but for one of another package beside it":    {map[string]string{"a/a.go": calls, "a/b_windows.go": "package main\n\nfunc open() int { return 1 }\n"}, "a"},
		"but for one of a directory that nobody asks": {map[string]string{"a/a.go": calls, "b/b.go": "package b\n", "b/b_windows.go": opens}, "a"},
		"but for an error beside what they declare": {
			map[string]string{"a/a.go": calls + "\nvar x int = \"\"\n", "a/b_windows.go": opens}, "a",
		},
	})
}

// A type or a function with a part for each system is ordinary code, and what is the same in each part explains nothing.
func TestAMethodOfAFileForAnotherSystemExplainsOnlyWhatLacksIt(t *testing.T) {
	t.Parallel()
	const s, opens = "package a\n\n// S is one.\ntype S struct{ N int }\n\n", "package a\n\nfunc (s *S) open() {}\n\nfunc start(of int) (S, error) { return S{}, nil }\n"
	type project = struct {
		files map[string]string
		want  string
	}
	cases := map[string]project{}
	add := func(name, a, b, want string) {
		for more, windows := range map[string]string{"": "", ", with a method of one system": "\nfunc (s *S) close() {}\n"} {
			cases[name+more] = project{map[string]string{
				"a/a.go": s + a, "a/z_linux.go": opens, "a/z_windows.go": strings.ReplaceAll(opens, "of int", "int") + windows, "b/b.go": "package b\n" + b,
			}, want}
		}
	}
	add("none, for its own methods", "type opener interface{ open() }\n\nvar x opener = &S{}\n\nfunc (s *S) F() { s.open() }\n", "", "")
	for name, body := range map[string]string{
		"a name that is hidden":           "func (s *S) F(store int) { store.State.N = 1 }\n",
		"a method that is gone":           "func (s *S) F() { s.nope() }\n",
		"a method that an interface asks": "type user interface{ use() }\n\nvar x user = &S{}\n",
		"a conversion":                    "func (s *S) F(x *int) { _ = (*S)(*x) }\n",
		"a function of each system":       "func (s *S) F() { of, _ := start(1); of.N = \"\" }\n",
		"an argument":                     "func (s *S) F() { _, _ = start(\"\") }\n",
	} {
		add(name, body, "", "a")
	}
	for name, body := range map[string]string{
		"in another package": "func F(s *a.S, x int) { x.y = 1 }\n", "a field in another package": "func F(s *a.S) { s.Gone = 1 }\n", "a value in another package": "func F(s *a.S) { s.N = \"\" }\n",
	} {
		add(name, "", "\nimport \"m/a\"\n\n"+body, "b")
	}
	mistaken(t, cases)
}

// What is in doubt excuses the statements that rest on it, through any number of variables, and not the rest of the function.
func TestAnErrorInAStatementApartFromWhatIsInDoubtIsOfTheCode(t *testing.T) {
	t.Parallel()
	const linux, windows = "package a\n\ntype handle int\n\nfunc open() (handle, error) { return 0, nil }\n", "package a\n\ntype handle struct{ at int }\n\nfunc open() (*handle, error) { return nil, nil }\n"
	cases := map[string]struct {
		files map[string]string
		want  string
	}{}
	add := func(want, name, body string) {
		cases[name] = struct {
			files map[string]string
			want  string
		}{map[string]string{"a/a.go": "package a\n\nimport \"example.org/lib\"\n\nvar _ = lib.X\n\nfunc last() int { panic(lib.Text(1)) }\n\nfunc f(n int) (at int) {\n" + body + "\nreturn 1\n}\n", "a/h_linux.go": linux, "a/h_windows.go": windows}, want}
	}
	const opens = "h, err := open()\n_, _ = h, err\n"
	add("a", "after it", opens+"n.State = 1")
	add("a", "before it", "n.State = 1\n"+opens)
	add("a", "in a condition beside it", "if n.State { "+opens+" }")
	add("a", "in a loop around it", "for n.State { "+opens+" }")
	add("a", "in a range around it", "for range n.State { "+opens+" }")
	add("a", "in a switch around it", "switch n.State { case 1: "+opens+" }")
	add("a", "in a case around it", "switch n { case \"\": "+opens+" }")
	add("a", "in a switch by type around it", "switch n.(type) { case int: "+opens+" }")
	add("a", "in a function that has it", "n = func() string { "+opens+"return \"\" }()")
	add("a", "in a function beside it", opens+"_ = func() int { return \"\" }")
	add("", "none, for its value", opens+"n = h.at")
	add("", "none, for one that comes from it", opens+"more := []*handle{h}\nfor _, each := range more { last := each; n = last.at }")
	add("", "none, for one of a list", opens+"var one, two = 1, h\n_ = one\nn = two.at")
	add("", "none, for a return that is missing after a panic", opens+"_ = func() int { panic(h.at) }\n_ = func() int { if n > 0 { return 1 }; panic(lib.Text(h)) }")
	add("", "none, for a parameter", "_ = func(h *handle) int { return h.at }")
	add("", "none, for the result of a function", "_ = func() (at *handle) { return &handle{at: 1} }")
	add("", "none, for a type of the function", "type both struct{ *handle }\nvar b both\nn = b.at")
	add("", "none, for a constant of the function", "const size = len([1]handle{{at: 1}})\nvar x [size]int = [1]int{}\n_ = x")
	add("", "none, for a case by type", "h, _ := open()\nswitch h := any(h).(type) { case *handle: n = h.at }\nswitch h := any(h).(type) { case interface{ handle() }, *handle: _ = h }")
	add("", "none, for a variable that is only used with it", "h, _ := open()\nleft := 1\nh.at = left")
	mistaken(t, cases)
}

// The go command builds the tests of a package with it, and code that only the tests use may use what they declare: "go vet" and "go test" pass.
// So they are asked for: a package that they refuse too is told as any other.
func TestANameThatATestOfThePackageDeclaresIsNoErrorOfTheCode(t *testing.T) {
	t.Parallel()
	const helps, port = "package a\n\n// F helps.\nfunc F() int { return port() }\n", "package a\n\nfunc port() int { return 1 }\n"
	const store = "package store\n\n// State is one.\nvar State struct{ N int }\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"a function":     {files: map[string]string{"a/a.go": helps, "a/a_test.go": port}},
		"a method":       {files: map[string]string{"a/a.go": "package a\n\ntype s int\n\nfunc f(x s) { x.port(); var _ interface{ port() } = x }\n", "a/a_test.go": "package a\n\nfunc (s) port() {}\n"}},
		"what it gives":  {files: map[string]string{"a/a.go": "package a\n\nfunc f() { x := port(); x.at = 1 }\n", "a/a_test.go": "package a\n\nfunc port() *struct{ at int } { return nil }\n"}},
		"a variable":     {files: map[string]string{"a/a.go": "package a\n\nfunc f() { env.at = 1 }\n", "a/a_test.go": "package a\n\nvar env struct{ at int }\n"}},
		"of an outside":  {files: map[string]string{"a/a.go": "package a\n\nfunc f() { env.At = 1; env.Go() }\n", "a/a_test.go": "package a\n\nimport \"example.org/env\"\n\nvar env out.Env\n\nvar _ = out.New\n"}},
		"an embedded":    {files: map[string]string{"a/a.go": "package a\n\ntype s struct{ base }\n\nfunc f(x s) { x.at = 1 }\n", "a/a_test.go": "package a\n\ntype base struct{ at int }\n"}},
		"beside a store": {files: map[string]string{"store/s.go": store, "a/a.go": "package a\n\nfunc f() { store.at = 1 }\n", "a/a_test.go": "package a\n\nvar store struct{ at int }\n"}},

		"but not another name":                {map[string]string{"a/a.go": helps, "a/a_test.go": "package a\n\nfunc ports() int { return 1 }\n"}, "a"},
		"but not for another system":          {map[string]string{"a/a.go": helps, "a/a_windows_test.go": port}, "a"},
		"but not behind a tag":                {map[string]string{"a/a.go": helps, "a/a_test.go": "//go:build e2e\n\n" + port}, "a"},
		"but not one of the tests outside":    {map[string]string{"a/a.go": helps, "a/a_test.go": "package a_test\n\nfunc port() int { return 1 }\n"}, "a"},
		"but not in another package":          {map[string]string{"a/a.go": "package a\n", "a/a_test.go": "package a\n\nfunc Port() int { return 1 }\n", "b/b.go": "package b\n\nimport \"m/a\"\n\nvar x = a.Port()\n"}, "b"},
		"but not an error beside it":          {map[string]string{"a/a.go": helps + "\nvar x int = \"\"\n", "a/a_test.go": port}, "a"},
		"but not one of what both of it has":  {map[string]string{"a/a.go": "package a\n\ntype s int\n\nfunc f(x s) { x.at = 1 }\n", "a/a_test.go": "package a\n\nfunc (s) port() {}\n\nvar at int\n"}, "a"},
		"but not with another argument":       {map[string]string{"a/a.go": "package a\n\nfunc f() { port(1) }\n", "a/a_test.go": port}, "a"},
		"but not a method of another type":    {map[string]string{"a/a.go": "package a\n\ntype s int\n\ntype u int\n\nfunc (u) f(s) {}\n\nfunc f(x s, y u) { y.f(x); y.port(x) }\n", "a/a_test.go": "package a\n\nfunc (s) port() {}\n"}, "a"},
		"but not what an embedded has not":    {map[string]string{"a/a.go": "package a\n\ntype s struct{ base }\n\nfunc f(x s) { x.to = 1 }\n", "a/a_test.go": "package a\n\ntype base struct{ at int }\n"}, "a"},
		"but not where a test is broken":      {map[string]string{"a/a.go": helps, "a/a_test.go": port, "a/b_test.go": "package a\n\n<<<<<<< HEAD\nvar at int\n"}, "a"},
		"but not where one outside is broken": {map[string]string{"a/a.go": helps, "a/a_test.go": port, "a/b_test.go": "package a_test\n\n<<<<<<< HEAD\nvar at int\n"}, "a"},
		"but not where a test is wrong":       {map[string]string{"a/a.go": helps, "a/a_test.go": port + "\nvar at int = \"\"\n"}, "a"},
		"but not of any name in a broken one": {map[string]string{"a/a.go": helps, "a/a_test.go": "package a\n\n<<<<<<< HEAD\nvar at int\n"}, "a"},
		"but not one of a lost import":        {map[string]string{"store/s.go": store, "a/a.go": "package a\n\nfunc f() { store.State.N = 1 }\n", "a/a_test.go": "package a\n\nvar store struct{ State struct{ N int } }\n"}, "a"},
		"but not one that a file beside imports": {map[string]string{"store/s.go": store, "a/b.go": "package a\n\nimport kept \"m/store\"\n\nvar at = kept.State.N\n",
			"a/a.go": "package a\n\nfunc f() { kept.State.N = 1 }\n", "a/a_test.go": "package a\n\nvar kept struct{ State struct{ N int } }\n"}, "a"},
		"but not beside an import with no known name": {map[string]string{"a/a.go": "package a\n\nimport \"example.org/go-kit\"\n\nfunc f() { env.at = kit.Size; env.to = 1 }\n", "a/a_test.go": "package a\n\nvar env struct{ at int }\n"}, "a"},
		"but not of the programs of a directory":      {map[string]string{"a/a.go": "package main\n\nfunc main() { port() }\n", "a/b.go": "package main\n\nfunc main() {}\n", "a/a_test.go": "package main\n\nfunc port() {}\n"}, "a"},
	})
}

func TestThePackagesThatUseWhatOnlyTheirTestsDeclareAreTold(t *testing.T) {
	t.Parallel()
	root := write(t, map[string]string{
		"go.mod": "module m\n\ngo 1.27\n",
		"a/a.go": "package a\n\nfunc f() int { return port() }\n", "a/a_test.go": "package a\n\nfunc port() int { return 1 }\n",
		"b/b.go": "package b\n\ntype s int\n\nfunc f(x s) { x.port() }\n", "b/b_test.go": "package b\n\nfunc (s) port() {}\n",
		"c/c.go": "package c\n\nfunc f() int { return port() }\n", "c/c_windows.go": "package c\n\nfunc port() int { return 1 }\n", "c/c_test.go": "package c\n\nfunc port() int { return 1 }\n",
		"d/d.go": "package d\n\nfunc f() int { return port() }\n\nfunc port() int { return 1 }\n", "d/d_test.go": "package d\n\nfunc more() {}\n",
		"e/e.go": "package e\n\nimport \"example.org/go-kit\"\n\nfunc f() { env.At = kit.Size }\n", "e/e_test.go": "package e\n\nvar env struct{ At int }\n",
	})

	if got, want := source.Read(find(t, root)).NeedTests, []string{"m/a", "m/b", "m/e"}; !slices.Equal(got, want) {
		t.Errorf("the packages that need their tests are %q, want %q", got, want)
	}
}

// Beside an import from outside that does not tell its name nothing says that a name before a dot is wrong, so what the test declares is looked for
// before the test is parsed, and has to be found wherever it is written.
func TestANameThatATestDeclaresIsFoundWhereverItIsWritten(t *testing.T) {
	t.Parallel()
	const uses = "package a\n\nimport \"example.org/go-kit\"\n\nfunc f() { env.At = 1 }\n"
	for text, want := range map[string]bool{
		"var env struct{ At int }": true, "var (\n\tto = \"(\"\n\tenv struct{ At int }\n)": true, "var(env struct{ At int })": true, "var to, env struct{ At int }": true,
		"var /* } */ env /* . */ = struct{ At int }{}": true, "func to() { _, _, _ = \"{\", '{', `\\{` } // {\n\nvar env struct{ At int }": true,
		"func to() { _, _ = \"\\\"{\", '\\'' /* { */ }; var env struct{ At int }": true,

		"var to struct{ At int }": false, "func to() { var env struct{ At int }; _ = env }": false, "func to(env int) {}": false, "var to = env.At": false, "func (to) env() {}\n\ntype to int": false, "// env is none\n\nvar to = \"env\"": false,
	} {
		root := write(t, map[string]string{"go.mod": "module m\n\ngo 1.27\n", "a/a.go": uses, "a/a_test.go": "package a\n\n" + text + "\n"})
		got := source.Read(find(t, root))
		if (len(got.NeedTests) == 1) != want || len(got.TypeErrors) != 0 {
			t.Errorf("beside\n%s\nthe packages that need their tests are %q, with the errors %+v, want one: %t, and none", text, got.NeedTests, got.TypeErrors, want)
		}
	}
}

// Each file of a directory of programs is run by its name, as "go run tools/a.go" does, and Go refuses only the directory as one package.
func TestTheProgramsOfOneDirectoryAreNoErrorOfTheirCode(t *testing.T) {
	t.Parallel()
	const one, helps = "package main\n\nfunc main() {}\n", "package main\n\nfunc main() { usage() }\n\nfunc usage() {}\n"
	const serves = "package main\n\ntype server struct{}\n\nfunc (server) run() {}\n\nfunc main() { server{}.run() }\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"two":                                  {files: map[string]string{"a/a.go": one, "a/b.go": one}},
		"three, two with a helper":             {files: map[string]string{"a/a.go": helps, "a/b.go": helps, "a/c.go": one}},
		"with a type, a value and a method":    {files: map[string]string{"a/a.go": serves + "\nvar at, to = 1, 2\n", "a/b.go": serves + "\nconst to = 1\n"}},
		"with a file that both use":            {files: map[string]string{"a/a.go": "package main\n\nfunc main() { help() }\n", "a/b.go": "package main\n\nfunc main() { help() }\n", "a/c.go": "package main\n\nfunc help() {}\n"}},
		"but not a name of a file of no one":   {map[string]string{"a/a.go": helps, "a/b.go": one, "a/c.go": "package main\n\nfunc usage() {}\n"}, "a"},
		"but not twice in one file":            {map[string]string{"a/a.go": helps, "a/b.go": helps + "\nfunc usage() {}\n"}, "a"},
		"but not main twice in one file":       {map[string]string{"a/a.go": one + "\nfunc main() {}\n"}, "a"},
		"but not a method twice in one file":   {map[string]string{"a/a.go": serves + "\nfunc (server) run() {}\n", "a/b.go": one}, "a"},
		"but not another error":                {map[string]string{"a/a.go": one + "\nvar x int = \"\"\n", "a/b.go": one}, "a"},
		"but not in a package that is no main": {map[string]string{"a/a.go": "package a\n\nfunc main() {}\n", "a/b.go": "package a\n\nfunc main() {}\n"}, "a"},
		"but not with one program":             {map[string]string{"a/a.go": helps, "a/b.go": "package main\n\nfunc usage() {}\n"}, "a"},
		"but not one that a method makes":      {map[string]string{"a/a.go": helps, "a/b.go": "package main\n\ntype t int\n\nfunc (t) main() {}\n\nfunc usage() {}\n"}, "a"},
	})
}

// What each program uses is counted once, as of the package that the directory is read as.
func TestThePackagesOfManyProgramsAreTold(t *testing.T) {
	t.Parallel()
	const uses = "package main\n\nimport \"m/core\"\n\nfunc main() { usage() }\n\nfunc usage() { core.Open() }\n"
	root := write(t, map[string]string{
		"go.mod":       "module m\n\ngo 1.27\n",
		"core/core.go": "package core\n\n// Open opens.\nfunc Open() {}\n",
		"tools/a.go":   uses, "tools/b.go": uses, "one/a.go": uses, "one/b.go": "package main\n\nfunc help() {}\n",
	})

	got := source.Read(find(t, root))

	if want := []string{"m/tools"}; !slices.Equal(got.ManyPrograms, want) {
		t.Errorf("the packages of many programs are %q, want %q", got.ManyPrograms, want)
	}
	from := map[string]int{}
	for _, each := range got.Project.Couplings() {
		from[each.Source.ImportPath+" to "+each.Target.ImportPath] = len(each.References)
	}
	if want := map[string]int{"m/tools to m/core": 2, "m/one to m/core": 1}; !maps.Equal(from, want) {
		t.Errorf("the references are %v, want %v", from, want)
	}
}

// Only a package tells its own name, so the one of a package from outside may be a name that Go itself declares.
func TestANameOfGoBeforeADotMayBeThatOfAPackageFromOutside(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for name := range slices.Values(types.Universe.Names()) {
		files["of_"+name+"/a.go"] = "package a\n\nimport \"example.org/go-" + name + "\"\n\nvar kept []string\n\nfunc keep() { kept = " + name + ".Current(1) }\n\nvar more = " + name + ".Size\n"
	}
	const uses = "\n\n// F uses it.\nfunc F() { cap.Current() }\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"each name of Go":             {files: files},
		"of another module":           {files: map[string]string{"n/go.mod": "module n\n", "n/cap/c.go": "package cup\n", "a/a.go": "package a\n\nimport \"n/cap\"" + uses}},
		"but another module's in use": {map[string]string{"n/go.mod": "module n\n", "n/log/l.go": "package log\n\n// P prints.\nfunc P() {}\n", "a/a.go": "package a\n\nimport \"n/log\"\n\n// F uses both.\nfunc F() { log.P(); store.State.N = 1 }\n"}, "a"},
		"but with no import":          {map[string]string{"a/a.go": "package a" + uses}, "a"},
		"but with another name":       {map[string]string{"a/a.go": "package a\n\nimport c \"example.org/cap\"\n\nvar _ = c.X" + uses}, "a"},
		"but for one that is here":    {map[string]string{"a/a.go": "package a\n\nimport \"m/cup\"\n\nvar _ = cup.X" + uses, "cup/c.go": "package cup\n\n// X is one.\nvar X int\n"}, "a"},
		"but in another file":         {map[string]string{"a/a.go": "package a" + uses, "a/b.go": "package a\n\nimport \"example.org/cap\"\n\nvar x = cap.X\n"}, "a"},
	})
}

// Go builds the package of a file that imports C with a file that cgo writes, which nobody has before the build.
func TestANameThatCgoOrSwigMakesIsNoErrorOfTheCode(t *testing.T) {
	t.Parallel()
	const c = "package a\n\n// struct s_st { int a; };\nimport \"C\"\n\n// X is of C.\nvar X C.struct_s_st\n"
	const uses = "package a\n\n// D has one.\ntype D struct{ H *_Ctype_struct_s_st }\n\n// E has some.\ntype E struct{ in _Ctype_int; at [_Ciconst_N]int }\n\nfunc (d D) free(e E) int { _Cfunc_free(d.H); return e.in.a }\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"beside a file that imports C":    {files: map[string]string{"a/c.go": c, "a/a.go": uses}},
		"beside one for another system":   {files: map[string]string{"a/c_windows.go": c, "a/a.go": uses}},
		"what swig writes":                {files: map[string]string{"a/a.go": "package a\n\n// X is of it.\nvar X = NewThing()\n", "a/a.swigcxx": "%module a\n"}},
		"but with no file that imports C": {map[string]string{"a/a.go": uses}, "a"},
		"but another name":                {map[string]string{"a/c.go": c, "a/a.go": "package a\n\nvar x = missing\n"}, "a"},
	})
}

// The go line of a module says by which rules its code is checked, and Go 1.21 finds other types for a generic function that is a value.
func TestTheErrorsOfTypesAreThoseOfTheGoOfTheModule(t *testing.T) {
	t.Parallel()
	const generic = "package a\n\n// S is one.\ntype S[W any] interface{ C(W) W }\n\n// Bind binds.\nfunc Bind[T, U, R any](f func(T, U) R, t T) func(U) R { return func(u U) R { return f(t, u) } }\n\n" +
		"// Chain chains.\nfunc Chain[G ~func() W, W any](s S[W], f G) W { return s.C(f()) }\n\n// Use uses.\nfunc Use[G ~func() W, W any](s S[W]) func(G) W { return Bind(Chain[G], s) }\n"
	const wrong = "package a\n\nvar x int = \"\"\n\nvar y = missing(1)\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"by the rules before 1.21": {files: map[string]string{"go.mod": "module m\n\ngo 1.20\n", "a/a.go": generic}},
		"by the rules of 1.21":     {map[string]string{"go.mod": "module m\n\ngo 1.21\n", "a/a.go": generic}, "a"},
		"with the number of a correction and a toolchain": {
			map[string]string{"go.mod": "module m\n\ngo 1.21.3\n\ntoolchain go1.22.1\n", "a/a.go": generic}, "a",
		},
		"by the rules of the module that is nearest": {
			map[string]string{"n/go.mod": "module n\n\ngo 1.21\n", "go.mod": "module m\n\ngo 1.20\n", "a/a.go": generic, "n/a.go": generic}, "n",
		},
		"by those of a file that asks for its own": {map[string]string{"go.mod": "module m\n\ngo 1.20\n", "a/a.go": "//go:build go1.21\n\n" + generic}, "a"},
		"with a newer Go than the one that reads":  {files: map[string]string{"go.mod": "module m\n\ngo 1.999\n", "a/a.go": wrong}},
		"with no version":                          {map[string]string{"go.mod": "module m\n", "a/a.go": wrong}, "a"},
	})
}

func TestTheModulesThatAskForANewerGoThanTheOneThatReadsAreTold(t *testing.T) {
	t.Parallel()
	root := write(t, map[string]string{
		"go.mod": "module m\n\ngo 1.21\n", "a.go": "package a\n", "n/go.mod": "module n\n\ngo 1.999.2\n", "n/n.go": "package n\n", "o/go.mod": "module o\n", "o/o.go": "package o\n",
		"left/go.mod": "module left\n\ngo 1.999\n", // which has no code
	})

	if got, want := find(t, root).ForNewerGo(), []string{filepath.Join(root, "n", "go.mod")}; !slices.Equal(got, want) {
		t.Errorf("the go.mod files that ask for a newer Go are %q, want %q", got, want)
	}
}

// A file that was not read explains only what it declares, and here none declares what is wrong.
func TestAFileThatWasNotReadExplainsNoErrorOfWhatItDoesNotDeclare(t *testing.T) {
	t.Parallel()
	const writes = "package a\n\n// F writes.\nfunc F(store int) { store.State.N = 1 }\n"
	const calls = "package a\n\nimport \"m/store\"\n\nvar x = store.Gone\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"behind a tag":                     {map[string]string{"a/a.go": writes, "a/z.go": "//go:build prod\n\npackage a\n\nvar _ = 1\n\nfunc other() {}\n"}, "a"},
		"for another system":               {map[string]string{"a/a.go": writes, "a/z_windows.go": "package a\n\nfunc other() {}\n"}, "a"},
		"of the package that is used":      {map[string]string{"a/a.go": calls, "store/s.go": "package store\n", "store/z.go": "//go:build prod\n\npackage store\n\nfunc Other() {}\n"}, "a"},
		"none, when it does declare it":    {files: map[string]string{"a/a.go": calls, "store/s.go": "package store\n", "store/z.go": "//go:build prod\n\npackage store\n\nvar Gone int\n"}},
		"none, when it declares that name": {files: map[string]string{"a/a.go": writes, "a/z.go": "//go:build prod\n\npackage a\n\ntype int struct{ State struct{ N float64 } }\n"}},
	})
}

// Only a name that nothing else declares may be of a test, so one that nobody may read takes nothing more from what is known of the code.
func TestATestThatCannotBeReadExplainsNoErrorOfTheCode(t *testing.T) {
	t.Parallel()
	root := write(t, map[string]string{
		"go.mod": "module m\n\ngo 1.27\n", "a/a.go": "package a\n\n// F opens.\nfunc F(at int) int { return at.open }\n", "a/a_test.go": "package a\n",
	})
	closeTo(t, filepath.Join(root, "a", "a_test.go"))

	found := source.Read(find(t, root))

	if want := []source.TypeErrors{{Package: "m/a", Count: 1}}; !slices.Equal(found.TypeErrors, want) {
		t.Errorf("the errors of types are %+v, want %+v", found.TypeErrors, want)
	}
}

// Neither is it code of the product for the rest of the reading.
func TestATestThatCannotBeReadIsNoCodeOfTheProduct(t *testing.T) {
	t.Parallel()
	files := productWithTests()
	files["x/go.mod"], files["x/x_test.go"] = "x\n", "package x\n"
	root := write(t, files)
	closeTo(t, filepath.Join(root, "kit", "k_test.go"))
	closeTo(t, filepath.Join(root, "x", "x_test.go"))
	found := find(t, root)

	if used, unused := found.NotParsed(nil); len(used)+len(unused) > 0 {
		t.Errorf("%q and %q are told as refused by Go, want none, as there is only a test beside it", used, unused)
	}
	if source.Read(found); importPaths(found.TestSupport) != "kit" {
		t.Errorf("the packages of test support are %q, want kit", importPaths(found.TestSupport))
	}
}

// An import with a dot gives the names that start with a capital, and no other.
func TestAnImportWithADotExplainsNoNameThatIsNotExported(t *testing.T) {
	t.Parallel()
	const dot = "package a\n\nimport . \"strings\"\n\n// Y is upper.\nvar Y = ToUpper(\"a\")\n\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"before a dot":              {map[string]string{"a/a.go": dot + "func f() { store.State.N = 1 }\n"}, "a"},
		"alone":                     {map[string]string{"a/a.go": dot + "var x = missing\n"}, "a"},
		"a wrong value":             {map[string]string{"a/a.go": dot + "var x int = \"\"\n"}, "a"},
		"none, for an exported one": {files: map[string]string{"a/a.go": dot + "var x, y, z = Count(\"\"), Store.State, Builder{}.Len\n\nfunc f() { var b Builder; b.len(Gone); Gone.at = 1 }\n"}},
		"none, for one from a file behind a tag": {files: map[string]string{
			"a/a.go": "package a\n\nimport . \"m/b\"\n\nvar x = Gone(1) + B\n", "b/b.go": "package b\n\n// B is one.\nconst B = 1\n", "b/c.go": "//go:build more\n\npackage b\n\n// Gone is one.\nfunc Gone(int) int { return 1 }\n",
		}},
		"but for one that no file has": {map[string]string{"a/a.go": "package a\n\nimport . \"m/b\"\n\nvar x = Gone(1) + B\n", "b/b.go": "package b\n\n// B is one.\nconst B = 1\n"}, "a"},
	})
}

// The name of a package of Go is known without its code, so an import of one gives no name but its own.
func TestAnImportOfThePackagesOfGoExplainsNoNameButItsOwn(t *testing.T) {
	t.Parallel()
	const body = "\n\n// F writes.\nfunc F() { store.State.N = 1 }\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"of which nothing is used":           {map[string]string{"a/a.go": "package a\n\nimport \"strings\"" + body}, "a"},
		"with a version in its path":         {map[string]string{"a/a.go": "package a\n\nimport \"math/rand/v2\"" + body}, "a"},
		"twice, with a name and without":     {map[string]string{"a/a.go": "package a\n\nimport (\n\t\"strings\"\n\ttext \"strings\"\n)\n\nvar _ = text.ToUpper\n\nvar _ = strings.ToUpper" + body}, "a"},
		"for a name of Go":                   {map[string]string{"a/a.go": "package a\n\nimport \"strings\"\n\nfunc f() { cap.Current() }\n"}, "a"},
		"none, for its own":                  {files: map[string]string{"a/a.go": "package a\n\nimport (\n\t\"math/rand/v2\"\n\t\"strings\"\n)\n\nvar _, _ = strings.ToUpper, rand.N[int]\n"}},
		"none, beside one from outside":      {files: map[string]string{"a/a.go": "package a\n\nimport (\n\t\"strings\"\n\n\t\"example.org/go-outside\"\n)\n\nvar _ = strings.ToUpper" + body}},
		"none, beside one that Go may add":   {files: map[string]string{"a/a.go": "package a\n\nimport \"newer/of/go\"" + body}},
		"none, beside one with a short path": {files: map[string]string{"go.mod": "module m\n\ngo 1.27\n\nrequire strange v1.0.0\n", "a/a.go": "package a\n\nimport \"strange/thing\"" + body}},
	})
}

// A name that no file declares is missing whatever else is around it, as a type that is in doubt gives a name to nothing.
func TestANameThatNothingDeclaresIsAnErrorBesideWhatIsInDoubt(t *testing.T) {
	t.Parallel()
	const windows = "package a\n\n// Open opens.\nfunc Open() T { return T{} }\n\n// T is one.\ntype T struct{ N int }\n"
	mistaken(t, map[string]struct {
		files map[string]string
		want  string
	}{
		"alone":                           {map[string]string{"a/a_windows.go": windows, "a/a.go": "package a\n\nfunc f() {\n\tt := Open()\n\tprintln(t.N, version)\n}\n"}, "a"},
		"of a package of the project":     {map[string]string{"a/a_windows.go": windows, "a/a.go": "package a\n\nimport \"m/b\"\n\nfunc f() { println(Open().N, b.Gone) }\n", "b/b.go": "package b\n"}, "a"},
		"none, for what is of the doubt":  {files: map[string]string{"a/a_windows.go": windows, "a/a.go": "package a\n\nfunc f() {\n\tt := Open()\n\tprintln(t.N + \"\", t.M)\n}\n"}},
		"none, for a member of it":        {files: map[string]string{"a/a_windows.go": windows, "a/a.go": "package a\n\ntype S struct{ T }\n\nfunc f(s S) { println(s.Gone, S{}.N) }\n"}},
		"none, for a name before its dot": {files: map[string]string{"a/a.go": "package a\n\nimport \"example.org/go-b\"\n\nfunc f() { b.F(len(b.G())) }\n"}},
	})
}
