package coupling

import (
	"reflect"
	"slices"
	"testing"
)

// traced is a project where two packages declare New, and where the packages of the last module are used from the others.
func traced() (project *Project, store, memory, web Package) {
	project = NewProject(app, tools)
	store, memory, web = packageIn(app, "store"), packageIn(app, "store/memory"), packageIn(app, "web")
	project.SetRoot("/src")
	for pkg, directory := range map[Package]string{store: "/src/store", memory: "/src/store/memory", web: "/src/web"} {
		project.AddPackage(pkg)
		project.Describe(pkg, Traits{Directory: directory})
	}
	project.Declare(store, []Declaration{
		{Name: "New", Kind: FunctionDeclaration, File: "store/s.go", Line: 9},
		{Name: "Item.ID", Kind: FieldDeclaration, File: "store/s.go", Line: 4, Depth: 1},
		{Name: "Item", Kind: TypeDeclaration, File: "store/s.go", Line: 3},
		{Name: "ID", Kind: TypeDeclaration, File: "store/s.go", Line: 1},
	})
	project.Declare(memory, []Declaration{
		{Name: "New", Kind: FunctionDeclaration, File: "store/memory/m.go", Line: 5},
		{Name: "First", Kind: VariableDeclaration, File: "store/memory/m.go", Line: 7},
		{Name: "Last", Kind: VariableDeclaration, File: "store/memory/m.go", Line: 7},
	})
	return project, store, memory, web
}

func TestATraceHasEveryReferenceToANameAndEveryOneMadeInItsDeclaration(t *testing.T) {
	project, store, memory, web := traced()
	http := Package{ImportPath: "net/http"}
	late := Reference{Kind: Call, File: "web/b.go", Line: 3, Name: "New", In: "Serve"}
	early := Reference{Kind: FunctionValue, File: "web/a.go", Line: 12, Name: "New", In: "make"}
	near := Reference{Kind: Call, File: "store/memory/m.go", Line: 6, Name: "New", In: "New"}
	item := Reference{Kind: TypeUse, File: "store/memory/m.go", Line: 5, Name: "Item", In: "New"}
	handler := Reference{Kind: TypeUse, File: "store/memory/m.go", Line: 8, Name: "Handler", In: "New"}
	project.AddReference(web, store, late)
	project.AddReference(web, store, early)
	project.AddReference(web, store, Reference{Kind: Call, File: "web/a.go", Line: 1, Name: "Newer", In: "New"})
	project.AddReference(web, http, Reference{Kind: Call, File: "web/a.go", Line: 2, Name: "New", In: "make"})
	project.AddReference(memory, store, near)
	project.AddReference(memory, store, item)
	project.AddReference(memory, http, handler)
	project.AddReference(memory, store, Reference{Kind: TypeUse, File: "store/memory/m.go", Line: 9, Name: "Item", In: "Other"})
	project.AddReference(memory, store, Reference{Kind: BareImport, File: "store/memory/m.go", Line: 2})

	want := []Trace{
		{Package: store, Declaration: Declaration{Name: "New", Kind: FunctionDeclaration, File: "store/s.go", Line: 9},
			UsedBy: []Use{{memory, near}, {web, early}, {web, late}}},
		{Package: memory, Declaration: Declaration{Name: "New", Kind: FunctionDeclaration, File: "store/memory/m.go", Line: 5},
			Uses: []Use{{store, item}, {store, near}, {http, handler}}},
	}
	if got := project.Trace("New"); !reflect.DeepEqual(got, want) {
		t.Errorf("the traces are\n%+v, want\n%+v", got, want)
	}
}

func TestAReferenceMadeForSeveralNamesIsOfEachOfThem(t *testing.T) {
	project, store, memory, _ := traced()
	both := Reference{Kind: TypeUse, Line: 7, Name: "Item", In: "First, Last"}
	project.AddReference(memory, store, both)

	for _, name := range []string{"First", "Last"} {
		if got := project.Trace(name); len(got) != 1 || !slices.Equal(got[0].Uses, []Use{{store, both}}) {
			t.Errorf("the traces of %s are %+v, want one that uses %+v", name, got, both)
		}
	}
}

