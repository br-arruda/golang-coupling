package output

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func TestTheReportOfThePanelHasASectionForEachHeadingAndAKindForEachForm(t *testing.T) {
	const report = "# Report\n\n**Project**: `shop`\n\n" +
		"## First ✅\n\nA **bold one** and 2 \\* 3 \\< 7, of `a/**` and `b\\*`.\n\n- **`x` → y**\n  - below\n- z\n\n> quoted\n> again\n\n" +
		"### Below (2 instances)\n\n| Name | Count | % |\n|---|---|---|\n| `a | b` | 3 | <1% |\n| c |  | 99% |\n\n" +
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
	for _, directory := range []string{"<b>x</b>", "a|b", "a | b", "a`b", "**c**", "- d", "# e", `f\*g`, "<script>alert(1)</script>"} {
		pkg := in(directory)
		hostile.AddPackage(pkg)
		hostile.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg), Functions: 1})
		refer(hostile, in("main"), pkg, coupling.VariableWrite)
	}
	for name, report := range map[string]Report{
		"the shop":           {Summary: whole.Summary, Files: 21, CoChanges: whole.CoChanges, All: true},
		"nothing in it":      {Summary: documentWith(analyzed(module)).Summary},
		"names that are odd": {Summary: documentWith(hostile).Summary, All: true},
	} {
		t.Run(name, func(t *testing.T) {
			text := written(t, report)

			document := reportDocumentOf(text)

			if got, want := wordsOf(textOfDocument(document)), wordsOf(withoutRules(text)); !reflect.DeepEqual(got, want) {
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

	if !strings.Contains(document, `{"text":"./<b>x</b>","code":true}`) {
		t.Errorf("the document is\n%s\nwant the name of the package as a text", document)
	}
}

// wordsOf are the words of a text once no mark is told from the letter that it is.
func wordsOf(text string) []string {
	return strings.Fields(strings.NewReplacer("*", "", "`", "", "|", " ", `\`, "", "#", " ", "-", " ", ">", " ").Replace(text))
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
