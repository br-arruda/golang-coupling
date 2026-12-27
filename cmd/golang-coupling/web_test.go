package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/nametest"
)

func TestThePanelIsServedAtThePortUntilTheCommandIsEnded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no signal that a program sends to another")
	}
	binary, root := built(t), projectOf(t, shop)
	before := filesOf(t, root)
	for signal, code := range map[syscall.Signal]int{
		syscall.SIGHUP: 129, syscall.SIGINT: 130, syscall.SIGQUIT: 131, syscall.SIGABRT: 134, syscall.SIGTERM: 143,
	} {
		served := serving(t, exec.Command(binary, "--web", "--no-open", "--port", freePort(t), root))

		if page := served.get(t, "/"); !strings.HasPrefix(page, "<!DOCTYPE html>") {
			t.Errorf("the panel starts with\n%s\nwant a page", page)
		}
		if status, said := served.end(t, signal); status != code || said != "" {
			t.Errorf("a command that got %v exited %d and said %q, want %d and nothing", signal, status, said, code)
		}
	}
	if after := filesOf(t, root); !reflect.DeepEqual(after, before) {
		t.Errorf("the analyzed directory has %v, and it had %v", after, before)
	}
}

// As nohup starts a command.
func TestThePanelStaysWhenTheTerminalClosesIfItWasStartedToPassOverThat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no signal that a program sends to another")
	}
	served := serving(t, exec.Command("sh", "-c", `trap "" HUP; exec "$0" "$@"`, built(t), "--web", "--no-open", "--port", freePort(t), projectOf(t, shop)))

	if err := served.command.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}

	time.Sleep(100 * time.Millisecond) // it would have ended by now
	if page := served.get(t, "/"); page == "" {
		t.Error("the panel is empty")
	}
	if status, said := served.end(t, syscall.SIGTERM); status != 143 || said != "" {
		t.Errorf("the command exited %d and said %q, want 143 and nothing", status, said)
	}
}

func TestThePanelTellsWhatTheDocumentTellsForTheSameFlags(t *testing.T) {
	t.Parallel()
	root := projectOf(t, shop)
	stable := filepath.Join(root, "stable.toml")
	write(t, stable, "[subdomains]\ngeneric = ['**']\n")
	binary := built(t)
	for _, flags := range [][]string{
		{"--no-git"}, {"--config", stable}, {"--no-git", "--max-dependents", "1", "--max-deps", "1"}, {"--git-months", "2"},
	} {
		printed, err := exec.Command(binary, append(flags, "--json", root)...).Output()
		if err != nil {
			t.Fatal(err)
		}
		served := serving(t, exec.Command(binary, append(flags, "--web", "--no-open", "--port", freePort(t), root)...))

		want, got := fieldsOf(t, string(printed)), fieldsOf(t, served.get(t, "/api/panel"))

		for _, field := range []string{"id", "issue_type", "severity", "description", "suggestion", "counts_for_grade"} {
			if told, wanted := ofEach(got["issues"], field), ofEach(want["issues"], field); len(wanted) == 0 || !reflect.DeepEqual(told, wanted) {
				t.Errorf("with %v the issues of the panel have as %s\n%v\nand those of the document have\n%v", flags, field, told, wanted)
			}
		}
		for _, name := range []string{"summary", "grade_rationale", "analysis_manifest", "analyzer_version"} {
			if got[name] == nil || !reflect.DeepEqual(got[name], want[name]) {
				t.Errorf("with %v the panel has as %s\n%v\nand the document has\n%v", flags, name, got[name], want[name])
			}
		}
	}
}

