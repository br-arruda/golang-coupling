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
