package output

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/nametest"
)

func TestTheReportOfThePanelHasASectionForEachHeadingAndAKindForEachForm(t *testing.T) {
	const report = "# Report\n\n**Project**: `shop`\n\n" +
		"## First ✅\n\nA **bold one** and 2 \\* 3 \\< 7, of `a/**` and `b\\*`.\n\n- **`x` → y**\n  - below\n- z\n\n> quoted\n> again\n\n" +
		"### Below (2 instances)\n\n| Name | Count | % |\n|---|---|---|\n| `a \\| b` | 3 | <1% |\n| c |  | 99% |\n\n" +
		"### Below (3 instances)\n\nUnclosed ** and ` stay.\n"

	got := reportDocumentOf(report)

	bold, code := reportText{Bold: true}, reportText{Code: true}
	of := func(as reportText, text string) reportText { as.Text = text; return as }
	plain := func(text string) []reportText { return []reportText{{Text: text}} }
	want := reportDocument{
		Version: 1, Title: "Report",
		Blocks: []reportBlock{{Kind: "paragraph", Text: []reportText{of(bold, "Project"), {Text: ": "}, of(code, "shop")}}},
		Sections: []reportSection{
			{Level: 2, Title: "First ✅", Address: "first", Blocks: []reportBlock{
				{Kind: "paragraph", Text: []reportText{{Text: "A "}, of(bold, "bold one"), {Text: " and 2 * 3 < 7, of "}, of(code, "a/**"), {Text: " and "}, of(code, `b\*`), {Text: "."}}},
				{Kind: "list", Items: []reportItem{
					{Text: []reportText{{Text: "x", Bold: true, Code: true}, of(bold, " → y")}, Items: []reportItem{{Text: plain("below")}}},
					{Text: plain("z")},
				}},
				{Kind: "quote", Text: plain("quoted")}, {Kind: "quote", Text: plain("again")},
			}},
			{Level: 3, Title: "Below (2 instances)", Address: "below", Blocks: []reportBlock{{Kind: "table",
				Header: []string{"Name", "Count", "%"}, Numbers: []int{2},
				Rows: [][][]reportText{{{of(code, "a | b")}, plain("3"), plain("<1%")}, {plain("c"), {}, plain("99%")}},
			}}},
			{Level: 3, Title: "Below (3 instances)", Address: "below-2", Blocks: []reportBlock{{Kind: "paragraph", Text: plain("Unclosed ** and ` stay.")}}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the document is\n%s\nwant\n%s", inJSON(t, got), inJSON(t, want))
	}
}

// The structure is read from the text, so what the report may write and the reading does not know shows here.
func TestTheWordsOfTheReportOfThePanelAreThoseOfTheReport(t *testing.T) {
	whole := documentOfShop()
	whole.BlindSpots = true
	whole.Manifest = manifest.Manifest{
		Notes:      []manifest.Note{{Name: "type-errors", Text: "The pattern internal/** has <no> file, nor `web/*`."}},
		BlindSpots: []manifest.BlindSpot{{Name: "teams", Description: "Teams <are> not known."}},
	}
	hostile := analyzed(module)
	for _, directory := range []string{"<b>x</b>", "a|b", "a | b", "a`b", "`c", "d``e`", "**c**", "- d", "# e", `f\*g`, "<script>alert(1)</script>"} {
		pkg := in(directory)
		hostile.AddPackage(pkg)
		hostile.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg), Functions: 1})
		hostile.AddReference(in("main"), pkg, coupling.Reference{Kind: coupling.VariableWrite, Name: "Limit", File: "`a`/" + directory + "/x.go", Line: 7})
	}
	for name, report := range map[string]Report{
		"the shop":      {Summary: whole.Summary, Files: 21, CoChanges: whole.CoChanges, All: true},
		"nothing in it": {Summary: documentWith(analyzed(module)).Summary},
		"names that are odd": {
			Summary: documentWith(hostile, issuesOfShop(hostile)...).Summary, All: true,
			CoChanges: []balance.CoChange{{FirstFile: "a`b/`x.go", SecondFile: "`c/x`.go", Commits: 3, Ratio: 1}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			report.Name = "a `shop`"
			text := written(t, report)

			document := reportDocumentOf(text)

			if got, want := wordsOf(textOfDocument(document)), wordsOf(withoutFences(withoutRules(text))); !reflect.DeepEqual(got, want) {
				t.Errorf("the words of the document are\n%q\nwant those of the report\n%q", got, want)
			}
			if headings := strings.Count("\n"+text, "\n## ") + strings.Count("\n"+text, "\n### "); len(document.Sections) != headings {
				t.Errorf("there are %d sections, want the %d headings of the report", len(document.Sections), headings)
			}
			addresses := map[string]bool{}
			for _, section := range document.Sections {
				if addresses[section.Address] || section.Address == "" || strings.Trim(section.Address, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
					t.Errorf("the section %q has the address %q, want one of its own in plain letters", section.Title, section.Address)
				}
				addresses[section.Address] = true
			}
		})
	}
}

