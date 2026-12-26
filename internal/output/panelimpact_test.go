package output

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/nametest"
)

func panelImpactIn(t *testing.T, impact PanelImpact) panelImpactDocument {
	t.Helper()
	var told panelImpactDocument
	if err := json.Unmarshal([]byte(written(t, impact)), &told); err != nil {
		t.Fatal(err)
	}
	return told
}

// told has a line for each package of a group: its steps, its path from the one that changes, and what the list says of it.
func (d panelImpactDocument) told(group int) string {
	var lines []string
	for _, place := range d.Groups[group].Reached {
		each := d.Reached[place]
		names := listOf(each.Path, func(node int) string { return d.Nodes[node].Name })
		lines = append(lines, strings.TrimSpace(fmt.Sprintf("%d %s %s", each.Steps, strings.Join(names, " → "), each.Text)))
	}
	return strings.Join(lines, "\n")
}

// joining adds to a project a package that calls another of it.
func joining(project *coupling.Project, directory, target string) {
	pkg := in(directory)
	project.AddPackage(pkg)
	project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg)})
	refer(project, pkg, in(target), coupling.Call)
}

func wantSame(t *testing.T, of string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got\n%v\nwant\n%v", of, got, want)
	}
}

func TestThePanelTellsApartWhoDependsOnAPackageDirectlyAndThroughOthersWithThePaths(t *testing.T) {
	got := panelImpactIn(t, PanelImpact{Impact: impactOn(shop(), "internal/store"), Ties: TiesOf(shop())})

	wantSame(t, "title", got.Title, "What a change of ./internal/store may reach")
	wantSame(t, "summary", got.Summary, "6 packages, 75% of the project: 4 depend on it directly, and 2 through others, up to 2 steps away.")
	wantSame(t, "directly", got.told(0), "1 ./internal/store → ./internal/billing Strength Model · 1 reference\n1 ./internal/store → ./internal/order Strength Functional · 1 reference\n"+
		"1 ./internal/store → ./internal/store/memory Strength Functional · 1 reference\n1 ./internal/store → ./internal/store/sql Strength Model · 1 reference")
	wantSame(t, "through others", got.told(1), "2 ./internal/store → ./internal/store/sql → ./cmd/shop 2 steps away, through ./internal/store/sql\n2 ./internal/store → ./internal/billing → ./internal/api 2 steps away, through ./internal/billing")
	wantSame(t, "order", got.Groups[1].Text, "The nearest first, and those of one distance in the order of their names. "+
		"Each has one of the shortest paths to the package that changes, and there may be others.")
	wantSame(t, "attention", got.Attention, panelAttention{"Review attention: MEDIUM, 50 of 100.", "A heuristic of the attention that a change asks for, not a probability of failure."})
	wantSame(t, "depths", got.Depths, []panelDepth{{1, "1 step", "1 step: 4 packages", false}, {0, "no limit", "No limit: 6 packages", true}})
	wantSame(t, "the package", got.Nodes[got.Package], panelImpactNode{"changed", "internal/store", "./internal/store"})
	for i, each := range got.Couplings {
		if path, steps := got.Reached[i].Path, got.Reached[i].Steps; each.From != path[steps] || each.To != path[steps-1] || (each.Kind == "direct") != (steps == 1) {
			t.Errorf("the coupling %d is %+v, want the last step of %v", i, each, path)
		}
	}
	wantSame(t, "picture", got.Picture, panelImpactPicture{Couplings: []int{0, 1, 2, 3, 4, 5}})
}