// The graph is made of the document, so what it names has to be there under the same names.
func TestTheGraphHasEachCouplingOfTheDocumentWithItsIssue(t *testing.T) {
	served := serving(t, exec.Command(built(t), "--web", "--no-open", "--port", freePort(t), "--no-git", projectOf(t, shop)))
	document, graph := fieldsOf(t, served.get(t, "/api/panel")), fieldsOf(t, served.get(t, "/api/graph?modules=shown"))

	couplings, _ := graph["couplings"].([]any)
	if all, _ := document["couplings"].([]any); len(all) == 0 || len(couplings) != len(all) {
		t.Fatalf("the graph has %d couplings, and the document %d", len(couplings), len(all))
	}
	for _, field := range []string{"strength", "distance", "classification", "score", "references"} {
		if got, want := ofEach(graph["couplings"], field), ofEach(document["couplings"], field); !reflect.DeepEqual(got, want) {
			t.Errorf("the couplings of the graph have as %s\n%v\nand those of the document have\n%v", field, got, want)
		}
	}
	issues := 0
	for _, each := range ofEach(graph["couplings"], "issue") {
		told, has := each.(map[string]any)
		if !has {
			continue
		}
		issues++
		if told["id"] == "" || told["kind"] != "Global Complexity" || told["severity"] == "" {
			t.Errorf("a coupling has the issue %v, want its id, its kind and its severity", told)
		}
	}
	if issues == 0 {
		t.Error("no coupling has an issue")
	}
}

// Each package is asked for by the path that the panel names it by, which has to mean that package alone.
func TestThePanelGivesWhoDependsOnAPackageDirectlyInTheOrderThatIsAsked(t *testing.T) {
	served := serving(t, exec.Command(built(t), "--web", "--no-open", "--port", freePort(t), "--no-git", projectOf(t, chain)))
	for order, address := range map[any]string{nil: "/api/impact?package=internal/rates", "strongest": "/api/impact?package=internal/rates&order=strongest"} {
		if got := fieldsOf(t, served.get(t, address))["order"]; got != order {
			t.Errorf("%s has the order %v, want %v", address, got, order)
		}
	}
}

func TestThePanelReachesFromEachPackageWhatTheImpactPrints(t *testing.T) {
	root := projectOf(t, chain)
	served := serving(t, exec.Command(built(t), "--web", "--no-open", "--port", freePort(t), "--no-git", root))
	for _, path := range ofEach(fieldsOf(t, served.get(t, "/api/panel"))["packages"], "path") {
		for _, limit := range []string{"", "1", "2"} {
			args, address := []string{"--no-git", "--json", "--impact", path.(string)}, "/api/impact?package="+url.QueryEscape(path.(string))
			if limit != "" {
				args, address = append(args, "--max-depth", limit), address+"&max-depth="+limit
			}
			printed := fieldsOf(t, succeed(t, append(args, root)...))
			var told struct {
				Nodes     []struct{ Path string }
				Reached   []struct{ Path []int }
				Total     float64
				Truncated bool
			}
			if err := json.Unmarshal([]byte(served.get(t, address)), &told); err != nil {
				t.Fatal(err)
			}
			var got, want []string
			for _, each := range told.Reached {
				names := ""
				for _, node := range each.Path {
					names += " example.com/shop/" + told.Nodes[node].Path
				}
				got = append(got, names)
			}
			cascading := printed["cascading_impact"].(map[string]any)
			for _, each := range ofEach(cascading["paths"], "path") {
				names := ""
				for _, name := range each.([]any) {
					names += " " + name.(string)
				}
				want = append(want, names)
			}
			if !reflect.DeepEqual(got, want) || told.Total != cascading["total_affected"] || told.Truncated != cascading["truncated"] {
				t.Errorf("%s: the panel reaches\n%q\n(%v, cut: %t)\nand --impact\n%q\n(%v, cut: %v)",
					address, got, told.Total, told.Truncated, want, cascading["total_affected"], cascading["truncated"])
			}
		}
	}
}