func TestNoMarkOfMarkdownIsLeftInTheReportOfThePanel(t *testing.T) {
	whole := documentOfShop()

	text := textOfDocument(reportDocumentOf(written(t, Report{Summary: whole.Summary, CoChanges: whole.CoChanges, All: true})))

	for _, mark := range []string{"**", "`", "\\<", "|---", "## ", "\n- ", "\n> "} {
		if strings.Contains(text, mark) {
			t.Errorf("the text of the document has the mark %q:\n%s", mark, text)
		}
	}
}

// A project may be of somebody else, and its names reach the page as the text that they are.
func TestANameWithATagIsATextOfTheReportOfThePanel(t *testing.T) {
	project, odd := analyzed(module), in("<b>x</b>")
	project.AddPackage(odd)
	project.Describe(odd, coupling.Traits{Directory: directoryOf(odd), Functions: 1})

	document := written(t, PanelReport{Report{Summary: documentWith(project).Summary}})

	if !strings.Contains(document, `{"text":"./<b>x</b>","code":true,"package":"<b>x</b>"}`) {
		t.Errorf("the document is\n%s\nwant the name of the package as a text", document)
	}
}

// A name with a backquote is of one more fence than the backquotes that it has together, as Markdown asks.
func TestANameWithABackquoteIsInItsOwnCodeInTheReport(t *testing.T) {
	for name, want := range map[string]string{
		"./b`t": "``./b`t``", "./d``e": "```./d``e```", "./f`": "`` ./f` ``", "`g/x.go": "`` `g/x.go ``", " h ": "`  h  `", "./plain": "`./plain`", "  ": "`  `",
	} {
		if got := asCode(name); got != want {
			t.Errorf("%q is written %s, want %s", name, got, want)
		}
		if got := textsOf("a " + want + " b"); !reflect.DeepEqual(got, []reportText{{Text: "a "}, {Text: name, Code: true}, {Text: " b"}}) {
			t.Errorf("%s is read as %+v, want the code %q alone", want, got, name)
		}
	}
}

