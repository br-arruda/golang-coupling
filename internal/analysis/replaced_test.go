package analysis_test

import (
	"maps"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

const (
	byItsType     = "(high volatility of example.com/x/dep, which has the type S that the write depends on, Core subdomain; nothing tells every type that the write goes through, so the two packages weigh it)."
	byThePackages = "(low volatility neutralizes the distance; nothing tells every type that the write goes through, so the two packages weigh it)."
)

// Two modules of the project put another one in different directories, and none has the package there. The directory decides what
// the configuration declares for it. Each project is analyzed many times, as an order that is not kept shows only in some of them.
func TestAPackageThatWasNotReadIsWhereTheModuleThatImportsItPutsItsModule(t *testing.T) {
	const replaces = "\nrequire example.com/x v1.0.0\n\nreplace example.com/x => "
	const variable = "package hub\n\nimport \"example.com/x/dep\"\n\nvar X dep.S\n"
	writer := func(hub string) string {
		return "package w\n\nimport \"" + hub + "\"\n\nfunc F() { hub.X.B = 2 }\n"
	}
	modules := map[string]string{"xa/go.mod": "module example.com/x\n", "xb/go.mod": "module example.com/x\n"}
	for name, test := range map[string]struct {
		files map[string]string
		core  string // the directory that is so declared, while the others are generic
		is    balance.Severity
		says  string
	}{
		"its own replace":                             {nil, "xa", balance.High, byItsType},
		"not the replace of another":                  {nil, "xb", balance.Low, byThePackages},
		"its own replace, of a module that is there":  {modules, "xa", balance.High, byItsType},
		"not the one of another, which is there also": {modules, "xb", balance.Low, byThePackages},
		"that of its go.work before its own": {map[string]string{"one/go.work": "use .\n\nreplace example.com/x => ../xc\n"},
			"xc", balance.High, byItsType},
		"not that of a go.work that does not use it": {map[string]string{"two/go.work": "use .\n\nreplace example.com/x => ../xc\n"},
			"xa", balance.High, byItsType},
		"that of another when it has none": {map[string]string{"one/go.mod": "module example.com/one\n\nrequire example.com/x v1.0.0\n"},
			"xb", balance.High, byItsType},
		"that of the package with the type on the way, when the one of the variable does not import it": {map[string]string{
			"two/two.go": "package two\n", "three/go.mod": "module example.com/three\n" + replaces + "../xb\n",
			"three/hub/hub.go": "package hub\n\nimport on \"example.com/one/hub\"\n\nvar X on.T\n",
			"one/hub/hub.go":   "package hub\n\nimport \"example.com/x/dep\"\n\ntype T struct{ In dep.S }\n",
			"one/w/w.go":       "package w\n\nimport \"example.com/three/hub\"\n\nfunc F() { hub.X.In.B = 2 }\n",
		}, "xa", balance.High, byItsType},
		// The two types have one name, so there is one place for both, and neither is it.
		"nowhere when two that are written through it do not agree": {map[string]string{"two/hub/hub.go": variable, "two/w/w.go": writer("example.com/two/hub")},
			"xa", balance.Low, byThePackages},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{
				"one/go.mod": "module example.com/one\n" + replaces + "../xa\n", "one/hub/hub.go": variable, "one/w/w.go": writer("example.com/one/hub"),
				"two/go.mod": "module example.com/two\n" + replaces + "../xb\n", "two/two.go": "package two\n\nimport \"example.com/x/dep\"\n\nvar _ dep.S\n",
			}
			maps.Copy(files, test.files)
			files[".coupling.toml"] = "[subdomains]\ncore = ['" + test.core + "/**']\ngeneric = ['**']\n"
			root := directoryOf(t, files)
			for range 30 {
				got := run(t, analysis.Options{Path: root, AllIssues: true, WithoutHistory: true})

				if wantOfWrite(t, got, test.is, test.says); t.Failed() {
					return
				}
			}
		})
	}
}
