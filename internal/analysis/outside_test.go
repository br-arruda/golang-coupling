package analysis_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheAnalysisTellsTheModulesThatTheProjectUsesOutsideIt(t *testing.T) {
	t.Parallel()
	root := directoryOf(t, map[string]string{
		"go.mod":       "module example.com/shop\n\nrequire (\n\tx.io/log v1.2.0\n\tx.io/unused v1.0.0\n)\n\nreplace x.io/log => ../log\n",
		"web/web.go":   "package web\n\nimport (\n\t\"fmt\"\n\n\t\"x.io/log/text\"\n\n\t\"example.com/shop/store\"\n)\n\nfunc Show() { fmt.Println(text.New(), store.Get()) }\n",
		"store/get.go": "package store\n\nimport \"y.io/sql\"\n\nfunc Get() any { return sql.Open() }\n",
	})
	in := func(directory string) coupling.Package {
		return coupling.Package{ImportPath: "example.com/shop/" + directory, ModulePath: "example.com/shop"}
	}
	once := func(directory string) []balance.OutsideUse {
		return []balance.OutsideUse{{User: in(directory), Strength: coupling.Contract, References: 1}}
	}
	log := balance.OutsideModule{
		Path: "x.io/log", Required: []coupling.Requirement{{Path: "x.io/log", Version: "v1.2.0", Replaced: true}},
		Users: []coupling.Package{in("web")}, Uses: once("web"), References: 1, Strength: coupling.Contract,
	}
	sql := balance.OutsideModule{Path: "y.io/sql", Users: []coupling.Package{in("store")}, Uses: once("store"), References: 1, Strength: coupling.Contract}

	got := run(t, analysis.Options{Path: root}).Outside

	if want := (balance.Outside{Modules: []balance.OutsideModule{log, sql}, StandardPackages: 1, StandardUsers: 1}); !reflect.DeepEqual(got, want) {
		t.Errorf("the project uses outside it\n%+v, want\n%+v", got, want)
	}

	got = run(t, analysis.Options{Path: filepath.Join(root, "web")}).Outside

	if want := (balance.Outside{Modules: []balance.OutsideModule{log}, StandardPackages: 1, StandardUsers: 1, NotRead: 1}); !reflect.DeepEqual(got, want) {
		t.Errorf("a part of the project uses outside it\n%+v, want\n%+v", got, want)
	}
}
