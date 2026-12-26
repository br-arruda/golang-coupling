package web

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// drawn is the document of a project with these packages, whose couplings are written as "from > to" with the fields of a
// coupling after a "|", as the document has them. A name that no package has is a module.
type drawn struct {
	packages    []string
	directories map[string][]string
	couplings   []string
}

// levelsOfTests are those of the document, but for what each says.
const levelsOfTests = `{
	"issue": [{"name": "Cascading Change Risk"}, {"name": "Global Complexity"}, {"name": "Hidden Coupling"}],
	"strength": [{"name": "Intrusive"}, {"name": "Functional"}, {"name": "Model"}, {"name": "Contract"}],
	"distance": [{"name": "Adjacent"}, {"name": "Different"}],
	"volatility": [{"name": "High"}, {"name": "Medium"}, {"name": "Low"}, {"name": "Not known"}]
}`

// small is a shop: a command, three packages below one directory, one that was not read, and one that nothing uses.
var small = drawn{
	packages:    []string{"cmd/shop", "internal/order", "internal/order/tax", "internal/store", "internal/store/gone", "tools"},
	directories: map[string][]string{"": {"internal"}, "internal": {"internal/order", "internal/store"}, "internal/order": {}, "internal/store": {}},
	couplings: []string{
		`internal/order > internal/store|"strength":"Functional","distance":"Different","classification":"Not Classified","score":"0.00","references":2,"issue":0`,
		`internal/store > internal/store/gone|"strength":"Model","distance":"Adjacent","volatility":"High","classification":"Loose Coupling","score":"1.00","references":9`,
		`internal/order > internal/order/tax|"strength":"Contract","distance":"Adjacent","volatility":"Low","classification":"Loose Coupling","score":"1.00","references":1`,
		`cmd/shop > internal/order|"strength":"Contract","distance":"Different","volatility":"Low","classification":"Loose Coupling","score":"1.00","references":1`,
		`internal/order/tax > internal/store|"history":true,"issue":1`,
		`internal/store > x.io/sql|"strength":"Model","references":4`,
		`cmd/shop > x.io/sql|"strength":"Contract","references":1`,
	},
}

func (d drawn) document() []byte {
	var packages, directories, couplings, modules, paths []string
	places := map[string]int{}
	for i, path := range d.packages {
		places[path] = i
		packages = append(packages, fmt.Sprintf(`{"path":%q,"name":%q,"not_read":%t}`, path, strings.TrimSuffix("./"+path, "/."), strings.HasSuffix(path, "/gone")))
	}
	for path := range d.directories {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		var entries []string
		for _, entry := range d.directories[path] {
			entries = append(entries, fmt.Sprintf(`{"directory":%d}`, slices.Index(paths, entry)))
		}
		directories = append(directories, fmt.Sprintf(`{"path":%q,"entries":[{"package":0},%s]}`, path, strings.Join(append(entries, `{"package":1}`), ",")))
	}
	moduleAt := map[string]int{}
	for _, each := range d.couplings {
		ends, fields, _ := strings.Cut(each, "|")
		source, target, _ := strings.Cut(ends, " > ")
		to := fmt.Sprintf(`"target":%d`, places[target])
		if _, isPackage := places[target]; !isPackage {
			if _, known := moduleAt[target]; !known {
				moduleAt[target] = len(modules)
				modules = append(modules, fmt.Sprintf(`{"path":%q}`, target))
			}
			to = fmt.Sprintf(`"module":%d`, moduleAt[target])
		}
		couplings = append(couplings, fmt.Sprintf(`{"source":%d,%s,%s}`, places[source], to, fields))
	}
	return fmt.Appendf(nil, `{"project":"shop","packages":[%s],"directories":[%s],"couplings":[%s],"modules":[%s],"levels":%s,"issues":[
		{"id":"a1","issue_type":"Global Complexity","severity":"High"},{"id":"b2","issue_type":"Hidden Coupling","severity":"Medium"}]}`,
		strings.Join(packages, ","), strings.Join(directories, ","), strings.Join(couplings, ","), strings.Join(modules, ","), levelsOfTests)
}