func TestThePanelGivesTheDirectOnesByNameOrTheStrongestFirstWithTheWayToTheOtherOrder(t *testing.T) {
	project := shop() // where billing and sql use a type of the store, and order and memory write a variable of it
	refer(project, in("internal/store/sql"), in("internal/store"), coupling.VariableWrite)
	refer(project, in("internal/store/sql"), in("internal/store"), coupling.VariableWrite)
	joining(project, "a/much", "internal/store")
	refer(project, in("a/much"), in("internal/store"), coupling.VariableWrite)
	impact := PanelImpact{Impact: impactOn(project, "internal/store"), Ties: TiesOf(project)}
	byName := panelImpactIn(t, impact)
	impact.StrongestFirst = true
	strongest := panelImpactIn(t, impact)

	names := func(told panelImpactDocument, group int) string {
		return strings.Join(listOf(told.Groups[group].Reached, func(at int) string { return told.Nodes[told.Reached[at].Package].Path }), " ")
	}
	wantSame(t, "by name", names(byName, 0), "a/much internal/billing internal/order internal/store/memory internal/store/sql")
	wantSame(t, "the strongest first", names(strongest, 0), "internal/store/sql a/much internal/order internal/store/memory internal/billing")
	wantSame(t, "the others", names(strongest, 1), names(byName, 1))
	wantSame(t, "the words of by name", []any{byName.Order, byName.Groups[0].Text, *byName.Groups[0].Other}, []any{"", "By name, with the strengths of the references.", panelOrder{"See the strongest first", "strongest"}})
	wantSame(t, "the words of the strongest", []any{strongest.Order, strongest.Groups[0].Text, *strongest.Groups[0].Other},
		[]any{"strongest", "The strongest first, among equals the most references, and then by name.", panelOrder{"See them by name", ""}})
	wantSame(t, "the strength of one with two", strongest.Reached[4].Text, "Strength Functional · 3 references: 2 Functional, 1 Model")
	if one := panelImpactIn(t, PanelImpact{Impact: impactOn(hub(1, 1), "internal/store")}); one.Groups[0].Other != nil || byName.Groups[1].Other != nil {
		t.Errorf("one package alone, and those through others, whose order is their distance, have another order: %+v, %+v", one.Groups[0].Other, byName.Groups[1].Other)
	}
}

// The panel is one more output of the search of --impact, and never a second search.
func TestThePanelReachesWhatTheImpactDocumentReachesByTheSamePaths(t *testing.T) {
	project := shop()
	for _, pkg := range project.Packages() {
		for _, depth := range []int{0, 1, 2} {
			impact := Impact{Summary: Summary{Project: project}, Of: pkg, MaxDepth: depth}
			got, want := panelImpactIn(t, PanelImpact{Impact: impact}), ImpactJSON{Impact: impact}.document().Cascading

			var paths, wanted []string
			for _, each := range got.Reached {
				names := listOf(each.Path, func(node int) string { return got.Nodes[node].Path })
				paths = append(paths, strings.Join(names, " "))
			}
			for _, each := range want.Paths {
				wanted = append(wanted, strings.ReplaceAll(strings.Join(each.Path, " "), module+"/", ""))
			}
			slices.Sort(paths)
			slices.Sort(wanted)
			if !slices.Equal(paths, wanted) || got.Cut != want.Cut || got.Total != want.Affected {
				t.Errorf("%s up to %d: the panel has\n%v\n(%d, cut: %t)\nand --impact\n%v\n(%d, cut: %t)", pkg.ImportPath, depth, paths, got.Total, got.Cut, wanted, want.Affected, want.Cut)
			}
		}
	}
}