func TestAPartOfADeclarationUsesWhatTheWholeDoes(t *testing.T) {
	project, store, memory, _ := traced()
	project.Declare(store, []Declaration{
		{Name: "Item"}, {Name: "Item.Meta", Depth: 1}, {Name: "Item.Meta.Owner", Depth: 2},
		{Name: "Item.Head"}, {Name: "Item.Head.Title", Depth: 1},
	})
	inType, inMethod := Reference{Kind: TypeUse, Line: 4, Name: "First", In: "Item"}, Reference{Kind: Call, Line: 9, Name: "New", In: "Item.Head"}
	project.AddReference(store, memory, inType)
	project.AddReference(store, memory, inMethod)

	for name, want := range map[string]Reference{
		"Item": inType, "Item.Meta": inType, "Item.Meta.Owner": inType, "Item.Head": inMethod, "Item.Head.Title": inMethod,
	} {
		if got := project.Trace(name); len(got) != 1 || !slices.Equal(got[0].Uses, []Use{{memory, want}}) {
			t.Errorf("the traces of %s are %+v, want one that uses %+v", name, got, want)
		}
	}
}

func TestANameWithItsPackageInFrontIsOfThatPackageAlone(t *testing.T) {
	project, store, memory, _ := traced()
	root := packageIn(app, "")
	project.AddPackage(root)
	project.Describe(root, Traits{Directory: "/src"})
	project.Declare(root, []Declaration{{Name: "Run", Kind: FunctionDeclaration}})
	for name, want := range map[string][]Package{
		"New":                              {store, memory},
		"./store.New":                      {store},
		"example.com/app/store.New":        {store},
		"./store.Item.ID":                  {store},
		"example.com/app/store/memory.New": {memory},
		"store/memory.New":                 {memory},
		"app/store/memory.New":             {memory},
		"..Run":                            {root},
		"example.com/app.Run":              {root},
		"store.New":                        {store},
		"memory.New":                       {memory},
		"store.Item.ID":                    {store},
		"tore.New":                         nil,
		"store.new":                        nil,
		".Run":                             nil,
		"./store":                          nil,
		"./store.":                         nil,
		"./web.New":                        nil,
		"new":                              nil,
		"Ne":                               nil,
		"ID.New":                           nil,
	} {
		var got []Package
		for _, each := range project.Trace(name) {
			got = append(got, each.Package)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s is traced in %v, want %v", name, got, want)
		}
	}
}

func TestAPackageInFrontOfANameIsTheOneOfAnImpact(t *testing.T) {
	project := NewProject(app)
	declare := func(directory string, names ...string) Package {
		pkg := packageIn(app, directory)
		project.AddPackage(pkg)
		for _, name := range names {
			project.Declare(pkg, []Declaration{{Name: name, Kind: FunctionDeclaration}})
		}
		return pkg
	}
	kubeA, kubeB := declare("a/kube", "New"), declare("b/kube", "New")
	declare("c/kube", "Newer")
	typed := declare("client", "kube.New") // a method of the type kube
	whole := declare("yaml.v3", "Node")

	for name, want := range map[string][]Package{
		"kube.New":     {kubeA, kubeB, typed},
		"a/kube.New":   {kubeA},
		"yaml.v3.Node": {whole},
	} {
		var got []Package
		for _, each := range project.Trace(name) {
			got = append(got, each.Package)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s is traced in %v, want %v", name, got, want)
		}
	}
}

