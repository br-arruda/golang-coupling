package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// writingShop is a project whose gate fails for one High issue: app writes a variable of store, which is core. Twelve packages more, that use
// one that is not expected to change, make its grade an A when nothing else is found.
func writingShop(changed map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":         "module example.com/shop\n\ngo 1.24\n",
		".coupling.toml": "[subdomains]\ncore = ['store']\ngeneric = ['kit', 'p*']\nsupporting = ['app']\n",
		"store/s.go":     "package store\n\n// State is shared.\nvar State struct{ N int }\n\n// T is a record.\ntype T struct{ A int }\n",
		"app/a.go":       writer("import \"example.com/shop/store\"\n\n", "x *int", "store.State.N = 1"),
		"app/b.go":       "package app\n\nimport \"example.com/shop/store\"\n\n// R reads.\nfunc R() int { return store.State.N }\n",
		"kit/k.go":       "package kit\n\n// Size is one.\nfunc Size() int { return 1 }\n",
	}
	for i := range 12 {
		files[fmt.Sprintf("p%d/p.go", i)] = fmt.Sprintf("package p%d\n\nimport \"example.com/shop/kit\"\n\n// V is one.\nvar V = kit.Size()\n", i)
	}
	maps.Copy(files, changed)
	return files
}

// writer is the file of app with these imports, and with a function that takes this and does that.
func writer(imports, takes, does string) string {
	return "package app\n\n" + imports + "// F writes.\nfunc F(" + takes + ") *int { " + does + "; return nil }\n"
}

const (
	importsStore = "import \"example.com/shop/store\"\n\n"
	importsBoth  = "import (\n\t\"unsafe\"\n\n\t\"example.com/shop/store\"\n)\n\n"
)

// notCompiled are changes with which go build fails for what the code itself says, and with which the write of the variable is not found.
var notCompiled = map[string]map[string]string{
	"the import with another name":         {"app/a.go": writer("import st \"example.com/shop/store\"\n\n", "x *int", "store.State.N = 1")},
	"the import taken out":                 {"app/a.go": writer("", "x *int", "store.State.N = 1")},
	"the import for its effect":            {"app/a.go": writer("import _ \"example.com/shop/store\"\n\n", "x *int", "store.State.N = 1")},
	"the package with another name":        {"store/s.go": "package depot\n\n// State is shared.\nvar State struct{ N int }\n"},
	"the package as a program":             {"store/s.go": "package main\n\n// State is shared.\nvar State struct{ N int }\n\nfunc main() {}\n"},
	"a parameter with its name":            {"app/a.go": writer(importsStore, "x *int, store int", "store.State.N = 1")},
	"a variable with its name":             {"app/a.go": writer(importsStore, "x *int", "store := 1; store.State.N = 1")},
	"unsafe that is not imported":          {"app/a.go": writer(importsStore, "x *int", "_ = (*store.T)(unsafe.Pointer(x))")},
	"a value that nothing declares":        {"app/a.go": writer(importsBoth, "x *int", "_ = (*store.T)(unsafe.Pointer(y))")},
	"a type that is not exported":          {"app/a.go": writer(importsBoth, "x *int", "_ = (*store.t)(unsafe.Pointer(x))")},
	"one argument too many":                {"app/a.go": writer(importsBoth, "x *int", "_ = (*store.T)(unsafe.Pointer(x, x))")},
	"a value of another type":              {"app/a.go": writer(importsStore, "x *int", "store.State.N = \"one\"")},
	"a name that nothing declares, beside": {"app/c.go": "package app\n\nvar x = missing\n"},
	"the import taken out, by a merge that is left in a test": {
		"app/a.go": writer("", "x *int", "store.State.N = 1"), "app/a_test.go": "package app\n\nimport \"testing\"\n\n<<<<<<< HEAD\nfunc TestF(t *testing.T) { F(nil) }\n=======\nfunc TestF(t *testing.T) {}\n>>>>>>> other\n",
	},
	"the import taken out, by a merge that is left in a test outside": {
		"app/a.go": writer("", "x *int", "store.State.N = 1"), "app/a_test.go": "package app_test\n\n<<<<<<< HEAD\nvar x int\n",
	},
	"the import taken out, beside a test with its name": {
		"app/a.go": writer("", "x *int", "store.State.N = 1"), "app/a_test.go": "package app\n\nvar store struct{ State struct{ N int } }\n",
	},
	"the import taken out, beside one of another module": {
		"go.work": "go 1.24\n\nuse (\n\t.\n\t./more\n)\n", "more/go.mod": "module example.com/more\n\ngo 1.24\n", "more/log/l.go": "package log\n\n// P prints.\nfunc P() {}\n",
		"app/a.go": writer("import \"example.com/more/log\"\n\n", "x *int", "log.P(); store.State.N = 1"),
	},
}

