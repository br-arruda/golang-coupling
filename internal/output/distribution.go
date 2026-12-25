package output

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// What each level says to a person who does not know the model.
var (
	reliance = map[string]string{
		"Contract":   "What the other package offers: its functions, types, constants and interfaces",
		"Model":      "The shape of its data: the fields of its structs",
		"Functional": "A state that the two share: it writes a variable of the other package",
		"Intrusive":  "What the other package does not offer, reached with go:linkname or unsafe",
	}
	places = map[string]string{
		"Adjacent":  "Above, below or beside the source, in the directories of one module",
		"Different": "Anywhere else in the project",
	}
	effects = map[string]string{
		"Low":     "What does not change makes up for any strength and distance",
		"Medium":  "Makes up for them in part",
		"High":    "Makes up for nothing: the strength and the distance have to",
		"Unknown": "Not known, so it weighs as High",
	}
)

// distribution counts the couplings between packages of the project by each dimension, and shows the worst balanced.
func (r Report) distribution() string {
	inside, _ := r.couplings()
	if len(inside) == 0 {
		return ""
	}
	return joined("\n", "## Coupling Distribution\n",
		"The shares are over the "+numbered(len(inside), "%d coupling", "%d couplings")+" between packages of the project.\n",
		"### By Integration Strength\n", strengths.table(inside, "Strength", "What the source relies on", reliance),
		"### By Distance\n", distances.table(inside, "Distance", "Where the target is", places),
		"### By Volatility\n", volatilities(inside).table(inside, "Volatility", "Effect on the balance", effects),
		r.worstBalanced(inside),
	)
}

func (d dimension) table(couplings []coupling.Coupling, name, meaning string, meanings map[string]string) string {
	counts := countBy(couplings, d.levelOf)
	var rows [][]string
	for _, level := range d.levels {
		rows = append(rows, []string{level, fmt.Sprint(counts[level]), percentage(counts[level], len(couplings)), meanings[level]})
	}
	return table([]string{name, "Count", "%", meaning}, rows)
}

// table is one of Markdown, which reads a "|" of a cell as the end of it, in code too, but after a "\".
func table(header []string, rows [][]string) string {
	text := "| " + strings.Join(header, " | ") + " |\n" + strings.Repeat("|---", len(header)) + "|\n"
	for _, row := range rows {
		text += "| " + strings.Join(listOf(row, func(cell string) string { return strings.ReplaceAll(cell, "|", `\|`) }), " | ") + " |\n"
	}
	return text
}

// maxWorst is how many of the couplings that score below 1 are listed.
const maxWorst = 10

func (r Report) worstBalanced(inside []coupling.Coupling) string {
	const title = "### Worst Balanced Couplings\n"
	total := len(inside)
	worst := slices.DeleteFunc(inside, isBalanced)
	if len(worst) == 0 {
		return joined("\n", title, "Every coupling between packages of the project scores 1, so none is listed.\n")
	}
	// They come by the names of their packages, which is how those that are equal here stay.
	slices.SortStableFunc(worst, func(a, b coupling.Coupling) int { return cmp.Compare(a.Score(), b.Score()) })
	listed := ""
	if len(worst) > maxWorst {
		listed = fmt.Sprintf("; the first %d are listed", maxWorst)
	}
	var rows [][]string
	for _, each := range worst[:min(maxWorst, len(worst))] {
		rows = append(rows, []string{
			r.quoted(each.Source), r.quoted(each.Target),
			strengths.levelOf(each), distances.levelOf(each), string(each.Volatility),
			scoreText(each.Score()), classificationOf(each).name, strongestReference(each),
		})
	}
	return joined("\n", title,
		fmt.Sprintf("Below a score of 1: %d of %s between packages of the project%s, from the lowest score.\n",
			len(worst), numbered(total, "%d coupling", "%d couplings"), listed),
		table([]string{"Source", "Target", "Strength", "Distance", "Volatility", "Score", "Classification", "Strongest Reference"}, rows))
}

func (r Report) quoted(pkg coupling.Package) string { return asCode(nameOf(r.Project, pkg)) }

// strongestReference names the first of the strongest kind, the one that the description of an issue names too. A coupling
// that scores below 1 is strong, and the references that make one strong all have a name.
func strongestReference(c coupling.Coupling) string {
	at := slices.IndexFunc(c.References, func(each coupling.Reference) bool { return each.Kind.Strength() == c.Strength })
	reference := c.References[at]
	return fmt.Sprintf("%s of %s at %s", reference.Kind, asCode(legible.Name(reference.Name)), inProse(placeOf(reference.File, reference.Line)))
}