func TestTheNamesLikeATextComeFromTheMostLikeIt(t *testing.T) {
	project := NewProject(app)
	pkg := packageIn(app, "http")
	project.AddPackage(pkg)
	project.Declare(pkg, []Declaration{
		{Name: "Loader.Close"}, {Name: "Loader"}, {Name: "Client.Load"}, {Name: "Client.Reload"}, {Name: "LOAD"}, {Name: "Client"},
		{Name: "Client.On.Load", Depth: 2}, {Name: "Loader.On.Close", Depth: 2},
	})

	want := []string{"Client.Load", "Client.On.Load", "LOAD", "Client.Reload", "Loader", "Loader.Close", "Loader.On.Close"}
	var got []string
	for _, each := range project.Similar("load") {
		got = append(got, each.Declaration.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the names are %q, want %q", got, want)
	}
}

func TestTheNamesThatContainATextAreListedByNameAndPackage(t *testing.T) {
	project, _, _, _ := traced()
	for text, want := range map[string][]string{
		"I":                         {"First of store/memory", "ID of store", "Item of store", "Item.ID of store"},
		"id":                        {"ID of store", "Item.ID of store"},
		"new":                       {"New of store", "New of store/memory"},
		"item.i":                    {"Item.ID of store"},
		"store.new":                 {"New of store"},
		"./store.It":                {"Item of store", "Item.ID of store"},
		"example.com/app/store.new": {"New of store"},
		"store":                     nil,
		"none":                      nil,
	} {
		var got []string
		for _, each := range project.Similar(text) {
			got = append(got, each.Declaration.Name+" of "+each.Package.directory())
		}
		if !slices.Equal(got, want) {
			t.Errorf("the names like %q are %q, want %q", text, got, want)
		}
	}
}

func TestANameThatSkipsALevelGetsTheOnesWithItsLastPart(t *testing.T) {
	project := NewProject(app)
	util, chart := packageIn(app, "util"), packageIn(app, "chart")
	project.AddPackage(util)
	project.AddPackage(chart)
	project.Declare(util, []Declaration{
		{Name: "Head"}, {Name: "Head.Meta", Depth: 1}, {Name: "Head.Meta.Notes", Depth: 2}, {Name: "Body.Notes"}, {Name: "Head.Meta.NotesOf", Depth: 2},
	})
	project.Declare(chart, []Declaration{{Name: "Notes"}, {Name: "Chart.Head"}})
	for text, want := range map[string][]string{
		"Head.Notes":                      {"Head.Meta.Notes", "Body.Notes", "Notes"},
		"head.notes":                      {"Head.Meta.Notes", "Body.Notes", "Notes"},
		"./util.Head.Notes":               {"Head.Meta.Notes", "Body.Notes", "Notes"},
		"example.com/app/util.Head.Notes": {"Head.Meta.Notes", "Body.Notes", "Notes"},
		"Head.None.Notes":                 {"Head.Meta.Notes", "Body.Notes", "Notes"},
		"Gone.Notes":                      {"Body.Notes", "Head.Meta.Notes", "Notes"},
		"Meta.Notes":                      {"Head.Meta.Notes", "Head.Meta.NotesOf"},
		"Head.None":                       nil,
		"Head.":                           {"Head.Meta", "Head.Meta.Notes", "Head.Meta.NotesOf"},
		"Gone.":                           nil,
	} {
		var got []string
		for _, each := range project.Similar(text) {
			got = append(got, each.Declaration.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the names like %q are %q, want %q", text, got, want)
		}
	}
}

func TestTheUsesOfANameAreThoseOfItsPartsTooWhetherOrNotTheProjectHasThePackage(t *testing.T) {
	project, store, memory, web := traced()
	gone := Package{ImportPath: "example.com/app/gone"}
	at := func(name string, line int) Reference {
		return Reference{Kind: FieldRead, File: "a.go", Line: line, Name: name}
	}
	for _, each := range []Reference{at("Item.ID.Low", 3), at("Item", 2), at("Items", 4), at("Item.ID", 1), at("Open.Item", 5)} {
		project.AddReference(web, store, each)
	}
	project.AddReference(memory, store, at("Item.ID", 9))
	project.AddReference(web, memory, at("Item", 6))
	project.AddReference(web, gone, at("Item", 7))

	for _, test := range []struct {
		of   Package
		name string
		want []Use
	}{
		{store, "Item", []Use{{memory, at("Item.ID", 9)}, {web, at("Item.ID", 1)}, {web, at("Item", 2)}, {web, at("Item.ID.Low", 3)}}},
		{store, "Item.ID.Low", []Use{{web, at("Item.ID.Low", 3)}}},
		{store, "Ite", nil},
		{gone, "Item", []Use{{web, at("Item", 7)}}},
	} {
		if got := project.UsesOf(test.of, test.name); !reflect.DeepEqual(got, test.want) {
			t.Errorf("the uses of %s of %s are\n%+v, want\n%+v", test.name, test.of.ImportPath, got, test.want)
		}
	}
	if got, want := project.UsesByName(gone), map[string][]Use{"Item": {{web, at("Item", 7)}}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the uses by name are\n%+v, want\n%+v", got, want)
	}
	if got, want := project.UsesByName(store)["Item.ID"], (Use{memory, at("Item.ID", 9)}); len(got) != 2 || !slices.Contains(got, want) {
		t.Errorf("the uses of a part by its name are\n%+v, want two, and among them\n%+v", got, want)
	}
}