func (d drawn) ask(query string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	graphsOf(d.document()).answer(answer, query)
	return answer
}

func (d drawn) graph(t *testing.T, query string) graph {
	t.Helper()
	answer := d.ask(query)
	var got graph
	if err := json.Unmarshal(answer.Body.Bytes(), &got); err != nil || answer.Code != http.StatusOK || answer.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%q answers %d and\n%s\n(error %v), want a graph", query, answer.Code, answer.Body, err)
	}
	return got
}

// grouped are the parts of the list, each with how many it has.
func (g graph) grouped() string {
	var told []string
	for _, each := range g.Groups {
		told = append(told, fmt.Sprintf("%s %d: %s", each.Title, len(each.Couplings), each.Text))
	}
	return strings.Join(told, " | ")
}

// ended are the packages and the modules, with what is said of them.
func (g graph) ended() string {
	var names []string
	for _, each := range g.Ends.Nodes {
		names = append(names, g.Nodes[each].Name)
	}
	return fmt.Sprintf("%s %d: %s %s", g.Ends.Title, g.Ends.Count, g.Ends.Text, strings.Join(names, ", "))
}

// ties are the couplings by the names of their ends, with their directions.
func (g graph) ties(lines []line) []string {
	var told []string
	for _, each := range lines {
		told = append(told, strings.TrimPrefix(each.Direction+" "+g.Nodes[each.From].Path+" > "+g.Nodes[each.To].Path, " "))
	}
	return told
}

func (g graph) texts() string {
	var texts []string
	for _, each := range g.LeftOut {
		texts = append(texts, each.Text)
	}
	return strings.Join(texts, " ")
}

func wantTies(t *testing.T, of string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: the couplings are\n%s\nwant\n%s", of, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func wantText(t *testing.T, of, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: the text is\n%q\nwant\n%q", of, got, want)
	}
}

func TestTheGraphOfTheProjectHasItsCouplingsInTheOrderOfTheDocument(t *testing.T) {
	got := small.graph(t, "")

	wantTies(t, "the project", got.ties(got.Couplings),
		"internal/order > internal/store", "internal/store > internal/store/gone", "internal/order > internal/order/tax", "cmd/shop > internal/order", "internal/order/tax > internal/store")
	first := line{From: 0, To: 1, Strength: "Functional", Distance: "Different", Volatility: "Not known", Classification: "Not Classified", Score: "0.00", References: 2,
		Issue: &issue{"a1", "Global Complexity", "High"}}
	if !reflect.DeepEqual(got.Couplings[0], first) {
		t.Errorf("the first is %+v, want %+v", got.Couplings[0], first)
	}
	if last := got.Couplings[4]; !last.History || last.Volatility+last.Strength+last.Classification != "" || *last.Issue != (issue{"b2", "Hidden Coupling", "Medium"}) {
		t.Errorf("what the history shows is %+v, want its issue and no level", last)
	}
	wantText(t, "title", got.Title, "The couplings of the whole project")
	wantText(t, "summary", got.Summary, "5 couplings between 5 packages, 1 of them only in the history.")
	wantText(t, "left out", got.texts(), "2 couplings to modules outside the project are not here.")
	wantText(t, "packages", got.ended(), "Packages 6: In the order of their names. 1 package has no coupling here. "+
		"./cmd/shop, ./internal/order, ./internal/order/tax, ./internal/store, ./internal/store/gone, ./tools")
	if len(got.Ends.Alone) != 1 || got.Nodes[got.Ends.Alone[0]].Name != "./tools" || len(got.Picture.Couplings) != 5 || got.Picture.Text != "" {
		t.Errorf("alone are %v and the picture is %+v, want tools and all the couplings", got.Ends.Alone, got.Picture)
	}
	if want := []way{{"internal", "./internal/", "4 packages, 4 couplings: has a picture", 4, 4, true, "directory=internal"}}; !slices.Equal(got.Inside, want) {
		t.Errorf("inside are %+v, want %+v", got.Inside, want)
	}
}

