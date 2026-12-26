package source_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// The names lead nobody knows where: each has to be one that nothing that was read declares, and none that is only used in a wrong way or that an
// import from outside the project may give.
func TestTheNamesThatNothingThatWasReadDeclaresAreTold(t *testing.T) {
	const (
		shop    = "package store\n\ntype T struct{ N int }\n\nfunc New() *T { return nil }\n\nfunc (t *T) Reset() {}\n"
		program = "package main\n\nimport \"m/store\"\n\nvar _ = store.New\n\n"
		outside = "package main\n\nimport \"example.org/cobra\"\n\n"
	)
	for name, test := range map[string]struct {
		text string
		more map[string]string
		want string
	}{
		"none":                                                           {program + "func main() { store.New().Reset() }\n", nil, ""},
		"a function":                                                     {program + "func main() { initialize().Reset() }\n", nil, "initialize"},
		"a type, each name once":                                         {program + "var a, b kit\n\nfunc main() {}\n", nil, "kit"},
		"a value of a wrong type":                                        {program + "var _ int = \"\"\n\nfunc main() { store.New(1) }\n", nil, ""},
		"a lost import":                                                  {"package main\n\nfunc main() { store.New().Reset() }\n", nil, "store"},
		"beside one that has its name":                                   {outside + "func main() { cobra.Run(); store.New() }\n", nil, "store"},
		"beside one of another name":                                     {outside + "func main() { snake.Run() }\n", nil, ""},
		"more than the imports":                                          {outside + "func main() { snake.Run(); store.New() }\n", nil, "snake store"},
		"beside one of Go":                                               {"package main\n\nimport \"math/rand/v2\"\n\nfunc main() { rand.Int(); store.New() }\n", nil, "store"},
		"a name of a package":                                            {program + "func main() { store.Open() }\n", nil, "Open"},
		"a method of a type of another":                                  {program + "func main() { store.New().Open() }\n", nil, "Open"},
		"a method that is asked for":                                     {program + "var _ interface{ Open() } = store.New()\n\nfunc main() {}\n", nil, "Open"},
		"one with another signature":                                     {program + "var _ interface{ Reset(int) } = store.New()\n\nfunc main() {}\n", nil, ""},
		"a type from outside may have":                                   {outside + "type kit struct{ cobra.Kit }\n\nfunc main() { kit{}.Open() }\n", nil, ""},
		"a name of a package from outside":                               {"package main\n\nimport c \"example.org/cobra\"\n\nfunc main() { c.Run() }\n", nil, ""},
		"a method that is asked for in a file that is left out":          {program + "var _ interface{ Open() } = store.New()\n\nfunc main() {}\n", map[string]string{"store/open.go": "//go:build prod\n\npackage store\n\nfunc (t *T) Open() {}\n"}, "Open"},
		"of a type with one from outside whose name is known":            {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit struct{ c.Kit }\n\nvar _ interface{ Open() } = kit{}\n\nfunc main() {}\n", nil, ""},
		"of an interface with one from outside":                          {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nvar one kit\n\nvar _ opener = one\n\nfunc main() {}\n", nil, ""},
		"of a field that is one":                                         {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nvar one struct{ in struct{ kit kit } }\n\nvar _ opener = one.in.kit\n\nfunc main() {}\n", nil, ""},
		"of what a call gives":                                           {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nfunc one() kit { return nil }\n\nvar _ opener = one()\n\nfunc main() {}\n", nil, ""},
		"of one that is given to a function":                             {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nvar one kit\n\nfunc open(opener) {}\n\nfunc do() { open(one) }\n\nfunc main() {}\n", nil, ""},
		"of one that is converted":                                       {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nvar one kit\n\nvar _ = opener(one)\n\nfunc main() {}\n", nil, ""},
		"of one that a generic function takes":                           {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nvar one kit\n\ntype in struct{}\n\nfunc (in) open(opener) {}\n\nfunc open[T opener](T) {}\n\nfunc do() { open(one); open[kit](one); in{}.open(one) }\n\nfunc main() {}\n", nil, ""},
		"of one that a generic type takes":                               {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\ntype box[T opener] struct{}\n\nvar _ box[kit]\n\nfunc main() {}\n", nil, ""},
		"of a type parameter from outside":                               {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nfunc do[T c.Kit](one T) { var _ opener = one }\n\nfunc main() {}\n", nil, ""},
		"of an interface with nothing from outside":                      {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nvar one interface{ Close() }\n\nvar _ opener = one\n\nfunc main() {}\n", nil, "Open"},
		"of a type that is asserted":                                     {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit interface{ c.Kit }\n\ntype opener interface{ Open() }\n\ntype file struct{}\n\nvar one opener\n\nvar _ = one.(file)\n\nfunc main() {}\n", nil, "Open"},
		"of one of two values that a call gives":                         {"package main\n\nimport c \"example.org/cobra\"\n\ntype file interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nfunc two() (file, error) { return nil, nil }\n\nfunc do() (opener, error) { return two() }\n\nfunc main() {}\n", nil, ""},
		"of one that such a call gives to a function":                    {"package main\n\nimport c \"example.org/cobra\"\n\ntype file interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nfunc two() (file, error) { return nil, nil }\n\nfunc take(opener, error) {}\n\nfunc do() { take(two()) }\n\nfunc main() {}\n", nil, ""},
		"of one that a loop gives":                                       {"package main\n\nimport c \"example.org/cobra\"\n\ntype file interface{ c.Kit }\n\ntype opener interface{ Open() }\n\nvar all map[string]file\n\nfunc do() { var one opener; for _, one = range all { _ = one } }\n\nfunc main() {}\n", nil, ""},
		"of a struct that has such an interface":                         {"package main\n\nimport c \"example.org/cobra\"\n\ntype file interface{ c.Kit }\n\ntype opener interface{ Open() }\n\ntype kit struct{ file }\n\nvar _ opener = kit{}\n\nvar _ opener = &kit{}\n\nfunc main() {}\n", nil, ""},
		"of one that a switch names":                                     {"package main\n\nimport c \"example.org/cobra\"\n\ntype file interface{ c.Kit }\n\ntype opener interface{ Open() }\n\ntype kit struct{ file }\n\nfunc do(one opener) { switch one.(type) { case kit: } }\n\nfunc main() {}\n", nil, ""},
		"of one of two values with nothing from outside":                 {"package main\n\nimport c \"example.org/cobra\"\n\ntype file interface{ c.Kit }\n\ntype opener interface{ Open() }\n\ntype kit struct{}\n\nfunc two() (kit, error) { return kit{}, nil }\n\nfunc do(in c.Kit) (opener, error) { return two() }\n\nfunc main() {}\n", nil, "Open"},
		"a name before a dot that a dot may give":                        {"package main\n\nimport . \"example.org/cobra\"\n\nvar _ = Open.String()\n\nfunc main() {}\n", nil, ""},
		"but none that is not exported":                                  {"package main\n\nimport . \"example.org/cobra\"\n\nvar _ = open.String()\n\nfunc main() {}\n", nil, "open"},
		"beside one with a part of its path as its name":                 {"package main\n\nimport \"github.com/redis/go-redis/v9\"\n\nfunc do() { redis.Do(); store.New() }\n\nfunc main() {}\n", nil, "store"},
		"of an error, which is of no package":                            {"package main\n\nimport c \"example.org/cobra\"\n\nfunc do(err error) { err.Open() }\n\nfunc main() {}\n", nil, "Open"},
		"of one that a loop gives with nothing from outside":             {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit struct{}\n\ntype opener interface{ Open() }\n\nvar all map[string]kit\n\nfunc do(in c.Kit) { var one opener; for _, one = range all { _ = one } }\n\nfunc main() {}\n", nil, "Open"},
		"of one that a generic function takes with nothing from outside": {"package main\n\nimport c \"example.org/cobra\"\n\ntype kit struct{}\n\ntype opener interface{ Open() }\n\nfunc open[T opener](T) {}\n\nfunc do(in c.Kit) { open(kit{}) }\n\nfunc main() {}\n", nil, "Open"},
		"of one of two packages with one name":                           {"package main\n\nimport (\n\t\"m/store\"\n\n\tother \"m/other/store\"\n)\n\nvar _ interface{ Open() } = store.New()\n\nvar _ other.T\n\nfunc main() {}\n", map[string]string{"other/store/store.go": "package store\n\ntype T struct{}\n"}, "Open"},
		"of an alias":                                                    {"package main\n\nimport c \"example.org/cobra\"\n\ntype opener interface{ Open() }\n\ntype kit struct{ name c.Name }\n\ntype other = kit\n\nvar _ opener = other{}\n\nfunc main() {}\n", nil, "Open"},
		"of an alias of what takes from outside":                         {"package main\n\nimport c \"example.org/cobra\"\n\ntype opener interface{ Open() }\n\ntype file interface{ c.Kit }\n\ntype other = file\n\nvar one other\n\nvar _ opener = one\n\nfunc main() {}\n", nil, ""},
		"of which nothing is asked for":                                  {outside + "type kit struct{ cobra.Kit }\n\nvar _ interface{ Open() } = kit{}\n\nfunc main() {}\n", nil, ""},
		"also beside a file that is left out": {program + "func main() { store.Kit{}.Open() }\n", map[string]string{
			"store/kit.go": "package store\n\nimport \"example.org/cobra\"\n\ntype Kit struct{ cobra.Kit }\n", "store/open.go": "//go:build prod\n\npackage store\n\nfunc (Kit) Open() {}\n",
		}, ""},
		"in a package of a cycle":            {program + "func main() {}\n", map[string]string{"a/a.go": "package a\n\nimport \"m/b\"\n\nfunc Do() { b.Do() }\n", "b/b.go": "package b\n\nimport \"m/a\"\n\nfunc Do() { a.Do(); initialize() }\n"}, "initialize"},
		"in the other one, which goes first": {program + "func main() {}\n", map[string]string{"a/a.go": "package a\n\nimport \"m/b\"\n\nfunc Do() { b.Do(); initialize() }\n", "b/b.go": "package b\n\nimport \"m/a\"\n\nfunc Do() { a.Do() }\n"}, "initialize"},
		"an import with a dot may give":      {"package main\n\nimport . \"example.org/cobra\"\n\nfunc main() { Open(); open() }\n", nil, "open"},
		"no dot of a package that is":        {"package main\n\nimport . \"m/store\"\n\nfunc main() { New(); Open() }\n", nil, "Open"},
		"one in a file that is left out":     {program + "func main() { store.Open() }\n", map[string]string{"store/open.go": "//go:build prod\n\npackage store\n\nfunc Open() {}\n"}, "Open"},
		"a method in such a file":            {program + "func main() { store.New().Open() }\n", map[string]string{"store/open.go": "//go:build prod\n\npackage store\n\nfunc (t *T) Open() {}\n"}, "Open"},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"go.mod": "module m\n\ngo 1.27\n", "store/store.go": shop, "app/main.go": test.text}
			for file, content := range test.more {
				files[file] = content
			}
			var got []string
			for _, each := range undeclaredIn(t, files) {
				got = append(got, each.Names...)
			}
			if strings.Join(got, " ") != test.want {
				t.Errorf("the names are %q, want %q", got, test.want)
			}
		})
	}
}

// undeclaredIn reads the project that has these files as the review of a change with recorded decisions does.
func undeclaredIn(t *testing.T, files map[string]string) []source.Undeclared {
	t.Helper()
	found := find(t, write(t, files))
	found.TellsUndeclared = true
	return source.Read(found).Undeclared
}

func TestTheNamesThatNothingDeclaresAreToldOnlyWhenTheyAreAskedFor(t *testing.T) {
	files := map[string]string{"go.mod": "module m\n", "a/a.go": "package a\n\nfunc Do() { missing() }\n"}
	if got := source.Read(find(t, write(t, files))).Undeclared; got != nil {
		t.Errorf("with nobody asking the names are %+v, want none", got)
	}
	if got := undeclaredIn(t, files); len(got) != 1 {
		t.Errorf("the names are %+v, want the one of m/a", got)
	}
}

// An import that may be of two modules has the couplings of both, so a name that one of them has leads where that one says.
func TestANameThatOneOfTwoModulesHasIsDeclared(t *testing.T) {
	const uses = "package use\n\nimport \"ex.com/m/store\"\n\nfunc Do() { store.Open() }\n"
	for has, want := range map[string]int{"": 1, "a": 0, "b": 0} {
		files := map[string]string{"c/go.mod": "module ex.com/c\n", "c/use/use.go": uses}
		for _, each := range []string{"a", "b"} {
			files[each+"/go.mod"], files[each+"/store/s.go"] = "module ex.com/m\n", "package store\n"
			if each == has {
				files[each+"/store/s.go"] += "\nfunc Open() {}\n"
			}
		}
		if got := undeclaredIn(t, files); len(got) != want {
			t.Errorf("with the name in %q the names are %+v, want %d", has, got, want)
		}
	}
}

// The build of a module takes another one of the project from here only where a file says it. Any other is the published one, which may have what
// this one lacks.
func TestANameThatThePublishedVersionOfAModuleMayHaveIsNotToldAsDeclaredNowhere(t *testing.T) {
	const uses = "package use\n\nimport \"ex.com/m/store\"\n\nfunc Do() { store.Open(); store.New().Close(); var _ interface{ Closes() } = store.New() }\n"
	const requires = "module ex.com/c\n\nrequire ex.com/m v1.0.0\n"
	for name, test := range map[string]struct {
		more map[string]string
		want string
	}{
		"as published":        {map[string]string{"c/go.mod": requires}, ""},
		"in its place":        {map[string]string{"c/go.mod": requires + "\nreplace ex.com/m => ../a\n"}, "Close Closes Open"},
		"in one workspace":    {map[string]string{"c/go.mod": requires, "go.work": "use (\n\t./a\n\t./c\n)\n"}, "Close Closes Open"},
		"in the place of one": {map[string]string{"c/go.mod": requires, "go.work": "use ./c\n\nreplace ex.com/m => ./a\n"}, "Close Closes Open"},
		"with another put":    {map[string]string{"c/go.mod": requires + "\nreplace ex.com/m => example.org/m v1.0.0\n"}, ""},
		"beside a workspace":  {map[string]string{"c/go.mod": requires, "go.work": "use ./a\n"}, ""},
		"as each one says": {map[string]string{
			"c/go.mod": requires, "d/go.mod": strings.Replace(requires, "ex.com/c", "ex.com/d", 1) + "\nreplace ex.com/m => ../a\n", "d/use/use.go": uses,
		}, "Close Closes Open"},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"a/go.mod": "module ex.com/m\n", "a/store/s.go": "package store\n\ntype T struct{}\n\nfunc New() T { return T{} }\n", "c/use/use.go": uses}
			for file, content := range test.more {
				files[file] = content
			}
			var got []string
			for _, each := range undeclaredIn(t, files) {
				got = append(got, each.Names...)
			}
			if strings.Join(got, " ") != test.want {
				t.Errorf("the names are %q, want %q", got, test.want)
			}
		})
	}
}
