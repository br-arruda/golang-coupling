package output

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// PanelReport is the report for its page of the panel. The page draws a document and reads no Markdown.
type PanelReport struct{ Report }

// Write writes the document at once. It is read from the text that the command prints, so that the two never differ.
func (p PanelReport) Write(w io.Writer) error {
	var text strings.Builder
	if err := p.Report.Write(&text); err != nil {
		return err
	}
	return writeOnOneLine(w, reportDocumentOf(text.String()))
}

// reportDocument is of the pages of the panel alone, as the panelDocument is.
type reportDocument struct {
	Version int    `json:"schema_version"`
	Title   string `json:"title"`
	// Blocks are those above the first section.
	Blocks []reportBlock `json:"blocks"`
	// Sections are in the order of the report. One of the level 3 is a part of the last one of the level 2 before it.
	Sections []reportSection `json:"sections"`
}

type reportSection struct {
	Level int    `json:"level"`
	Title string `json:"title"`
	// Address tells the section from the others in a link. It has nothing of a count in the title, which changes from one
	// analysis to the next.
	Address string        `json:"address"`
	Blocks  []reportBlock `json:"blocks"`
}

// reportBlock is a paragraph or a quote, which have a text, a list, which has items, or a table.
type reportBlock struct {
	Kind   string           `json:"kind"`
	Text   []reportText     `json:"text,omitempty"`
	Items  []reportItem     `json:"items,omitempty"`
	Header []string         `json:"header,omitempty"`
	Rows   [][][]reportText `json:"rows,omitempty"`
	// Numbers are the columns of the table, from 0, in which every row has a number.
	Numbers []int `json:"numbers,omitempty"`
}

type reportItem struct {
	Text  []reportText `json:"text"`
	Items []reportItem `json:"items,omitempty"`
}

// reportText is a part of a text, all in one form.
type reportText struct {
	Text string `json:"text"`
	Bold bool   `json:"bold,omitempty"`
	Code bool   `json:"code,omitempty"`
}

const (
	paragraph = "paragraph"
	quote     = "quote"
	list      = "list"
	aTable    = "table"
)

// contentsAddress is of the table of contents, which the page has and the report does not.
const contentsAddress = "contents"

// reportReading reads a report by its lines, in the forms that Report writes. A line in no other form is a paragraph, so that
// no word is lost.
type reportReading struct {
	document  reportDocument
	addresses map[string]bool
	// open is the kind of the block that the next line may go on with, empty after an empty line.
	open string
}

func reportDocumentOf(report string) reportDocument {
	reading := reportReading{addresses: map[string]bool{contentsAddress: true}}
	reading.document = reportDocument{Version: panelVersion, Blocks: []reportBlock{}, Sections: []reportSection{}}
	for line := range strings.Lines(report) {
		reading.read(strings.TrimSuffix(line, "\n"))
	}
	return reading.document
}

func (r *reportReading) read(line string) {
	form, text := formOf(line)
	switch {
	case line == "":
		r.open = ""
	case form == "# " && r.document.Title == "":
		r.document.Title = text
	case form == "## ":
		r.section(2, text)
	case form == "### ":
		r.section(3, text)
	case form == "  - " && r.open == list:
		items := r.block(list).Items
		last := &items[len(items)-1]
		last.Items = append(last.Items, reportItem{Text: textsOf(text)})
	case form == "- ":
		block := r.block(list)
		block.Items = append(block.Items, reportItem{Text: textsOf(text)})
	case form == "> ":
		r.lone(quote, text)
	case strings.HasPrefix(line, "|"):
		r.row(line)
	default:
		r.lone(paragraph, line)
	}
}

// lone puts a block that is one line.
func (r *reportReading) lone(kind, line string) {
	r.open = ""
	r.block(kind).Text = textsOf(line)
}

// formOf tells the mark at the start of a line from what follows it.
func formOf(line string) (form, text string) {
	for _, form := range []string{"# ", "## ", "### ", "  - ", "- ", "> "} {
		if text, isIt := strings.CutPrefix(line, form); isIt {
			return form, text
		}
	}
	return "", line
}

func (r *reportReading) section(level int, title string) {
	r.document.Sections = append(r.document.Sections, reportSection{level, title, r.addressOf(title), []reportBlock{}})
	r.open = ""
}

// addressOf gives the words of a title without what is in parentheses at its end, and a number when another section has them.
func (r *reportReading) addressOf(title string) string {
	if before, _, hasEnd := strings.Cut(title, " ("); hasEnd {
		title = before
	}
	words := strings.FieldsFunc(strings.ToLower(title), func(letter rune) bool {
		return letter > unicode.MaxASCII || !unicode.IsLetter(letter) && !unicode.IsDigit(letter)
	})
	address := strings.Join(words, "-")
	if address == "" {
		address = "section"
	}
	first := address
	for number := 2; r.addresses[address]; number++ {
		address = fmt.Sprintf("%s-%d", first, number)
	}
	r.addresses[address] = true
	return address
}