func TestTheGraphOfADirectoryTellsApartWhatTiesItToTheRest(t *testing.T) {
	got := small.graph(t, "directory=internal/order")

	wantTies(t, "inside", got.ties(got.Couplings), "internal/order > internal/order/tax")
	wantTies(t, "beyond", got.ties(got.Beyond.Couplings), "internal/order > internal/store", "cmd/shop > internal/order", "internal/order/tax > internal/store")
	wantText(t, "beyond", got.Beyond.Text, "3 couplings with the rest of the project: 1 from it, 1 to it, 1 only in the history. "+
		"1 of the 2 of the code has a balance score below 1.00, the best there is, and comes first. What only the history shows comes last.")
	wantText(t, "title", got.Title, "The couplings inside ./internal/order/")
	wantText(t, "summary", got.Summary, "1 coupling between 2 packages.")
	wantText(t, "packages", got.ended(), "Packages 2: In the order of their names. ./internal/order, ./internal/order/tax")

	filtered := small.graph(t, "directory=internal/order&strength=Contract")
	wantTies(t, "beyond a filter", filtered.ties(filtered.Beyond.Couplings), "cmd/shop > internal/order")
}

func TestTheGraphOfAPackageHasOnlyItsOwnCouplingsEachWithItsDirection(t *testing.T) {
	got := small.graph(t, "package=internal/store&modules=shown")

	wantTies(t, "the package", got.ties(got.Couplings),
		"in internal/order > internal/store", "out internal/store > internal/store/gone", "together internal/order/tax > internal/store", "out internal/store > x.io/sql")
	wantText(t, "summary", got.Summary, "4 couplings between 4 packages and 1 module, 1 of them only in the history.")
	wantText(t, "left out", got.texts(), "1 coupling of these packages with each other is not here.")
	wantText(t, "packages", got.ended(), "Packages, and then modules outside the project 5: The packages are in the order of their names. "+
		"./internal/order, ./internal/order/tax, ./internal/store, ./internal/store/gone, x.io/sql")

	wantText(t, "groups", got.grouped(), "Depends on 2: The balance score of the one between packages is 1.00, the best there is. The one to a module outside the project has no score, and comes last. | "+
		"Used by 1: The balance score is 0.00, the worst there is. | "+
		"Changed together, with no code between them 1: No code ties the two, and the same commits changed them. It is evidence of the history, to confirm: it may be a chance.")
	wantText(t, "a package that was not read", small.graph(t, "package=internal/store/gone").grouped(),
		"Depends on 0: Not known, as the analysis did not read this package. | Used by 1: The balance score is 1.00, the best there is.")
	alone := small.graph(t, "package=tools")
	wantText(t, "a package with none", alone.Summary+" "+alone.Picture.Text+" "+alone.grouped(),
		"No coupling is here, so there is no picture. There is no coupling to draw. Depends on 0: No coupling that is here starts at it. | Used by 0: No coupling that is here leads to it.")
}