func TestASearchOfThePanelThatWasCutSaysThatItsNumbersAreLowerBounds(t *testing.T) {
	project := hub(2, 1)
	joining(project, "farther", "far/0")
	at := func(depth int) panelImpactDocument {
		impact := impactOn(project, "internal/store")
		impact.MaxDepth = depth
		return panelImpactIn(t, PanelImpact{Impact: impact})
	}

	one := at(1)
	wantSame(t, "summary of one step", one.Summary, "At least 2 packages, at least 40% of the project: 2 depend on it directly, and more through others. "+
		"The search stopped at 1 step, so these are lower bounds.")
	wantSame(t, "group of one step", one.Groups[1], panelImpactGroup{Title: "Depend on it through others", Text: "The search went no farther than 1 step, and there are more beyond it.", Reached: []int{}})
	if one.Groups[0].Title != "Depend on it directly 2" || !strings.Contains(one.Attention.Title, ", at least ") {
		t.Errorf("the direct ones are all found, and the score may be higher: %+v, %+v", one.Groups[0], one.Attention)
	}
	two := at(2)
	wantSame(t, "summary of two steps", two.Summary, "At least 3 packages, at least 60% of the project: 2 depend on it directly, and at least 1 through others. "+
		"The search stopped at 2 steps, so these are lower bounds.")
	if far := two.Groups[1]; far.Title != "Depend on it through others at least 1" || !strings.HasSuffix(far.Text, " There are more beyond 2 steps.") {
		t.Errorf("those through others are told as %q, %q", far.Title, far.Text)
	}
	for _, whole := range []panelImpactDocument{at(3), at(9), at(0)} {
		if whole.Cut || strings.Contains(whole.Summary+whole.Groups[1].Title+whole.Groups[1].Text+whole.Attention.Title, "least") || whole.Total != 4 {
			t.Errorf("a search that found all says %q and %q", whole.Summary, whole.Groups[1].Text)
		}
	}
	wantSame(t, "depths", one.Depths, []panelDepth{{1, "1 step", "1 step: 2 packages", true}, {2, "2 steps", "2 steps: 3 packages", false}, {0, "no limit", "No limit: 4 packages", false}})
}

func TestThePanelTellsWhichPackagesAreTheFarthest(t *testing.T) {
	project := hub(1, 2)
	joining(project, "farther", "far/0")
	of := func(maxDepth int) (text, paths string) {
		impact := impactOn(project, "internal/store")
		impact.MaxDepth = maxDepth
		got := panelImpactIn(t, PanelImpact{Impact: impact})
		if got.Farthest == nil {
			return "", ""
		}
		got.Groups[0].Reached = got.Farthest.Reached
		return got.Farthest.Text, got.told(0)
	}

	for limit, want := range map[int][2]string{
		0: {"The farthest is 3 steps away:", "3 ./internal/store → ./near/0 → ./far/0 → ./farther 3 steps away, through ./near/0 first"},
		2: {"The farthest of those found are 2 packages, each 2 steps away. The first of them:", "2 ./internal/store → ./near/0 → ./far/0 2 steps away, through ./near/0\n2 ./internal/store → ./near/0 → ./far/1 2 steps away, through ./near/0"},
		1: {"", ""},
	} {
		text, paths := of(limit)
		wantSame(t, fmt.Sprintf("up to %d", limit), [2]string{text, paths}, want)
	}
}

func TestThePanelOffersTheFirstLimitsOfTheSearchAndTheOneOfTheAddress(t *testing.T) {
	project := hub(1, 0)
	joining(project, "chain/2", "near/0")
	for i := 3; i <= 9; i++ {
		joining(project, fmt.Sprintf("chain/%d", i), fmt.Sprintf("chain/%d", i-1))
	}
	for limit, want := range map[int]string{
		0: "1 2 3 4 5 [0]", 3: "1 2 [3] 4 5 0", 7: "1 2 3 4 5 [7] 0", 9: "1 2 3 4 5 [0]", 20: "1 2 3 4 5 [0]",
	} {
		impact := impactOn(project, "internal/store")
		impact.MaxDepth = limit
		var offered []string
		for _, each := range panelImpactIn(t, PanelImpact{Impact: impact}).Depths {
			if count := cmp.Or(each.Steps, 9); !strings.HasSuffix(each.Text, ": "+numbered(count, "%d package", "%d packages")) {
				t.Errorf("up to %d the limit %+v has not one package for each step", limit, each)
			}
			steps := strconv.Itoa(each.Steps)
			if each.Chosen {
				steps = "[" + steps + "]"
			}
			offered = append(offered, steps)
		}
		wantSame(t, fmt.Sprintf("up to %d", limit), strings.Join(offered, " "), want)
	}
}

