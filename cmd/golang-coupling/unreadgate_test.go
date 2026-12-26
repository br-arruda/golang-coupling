package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// converting is the code of a package that converts an unsafe pointer to a type of another one, which is core: a High issue. Its parts are
// what is before the function, the type that the function gives and what is first in its body.
func converting(before, gives, first string) string {
	return "package app\n\nimport (\n\t\"unsafe\"\n\n\t\"example.com/shop/store\"\n)\n\n" + before +
		"// F converts.\nfunc F(x *int) *" + gives + " {\n" + first + "\t_ = (*store.T)(unsafe.Pointer(x))\n\treturn nil\n}\n"
}

// withoutF is a file with the imports of that package and these types alone.
func withoutF(types string) string {
	imports, _, _ := strings.Cut(converting("", "int", ""), "// F converts.")
	return imports + types
}

// unsafeShop is a project with that package, which has this code, and with more files or others in the place of its own.
func unsafeShop(app string, more map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":         "module example.com/shop\n\ngo 1.24\n",
		".coupling.toml": "[subdomains]\ncore = ['store/**']\nsupporting = ['app/**']\n",
		"store/s.go":     "package store\n\n// T is a record.\ntype T struct{ N int }\n",
		"app/a.go":       app,
	}
	for name, text := range more {
		files[name] = text
	}
	return files
}

const fiveThatPanic = "type z0 [len([]z0{{}})]int\n\ntype z1 [len([]z1{{}})]int\n\ntype z2 [len([]z2{{}})]int\n\ntype z3 [len([]z3{{}})]int\n\ntype z4 [len([]z4{{}})]int\n\n"

// panicsWithIt is a type on which the checker of Go panics and that has the conversion in itself, so the issue is lost with it.
const panicsWithIt = "type z [len([]z{{}}) + len([1]func(*int) *int{func(x *int) *int { _ = (*store.T)(unsafe.Pointer(x)); return nil }})]int\n"

// notReadWhole are ways to break the code of the package so that it is not read whole, with the start of what is said of each.
var notReadWhole = map[string]struct {
	app  string
	more map[string]string
	says string
}{
	"an error of syntax":                            {converting("", "int", "\ty := := 1\n"), nil, "1 file (app/a.go) could not be read or parsed, "},
	"a type that has the conversion":                {withoutF(panicsWithIt), nil, "1 package (./app) has code whose types could not be checked, "},
	"more such types than are taken out alone":      {withoutF(fiveThatPanic + panicsWithIt), nil, "1 package (./app) has code whose types could not be checked, "},
	"a package clause that is no such":              {strings.Replace(converting("", "int", ""), "package", "packag", 1), nil, "1 file (app/a.go) could not be read or parsed, "},
	"a constraint that does not parse":              {"//go:build linux &&\n\n" + converting("", "int", ""), nil, "1 file (app/a.go) could not be read or parsed, "},
	"an import with another name than the one used": {strings.Replace(converting("", "int", ""), "\"example.com", "st \"example.com", 1), nil, "1 package (./app) has errors of types, "},
	"a file of another package beside it": {
		converting("", "int", ""), map[string]string{"app/b.go": "package other\n"}, "1 directory (app) has files of more than one package, ",
	},
}

const noGatePasses = "; a gate does not pass on code that could not be read whole"

// blocked is what a gate that failed gives as the reasons, one in each line.
func blocked(t *testing.T, args ...string) (reasons, printed string) {
	t.Helper()
	var stdout, stderr strings.Builder
	status := run(args, present, &stdout, &stderr)
	if status != 1 || stderr.Len() > 0 || !strings.Contains(stdout.String(), "❌ FAILED") {
		t.Errorf("golang-coupling %v exited %d, says %q and printed\n%s\nwant 1 and a gate that failed", args, status, stderr.String(), stdout.String())
	}
	for _, title := range []string{"\nBlocking Issues:\n", "\nBlocking Reasons:\n"} {
		if _, after, isThere := strings.Cut(stdout.String(), title); isThere {
			reasons, _, _ = strings.Cut(after, "\n\n")
		}
	}
	return reasons, stdout.String()
}

func TestAGateDoesNotPassOnCodeThatCouldNotBeReadWhole(t *testing.T) {
	t.Parallel()
	if reasons, _ := blocked(t, "--check", projectOf(t, unsafeShop(converting("", "int", ""), nil))); reasons != "  - Grade D is below minimum C" {
		t.Fatalf("the sound code is blocked by\n%s\nwant its grade alone", reasons)
	}
	for name, broken := range notReadWhole {
		root := projectOf(t, unsafeShop(broken.app, broken.more))
		for _, limits := range [][]string{nil, {"--min-grade", "F"}, {"--min-grade", "F", "--max-critical", "9", "--fail-on", "critical"}} {
			reasons, _ := blocked(t, append([]string{"--check", root}, limits...)...)
			if !strings.HasPrefix(reasons, "  - "+broken.says) || !strings.HasSuffix(reasons, noGatePasses) || strings.Contains(reasons, "\n") {
				t.Errorf("%s, with %v: the gate is blocked by\n%s\nwant one reason, that starts with %q and ends with %q", name, limits, reasons, broken.says, noGatePasses)
			}
		}
	}
}

