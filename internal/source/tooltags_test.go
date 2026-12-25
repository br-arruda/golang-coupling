package source_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// setByGo are the tags that Go sets by itself for the platform of the analysis, as the tool keeps them.
var setByGo = []string{
	"amd64.v1", "goexperiment.dwarf5", "goexperiment.greenteagc", "goexperiment.jsonv2", "goexperiment.randomizedheapbase64",
	"goexperiment.regabiargs", "goexperiment.regabiwrappers", "goexperiment.sizespecializedmalloc",
}

// listedByGo is what the go command that runs the tests lists by this template for the platform of the analysis, whatever the
// machine and the person choose, with these experiments of GOEXPERIMENT.
func listedByGo(t *testing.T, root, experiments, template, pattern string) []string {
	t.Helper()
	command := exec.Command("go", "list", "-f", template, pattern)
	command.Dir = root
	command.Env = append(os.Environ(), "GOENV=off", "GOFLAGS=", "GOWORK=off", "GOOS=linux", "GOARCH=amd64", "GOAMD64=v1",
		"CGO_ENABLED=1", "GOEXPERIMENT="+experiments)
	output, err := command.Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pattern, err)
	}
	return strings.Fields(string(output))
}

// knownToGo are the tags of all the experiments that this Go has, each of which has a file for when it is on and one for when
// it is off.
func knownToGo(t *testing.T) []string {
	t.Helper()
	var tags []string
	for _, file := range listedByGo(t, "", "", `{{join .GoFiles " "}}`, "internal/goexperiment") {
		if name, isExperiment := strings.CutPrefix(file, "exp_"); isExperiment {
			tags = append(tags, "goexperiment."+name[:strings.Index(name, "_")])
		}
	}
	if len(tags) == 0 {
		t.Fatal("no experiment was found in internal/goexperiment, which this test reads the names from")
	}
	return tags
}

func TestTheFilesReadForATagThatGoSetsByItselfAreThoseThatGoBuilds(t *testing.T) {
	set := listedByGo(t, "", "", `{{join context.ToolTags " "}}`, "internal/goexperiment")
	if slices.Sort(set); !slices.Equal(set, setByGo) {
		t.Errorf("this Go sets the tags %q by itself for %s, and the tool was written for %q: change them in tooltags.go and in this test",
			set, source.Platform(), setByGo)
	}
	constraints := []string{
		"boringcrypto", "!boringcrypto", "goexperiment.nosuch", "!goexperiment.nosuch", "arm64.v8.0", "386.sse2",
		"goexperiment.jsonv2 && amd64.v1 && linux", "goexperiment.jsonv2 && enterprise", "!goexperiment.jsonv2 || !amd64.v1",
		"!goexperiment.jsonv2 || amd64", "goexperiment.jsonv2 && windows", "goexperiment.jsonv2 && !goexperiment.arenas",
	}
	for _, tag := range slices.Concat(knownToGo(t), setByGo, []string{"amd64.v2", "amd64.v3", "amd64.v4"}) {
		constraints = append(constraints, tag, "!"+tag)
	}
	files, constraintOf := map[string]string{"go.mod": "module m\n\ngo 1.21\n", "a/a.go": "package a\n"}, map[string]string{}
	for _, constraint := range constraints {
		name := strings.NewReplacer("!", "no-", " && ", "-and-", " || ", "-or-", ".", "-").Replace(constraint) + ".go"
		files["a/"+name], constraintOf[name] = "//go:build "+constraint+"\n\npackage a\n", constraint
	}
	root := write(t, files)
	byDefault, withNone := listedByGo(t, root, "", `{{join .GoFiles " "}}`, "./a"), listedByGo(t, root, "none", `{{join .GoFiles " "}}`, "./a")

	found := find(t, root)

	var read []string
	for _, each := range found.Packages[0].Files {
		read = append(read, filepath.Base(each.Path))
	}
	for name, constraint := range constraintOf {
		if isRead, isBuilt := slices.Contains(read, name), slices.Contains(byDefault, name); isRead != isBuilt {
			t.Errorf("a file with %q is read: %t, and Go builds it: %t", constraint, isRead, isBuilt)
		}
	}
	// What Go builds only with its experiments off is told so, and what it does not build even then is for no build here.
	for _, each := range found.LeftOut {
		constraint := constraintOf[filepath.Base(each.Path)]
		tag, isOff := strings.CutPrefix(constraint, "!")
		if !isOff || !slices.Contains(setByGo, tag) {
			continue
		}
		want := source.LeftOut{Path: each.Path, Reason: source.NotBuilt}
		if slices.Contains(withNone, filepath.Base(each.Path)) {
			want.Reason, want.Tags = source.BehindTag, constraint
		}
		if each != want {
			t.Errorf("a file with %q is left out as %+v, want %+v", constraint, each, want)
		}
	}
}

// The experiments and the level of the architecture of the machine, or of the person, are not those of the analysis.
func TestTheTagsThatGoSetsAreNotThoseOfTheEnvironment(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary, "-test.run=^TestAFileBehindATagIsToldWithTheFewestTagsThatBuildIt$", "-test.count=1", "-test.v")
	command.Env = append(os.Environ(), "GOEXPERIMENT=nojsonv2,arenas", "GOAMD64=v3", "GOARCH=arm64", "GOOS=darwin")
	output, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "--- PASS") {
		t.Errorf("with another platform and other experiments in the environment: %v\n%s", err, output)
	}
}