// The sentence says of a list what is true of it, and a row has the score when the scores of its list are not all the same.
func TestAListSaysItsOrderByTheScoresThatItHas(t *testing.T) {
	const ties = ", then the strongest, through which a change passes most easily, and then the most used."
	for want, scores := range map[string][]string{
		"All 3 have the balance score 1.00, the best there is: the strongest first, through which a change passes most easily, and then the most used.":                                                        {"1.00", "1.00", "1.00"},
		"All 3 have the balance score 1.00, the best there is: those with an issue first" + ties:                                                                                                               {"1.00!", "1.00", "1.00"},
		"Both have the balance score 0.00, the worst there is: the strongest first, through which a change passes most easily, and then the most used.":                                                        {"0.00!", "0.00!"},
		"Both have the balance score 0.25: the strongest first, through which a change passes most easily, and then the most used.":                                                                            {"0.25", "0.25"},
		"1 of the 3 has a balance score below 1.00, the best there is, and comes first. Of those with the same score: those with an issue first" + ties:                                                        {"0.00!", "1.00!", "1.00"},
		"2 of the 3 have a balance score below 1.00, the best there is, and come first, from the lowest.":                                                                                                      {"0.00!", "0.25", "1.00"},
		"2 of the 3 have a balance score below 1.00, the best there is, and come first. Of those with the same score: the strongest first, through which a change passes most easily, and then the most used.": {"0.00", "0.00", "1.00"},
		"Both have a balance score below 1.00, the best there is: from the lowest.":                                                                                                                            {"0.00", "0.25"},
		"The balance score is 0.25.": {"0.25"},
		"The balance score of the one between packages is 1.00, the best there is. The 2 to modules outside the project have no score, and come last.": {"1.00", "", ""},
		"They are to modules outside the project, which have no balance score: first the module that the most packages use.":                           {"", ""},
		"It is to a module outside the project, which has no balance score.":                                                                           {""},
	} {
		many := drawn{packages: []string{"a"}, directories: map[string][]string{"": {}}}
		for i, score := range scores {
			to, fields := fmt.Sprintf("b%d", i), `"strength":"Model"`
			if score == "" {
				to = "x.io/" + to
			} else {
				many.packages = append(many.packages, to)
				fields += fmt.Sprintf(`,"score":%q`, strings.TrimSuffix(score, "!"))
			}
			if strings.HasSuffix(score, "!") {
				fields += `,"issue":0`
			}
			many.couplings = append(many.couplings, fmt.Sprintf("a > %s|%s", to, fields))
		}
		got := many.graph(t, "modules=shown").Groups[0]
		wantText(t, strings.Join(scores, " "), got.Text, want)
		if want := strings.Contains(want, "below 1.00"); got.ScoresDiffer != want {
			t.Errorf("%v: that the scores differ is %t, want %t", scores, got.ScoresDiffer, want)
		}
	}
}

func TestAScopeLeadsToEachDirectoryAboveItWithTheSameFilters(t *testing.T) {
	want := []upwards{{"", "strength=Contract"}, {"internal", "directory=internal&strength=Contract"}, {"internal/order", "directory=internal%2Forder&strength=Contract"}}
	if got := small.graph(t, "package=internal/order/tax&strength=Contract"); !slices.Equal(got.Above, want) || got.Name != "./internal/order/tax" {
		t.Errorf("above %s are %v, want %v", got.Name, got.Above, want)
	}
	if got := small.graph(t, "directory=internal/order&strength=Contract").Above; !slices.Equal(got, want[:2]) {
		t.Errorf("above the directory are %v, want %v", got, want[:2])
	}
	if got := small.graph(t, "").Above; len(got) != 0 {
		t.Errorf("above the project are %v, want nothing", got)
	}
	root := drawn{packages: []string{"."}, directories: map[string][]string{"": {}}}
	wantText(t, "the root", root.graph(t, "package=.").Title, "The couplings of the package at the root of the project")
}

