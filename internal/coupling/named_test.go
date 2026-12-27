package coupling

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestAPackageIsFoundByTheNameThatAPersonGives(t *testing.T) {
	const shop = "example.com/shop"
	root, order, store := packageIn(shop, ""), packageIn(shop, "internal/order"), packageIn(shop, "internal/store")
	orderStore, topStore := packageIn(shop, "internal/order/store"), packageIn(shop, "store")
	tool := packageIn("example.com/tool", "run")
	project := NewProject(shop, "example.com/tool")
	project.SetRoot(filepath.FromSlash("/src/shop"))
	for pkg, directory := range map[Package]string{
		root: "/src/shop", order: "/src/shop/internal/order", store: "/src/shop/internal/store", topStore: "/src/shop/store",
		orderStore: "/src/shop/internal/order/store", tool: "/src/shop/build/tool/run",
	} {
		project.AddPackage(pkg)
		project.Describe(pkg, Traits{Directory: filepath.FromSlash(directory)})
	}

	for _, test := range []struct {
		name string
		want []Package
	}{
		{"./internal/order", []Package{order}},
		{"internal/order", []Package{order}},
		{"internal/order/", []Package{order}},
		{"example.com/shop/internal/order", []Package{order}},
		{"order", []Package{order}},
		{"shop/internal/order", []Package{order}},
		{".", []Package{root}},
		{"./", []Package{root}},
		{"example.com/shop", []Package{root}},
		{"shop", []Package{root}},

		{"./build/tool/run", []Package{tool}},
		{"tool/run", []Package{tool}},
		{"build/tool/run", []Package{tool}},
		{"example.com/tool/run", []Package{tool}},

		{"store", []Package{topStore}},
		{"./store", []Package{topStore}},
		{"order/store", []Package{orderStore}},
		{"shop/store", []Package{topStore}},

		{"rder", nil},
		{"ord", nil},
		{"./order", nil},
		{"/order", nil},
		{"internal", nil},
		{"net/http", nil},
	} {
		if got := project.Named(test.name); !slices.Equal(got, test.want) {
			t.Errorf("the packages named %q are %v, want %v", test.name, got, test.want)
		}
	}
}

func TestANameThatFitsSeveralPackagesGivesThemInOneOrder(t *testing.T) {
	project := NewProject(app)
	want := []Package{packageIn(app, "a/store"), packageIn(app, "b/store"), packageIn(app, "c/store")}
	for _, pkg := range want {
		project.AddPackage(pkg)
	}
	project.AddPackage(packageIn(app, "d"))

	if got := project.Named("store"); !slices.Equal(got, want) {
		t.Errorf("the packages named store are %v, want %v", got, want)
	}
}