// oddNames are of directories and files, each with something that Markdown, a table or a page reads as its own.
var oddNames = []string{
	"a|b", "a | b", "| a |", `a\|b`, `a\`, `\`, `a\\b`, "a`b", "`a`", "``a", "a``b`c", "`|`", "[a](b)", "![a](b)", "[a]", "a_b", "_a_", "__a__", "~a~", "~~a~~",
	"*a*", "**a**", "# a", "> a", "- a", "1. a", " a", "a ", " a ", "a  b", "<b>a</b>", "<!--a-->", "&lt;", "&#124;", "%5Cxff", "a?b#c", "a\ufffd", "a:b", "---", "$a$",
	"a\xff", "a\xfe", `a\xff`, "a\u200b", "a\u202eb", "a\x1b7", "a\nb",
}

// rowsOf are those of a table in Markdown, its header first, each by its cells.
func rowsOf(report string) (tables [][]int) {
	isIn := false
	for line := range strings.Lines(report) {
		if !strings.HasPrefix(line, "|") {
			isIn = false
			continue
		}
		if !isIn {
			tables = append(tables, nil)
		}
		isIn = true
		last := len(tables) - 1
		tables[last] = append(tables[last], strings.Count(strings.ReplaceAll(line, `\|`, ""), "|")-1)
	}
	return tables
}

func TestEachRowOfATableHasTheCellsOfItsHeaderWhateverItsNamesHave(t *testing.T) {
	for _, name := range nametest.Whole(t, oddNames...) {
		project, odd := analyzed(module), in(name)
		project.AddPackage(odd)
		project.Describe(odd, coupling.Traits{Directory: directoryOf(odd), Functions: 1, Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 40}})
		file, other := name+"/"+name+".go", "b/"+name+".go"
		project.AddReference(odd, in("b"), coupling.Reference{Kind: coupling.VariableWrite, Name: "Limit", File: file, Line: 7})
		report := Report{Summary: documentWith(project).Summary, All: true, CoChanges: []balance.CoChange{{FirstFile: file, SecondFile: other, Commits: 3, Ratio: 1}}}

		text := written(t, report)
		document := reportDocumentOf(text)

		for _, rows := range rowsOf(text) {
			for _, cells := range rows {
				if cells != rows[0] {
					t.Errorf("with the name %q a table has rows of %v cells, want each to have those of the header:\n%q", name, rows, text)
					break
				}
			}
		}
		directory := nameOf(project, odd)
		for title, want := range map[string][]string{
			"Worst Balanced Couplings":      {directory, "VariableWrite of Limit at " + placeOf(file, 7)},
			"Package Statistics":            {directory},
			"Packages with High Volatility": {directory},
			"Files That Changed Together":   {legible.Name(file), legible.Name(other)},
		} {
			row := rowWith(document, title, want[0])
			for _, cell := range want {
				if !slices.Contains(row, cell) {
					t.Errorf("with the name %q the row of %s is %q, want in it the cell %q", name, title, row, cell)
				}
			}
		}
	}
}

// rowWith is the row of the section that starts with this cell.
func rowWith(document reportDocument, title, first string) []string {
	for _, section := range document.Sections {
		for _, block := range section.Blocks {
			for _, row := range block.Rows {
				if cells := listOf(row, plainOf); section.Title == title && cells[0] == first {
					return cells
				}
			}
		}
	}
	return nil
}

func TestANameInASentenceOfTheReportIsNoMarkOfMarkdown(t *testing.T) {
	for name, want := range map[string]string{
		"[a](b)": `\[a](b)`, "~a~": `\~a\~`, "&lt;": `\&lt;`, "<b>": `\<b>`, `a\*b`: `a\\\*b`, "a_b_test.go": "a_b_test.go", "_a_": `\_a\_`, "é__a": "é__a", "a|b": "a|b",
		"_a": "_a", "__a__/b_.go": `\_\_a\_\_/b\_.go`,
	} {
		if got := inProse(name); got != want {
			t.Errorf("%q is written %s, want %s", name, got, want)
		}
	}
	for _, name := range oddNames {
		sentence := "The files " + legible.Name(name) + " and _x_/" + legible.Name(name) + " changed."
		if got := textsOf(inProse(sentence)); !reflect.DeepEqual(got, []reportText{{Text: sentence}}) {
			t.Errorf("the page reads %#v, want the one text %q", got, sentence)
		}
	}
}

// A note has code of its own beside the names of the project.
func TestANameOfANoteIsToldFromItsCodeInTheReport(t *testing.T) {
	for _, name := range oddNames {
		note := manifest.NoteOf("odd", func(in manifest.Naming) string {
			return "The files " + strings.Join(in.All([]string{name, name}), " and ") + " are left out: run `a <b> *`."
		})
		unseen := documentWith(analyzed(module)).Summary
		unseen.Manifest.Notes = []manifest.Note{note}

		document := reportDocumentOf(written(t, Report{Summary: unseen}))

		shown := legible.Name(name)
		want := []reportText{{Text: "The files " + shown + " and " + shown + " are left out: run "}, {Text: "a <b> *", Code: true}, {Text: "."}}
		sections := document.Sections
		if got := sections[len(sections)-1].Blocks[1].Items[0].Text; !reflect.DeepEqual(got, want) {
			t.Errorf("with the name %q the note is read as %#v, want %#v", name, got, want)
		}
	}
}

func TestAFenceThatNothingClosesIsAText(t *testing.T) {
	if got, want := textsOf("a `` b ` c"), []reportText{{Text: "a `` b ` c"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the text is read as %+v, want %+v", got, want)
	}
}

func TestADescriptionWithNamesThatHaveABackquoteHasNoCode(t *testing.T) {
	project := analyzed(module)
	issue := balance.Issue{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: "a", Target: "b", Description: "The files a`b.go and c`d.go changed together."}

	document := inJSON(t, reportDocumentOf(written(t, Report{Summary: documentWith(project, issue).Summary})))

	if want := "The files a`b.go and c`d.go changed together."; !strings.Contains(document, want) {
		t.Errorf("the document is\n%s\nwant it to have, in one text,\n%s", document, want)
	}
}

func TestASectionThatIsCalledContentsLeavesTheAddressToTheOneOfThePage(t *testing.T) {
	document := reportDocumentOf("# Report\n\n## Contents\n\n## Contents\n")

	if got := []string{document.Sections[0].Address, document.Sections[1].Address}; !reflect.DeepEqual(got, []string{"contents-2", "contents-3"}) {
		t.Errorf("the sections have the addresses %q, want none to be that of the table of contents", got)
	}
}

func TestAnEmptyLineEndsAListAndATable(t *testing.T) {
	document := reportDocumentOf("# Report\n\n- a\n- b\n\n- c\n\n| d |\n|---|\n| 1 |\n\n| e |\n|---|\n| 2 |\n")

	var got []string
	for _, block := range document.Blocks {
		got = append(got, fmt.Sprint(block.Kind, " ", len(block.Items), " ", block.Header, " ", len(block.Rows)))
	}
	if want := []string{"list 2 [] 0", "list 1 [] 0", "table 0 [d] 1", "table 0 [e] 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the blocks are %q, want %q", got, want)
	}
}

// withoutFences leaves of a report the backquotes that are of its names, by the ways in which it may write these.
func withoutFences(report string) string {
	const ofAName = "\x00"
	marks := []string{"\\`", ofAName}
	for _, name := range []string{"./a`b", "./`c", "./d``e`", "a`b/`x.go", "`c/x`.go", "a `shop`"} {
		marks = append(marks, asCode(name), strings.ReplaceAll(name, "`", ofAName))
	}
	return strings.ReplaceAll(strings.NewReplacer(append(marks, "`", "")...).Replace(report), ofAName, "`")
}