// The address of a package that has a "\" is the name of the one that has it twice.
func TestEachPackageOfThePanelHasItsOwnImpactWhateverItsNameIs(t *testing.T) {
	files := maps.Clone(chain)
	for i, name := range nametest.Taken(t, "a b", `a\b`, `a\\b`, "x\xff", "x\xfe", `x\xff`, "`c`", "d|e", "zero\u200bw") {
		files[name+"/a.go"] = fmt.Sprintf("package odd%d\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Reset() { rates.Current = 0 }\n", i)
	}
	served := serving(t, exec.Command(built(t), "--web", "--no-open", "--port", freePort(t), "--no-git", projectOf(t, files)))
	packages := fieldsOf(t, served.get(t, "/api/panel"))["packages"]
	names, reached := ofEach(packages, "name"), map[any]bool{}
	for _, each := range ofEach(fieldsOf(t, served.get(t, "/api/impact?package=internal/rates"))["nodes"], "path") {
		reached[each] = true
	}
	for i, path := range ofEach(packages, "path") {
		told := fieldsOf(t, served.get(t, "/api/impact?package="+url.QueryEscape(path.(string))))
		changed := told["nodes"].([]any)[int(told["package"].(float64))].(map[string]any)
		if changed["path"] != path || changed["name"] != names[i] || !reached[path] {
			t.Errorf("the impact of %q is of %v, want %v, which a change of ./internal/rates reaches (%t)", path, changed, names[i], reached[path])
		}
	}
	if len(names) != len(files)-1 {
		t.Errorf("the panel has %d packages, want %d", len(names), len(files)-1)
	}
}