func TestAGateDoesNotPassOnCodeThatDoesNotCompile(t *testing.T) {
	t.Parallel()
	const says = "  - 1 package (./app) has errors of types, "
	if reasons, _ := blocked(t, "--check", projectOf(t, writingShop(nil))); reasons != "  - Grade D is below minimum C" {
		t.Fatalf("the sound code is blocked by\n%s\nwant its grade alone", reasons)
	}
	for name, change := range notCompiled {
		reasons, printed := blocked(t, "--check", "--min-grade", "F", projectOf(t, writingShop(change)))
		if !strings.HasPrefix(reasons, says) || !strings.HasSuffix(reasons, noGatePasses) || strings.Contains(reasons, "\n") || strings.Contains(printed, "Grade: A ") {
			t.Errorf("%s: the gate is\n%s\nwant one reason, that starts with %q and ends with %q, and no A", name, printed, says, noGatePasses)
		}
		if reasons, printed := blocked(t, "--check", "--min-grade", "A", projectOf(t, writingShop(change))); !strings.Contains(reasons, says) {
			t.Errorf("%s: the gate that asks for an A is\n%s\nwant %q among its reasons", name, printed, says)
		}
	}
}

func TestAChangeThatDoesNotCompileFailsTheGateOfAComparison(t *testing.T) {
	t.Parallel()
	const says = "  - 1 package (./app) has errors of types, "
	for name, change := range notCompiled {
		root := repositoryOf(t, writingShop(map[string]string{"app/a.go": "package app\n"}))
		for file, text := range writingShop(change) {
			write(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}

		reasons, printed := blocked(t, "--check", "--baseline", "HEAD", "--fail-on", "critical", root)

		if !strings.HasPrefix(reasons, says) || !strings.HasSuffix(reasons, noGatePasses) {
			t.Errorf("%s: the gate is\n%s\nwant a reason that starts with %q and ends with %q", name, printed, says, noGatePasses)
		}
	}
}

// notParsed are changes of the files that say of which modules the project is, with which Go builds nothing, and what is said of each.
var notParsed = map[string]struct {
	change map[string]string
	says   string
}{
	"a mark of a merge in the go.mod": {
		map[string]string{"go.mod": "module example.com/shop\n\n<<<<<<< HEAD\ngo 1.24\n"}, "1 go.mod or go.work file (go.mod) could not be read, or is refused by Go, ",
	},
	"one in the go.work": {
		map[string]string{"go.work": "go 1.24\n\nuse .\n=======\n"}, "1 go.mod or go.work file (go.work) could not be read, or is refused by Go, ",
	},
	"two modules in the go.mod of a part": {
		map[string]string{"store/go.mod": "module example.com/shop/store\nmodule example.com/store\n"}, "1 go.mod or go.work file (store/go.mod) could not be read, or is refused by Go, ",
	},
}

func TestAGateDoesNotPassWithAModuleFileThatDoesNotParse(t *testing.T) {
	t.Parallel()
	for name, test := range notParsed {
		root := repositoryOf(t, writingShop(map[string]string{"app/a.go": "package app\n"}))
		for file, text := range writingShop(test.change) {
			write(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		for _, asks := range []string{"--check --min-grade F", "--check --baseline HEAD --fail-on critical"} {
			reasons, printed := blocked(t, append(strings.Fields(asks), root)...)
			if !strings.HasPrefix(reasons, "  - "+test.says) || !strings.HasSuffix(reasons, noGatePasses) || strings.Contains(printed, "Grade: A  ") || strings.Contains(printed, "-> A\n") {
				t.Errorf("%s: the gate of %q is\n%s\nwant a reason that starts with %q and ends with %q, and no A", name, asks, printed, test.says, noGatePasses)
			}
		}
	}
}

// With two paths in the only go.mod nobody knows the import path of any package, so there is nothing to analyze.
func TestNoAnswerIsGivenOnAProjectWhoseGoModHasTwoPaths(t *testing.T) {
	t.Parallel()
	const marked = "<<<<<<< HEAD\nmodule example.com/zz\n=======\nmodule example.com/shop\n>>>>>>> b\n"
	broken := projectOf(t, writingShop(map[string]string{"go.mod": marked}))
	changed := repositoryOf(t, writingShop(nil))
	write(t, filepath.Join(changed, "go.mod"), marked)
	for _, args := range [][]string{{broken}, {"--summary", broken}, {"--check", broken}, {"--json", broken}, {"--check", "--baseline", "HEAD", changed}} {
		var stdout, stderr strings.Builder
		if status := run(args, present, &stdout, &stderr); status != 1 || stdout.Len() > 0 || !strings.Contains(stderr.String(), "go.mod does not parse: line 1: unknown directive: <<<<<<<") {
			t.Errorf("golang-coupling %v exited %d, printed %q and says %q, want 1 and why the go.mod is not read", args, status, stdout.String(), stderr.String())
		}
	}
}

func TestARevisionWhoseGoModHasTwoPathsIsToldAsNotRead(t *testing.T) {
	t.Parallel()
	root := repositoryOf(t, writingShop(map[string]string{"go.mod": "module example.com/zz\nmodule example.com/shop\n"}))
	write(t, filepath.Join(root, "go.mod"), "module example.com/shop\n\ngo 1.24\n")
	var stdout, stderr strings.Builder
	if status := run([]string{"--check", "--baseline", "HEAD", root}, present, &stdout, &stderr); status != 1 || stdout.Len() > 0 || !strings.Contains(stderr.String(), "go.mod does not parse: line 2: repeated module statement") {
		t.Errorf("the command exited %d, printed %q and says %q, want 1 and why the go.mod of the revision is not read", status, stdout.String(), stderr.String())
	}
}

// A package that is not there fails no gate by itself, and neither does one that a go.mod of its own takes out of the module.
func TestAPackageThatIsImportedAndHasAGoModOfItsOwnGivesABAtBest(t *testing.T) {
	t.Parallel()
	const (
		says   = "1 package of the project (./store) that the code imports was not read, because a go.mod in its directory, or between it and the one of its module, takes it out of that module, so "
		reason = "1 package(s) or module(s) with which the project is built were not read: too little data to certify balance; grade capped at B."
	)
	for name, goMod := range map[string]string{"an empty one": "", "one of another module": "module example.com/other\n"} {
		root := repositoryOf(t, writingShop(map[string]string{"store/go.mod": goMod}))
		for _, asks := range []string{"", "--summary", "--check", "--json"} {
			printed := succeed(t, append(strings.Fields(asks), root)...)
			if !strings.Contains(printed, says) || !strings.Contains(printed, reason) || strings.Contains(printed, noGatePasses) {
				t.Errorf("with %s, %q prints\n%s\nwant %q, %q and nothing that fails a gate", name, asks, printed, says, reason)
			}
		}
		if panel := panelDocument(t, root); !strings.Contains(panel, says) || !strings.Contains(panel, reason) {
			t.Errorf("with %s the panel has\n%.3000s\nwant %q and %q", name, panel, says, reason)
		}
	}
}

// Go never reads the go.mod of a template, which is below a module and which nothing uses, so the project builds with it.
func TestAGatePassesBesideATemplateOfAModule(t *testing.T) {
	t.Parallel()
	root := repositoryOf(t, writingShop(map[string]string{"template/{{name}}/go.mod": "module {{module}}\n", "template/{{name}}/a.go": "package a\n"}))
	const says = "1 go.mod or go.work file (template/{{name}}/go.mod) could not be read, or is refused by Go, and Go does not read it to build the project, "
	for _, asks := range []string{"--check --min-grade D", "--check --baseline HEAD", "--json"} {
		if printed := succeed(t, append(strings.Fields(asks), root)...); !strings.Contains(printed, says) || strings.Contains(printed, noGatePasses) {
			t.Errorf("%q prints\n%s\nwant %q and nothing that fails a gate", asks, printed, says)
		}
	}
}