func TestAFilterSaysWhatItHidesAndHowManyEachOfItsValuesWouldShow(t *testing.T) {
	got := small.graph(t, "volatility=Not+known")
	wantTies(t, "not known", got.ties(got.Couplings), "internal/order > internal/store")
	wantText(t, "left out", got.texts(), "The filters leave out 4 of 5 couplings. 2 couplings to modules outside the project are not here.")
	if *got.LeftOut[0].Query != "" || *got.LeftOut[1].Query != "modules=shown&volatility=Not+known" {
		t.Errorf("what is left out comes back with %+v, want no filter, and the modules besides", got.LeftOut)
	}
	wantTies(t, "a module is not known either", small.graph(t, *got.LeftOut[1].Query).ties(small.graph(t, *got.LeftOut[1].Query).Couplings),
		"internal/order > internal/store", "internal/store > x.io/sql", "cmd/shop > x.io/sql")

	hidden := small.graph(t, "issue=Hidden+Coupling")
	wantTies(t, "hidden", hidden.ties(hidden.Couplings), "internal/order/tax > internal/store")
	wantText(t, "hidden", hidden.Summary, "1 coupling between 2 packages, which no code ties: the same commits changed them.")

	counts := map[string]string{}
	for _, filter := range got.Filters {
		for _, each := range filter.Values {
			counts[filter.Name] += fmt.Sprintf("%s %d, ", each.Name, each.Count)
		}
		if want := map[string]string{"volatility": "Not known"}[filter.Name]; filter.Chosen != want {
			t.Errorf("%s has %q chosen, want %q", filter.Name, filter.Chosen, want)
		}
	}
	for name, want := range map[string]string{
		"issue":      " 1, any 1, Cascading Change Risk 0, Global Complexity 1, Hidden Coupling 0, ",
		"strength":   " 1, Intrusive 0, Functional 1, Model 0, Contract 0, ",
		"distance":   " 1, Adjacent 0, Different 1, ",
		"volatility": " 5, High 1, Medium 0, Low 2, Not known 1, ",
		"modules":    " 1, shown 3, ",
	} {
		wantText(t, name, counts[name], want)
	}
}

// A page only follows what the answer gives, so each query leads to what was told of it.
func TestEveryQueryOfAnAnswerGivesWhatItWasToldToGive(t *testing.T) {
	graphs, asked := graphsOf(small.document()), map[string]bool{}
	ask := func(query string) graph {
		question, refused := graphs.questionIn(query)
		if refused != nil {
			t.Fatalf("%q, which an answer gives, is refused: %v", query, refused)
		}
		return graphs.graphFor(question)
	}
	var follow func(query string)
	follow = func(query string) {
		if asked[query] {
			return
		}
		asked[query] = true
		got := ask(query)
		if got.Query != query {
			t.Errorf("the answer to %q says that it answers %q", query, got.Query)
		}
		if again := ask(query); !reflect.DeepEqual(again, got) {
			t.Errorf("%q gives two answers", query)
		}
		for _, filter := range got.Filters {
			for _, each := range filter.Values {
				if count := len(ask(each.Query).Couplings); count != each.Count {
					t.Errorf("%q has %d couplings, and %q told %d", each.Query, count, query, each.Count)
				}
				if strings.Count(each.Query, "&") <= 2 {
					follow(each.Query)
				}
			}
		}
		for _, each := range got.Inside {
			if inside := ask(each.Query); len(inside.Couplings) != each.Couplings || each.Picture != (len(inside.Picture.Couplings) > 0) {
				t.Errorf("%q has %d couplings, and %q told %+v", each.Query, len(inside.Couplings), query, each)
			}
			follow(each.Query)
		}
		for _, each := range got.LeftOut {
			if each.Query != nil {
				ask(*each.Query) // refused, it fails
			}
		}
		for _, each := range got.Above {
			follow(each.Query)
		}
		for _, each := range got.Nodes {
			if each.Kind == "package" && ask(each.Query).Scope.Package != each.Path {
				t.Errorf("%q is not of %s", each.Query, each.Path)
			}
		}
	}
	follow("")
	if len(asked) < 200 {
		t.Errorf("only %d queries were followed", len(asked))
	}
}

// chain has this many packages, each of which depends on the next, and then more couplings from the first.
func chain(packages, couplings int) drawn {
	many := drawn{directories: map[string][]string{"": {}}}
	for i := range packages {
		many.packages = append(many.packages, fmt.Sprintf("p%03d", i))
	}
	for i := range couplings {
		from, to := i, i+1
		if to >= packages {
			from, to = 0, i-packages+3
		}
		many.couplings = append(many.couplings, fmt.Sprintf(`p%03d > p%03d|"strength":"Contract","distance":"Different","volatility":"Low"`, from, to))
	}
	return many
}

