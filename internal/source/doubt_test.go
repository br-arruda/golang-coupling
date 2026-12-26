package source_test

import (
	"maps"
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

		"but for a name that none of them declares":   {map[string]string{"a/a.go": calls, "a/b_windows.go": "package a\n\nfunc close() int { return 1 }\n"}, "a"},
		"but for one of another package beside it":    {map[string]string{"a/a.go": calls, "a/b_windows.go": "package main\n\nfunc open() int { return 1 }\n"}, "a"},
		"but for one of a directory that nobody asks": {map[string]string{"a/a.go": calls, "b/b.go": "package b\n", "b/b_windows.go": opens}, "a"},
		"but for an error beside what they declare": {
			map[string]string{"a/a.go": calls + "\nvar x int = \"\"\n", "a/b_windows.go": opens}, "a",
		},
	})
}