func TestAPackageThatNothingDependsOnHasNoPathInThePanel(t *testing.T) {
	got := panelImpactIn(t, PanelImpact{Impact: impactOn(shop(), "internal/store/memory")})

	wantSame(t, "summary", got.Summary, "No package of the project depends on it, so a change of it reaches no other.")
	wantSame(t, "groups", got.Groups, []panelImpactGroup{
		{Title: "Depend on it directly 0", Text: "No package of the project does.", Reached: []int{}}, {Title: "Depend on it through others 0", Text: "No package of the project does.", Reached: []int{}},
	})
	wantSame(t, "picture", got.Picture, panelImpactPicture{Couplings: []int{}, Text: "There is no path to draw."})
	wantSame(t, "depths", got.Depths, []panelDepth{{0, "no limit", "No limit: 0 packages", true}})
}

func TestThePictureOfAnImpactHasAllThePathsWhileAPersonCanFollowThem(t *testing.T) {
	project := hub(20, 20)
	for i := range 20 {
		joining(project, fmt.Sprintf("third/%02d", i), "far/0")
	}

	whole := panelImpactIn(t, PanelImpact{Impact: impactOn(project, "internal/store")}).Picture

	wantSame(t, "60 lines in steps of 20", []any{len(whole.Couplings), whole.Text}, []any{60, ""})
}

// Those are what a person cannot take from the list at a glance, and the direct ones are.
func TestThePictureOfAnImpactThatNobodyCouldFollowHasThePathsToTheFarthest(t *testing.T) {
	one := hub(20, 21)
	joining(one, "third", "far/0")
	long := hub(1, 0) // 21 chains of 4 packages after the direct one
	for i := range 21 {
		joining(long, fmt.Sprintf("a/%02d", i), "near/0")
		joining(long, fmt.Sprintf("b/%02d", i), fmt.Sprintf("a/%02d", i))
		joining(long, fmt.Sprintf("c/%02d", i), fmt.Sprintf("b/%02d", i))
		joining(long, fmt.Sprintf("d/%02d", i), fmt.Sprintf("c/%02d", i))
	}
	for _, test := range []struct {
		project *coupling.Project
		ends    int
		lines   int
		text    string
	}{
		{one, 1, 3, "Nobody could follow a picture of 42 packages, so it has only the path to the farthest. The list has them all."},
		{hub(3, 21), 20, 21, "Nobody could follow a picture of 24 packages, so it has only the paths to 20 of the 21 farthest. The list has them all."},
		{long, 14, 57, "Nobody could follow a picture of 85 packages, so it has only the paths to 14 of the 21 farthest. The list has them all."},
		{hub(3, 0), 0, 0, "There is no path to draw: each package that was found depends on it directly."},
		{hub(21, 0), 0, 0, "There is no path to draw: each package that was found depends on it directly."},
	} {
		got := panelImpactIn(t, PanelImpact{Impact: impactOn(test.project, "internal/store")})

		wantSame(t, "text", got.Picture.Text, test.text)
		if len(got.Picture.Couplings) != test.lines || !slices.IsSorted(got.Picture.Couplings) {
			t.Errorf("the lines are %v, want %d in their order", got.Picture.Couplings, test.lines)
		}
		ends := 0
		for _, line := range got.Picture.Couplings {
			steps := got.Reached[line].Steps
			if steps > 1 && !slices.ContainsFunc(got.Picture.Couplings, func(other int) bool { return got.Couplings[other].From == got.Couplings[line].To }) {
				t.Errorf("the line %d starts a path in the middle", line)
			}
			if got.Farthest != nil && slices.Contains(got.Farthest.Reached, line) {
				ends++
			}
		}
		wantSame(t, "the farthest that are drawn", ends, test.ends)
	}
}