// large has three directories: one that makes a picture, one with too many couplings for one, and one with none.
func large() drawn {
	many := drawn{directories: map[string][]string{"": {"a", "b", "c"}, "a": {}, "b": {}, "c": {}}}
	for _, directory := range []string{"a", "b", "c"} {
		for i := range 25 {
			many.packages = append(many.packages, fmt.Sprintf("%s/p%02d", directory, i))
		}
	}
	for i := range 85 {
		directory, from, to := "a", i%24, i%24+1
		if i >= 24 {
			directory, from, to = "b", (i-24)%20, (i-24)%20+1+(i-24)/20
		}
		many.couplings = append(many.couplings, fmt.Sprintf(
			`%s/p%02d > %s/p%02d|"strength":"Model","distance":"Adjacent","volatility":"Low","classification":"Loose Coupling","score":"1.00","references":%d`,
			directory, from, directory, to, i+1))
	}
	return many
}

var writeAnswers = flag.Bool("write-answers", false, "write again the answers that the tests of the pages read")

// The pages are tested with what the server gives, and not with what somebody wrote that it gives. After a change that is wanted:
//
//	go test ./internal/web -run TestThePagesAreTestedWithWhatTheServerGives -write-answers
func TestThePagesAreTestedWithWhatTheServerGives(t *testing.T) {
	const name = "testdata/couplings.json"
	answers := map[string]map[string]graph{"small": {}, "large": {}, "hub": {}}
	for _, query := range []string{
		"", "modules=shown", "directory=internal", "directory=internal%2Forder", "package=internal%2Fstore", "modules=shown&package=internal%2Fstore",
		"package=internal%2Fstore%2Fgone", "package=tools", "issue=Hidden+Coupling", "strength=Intrusive", "strength=Contract",
	} {
		answers["small"][query] = small.graph(t, query)
	}
	for _, query := range []string{"", "directory=a", "directory=b", "directory=c"} {
		answers["large"][query] = large().graph(t, query)
	}
	answers["hub"]["package=in%2Fhub"] = hub(22, 1).graph(t, "package=in%2Fhub")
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
		t.Errorf("%s is not what the server gives (error %v): write it again as the comment of this test says", name, err)
	}
}

func TestTheGraphHasTheNamesThatTheTerminalPrints(t *testing.T) {
	const document = `{"packages":[{"path":"in/a\u200b/b","name":"\"./in/a\\u200b/b\""},{"path":"in/a\u200b/c","name":"\"./in/a\\u200b/c\""}],
		"directories":[{"path":"","entries":[{"directory":1}]},{"path":"in/a\u200b","name":"\"./in/a\\u200b/\"","entries":[{"package":0},{"package":1}]}],
		"modules":[{"path":"x.io/a\u200b","name":"\"x.io/a\\u200b\""},{"path":"x.io/b"}],
		"couplings":[{"source":0,"target":1,"score":"1.00"},{"source":0,"module":0},{"source":0,"module":1}]}`
	ask := func(query string) graph {
		answer := httptest.NewRecorder()
		graphsOf([]byte(document)).answer(answer, query)
		var got graph
		if err := json.Unmarshal(answer.Body.Bytes(), &got); err != nil {
			t.Fatalf("%q is answered\n%q\n(error %v)", query, answer.Body, err)
		}
		return got
	}

	whole := ask("modules=shown")

	var names []string
	for _, each := range whole.Nodes {
		names = append(names, each.Name)
	}
	if want := []string{`"./in/a\u200b/b"`, `"./in/a\u200b/c"`, `"x.io/a\u200b"`, "x.io/b"}; !slices.Equal(names, want) {
		t.Errorf("the nodes are %q, want %q", names, want)
	}
	if len(whole.Inside) != 1 || whole.Inside[0].Name != `"./in/a\u200b/"` {
		t.Fatalf("the directories inside are %#v, want one with the name of the terminal", whole.Inside)
	}
	below := ask(whole.Inside[0].Query)
	wantText(t, "the title", below.Title, `The couplings inside "./in/a\u200b/"`)
	if len(below.Couplings) != 3 {
		t.Errorf("the directory has the couplings %#v, want the three of its packages", below.Couplings)
	}
}