func TestThePanelTakesForAnImpactAnyNameThatTheCommandTakes(t *testing.T) {
	files := maps.Clone(chain)
	files["lib/web/web.go"] = "package web\n"
	files["internal/kit/kit.go"] = "package kit\n\nimport \"testing\"\n\nfunc Open(t *testing.T) {}\n"
	served := serving(t, exec.Command(built(t), "--web", "--no-open", "--port", freePort(t), "--no-git", projectOf(t, files)))
	want := served.get(t, "/api/impact?package=internal/rates")
	for _, name := range []string{"rates", "./internal/rates", "example.com/shop/internal/rates"} {
		if got := served.get(t, "/api/impact?package="+url.QueryEscape(name)); got != want {
			t.Errorf("the impact of %s is\n%s\nwant that of internal/rates\n%s", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"web": `{"why":"The name \"web\" fits 2 packages. `, "rate": `{"why":"No package of the project has the name \"rate\".`,
		"kit": `{"why":"The name \"kit\" is that of test support (./internal/kit): `,
	} {
		answer, err := http.Get(strings.TrimSuffix(served.address, "/") + "/api/impact?package=" + name)
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(answer.Body)
		_ = answer.Body.Close()
		if err != nil || answer.StatusCode != http.StatusNotFound || !strings.HasPrefix(string(text), want) {
			t.Errorf("%s is answered %d and\n%s\n(error %v), want 404 and\n%s", name, answer.StatusCode, text, err, want)
		}
	}
}

// The rule of the ranking is written in the help and in the panel.
func TestThePanelSaysOfTheRankingWhatTheHelpSays(t *testing.T) {
	served := serving(t, exec.Command(built(t), "--web", "--no-open", "--port", freePort(t), "--no-git", projectOf(t, shop)))
	var document struct {
		Start struct {
			Ranking  struct{ Order string }
			Together struct {
				Notes  []string
				Remedy string
			} `json:"changed_together"`
		}
	}
	if err := json.Unmarshal([]byte(served.get(t, "/api/panel")), &document); err != nil {
		t.Fatal(err)
	}
	help, err := exec.Command(built(t), "--help").Output()
	if err != nil {
		t.Fatal(err)
	}

	order, isFirst := strings.CutPrefix(document.Start.Ranking.Order, "First come ")
	order, _, _ = strings.Cut(order, ".")

	if !isFirst || !strings.Contains(strings.Join(strings.Fields(string(help)), " "), order+" (default:") {
		t.Errorf("the panel says %q of the ranking, want the words of the help\n%s", document.Start.Ranking.Order, help)
	}
	if together := document.Start.Together; len(together.Notes) != 1 || !strings.Contains(together.Remedy, "without `--no-git`") {
		t.Errorf("the panel says of the history %+v, want why there is none and what to do", together)
	}
}

// The panel is given neither --all nor --blind-spots, as it shows what both ask for.
func TestTheReportOfThePanelIsTheWholeOneThatTheCommandPrints(t *testing.T) {
	const pairs = 11 // one more than the report shows when not all are asked for
	root := shopWithPairs(t, pairs)
	for _, flags := range [][]string{{"--git-months", "600"}, {"--no-git"}, {"--no-git", "--max-dependents", "1", "--max-deps", "1"}} {
		printed, err := exec.Command(built(t), append(flags, "--all", "--blind-spots", root)...).Output()
		if err != nil {
			t.Fatal(err)
		}
		served := serving(t, exec.Command(built(t), append(flags, "--web", "--no-open", "--port", freePort(t), root)...))

		var document reportOfPanel
		if err := json.Unmarshal([]byte(served.get(t, "/api/report")), &document); err != nil {
			t.Fatal(err)
		}
		told := document.String()

		if got, want := wordsOfReport(told), wordsOfReport(string(printed)); !reflect.DeepEqual(got, want) {
			t.Errorf("with %v the words of the report of the panel are\n%q\nand those of the command\n%q", flags, got, want)
		}
		if of := fmt.Sprintf("%d of %d pairs of files", pairs, pairs); flags[0] != "--no-git" && !strings.Contains(told, of) {
			t.Errorf("with %v the report of the panel is\n%s\nwant in it %q", flags, told, of)
		}
		for _, cut := range []string{"--all", "--blind-spots"} {
			if strings.Contains(told, cut) {
				t.Errorf("with %v the report of the panel sends the person to %s, which the panel does not take", flags, cut)
			}
		}
		wantPages(t, document, served.get(t, "/api/panel"))
	}
}

// reportOfPanel has the texts of the document, in their order.
type reportOfPanel struct {
	Title    string
	Blocks   []blockOfReport
	Sections []struct {
		Title  string
		Blocks []blockOfReport
	}
}

type blockOfReport struct {
	Text  textOfReport
	Items []struct {
		Text  textOfReport
		Items []struct{ Text textOfReport }
	}
	Header []string
	Rows   [][]textOfReport
}

type textOfReport []struct{ Text, Package, Issue string }

// wantPages asks that the panel has each package and each issue that its report leads to, and that the report leads to each of the issues.
func wantPages(t *testing.T, report reportOfPanel, panel string) {
	t.Helper()
	var has struct {
		Packages []struct{ Path, Name string }
		Issues   []struct{ ID string }
	}
	if err := json.Unmarshal([]byte(panel), &has); err != nil {
		t.Fatal(err)
	}
	names, issues, ledTo := map[string]string{}, map[string]bool{}, map[string]bool{}
	for _, pkg := range has.Packages {
		names[pkg.Path] = pkg.Name
	}
	for _, issue := range has.Issues {
		issues[issue.ID] = true
	}
	for _, text := range report.texts() {
		for _, each := range text {
			if each.Package != "" && names[each.Package] != each.Text {
				t.Errorf("%q leads to the package %q, which the panel calls %q", each.Text, each.Package, names[each.Package])
			}
			if each.Issue != "" {
				ledTo[each.Issue] = true
			}
		}
	}
	if len(issues) == 0 || !reflect.DeepEqual(ledTo, issues) {
		t.Errorf("the report leads to the issues %v, want all those of the panel, %v", ledTo, issues)
	}
}

// texts are those of the blocks, but for the headers.
func (r reportOfPanel) texts() []textOfReport {
	blocks := slices.Clone(r.Blocks)
	for _, section := range r.Sections {
		blocks = append(blocks, section.Blocks...)
	}
	var all []textOfReport
	for _, block := range blocks {
		all = append(all, block.Text)
		for _, item := range block.Items {
			all = append(all, item.Text)
			for _, below := range item.Items {
				all = append(all, below.Text)
			}
		}
		all = append(all, slices.Concat(block.Rows...)...)
	}
	return all
}

func (t textOfReport) String() string {
	var text strings.Builder
	for _, each := range t {
		text.WriteString(each.Text)
	}
	return text.String() + "\n"
}

func (r reportOfPanel) String() string {
	var text strings.Builder
	write := func(blocks []blockOfReport) {
		for _, block := range blocks {
			text.WriteString(block.Text.String())
			for _, item := range block.Items {
				text.WriteString(item.Text.String())
				for _, below := range item.Items {
					text.WriteString(below.Text.String())
				}
			}
			text.WriteString(strings.Join(block.Header, " ") + "\n")
			for _, cell := range slices.Concat(block.Rows...) {
				text.WriteString(cell.String())
			}
		}
	}
	text.WriteString(r.Title + "\n")
	write(r.Blocks)
	for _, section := range r.Sections {
		text.WriteString(section.Title + "\n")
		write(section.Blocks)
	}
	return text.String()
}

// wordsOfReport leaves out the marks of Markdown.
func wordsOfReport(text string) []string {
	words := strings.Fields(strings.NewReplacer("**", "", "`", "", "|", " ", `\`, "").Replace(text))
	return slices.DeleteFunc(words, func(word string) bool { return strings.Trim(word, "-#>") == "" })
}

// What a package says of its volatility rests on numbers that only the reading of the history knows.
func TestThePanelSaysHowFarBackAndHowWideTheHistoryWasRead(t *testing.T) {
	served := serving(t, exec.Command(built(t), "--git-months", "600", "--web", "--no-open", "--port", freePort(t), changingShop(t)))

	text := served.get(t, "/api/panel")

	for _, want := range []string{"the last 600 months", "Commits that changed more than 8 packages are left out"} {
		if !strings.Contains(text, want) {
			t.Errorf("the document of the panel is\n%s\nwant in it %q", text, want)
		}
	}
}

func ofEach(list any, field string) []any {
	var values []any
	for _, each := range list.([]any) {
		values = append(values, each.(map[string]any)[field])
	}
	return values
}

// evidence is a place that an issue of the panel names.
type evidence struct {
	File string
	Line int
}

// asked is the path of the request for the lines around the place.
func (e evidence) asked() string {
	return fmt.Sprintf("/api/lines?file=%s&line=%d", url.QueryEscape(e.File), e.Line)
}

// placesIn are those of each issue, at least one.
func placesIn(t *testing.T, served served) (places []evidence) {
	t.Helper()
	var document struct {
		Issues []struct{ Evidence []evidence }
	}
	if err := json.Unmarshal([]byte(served.get(t, "/api/panel")), &document); err != nil {
		t.Fatal(err)
	}
	for _, issue := range document.Issues {
		places = append(places, issue.Evidence...)
	}
	if len(places) == 0 {
		t.Fatal("no issue has a place to look at")
	}
	return places
}

// Each place that an evidence names is given, from the directory that the person named, through a link or not. What git
// ignores, what the configuration excludes and the rest of the project are not.
func TestThePanelGivesTheLinesOfItsEvidenceAndNoOther(t *testing.T) {
	root := projectOf(t, shop)
	write(t, filepath.Join(root, ".gitignore"), "ignored/\n")
	write(t, filepath.Join(root, "ignored", "keys.go"), "package keys\n\nconst Secret = 1\n")
	write(t, filepath.Join(root, "excluded", "keys.go"), "package keys\n\nconst Secret = 1\n")
	write(t, filepath.Join(root, ".coupling.toml"), "[analysis]\nexclude = ['excluded/**']\n")
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(root, linked); err != nil {
		t.Skipf("this system makes no link: %v", err)
	}
	served := serving(t, exec.Command(built(t), "--no-git", "--max-dependents", "1", "--max-deps", "1", "--web", "--no-open", "--port", freePort(t), linked))
	places := placesIn(t, served)
	for _, each := range places {
		text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(each.File)))
		if err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(strings.Split(string(text), "\n")[each.Line-1])
		got := served.get(t, each.asked())
		if line := fmt.Sprintf(`{"number":%d,"text":%s}`, each.Line, want); !strings.Contains(got, line) || !strings.Contains(got, `"changed":false`) {
			t.Errorf("the lines around %s:%d are\n%s\nwant in them %s", each.File, each.Line, got, line)
		}
	}
	above := filepath.Join(t.TempDir(), "above")
	if err := os.Symlink(filepath.Dir(root), above); err != nil {
		t.Fatal(err)
	}
	below := serving(t, exec.Command(built(t), "--no-git", "--max-dependents", "1", "--max-deps", "1", "--web", "--no-open", "--port", freePort(t), filepath.Join(above, filepath.Base(root))))
	below.get(t, places[0].asked()) // given below a link too
	for _, file := range []string{"ignored/keys.go", "excluded/keys.go", ".coupling.toml", ".gitignore", "go.mod"} {
		answer, err := http.Get(served.address + "api/lines?line=1&file=" + url.QueryEscape(file))
		if err != nil {
			t.Fatal(err)
		}
		_ = answer.Body.Close()
		if answer.StatusCode != http.StatusNotFound {
			t.Errorf("%s answers %d, want 404", file, answer.StatusCode)
		}
	}
}

func TestAPortInUseIsToldWithHowToChooseAnother(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	var stdout, stderr strings.Builder

	status := run([]string{"--web", "--no-open", "--port", port, projectOf(t, shop)}, present, &stdout, &stderr)

	said := stderr.String()
	if status != 1 || stdout.Len() != 0 || strings.Count(said, "\n") != 1 ||
		!strings.HasPrefix(said, "golang-coupling: the port "+port+" cannot be used: ") || !strings.HasSuffix(said, "; choose another with --port\n") {
		t.Errorf("the command exited %d and printed %q, error output %q; want 1, nothing and how to choose a port", status, stdout.String(), said)
	}
}

func TestAPathThatCannotBeAnalyzedHasNoPanel(t *testing.T) {
	var stdout, stderr strings.Builder

	status := run([]string{"--web", "--no-open", "--port", freePort(t), filepath.Join(t.TempDir(), "none")}, present, &stdout, &stderr)

	if status != 1 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "golang-coupling: the path does not exist: ") {
		t.Errorf("the command exited %d and printed %q, error output %q; want 1, nothing and the reason", status, stdout.String(), stderr.String())
	}
}

// A path that is wrong is for the person to correct first, and what is told of it does not depend on what the machine has
// at the port: here the default one is taken for the whole test.
func TestAPathThatIsWrongIsToldWhateverHasThePort(t *testing.T) {
	holdDefaultPort(t)
	root := t.TempDir()
	write(t, filepath.Join(root, "shop", "go.mod"), "module example.com/shop\n\ngo 1.24\n")
	write(t, filepath.Join(root, "shop", "s.go"), "package shop\n")
	t.Chdir(root)
	tests := []struct{ typed, says string }{
		{"missing", "the path does not exist: missing"},
		{"shop/s.go", "the path is a file, not a directory: shop/s.go"},
	}
	if runtime.GOOS != "windows" { // which makes the text of a path shorter before it looks for anything
		tests = append(tests, []struct{ typed, says string }{
			{"missing/../shop", "the path does not exist: missing/../shop"},
			{"shop/missing/../../shop", "the path does not exist: shop/missing/../../shop"},
			{"shop/s.go/../../shop", "the path cannot be read: shop/s.go/../../shop"},
		}...)
		if err := os.Symlink("nowhere", filepath.Join(root, "dangling")); err == nil {
			tests = append(tests, struct{ typed, says string }{"dangling/../shop", "the path does not exist: dangling/../shop"})
		}
	}
	for _, test := range tests {
		var stdout, stderr strings.Builder

		status := run([]string{"--web", "--no-open", test.typed}, present, &stdout, &stderr)

		if said := stderr.String(); status != 1 || stdout.Len() != 0 || !strings.HasPrefix(said, "golang-coupling: "+test.says) {
			t.Errorf("of %s the command exits %d, prints %q and says %q, want 1 and %q", test.typed, status, stdout.String(), said, test.says)
		}
	}
}

// The port is asked for only once the path is a directory: a project that is there still is told of a port that is taken.
func TestTheDefaultPortInUseIsToldOfAProjectThatIsThere(t *testing.T) {
	holdDefaultPort(t)
	var stdout, stderr strings.Builder

	status := run([]string{"--web", "--no-open", "--no-git", projectOf(t, shop)}, present, &stdout, &stderr)

	if said := stderr.String(); status != 1 || stdout.Len() != 0 || !strings.HasPrefix(said, "golang-coupling: the port 3000 cannot be used: ") {
		t.Errorf("the command exited %d and printed %q, error output %q; want 1, nothing and that the port cannot be used", status, stdout.String(), said)
	}
}

// holdDefaultPort leaves the default port of the panel taken until the test ends: by the test, or by the program of the
// machine that already has it.
func holdDefaultPort(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", defaultPort))
	if errors.Is(err, syscall.EADDRINUSE) {
		return
	}
	if err != nil {
		t.Skipf("this system does not let the tests listen on the port %d: %v", defaultPort, err)
	}
	t.Cleanup(func() { _ = listener.Close() })
}

func TestTheBrowserIsOpenedAtTheAddressOfThePanel(t *testing.T) {
	opened := filepath.Join(t.TempDir(), "opened")
	served := serving(t, withOpener(t, fmt.Sprintf("echo \"$@\" > '%[1]s.new' && /bin/mv '%[1]s.new' '%[1]s'", opened)))

	waitFor(t, opened, served.saidWrong)
	if text, err := os.ReadFile(opened); err != nil || string(text) != served.address+"\n" {
		t.Errorf("the browser was opened at %q (error %v), want %s", text, err, served.address)
	}
	if status, said := served.end(t, syscall.SIGTERM); status != 143 || said != "" {
		t.Errorf("the command exited %d and said %q, want 143 and nothing", status, said)
	}
}

func TestABrowserThatDoesNotOpenIsToldInALineAndStopsNothing(t *testing.T) {
	for name, script := range map[string]string{"it fails": "exit 3", "there is none": ""} {
		t.Run(name, func(t *testing.T) {
			served := serving(t, withOpener(t, script))

			said := served.waitForError()

			if !strings.HasPrefix(said, "golang-coupling: the browser was not opened: ") || !strings.HasSuffix(said, "; open the address yourself\n") ||
				strings.Count(said, "\n") != 1 {
				t.Errorf("the command said %q, want a line that says so", said)
			}
			if page := served.get(t, "/"); page == "" {
				t.Error("the panel is empty")
			}
		})
	}
}

// Ctrl+C in a terminal goes to every program of its group, and the browser may be one that the command started.
func TestTheBrowserIsNotOfTheGroupThatTheTerminalEnds(t *testing.T) {
	if _, err := os.Stat("/bin/ps"); runtime.GOOS != "windows" && errors.Is(err, fs.ErrNotExist) {
		t.Skip("there is no /bin/ps, which tells the group of a program")
	}
	groups := filepath.Join(t.TempDir(), "groups")
	served := serving(t, withOpener(t, fmt.Sprintf("/bin/ps -o pgid= -p $$,$PPID > '%[1]s.new' && /bin/mv '%[1]s.new' '%[1]s'", groups)))

	waitFor(t, groups, served.saidWrong)

	text, err := os.ReadFile(groups)
	if found := strings.Fields(string(text)); err != nil || len(found) != 2 || found[0] == found[1] {
		t.Errorf("the groups of the command and of the browser are %q (error %v), want two", found, err)
	}
}

func TestEachSystemOpensAnAddressInItsOwnWay(t *testing.T) {
	const at = "http://127.0.0.1:3000/"
	for system, want := range map[string]string{
		"linux": "xdg-open " + at, "freebsd": "xdg-open " + at, "darwin": "open " + at, "windows": "rundll32 url.dll,FileProtocolHandler " + at,
	} {
		if got := strings.Join(opener(system, at), " "); got != want {
			t.Errorf("on %s the browser is opened by %q, want %q", system, got, want)
		}
	}
}

// withOpener is a command that may open the browser, by this script. No other program is found, and none at all when the
// script is empty.
func withOpener(t *testing.T, script string) *exec.Cmd {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the browser of these tests is a script of sh")
	}
	tools := t.TempDir()
	if script != "" {
		if err := os.WriteFile(filepath.Join(tools, opener(runtime.GOOS, "")[0]), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command(built(t), "--web", "--no-git", "--port", freePort(t), projectOf(t, shop))
	command.Env = append(os.Environ(), "PATH="+tools)
	return command
}

func freePort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	return port
}

// served is a command that serves the panel.
type served struct {
	command *exec.Cmd
	address string
	errors  string // the file of its error output
}

// serving starts the command, which has to print the address of the panel and how to end it, and ends it with the test.
func serving(t *testing.T, command *exec.Cmd) served {
	t.Helper()
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	said, err := os.Create(filepath.Join(t.TempDir(), "errors"))
	if err != nil {
		t.Fatal(err)
	}
	command.Stderr = said
	// These tests may have been told to pass over a signal, as nohup tells them, and would pass that on to the command: what
	// they hear while they start it, it does not get.
	heard := make(chan os.Signal, 1)
	signal.Notify(heard, endingSignals...)
	err = command.Start()
	signal.Stop(heard)
	if err := errors.Join(err, said.Close()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
	})
	lines := bufio.NewReader(output)
	first, _ := lines.ReadString('\n')
	second, _ := lines.ReadString('\n')
	address, isTold := strings.CutPrefix(strings.TrimSpace(first), "The panel is at ")
	port := ""
	for i, each := range command.Args {
		if each == "--port" {
			port = command.Args[i+1]
		}
	}
	if !isTold || address != "http://127.0.0.1:"+port+"/" || second != "Press Ctrl+C to end it.\n" {
		text, _ := os.ReadFile(said.Name())
		t.Fatalf("%v printed\n%s%s\nand said %q; want the address of the panel and how to end it", command.Args, first, second, text)
	}
	return served{command, address, said.Name()}
}

func (s served) get(t *testing.T, path string) string {
	t.Helper()
	answer, err := http.Get(strings.TrimSuffix(s.address, "/") + path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = answer.Body.Close() }()
	text, err := io.ReadAll(answer.Body)
	if err != nil || answer.StatusCode != http.StatusOK {
		t.Fatalf("%s answers %d (error %v)", path, answer.StatusCode, err)
	}
	return string(text)
}

// end sends this signal, and gives the exit code and the error output. A command that does not end is killed after a while, and
// its exit code is then -1.
func (s served) end(t *testing.T, sent os.Signal) (int, string) {
	t.Helper()
	err := s.command.Process.Signal(sent)
	late := time.AfterFunc(time.Minute, func() { _ = s.command.Process.Kill() })
	state, waited := s.command.Process.Wait()
	late.Stop()
	said, unread := os.ReadFile(s.errors)
	if err := errors.Join(err, waited, unread); err != nil {
		t.Fatal(err)
	}
	return state.ExitCode(), string(said)
}

// waitForError waits until the command says something in the error output, for as long as the tests may take.
func (s served) waitForError() string {
	for {
		if said := s.saidWrong(); said != "" {
			return said
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// saidWrong is the error output, and empty until its line has an end. The command says there that the browser was not opened.
func (s served) saidWrong() string {
	if said, err := os.ReadFile(s.errors); err == nil && strings.HasSuffix(string(said), "\n") {
		return string(said)
	}
	return ""
}

func filesOf(t *testing.T, root string) map[string]time.Time {
	t.Helper()
	files := map[string]time.Time{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err == nil {
			files[path] = info.ModTime()
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func fieldsOf(t *testing.T, document string) map[string]any {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(document), &fields); err != nil {
		t.Fatalf("%v in\n%s", err, document)
	}
	return fields
}