func TestThePictureOfTwoOrMoreFarthestThatFitHasAllOfThem(t *testing.T) {
	project := hub(20, 21)
	joining(project, "third/a", "far/0")
	joining(project, "third/b", "far/1")

	got := panelImpactIn(t, PanelImpact{Impact: impactOn(project, "internal/store")}).Picture

	wantSame(t, "text", got.Text, "Nobody could follow a picture of 43 packages, so it has only the paths to the 2 farthest. The list has them all.")
}

func TestANameThatIsNotReadAsItIsIsQuotedInTheWordsOfAnImpact(t *testing.T) {
	project := hub(1, 1)
	joining(project, "a\nb", "internal/store")
	joining(project, "user", "a\nb")

	got := panelImpactIn(t, PanelImpact{Impact: impactOn(project, "a\nb")})
	far := panelImpactIn(t, PanelImpact{Impact: impactOn(project, "internal/store")})

	wantSame(t, "title", got.Title, "What a change of "+got.Name+" may reach")
	wantSame(t, "name", got.Name, `"./a\nb"`)
	if text := far.Reached[len(far.Reached)-1].Text; text != `2 steps away, through "./a\nb"` {
		t.Errorf("the way to the user is told as %q", text)
	}
}

// The pages join the two documents by the address, so that each package has one name and one address in all of them.
func TestAPackageOfAnImpactHasTheNameAndTheAddressThatItHasInThePanel(t *testing.T) {
	names := nametest.Whole(t, append([]string{unseen, turned + "/a", noText, noText2, `x\xff`, `x\\xff`}, oddNames...)...)
	project := projectWith(append(names, "base", "user")...)
	project.AddReference(in("user"), in("base"), coupling.Reference{Kind: coupling.Call})
	for _, name := range names {
		project.AddReference(in(name), in("user"), coupling.Reference{Kind: coupling.Call})
	}
	want := map[string]string{}
	for _, each := range toldOf(t, Panel{Summary: Summary{Project: project}}).Packages {
		want[each.Path] = each.Name
	}

	got := map[string]string{}
	for _, node := range panelImpactIn(t, PanelImpact{Impact: impactOn(project, "base")}).Nodes {
		got[node.Path] = node.Name
	}

	wantSame(t, "the names by their addresses", got, want)
	if len(want) != len(names)+2 {
		t.Errorf("%d packages have %d addresses", len(names)+2, len(want))
	}
}

func TestAnAddressOfThePagesIsOfOnePackageAlsoWhenItReadsAsTheNameOfAnother(t *testing.T) {
	project := projectWith(nametest.Whole(t, "plain", `a\b`, `a\\b`, noText, `x\xff`, "x\ufffd")...)
	for _, want := range project.Packages() {
		address := Summary{Project: project}.addressOf(want)
		if got, isThere := PackageAt(project, address); !isThere || got != want {
			t.Errorf("the address %q is of %q (%t), want %q", address, got.ImportPath, isThere, want.ImportPath)
		}
	}
	if got, isThere := PackageAt(project, "lain"); isThere {
		t.Errorf("the address lain is of %q, want none", got.ImportPath)
	}
}

func TestThePackagesThatANameFitsHaveTheirNamesAndTheirAddresses(t *testing.T) {
	project := projectWith(noText+"/store", "in/store")

	const want = `{"why":"The name \"store\" fits 2 packages. Choose the one that changes.","candidates":[{"path":"in/store","name":"./in/store"},{"path":"x\\xff/store","name":"\"./x\\xff/store\""}]}`
	wantSame(t, "store", written(t, PanelNotNamed{project, "store"}), want+"\n")
}