func TestAPictureIsDrawnOnlyWhileAPersonCanFollowIt(t *testing.T) {
	for _, test := range []struct {
		packages, couplings int
		drawn               bool
	}{{40, 60, true}, {61, 60, true}, {40, 61, false}, {62, 61, false}} {
		got := chain(test.packages, test.couplings).graph(t, "")
		if isDrawn := len(got.Picture.Couplings) == test.couplings; isDrawn != test.drawn || isDrawn != (got.Picture.Text == "") || len(got.Couplings) != test.couplings {
			t.Errorf("%d couplings between %d packages: %d of %d are drawn, and %q", test.couplings, test.packages, len(got.Picture.Couplings), len(got.Couplings), got.Picture.Text)
		}
	}
	wantText(t, "too many", chain(41, 61).graph(t, "").Picture.Text,
		"61 couplings would make a picture that nobody can follow: it has at most 60.")
}

// hub is a project in which so many packages depend on in/hub, which depends on so many others.
func hub(dependents, dependencies int) drawn {
	star := drawn{packages: []string{"in/hub"}, directories: map[string][]string{"": {"in"}, "in": {}}}
	add := func(count int, name, coupling string) {
		for i := range count {
			star.packages = append(star.packages, fmt.Sprintf(name, i))
			star.couplings = append(star.couplings, fmt.Sprintf(coupling, i)+`|"strength":"Model","score":"1.00"`)
		}
	}
	add(dependents, "a%02d", "a%02d > in/hub")
	add(dependencies, "b%02d", "in/hub > b%02d")
	return star
}

func TestWhatIsManyOfOneKindIsCutAndCounted(t *testing.T) {
	star := hub(25, 20)

	got := star.graph(t, "package=in%2Fhub")
	if len(got.Couplings) != 45 || len(got.Picture.Couplings) != 40 {
		t.Errorf("%d couplings and %d drawn, want 45 and 40", len(got.Couplings), len(got.Picture.Couplings))
	}
	wantText(t, "picture", got.Picture.Text, "The picture has only the first 20 of the 25 that depend on it, in the order of the list, which has all.")
	if want := map[string]string{"in": "the first 20 of the 25 that depend on ./in/hub"}; !maps.Equal(got.Picture.Only, want) {
		t.Errorf("a coupling that is not in the picture is told by %q, want %q", got.Picture.Only, want)
	}
	if both := hub(21, 22).graph(t, "package=in%2Fhub").Picture.Only; both["out"] != "the first 20 of the 22 that ./in/hub depends on" || len(both) != 2 {
		t.Errorf("couplings of both directions that are not in the picture are told by %q", both)
	}

	beyond := star.graph(t, "directory=in").Beyond
	if beyond.Count != 45 || len(beyond.Couplings) != 20 {
		t.Errorf("beyond are %d of %d, want 20 of 45", len(beyond.Couplings), beyond.Count)
	}
	wantText(t, "beyond", beyond.Text, "45 couplings with the rest of the project: 20 from it, 25 to it. All 45 have the balance score 1.00, the best there is: "+
		"the strongest first, through which a change passes most easily, and then the most used. These are the first 20.")
}

// The other sites of the browser are kept from it as from the rest of the panel.
func TestTheGraphIsGivenOnlyToThePagesOfThePanel(t *testing.T) {
	server := handler(address, Analyzed{Document: small.document()})
	for host, want := range map[string]int{address: http.StatusOK, "elsewhere.example": http.StatusMisdirectedRequest} {
		answer := askTo(server, http.MethodGet, host, "/api/graph")
		if answer.Code != want || answer.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Errorf("a request to %s is answered %d with %v, want %d", host, answer.Code, answer.Header(), want)
		}
	}
	if answer := askTo(server, http.MethodPost, address, "/api/graph"); answer.Code != http.StatusMethodNotAllowed {
		t.Errorf("a POST is answered %d, want 405", answer.Code)
	}
}