// block is the one of this kind that is open, or a new one below what was read.
func (r *reportReading) block(kind string) *reportBlock {
	blocks := &r.document.Blocks
	if sections := r.document.Sections; len(sections) > 0 {
		blocks = &sections[len(sections)-1].Blocks
	}
	if r.open != kind {
		*blocks = append(*blocks, reportBlock{Kind: kind})
		r.open = kind
	}
	return &(*blocks)[len(*blocks)-1]
}

// aNumber is what a column of numbers has in every row.
var aNumber = regexp.MustCompile(`^[<>]?\d+(\.\d+)?%?$`)

func (r *reportReading) row(line string) {
	isHeader := r.open != aTable
	table := r.block(aTable)
	switch {
	case isHeader:
		for i, cell := range cellsOf(line) {
			table.Header = append(table.Header, plainOf(cell))
			table.Numbers = append(table.Numbers, i)
		}
	case strings.Trim(line, "|-") != "":
		cells := cellsOf(line)
		table.Rows = append(table.Rows, cells)
		table.Numbers = slices.DeleteFunc(table.Numbers, func(column int) bool {
			return column >= len(cells) || !aNumber.MatchString(plainOf(cells[column]))
		})
	}
}

func plainOf(texts []reportText) string {
	return strings.Join(listOf(texts, func(each reportText) string { return each.Text }), "")
}

// cellsOf gives the cells of a row. What is code may have the mark that is between two of them.
func cellsOf(line string) [][]reportText {
	line = strings.TrimSuffix(strings.TrimPrefix(line, "| "), " |")
	var cells [][]reportText
	start := 0
	for at := 0; at < len(line); {
		switch {
		case strings.HasPrefix(line[at:], " | "):
			cells = append(cells, textsOf(line[start:at]))
			at += len(" | ")
			start = at
		default:
			_, _, length := codeAt(line[at:])
			at += length
		}
	}
	return append(cells, textsOf(line[min(start, len(line)):]))
}

// codeAt tells what is between a run of backquotes at the start of a text and the next run of as many, as asCode writes it, and
// how long that is with both. A run that no other closes is as many letters, and any other letter is one.
func codeAt(text string) (code string, isCode bool, length int) {
	fence := lengthOfRun(text)
	for at := fence; fence > 0 && at < len(text); {
		run := lengthOfRun(text[at:])
		if run == fence {
			return withoutPadding(text[fence:at]), true, at + run
		}
		at += max(run, 1)
	}
	return "", false, max(fence, 1)
}

func lengthOfRun(text string) int { return len(text) - len(strings.TrimLeft(text, "`")) }

func withoutPadding(code string) string {
	if isPadded(code) {
		return code[1 : len(code)-1]
	}
	return code
}

const boldMark = "**"

// textsOf tells apart what is bold and what is code. A mark that nothing closes is a letter as any other.
func textsOf(line string) []reportText {
	texts := []reportText{}
	isBold := false
	var plain strings.Builder
	end := func() {
		if plain.Len() > 0 {
			texts = append(texts, reportText{Text: plain.String(), Bold: isBold})
			plain.Reset()
		}
	}
	for at := 0; at < len(line); {
		rest := line[at:]
		code, isCode, length := codeAt(rest)
		switch {
		case isCode:
			end()
			texts = append(texts, reportText{Text: code, Bold: isBold, Code: true})
			at += length
		case isEscaped(rest):
			plain.WriteByte(rest[1])
			at += 2
		case strings.HasPrefix(rest, boldMark) && (isBold || hasBoldMark(rest[len(boldMark):])):
			end()
			isBold = !isBold
			at += len(boldMark)
		default:
			plain.WriteString(rest[:length])
			at += length
		}
	}
	end()
	return texts
}

// isEscaped says whether the text starts with a letter that inMarkdown or inProse kept from being read as a mark.
func isEscaped(text string) bool {
	return len(text) > 1 && text[0] == '\\' && strings.IndexByte("\\*<`", text[1]) >= 0
}

func hasBoldMark(text string) bool {
	for at := 0; at < len(text); {
		switch {
		case isEscaped(text[at:]):
			at += 2
		case strings.HasPrefix(text[at:], boldMark):
			return true
		default:
			_, _, length := codeAt(text[at:])
			at += length
		}
	}
	return false
}