func TestThePanelHasTheCommandThatGivesTheSameAnswerOrSaysWhyItHasNone(t *testing.T) {
	const run = "To keep this answer in a file, run this where the panel was started, with the same options, and write there what it prints:"
	project := shop()
	joining(project, "it's", "internal/store")
	joining(project, "a b", "internal/store")
	for _, test := range []struct {
		of, path string
		maxDepth int
		want     panelKept
	}{
		{"internal/store", ".", 0, panelKept{run, "golang-coupling --impact ./internal/store --json"}},
		{"internal/store", "../shop", 2, panelKept{run, "golang-coupling --impact ./internal/store --json --max-depth 2 ../shop"}},
		{"internal/store", "-shop", 0, panelKept{run, "golang-coupling --impact ./internal/store --json ./-shop"}},
		{"it's", ".", 0, panelKept{Text: "No command that keeps this answer is shown, as the name ./it's has a character that cannot be written in one."}},
		{"internal/store", "it's", 0, panelKept{Text: "No command that keeps this answer is shown, as the path it's has a character that cannot be written in one."}},
	} {
		impact := PanelImpact{Impact: impactOn(project, test.of), Path: test.path}
		impact.MaxDepth = test.maxDepth
		wantSame(t, test.of+" in "+test.path, panelImpactIn(t, impact).Kept, test.want)
	}
	quoted := panelImpactIn(t, PanelImpact{Impact: impactOn(project, "a b")}).Kept
	if quoted.Command != "golang-coupling --impact './a b' --json" || !strings.Contains(quoted.Text, "for a POSIX shell, as bash, and for PowerShell") {
		t.Errorf("a name with a space has %+v, want it quoted, with the shells that read it", quoted)
	}
}

func TestANameThatIsNotOfOnePackageHasTheOnesThatItFitsInThePanel(t *testing.T) {
	project := shop()
	joining(project, "lib/store", "internal/order")
	for name, want := range map[string]string{
		"store":                   `{"why":"The name \"store\" fits 2 packages. Choose the one that changes.","candidates":[{"path":"internal/store","name":"./internal/store"},{"path":"lib/store","name":"./lib/store"}]}`,
		"stor":                    `{"why":"No package of the project has the name \"stor\".","candidates":[]}`,
		strings.Repeat("a", 1000): `{"why":"No package of the project has the name \"` + strings.Repeat("a", 200) + `\"… (the first 200 of its 1000 characters).","candidates":[]}`,
	} {
		wantSame(t, name, written(t, PanelNotNamed{project, name}), want+"\n")
	}
}

// The notes about the history bear on a finding, and not on who depends on a package.
func TestThePanelSaysThatWhatWasNotReadOfTheCodeMayDependOnThePackage(t *testing.T) {
	impact := impactOn(shop(), "internal/store")
	notes := []manifest.Note{{Name: "shallow-history"}, {Name: "files-not-built"}, {Name: "type-errors"}}
	for count, want := range []string{
		"", "", "A note of this run tells what was not read of the code: more packages may depend on it there.",
		"2 notes of this run tell what was not read of the code: more packages may depend on it there.",
	} {
		impact.Manifest = manifest.Manifest{Notes: notes[:count]}
		wantSame(t, fmt.Sprintf("%d notes", count), panelImpactIn(t, PanelImpact{Impact: impact}).NotRead, want)
	}
}

func TestTheRootOfTheProjectHasWordsForItsNameInItsImpact(t *testing.T) {
	project := shop()
	root := coupling.Package{ModulePath: module, ImportPath: module}
	project.AddPackage(root)
	project.Describe(root, coupling.Traits{Directory: directoryOf(root)})

	got := panelImpactIn(t, PanelImpact{Impact: Impact{Summary: Summary{Project: project}, Of: root}})

	wantSame(t, "title", got.Title, "What a change of the package at the root of the project may reach")
	wantSame(t, "path", got.Nodes[got.Package], panelImpactNode{"changed", ".", "."})
}