func TestARequestForNoGraphIsRefusedInWords(t *testing.T) {
	for query, want := range map[string]struct {
		status int
		why    string
	}{
		"directory=internal&package=tools":   {400, "a directory or a package, and not both"},
		"directory=":                         {400, `one value of "directory"`},
		"package=tools&package=cmd/shop":     {400, `one value of "package"`},
		"strength=Model&strength=Contract":   {400, `one value of "strength"`},
		"strength=":                          {400, `one value of "strength"`},
		"strength=model":                     {400, `it has Intrusive, Functional, Model, Contract`},
		"distance=External":                  {400, `it has Adjacent, Different`},
		"volatility=Unknown":                 {400, `it has High, Medium, Low, Not known`},
		"issue=God Module":                   {400, `it has any, Cascading Change Risk`},
		"modules=hidden":                     {400, `it has shown`},
		"root=/":                             {400, `The address has "root"`},
		"classification=Pain Zone":           {400, `The address has "classification"`},
		"Directory=internal":                 {400, `The address has "Directory"`},
		"directory=%zz":                      {400, "cannot be read"},
		"directory=internal;strength=Model":  {400, "cannot be read"},
		"directory=internal/":                {404, `No directory "internal/"`},
		"directory=../internal":              {404, `No directory "../internal"`},
		"directory=/etc":                     {404, `No directory "/etc"`},
		"directory=cmd":                      {404, "has more than one package below it"},
		"package=internal":                   {404, `No package "internal" is in this analysis`},
		"package=x.io/sql":                   {404, `No package "x.io/sql"`},
		"package=tools\x00&strength=Model":   {404, `No package "tools\x00"`},
		"package=" + url.QueryEscape("<b>x"): {404, `No package "<b>x"`},
	} {
		answer := small.ask(query)
		if answer.Code != want.status || !strings.Contains(answer.Body.String(), want.why) || answer.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Errorf("%q answers %d and %q, want %d and %q", query, answer.Code, answer.Body, want.status, want.why)
		}
	}
}

func TestAnAddressWithManyMistakesHasOneAnswerWhateverTheirOrder(t *testing.T) {
	for _, test := range []struct {
		parts []string
		want  string
	}{
		{[]string{"x=1", "strength=zz", "directory=nope", "package="}, `The address has "x"`},
		{[]string{"b=1", "a=", "c=1", "package=nope"}, `The address has "a"`},
		{[]string{"modules=", "strength=zz", "package=", "issue=a", "issue=b"}, `one value of "package"`},
		{[]string{"modules=", "strength=zz", "distance=1", "distance=2"}, `one value of "distance"`},
		{[]string{"modules=zz", "volatility=zz", "distance=zz", "directory=nope", "package=nope"}, `The filter "distance" has no value "zz"`},
		{[]string{"directory=nope", "package=nope"}, "a directory or a package, and not both"},
	} {
		wantOneAnswer(t, small.ask, test.parts, test.want)
	}
}

// wantOneAnswer asks many times, as what goes over a map may give the same answer a few times in a row.
func wantOneAnswer(t *testing.T, ask func(string) *httptest.ResponseRecorder, parts []string, want string) {
	t.Helper()
	first := ask(strings.Join(parts, "&")).Body.String()
	if !strings.Contains(first, want) {
		t.Errorf("%q is answered %q, want %q", parts, first, want)
	}
	for turn := range 100 {
		start := turn % len(parts)
		query := strings.Join(slices.Concat(parts[start:], parts[:start]), "&")
		if again := ask(query).Body.String(); again != first {
			t.Errorf("%q is answered %q and then %q", query, first, again)
			return
		}
	}
}

func TestARefusalRepeatsOnlyTheStartOfWhatIsLong(t *testing.T) {
	long := strings.Repeat("a", 100_000)
	for _, query := range []string{"package=" + long, "directory=" + long, "strength=" + long, long + "=1"} {
		if answer := small.ask(query); answer.Body.Len() > 500 || !strings.Contains(answer.Body.String(), `aaa"… (the first 200 of its 100000 characters)`) {
			t.Errorf("%.20s… is answered with %d bytes: %.300s", query, answer.Body.Len(), answer.Body)
		}
	}
}