func TestAChangeWhoseCodeCouldNotBeReadWholeFailsTheGateOfAComparison(t *testing.T) {
	t.Parallel()
	for name, broken := range notReadWhole {
		root := repositoryOf(t, unsafeShop("package app\n", nil))
		write(t, filepath.Join(root, "app", "a.go"), converting("", "int", ""))
		if _, printed := blocked(t, "--check", "--baseline", "HEAD", root); !strings.Contains(printed, "\nBlocking New/Worsened Issues:\n  - [High] ") {
			t.Fatalf("the gate of the sound change is\n%s\nwant a new High issue", printed)
		}
		for file, text := range broken.more {
			write(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		write(t, filepath.Join(root, "app", "a.go"), broken.app)

		reasons, _ := blocked(t, "--check", "--baseline", "HEAD", "--fail-on", "critical", root)

		if !strings.HasPrefix(reasons, "  - "+broken.says) || !strings.HasSuffix(reasons, noGatePasses) {
			t.Errorf("%s: the gate is blocked by\n%s\nwant a reason that starts with %q and ends with %q", name, reasons, broken.says, noGatePasses)
		}
	}
}

// failing are the notes of a document that a gate does not pass with, by the names of the fields that lead to them.
func failing(t *testing.T, document string, path ...string) []string {
	t.Helper()
	var at map[string]json.RawMessage
	raw := json.RawMessage(document)
	for _, name := range path {
		if err := json.Unmarshal(raw, &at); err != nil {
			t.Fatal(err)
		}
		raw, at = at[name], nil
	}
	var notes []struct {
		Description string `json:"description"`
		Fails       bool   `json:"fails_check"`
	}
	if err := json.Unmarshal(raw, &notes); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
	var texts []string
	for _, each := range notes {
		if each.Fails {
			texts = append(texts, each.Description)
		}
	}
	return texts
}

func TestEachOutputTellsTheCodeWithWhichNoGatePassesInTheSameWords(t *testing.T) {
	t.Parallel()
	for name, broken := range notReadWhole {
		root := repositoryOf(t, unsafeShop("package app\n", nil))
		for file, text := range broken.more {
			write(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		write(t, filepath.Join(root, "app", "a.go"), broken.app)
		reasons, _ := blocked(t, "--check", root)
		reason := strings.TrimPrefix(reasons, "  - ") + "."

		for _, asks := range []string{"", "--summary", "--ai", "--baseline HEAD", "--hotspots", "--impact ./store"} {
			if printed := succeed(t, append(strings.Fields(asks), root)...); !strings.Contains(printed, reason) {
				t.Errorf("%s: with %q the command printed\n%s\nwant %q", name, asks, printed, reason)
			}
		}
		for _, asks := range []string{"--json", "--json --baseline HEAD", "--json --hotspots"} {
			if got := failing(t, succeed(t, append(strings.Fields(asks), root)...), "analysis_manifest", "notes"); !slices.Equal(got, []string{reason}) {
				t.Errorf("%s: with %q the notes that fail a gate are %q, want %q", name, asks, got, reason)
			}
		}
		if panel := panelDocument(t, root); !strings.Contains(panel, reason) {
			t.Errorf("%s: the panel has\n%.3000s\nwant %q", name, panel, reason)
		}
		for _, asks := range []string{"--agent --changed-since HEAD", "--agent --focus ./store"} {
			got := failing(t, succeed(t, append(strings.Fields(asks), root)...), "not_analyzed", "notes")
			if len(got) != 1 || !strings.HasSuffix(got[0], noGatePasses+".") {
				t.Errorf("%s: with %q the notes that fail a gate are %q, want one that ends with %q", name, asks, got, noGatePasses)
			}
		}
	}
}

// An issue that the code of the revision hides is told as new, as nobody knows that it is old, and the note of the revision says so.
func TestAGateSaysThatAnIssueMayBeOldWhenTheRevisionCouldNotBeReadWhole(t *testing.T) {
	t.Parallel()
	const old = "; an issue that is told as new may then be an old one"
	for name, broken := range notReadWhole {
		root := repositoryOf(t, unsafeShop(broken.app, broken.more))
		for file := range broken.more {
			git(t, root, "rm", "--quiet", file)
		}
		write(t, filepath.Join(root, "app", "a.go"), "package app\n")
		sound := succeed(t, "--check", "--baseline", "HEAD", root)
		write(t, filepath.Join(root, "app", "a.go"), converting("", "int", ""))

		reasons, failed := blocked(t, "--check", "--baseline", "HEAD", root)

		if reasons != "" || !strings.Contains(failed, "\nBlocking New/Worsened Issues:\n  - [High] ") {
			t.Errorf("%s in the revision: the gate is\n%s\nwant it blocked by the new High issue alone", name, failed)
		}
		for asks, printed := range map[string]string{
			"--check --baseline HEAD": failed, "--check --baseline HEAD with no issue": sound,
			"--baseline HEAD": succeed(t, "--baseline", "HEAD", root), "--changed-since HEAD": succeed(t, "--changed-since", "HEAD", root),
		} {
			_, notes, _ := strings.Cut(printed, "\nNotes of ")
			_, note, isThere := strings.Cut(notes, broken.says)
			if note, _, _ = strings.Cut(note, "\n"); !isThere || !strings.HasSuffix(note, old+".") || strings.Contains(printed, noGatePasses) {
				t.Errorf("%s in the revision: with %s the command printed\n%s\nwant a note of the revision that starts with %q and ends with %q", name, asks, printed, broken.says, old)
			}
		}
		if got := failing(t, succeed(t, "--json", "--baseline", "HEAD", root), "diff", "baseline_notes"); len(got) > 0 {
			t.Errorf("%s in the revision: the notes %q of it fail the gate, want none", name, got)
		}
	}
}

const syntaxError = "package app\n\nfunc x( {\n"

// notOfTheAnalysis is what a project may have beside its code without a gate that fails for it.
var notOfTheAnalysis = map[string]map[string]string{
	"nothing more":                       nil,
	"a test that does not parse":         {"app/a_test.go": syntaxError},
	"a file for another system":          {"app/b_windows.go": syntaxError},
	"a file behind a tag":                {"app/b.go": "//go:build extra\n\n" + syntaxError},
	"a program that is only run by hand": {"app/gen.go": "//go:build ignore\n\npackage main\n\nfunc x( {\n"},
	"a file that is left out":            {"app/b.go": syntaxError, ".coupling.toml": calmSubdomains + "\n[analysis]\nexclude = [\"app/b.go\"]\n"},
	"a file below testdata":              {"app/testdata/b.go": syntaxError},
	"a file in a vendor directory":       {"vendor/x/b.go": syntaxError},
	"a file in a hidden directory":       {".cache/b.go": syntaxError},
	"a file in no module":                {"outside/go.mod": "", "outside/b.go": syntaxError},
	"a package outside the project":      {"app/b.go": "package app\n\nimport \"example.org/other\"\n\nvar X = other.Y.Z\n"},
	"a cycle of imports":                 {"store/b.go": "package store\n\nimport \"example.com/shop/app\"\n\nvar _ = app.Of\n"},
}

const usesTheStore = "package app\n\nimport \"example.com/shop/store\"\n\n// Of is one.\nfunc Of() store.T { return store.T{} }\n"

func TestWhatIsNoCodeOfTheAnalysisStopsNoGate(t *testing.T) {
	t.Parallel()
	for name, more := range notOfTheAnalysis {
		if printed := succeed(t, "--check", projectOf(t, unsafeShop(usesTheStore, more))); !strings.Contains(printed, "✅ PASSED") || strings.Contains(printed, noGatePasses) {
			t.Errorf("with %s the gate is\n%s\nwant one that passes, and no note with %q", name, printed, noGatePasses)
		}
	}
	absent := map[string]string{"app/b.go": "package app\n\nimport \"example.com/shop/gen\"\n\nvar X = gen.Y\n"}
	if printed := succeed(t, "--check", projectOf(t, unsafeShop(usesTheStore, absent))); !strings.Contains(printed, "✅ PASSED") || strings.Contains(printed, noGatePasses) {
		t.Errorf("with a package that is not there the gate is\n%s\nwant one that passes, and no note with %q", printed, noGatePasses)
	}
}

const calmSubdomains = "[subdomains]\ncore = ['store/**']\nsupporting = ['app/**', 'base/**', 'user*/**']\n"

// calmShop is unsafeShop with 12 packages more that use one that is not expected to change: enough for an A where nothing else is found.
func calmShop(app string, more map[string]string) map[string]string {
	files := unsafeShop(app, map[string]string{".coupling.toml": calmSubdomains, "base/b.go": "package base\n\n// T is a record.\ntype T struct{ N int }\n"})
	for i := range 12 {
		name := fmt.Sprintf("user%d", i)
		files[name+"/u.go"] = "package " + name + "\n\nimport \"example.com/shop/base\"\n\n// F takes one.\nfunc F(base.T) {}\n"
	}
	for name, text := range more {
		files[name] = text
	}
	return files
}

// heldAtB are how the reason of the grade tells each of notReadWhole, by its key there.
var heldAtB = map[string]string{
	"an error of syntax":                            "1 file(s) could not be read or parsed",
	"a type that has the conversion":                "1 package(s) have code whose types could not be checked",
	"more such types than are taken out alone":      "1 package(s) have code whose types could not be checked",
	"a package clause that is no such":              "1 file(s) could not be read or parsed",
	"a constraint that does not parse":              "1 file(s) could not be read or parsed",
	"an import with another name than the one used": "1 package(s) have errors of types",
	"a file of another package beside it":           "1 directory(ies) have files of more than one package",
}

func TestCodeThatCouldNotBeReadWholeGivesABAtBestInEveryOutput(t *testing.T) {
	t.Parallel()
	const capped = ": too little data to certify balance; grade capped at B."
	if printed := succeed(t, "--summary", projectOf(t, calmShop("package app\n", nil))); !strings.Contains(printed, "\nGrade: A ") {
		t.Fatalf("the summary of the sound project is\n%s\nwant an A", printed)
	}
	for name, broken := range notReadWhole {
		reason := heldAtB[name] + capped
		root := repositoryOf(t, calmShop("package app\n", nil))
		for file, text := range broken.more {
			write(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		write(t, filepath.Join(root, "app", "a.go"), broken.app)

		for asks, grade := range map[string]string{
			"": "**Health Grade**: 🟢 B (", "--summary": "\nGrade: B ", "--ai": "\nGrade: B ", "--json": `"health_grade": "B"`, "--json --baseline HEAD": `"health_grade": "B"`,
		} {
			if printed := succeed(t, append(strings.Fields(asks), root)...); !strings.Contains(printed, reason) || !strings.Contains(printed, grade) {
				t.Errorf("%s: with %q the command printed\n%s\nwant %q and %q", name, asks, printed, grade, reason)
			}
		}
		if panel := panelDocument(t, root); !strings.Contains(panel, reason) || !strings.Contains(panel, `"health_grade":"B"`) {
			t.Errorf("%s: the panel has\n%.3000s\nwant a B, and %q", name, panel, reason)
		}
		if printed := succeed(t, "--agent", "--changed-since", "HEAD", root); !strings.Contains(printed, `"grade_change": {"baseline": "A", "current": "B"}`) {
			t.Errorf("%s: the document for an agent is\n%s\nwant a grade that goes from A to B", name, printed)
		}
		if printed := succeed(t, "--baseline", "HEAD", root); !strings.Contains(printed, "A -> B") {
			t.Errorf("%s: the comparison is\n%s\nwant a grade that goes from A to B", name, printed)
		}
		if reasons, printed := blocked(t, "--check", "--min-grade", "A", root); !strings.Contains(reasons, "Grade B is below minimum A") || !strings.Contains(printed, reason) {
			t.Errorf("%s: the gate that asks for an A is\n%s\nwant a B, and %q", name, printed, reason)
		}
		git(t, root, "add", ".")
		git(t, root, "commit", "--quiet", "--message", "broken")
		if printed := succeed(t, "--history=1", root); !strings.Contains(printed, "  B*  ") || !strings.Contains(printed, ", or with code that could not be read whole, it is a B at best, ") {
			t.Errorf("%s: the history is\n%s\nwant a B that is held there, and why", name, printed)
		}
	}
}

func TestWhatIsNoCodeOfTheAnalysisHoldsNoGrade(t *testing.T) {
	t.Parallel()
	for name, more := range notOfTheAnalysis {
		if printed := succeed(t, "--summary", projectOf(t, calmShop(usesTheStore, more))); !strings.Contains(printed, "\nGrade: A ") {
			t.Errorf("with %s the summary is\n%s\nwant an A", name, printed)
		}
	}
}

// A point of a history is a commit that is there already, and no gate is about it.
func TestAHistorySaysNothingOfAGateOnCodeThatCouldNotBeReadWhole(t *testing.T) {
	t.Parallel()
	for name, broken := range notReadWhole {
		root := repositoryOf(t, unsafeShop(broken.app, broken.more))
		for _, asks := range []string{"--history", "--history --json"} {
			printed := succeed(t, append(strings.Fields(asks), root)...)
			if !strings.Contains(printed, broken.says) || strings.Contains(printed, "gate") || strings.Contains(printed, "fails_check") || strings.Contains(printed, "told as new") {
				t.Errorf("%s: with %s the command printed\n%s\nwant %q and nothing of a gate", name, asks, printed, broken.says)
			}
		}
	}
}