// wordsOf are the words of a text once no mark is told from the letter that it is, but for those of code.
func wordsOf(text string) []string {
	return strings.Fields(strings.NewReplacer("*", "", "|", " ", `\`, "", "#", " ", "-", " ", ">", " ").Replace(text))
}

// withoutRules leaves out of a report the lines below the headers of its tables.
func withoutRules(report string) string {
	var lines []string
	for line := range strings.Lines(report) {
		if strings.Trim(line, "|-\n") != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

// textOfDocument has each text of the document in its order, the parts of one text together.
func textOfDocument(document reportDocument) string {
	var text strings.Builder
	line := func(parts []reportText) {
		for _, each := range parts {
			text.WriteString(each.Text)
		}
		text.WriteString("\n")
	}
	blocks := func(blocks []reportBlock) {
		for _, block := range blocks {
			line(block.Text)
			for _, item := range block.Items {
				line(item.Text)
				for _, below := range item.Items {
					line(below.Text)
				}
			}
			text.WriteString(strings.Join(block.Header, "\n") + "\n")
			for _, row := range block.Rows {
				for _, cell := range row {
					line(cell)
				}
			}
		}
	}
	text.WriteString(document.Title + "\n")
	blocks(document.Blocks)
	for _, section := range document.Sections {
		text.WriteString(section.Title + "\n")
		blocks(section.Blocks)
	}
	return text.String()
}

func inJSON(t *testing.T, value any) string {
	t.Helper()
	text, err := json.MarshalIndent(value, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}