// The search of the panel has no such package, so the page is told not to lead there.
func TestANameOfTestSupportSaysInThePanelWhatTheImpactSaysOfIt(t *testing.T) {
	project := shop()
	project.SetRoot("/src")
	for _, each := range []string{"tests/a`kit", "kit", "lib/kit", "tests/store"} {
		project.AddTestSupport(in(each), "/src/"+each)
	}
	for name, names := range map[string]string{"lib/kit": "./lib/kit", "a`kit": "./tests/a`kit", "kit": "./kit"} {
		_, refused := PackageNamed(project, name)
		if refused == nil {
			t.Fatalf("%s is the name of a package", name)
		}
		var got panelNotNamedDocument
		if err := json.Unmarshal([]byte(written(t, PanelNotNamed{project, name})), &got); err != nil {
			t.Fatal(err)
		}
		want := "The" + strings.TrimPrefix(strings.NewReplacer("`testing.T`", "testing.T", "`testing.TB`", "testing.TB").Replace(refused.Error()), "the") + "."
		wantSame(t, name, got, panelNotNamedDocument{Why: want, IsTestSupport: true, Candidates: []panelCandidate{}})
		if !strings.HasPrefix(want, `The name "`+name+`" is that of test support (`+names+`): each file there`) {
			t.Errorf("%s is told as\n%s", name, want)
		}
	}
	if got := written(t, PanelNotNamed{project, "stor"}); strings.Contains(got, "test") {
		t.Errorf("a name of nothing is told as\n%s", got)
	}
}

var writeAnswers = flag.Bool("write-answers", false, "write again the answers that the tests of the pages read")

// The pages are tested with what the server gives, and not with what somebody wrote that it gives. After a change that is wanted:
//
//	go test ./internal/output -run TestThePageOfAnImpactIsTestedWithWhatThePanelIsGiven -write-answers
func TestThePageOfAnImpactIsTestedWithWhatThePanelIsGiven(t *testing.T) {
	const name = "../web/testdata/impacts.json"
	large := hub(25, 24)
	joining(large, "third", "far/0")
	odd := hub(1, 0) // with no name that a system reads as more than one, as every system compares the file
	for _, name := range []string{noText, turned + "/a b", "`c`|_d_"} {
		joining(odd, name, "internal/store")
		joining(odd, name+"/user", name)
	}
	answers := map[string]json.RawMessage{}
	for title, test := range map[string]struct {
		project        *coupling.Project
		changed        string
		maxDepth       int
		strongestFirst bool
	}{
		"whole": {shop(), "internal/store", 0, false}, "cut": {shop(), "internal/store", 1, false}, "nothing": {shop(), "internal/store/memory", 0, false},
		"direct": {hub(3, 0), "internal/store", 0, false}, "large": {large, "internal/store", 0, false}, "large cut": {large, "internal/store", 2, false},
		"strongest": {shop(), "internal/store", 0, true}, "odd": {odd, "internal/store", 0, false}, "odd itself": {odd, noText, 0, false},
	} {
		impact := impactOn(test.project, test.changed)
		impact.MaxDepth = test.maxDepth
		impact.Manifest = manifest.Manifest{Notes: []manifest.Note{{Name: "files-not-built"}}}
		answers[title] = json.RawMessage(written(t, PanelImpact{Impact: impact, Ties: TiesOf(test.project), StrongestFirst: test.strongestFirst}))
	}
	two := shop()
	joining(two, "lib/store", "internal/order")
	withRoot, root := shop(), coupling.Package{ModulePath: module, ImportPath: module}
	withRoot.AddPackage(root)
	withRoot.Describe(root, coupling.Traits{Directory: directoryOf(root)})
	support := shop()
	support.AddTestSupport(in("tests/kit"), directoryOf(in("tests/kit")))
	for title, notNamed := range map[string]PanelNotNamed{"several": {two, "store"}, "none": {two, "stor"}, "several with the root": {withRoot, "shop"}, "test support": {support, "kit"},
		"odd several": {odd, "user"}, "odd none": {odd, noText + "/none"}} {
		answers[title] = json.RawMessage(written(t, notNamed))
	}
	want, err := json.MarshalIndent(answers, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if *writeAnswers {
		if err := os.WriteFile(name, want, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s is not what the panel is given (error %v): write it again as the comment of this test says", name, err)
	}
}
