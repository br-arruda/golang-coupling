package output

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// PanelImpact is the impact of a change of a package for the pages of the panel. It tells what the text of --impact does, from
// the same search, and has in words all that a page says of it.
type PanelImpact struct {
	Impact
	// Ties are those of the project, found by TiesOf.
	Ties Ties
	// StrongestFirst is the order of who depends on the package directly, which else is by name, as --impact has it.
	StrongestFirst bool
	// Path is of the analyzed directory as the person wrote it, for the command that gives the same answer.
	Path string
	// IsPast says that the project is as it was at a commit, for which no command gives the answer.
	IsPast bool
}

// Ties are what is told of each coupling of a project by its two packages, the one that relies on the other first.
type Ties map[[2]coupling.Package]panelTie

type panelTie struct {
	strength   coupling.Strength
	references int
	text       string
}

// TiesOf finds them once for many impacts, as it goes through all the references of the project.
func TiesOf(project *coupling.Project) Ties {
	ties := Ties{}
	for _, each := range project.Couplings() {
		ties[[2]coupling.Package{each.Source, each.Target}] = panelTie{each.Strength, len(each.References), strengthInWords(each)}
	}
	return ties
}

// strengthInWords says the strength of a coupling, how many references it has, and of what strengths, the strongest first, when
// they are not of one.
func strengthInWords(c coupling.Coupling) string {
	text := fmt.Sprintf("Strength %s · %s", c.Strength, numbered(len(c.References), "%d reference", "%d references"))
	counts := countsOf(c)
	if len(counts) == 1 {
		return text
	}
	slices.SortFunc(counts, func(a, b strengthCount) int { return byStrength(a.is, b.is) })
	return text + ": " + strings.Join(listOf(counts, func(each strengthCount) string { return fmt.Sprintf("%d %s", each.count, each.is) }), ", ")
}

// byStrength puts the strongest first.
func byStrength(a, b coupling.Strength) int { return cmp.Compare(b.Value(), a.Value()) }

// A picture with more lines than these cannot be followed, which is the limit of the picture of the couplings, and one with more
// boxes than these in a step is higher than any screen.
const (
	maxLinesOfPicture = 60
	maxInAStep        = 20
)

// maxDepths is how many limits of the search a page offers.
const maxDepths = 5

// panelImpactVersion is of this document alone, as panelVersion is of that of the panel.
const panelImpactVersion = 1

// panelImpactDocument names the packages by their places in Nodes, from 0.
type panelImpactDocument struct {
	Version int    `json:"schema_version"`
	Project string `json:"project"`
	// Title ends with Name, which is the one of the package that changes, whose place is Package.
	Title   string            `json:"title"`
	Name    string            `json:"name"`
	Package int               `json:"package"`
	Nodes   []panelImpactNode `json:"nodes"`
	// MaxDepth is absent when the search had no limit, and Cut says that the limit left something out: then Total and the
	// count of who depends on the package through others are lower bounds, as the texts say.
	MaxDepth int    `json:"max_depth,omitempty"`
	Cut      bool   `json:"truncated"`
	Total    int    `json:"total"`
	Summary  string `json:"summary"`
	// Order is "strongest" when who depends on the package directly was asked for in that order, and absent for by name.
	Order string `json:"order,omitempty"`
	// Farthest is absent when no package depends on the one that changes through others.
	Farthest *panelFarthest `json:"farthest,omitempty"`
	// Depths are the first limits that leave something out, and the one of this search, with no limit at the end.
	Depths []panelDepth `json:"depths"`
	// Reached are the packages that depend on the one that changes, with those that depend on it directly first.
	Reached []panelReached     `json:"reached"`
	Groups  []panelImpactGroup `json:"groups"`
	// Couplings are the steps of the paths, one for each package that is reached and at the same place, from who relies on
	// the other: the picture has some of them.
	Couplings []panelStep        `json:"couplings"`
	Picture   panelImpactPicture `json:"picture"`
	Attention panelAttention     `json:"attention"`
	Kept      panelKept          `json:"kept"`
	// NotRead says what the analysis did not read of the code, where more may depend on the package. It is empty when it read all.
	NotRead string `json:"not_read,omitempty"`
}

type panelImpactNode struct {
	// Kind is "changed" for the package that changes, and "package" for any other.
	Kind string `json:"kind"`
	// Path and Name are those of the package in the document of the panel.
	Path string `json:"path"`
	Name string `json:"name"`
}

type panelDepth struct {
	// Steps is absent for no limit.
	Steps int `json:"steps,omitempty"`
	// Limit is what it is in words, and Text has how many packages are within it too.
	Limit string `json:"limit"`
	Text  string `json:"text"`
	// Chosen is of the one that this search had, which is no limit when it left nothing out.
	Chosen bool `json:"chosen,omitempty"`
}

// panelFarthest has the places in the list of those at the last step, by name. Text is before the name of the first.
type panelFarthest struct {
	Text    string `json:"text"`
	Reached []int  `json:"reached"`
}

type panelReached struct {
	Package int `json:"package"`
	Steps   int `json:"steps"`
	// Path goes from the package that changes to the one that is reached, as --impact writes it: each relies on the one before.
	Path []int `json:"path"`
	// Text is what the list says beside the name: the references to the package that changes, or how far from it the package is.
	Text string `json:"text"`
}

// panelImpactGroup is a part of the list. Title says how many there are, and that there are more when the search was cut; Text
// says their order, or why there is none. Count is how many were found.
type panelImpactGroup struct {
	Title   string `json:"title"`
	Text    string `json:"text"`
	Count   int    `json:"count"`
	Reached []int  `json:"reached"`
	// Other is the other order that the list may have. It is absent when there is none.
	Other *panelOrder `json:"other,omitempty"`
}

// panelOrder has the words of the way to an order, and its name as in Order.
type panelOrder struct {
	Text  string `json:"text"`
	Order string `json:"order,omitempty"`
}

// strongest is the name of an order in an address.
const strongest = "strongest"

type panelStep struct {
	From int `json:"from"`
	To   int `json:"to"`
	// Kind is "direct" for a coupling with the package that changes, and "through" for any other.
	Kind string `json:"kind"`
}

// panelImpactPicture has the places of the couplings that are drawn. Text says what it lacks, or why there is none.
type panelImpactPicture struct {
	Couplings []int  `json:"couplings"`
	Text      string `json:"text,omitempty"`
	// Only is what alone it has, where it has not all.
	Only string `json:"only,omitempty"`
}

// panelAttention has the level with its score, and what it means.
type panelAttention struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// panelKept says how to keep the answer. Command is absent when none can be written, and Text says why.
type panelKept struct {
	Text    string `json:"text"`
	Command string `json:"command,omitempty"`
}

// Write writes the document at once, on one line, as only the pages read it.
func (p PanelImpact) Write(w io.Writer) error { return writeOnOneLine(w, p.document()) }

func (p PanelImpact) document() panelImpactDocument {
	reach := p.Project.Reach(p.Of, p.MaxDepth)
	told := panelImpactDocument{
		Version: panelImpactVersion, Project: legible.Name(p.Name),
		Name: p.shownName(p.Of), MaxDepth: p.MaxDepth, Cut: reach.Cut, Total: len(reach.Paths), Farthest: farthestOf(reach),
		Depths: p.depths(reach.Cut), Attention: p.attention(reach), NotRead: p.notRead(), Kept: p.kept(),
	}
	told.Title = "What a change of " + told.Name + " may reach"
	p.addReached(&told, reach)
	told.Summary = p.summary(reach)
	told.Groups = p.groups(reach)
	if p.StrongestFirst {
		told.Order = strongest
	}
	told.Picture = pictureOf(reach, told)
	return told
}

// shownName has words for the package at the root, whose name is a dot.
func (p PanelImpact) shownName(pkg coupling.Package) string {
	if name := nameOf(p.Project, pkg); name != "." {
		return name
	}
	return "the package at the root of the project"
}

// stepsTo is how many steps there are from the package that changes to the end of a path.
func stepsTo(path []coupling.Package) int { return len(path) - 1 }

// farthest is how many steps away the last of those that were found is.
func farthest(reach coupling.Reach) int {
	if len(reach.Paths) == 0 {
		return 0
	}
	return stepsTo(reach.Paths[len(reach.Paths)-1])
}

// addReached puts in the document the packages and the paths, step by step, and those of a step by name, as --impact lists
// those of the first two.
func (p PanelImpact) addReached(told *panelImpactDocument, reach coupling.Reach) {
	places := map[coupling.Package]int{}
	nodeOf := func(pkg coupling.Package) int {
		place, isThere := places[pkg]
		if !isThere {
			place = len(told.Nodes)
			places[pkg] = place
			told.Nodes = append(told.Nodes, panelImpactNode{"package", p.addressOf(pkg), nameOf(p.Project, pkg)})
		}
		return place
	}
	told.Package = nodeOf(p.Of)
	told.Nodes[told.Package].Kind = "changed"
	paths := map[coupling.Package][]coupling.Package{}
	for _, path := range reach.Paths {
		paths[path[stepsTo(path)]] = path
	}
	told.Reached, told.Couplings = []panelReached{}, []panelStep{}
	for steps := 1; steps <= farthest(reach); steps++ {
		for _, pkg := range reach.At(steps) {
			path := listOf(paths[pkg], nodeOf)
			kind := "through"
			if steps == 1 {
				kind = "direct"
			}
			told.Reached = append(told.Reached, panelReached{path[steps], steps, path, p.wayTo(paths[pkg])})
			told.Couplings = append(told.Couplings, panelStep{path[steps], path[steps-1], kind})
		}
	}
}

// wayTo says how the package at the end of a path depends on the one that changes.
func (p PanelImpact) wayTo(path []coupling.Package) string {
	switch steps := stepsTo(path); steps {
	case 1:
		return p.tieOf(path[1]).text
	case 2:
		return "2 steps away, through " + p.shownName(path[1])
	default:
		return stepsInWords(steps) + " away, through " + p.shownName(path[1]) + " first"
	}
}

// tieOf is of a package that depends directly on the one that changes.
func (p PanelImpact) tieOf(pkg coupling.Package) panelTie {
	return p.Ties[[2]coupling.Package{pkg, p.Of}]
}

// addressOf leads to a package as the document of the panel does, which has its true path by it.
func (s Summary) addressOf(pkg coupling.Package) string {
	return addressOf(Panel{Summary: s}.pathOf(pkg))
}

func (p PanelImpact) summary(reach coupling.Reach) string {
	if len(reach.Paths) == 0 {
		return "No package of the project depends on it, so a change of it reaches no other."
	}
	bound, direct := atLeast(reach.Cut), len(reach.At(1))
	text := fmt.Sprintf("%s, %s%s of the project: %d %s on it directly",
		capitalized(bound+numbered(len(reach.Paths), "%d package", "%d packages")), bound, percentage(len(reach.Paths), len(p.Project.Packages())),
		direct, dependOrDepends(direct))
	last := farthest(reach)
	switch through := len(reach.Paths) - direct; {
	case reach.Cut:
		others := "more"
		if through > 0 {
			others = fmt.Sprintf("%s%d", bound, through)
		}
		text += fmt.Sprintf(", and %s through others. The search stopped at %s, so these are lower bounds.", others, stepsInWords(last))
	case through == 0:
		text += ", and none through others."
	default:
		text += fmt.Sprintf(", and %d through others, up to %s away.", through, stepsInWords(last))
	}
	return text
}

func capitalized(text string) string { return strings.ToUpper(text[:1]) + text[1:] }

func dependOrDepends(count int) string {
	if count == 1 {
		return "depends"
	}
	return "depend"
}

func stepsInWords(steps int) string { return numbered(steps, "%d step", "%d steps") }

// depths are of the whole search, whatever the limit of this one is.
func (p PanelImpact) depths(isCut bool) []panelDepth {
	whole := p.Project.Reach(p.Of, 0)
	depths, count := []panelDepth{}, 0
	within := func(limit string, count int) string {
		return capitalized(limit) + ": " + numbered(count, "%d package", "%d packages")
	}
	for steps := 1; steps < farthest(whole); steps++ {
		count += len(whole.At(steps))
		if steps <= maxDepths || steps == p.MaxDepth {
			limit := stepsInWords(steps)
			depths = append(depths, panelDepth{steps, limit, within(limit, count), isCut && steps == p.MaxDepth})
		}
	}
	const none = "no limit"
	return append(depths, panelDepth{Limit: none, Text: within(none, len(whole.Paths)), Chosen: !isCut})
}

// groups are those that depend on the package directly, and those that do so through others.
func (p PanelImpact) groups(reach coupling.Reach) []panelImpactGroup {
	direct := len(reach.At(1))
	near := panelImpactGroup{
		Title: fmt.Sprintf("Depend on it directly %d", direct), Text: "By name, with the strengths of the references.",
		Count: direct, Reached: upTo(0, direct),
	}
	if direct == 0 {
		near.Text = "No package of the project does."
	}
	if direct > 1 {
		near.Other = &panelOrder{"See the strongest first", strongest}
	}
	if direct > 1 && p.StrongestFirst {
		near.Text, near.Other = "The strongest first, among equals the most references, and then by name.", &panelOrder{Text: "See them by name"}
		packages := reach.At(1)
		slices.SortStableFunc(near.Reached, func(a, b int) int {
			one, other := p.tieOf(packages[a]), p.tieOf(packages[b])
			return cmp.Or(byStrength(one.strength, other.strength), cmp.Compare(other.references, one.references))
		})
	}
	far := panelImpactGroup{
		Title: "Depend on it through others", Count: len(reach.Paths) - direct, Reached: upTo(direct, len(reach.Paths)),
	}
	if far.Count > 0 || !reach.Cut {
		far.Title += fmt.Sprintf(" %s%d", atLeast(reach.Cut), far.Count)
	}
	const byPath = "Each has one of the shortest paths to the package that changes, and there may be others."
	switch {
	case far.Count == 0 && reach.Cut:
		far.Text = "The search went no farther than " + stepsInWords(p.MaxDepth) + ", and there are more beyond it."
	case far.Count == 0:
		far.Text = "No package of the project does."
	default:
		far.Text = "The nearest first, and those of one distance in the order of their names. " + byPath
	}
	if far.Count > 0 && reach.Cut {
		far.Text += " There are more beyond " + stepsInWords(p.MaxDepth) + "."
	}
	return []panelImpactGroup{near, far}
}

// upTo has the numbers from the first to the one before the end.
func upTo(first, end int) []int {
	places := make([]int, 0, end-first)
	for place := first; place < end; place++ {
		places = append(places, place)
	}
	return places
}

// farthestOf tells of the last step, and nothing when it is the first.
func farthestOf(reach coupling.Reach) *panelFarthest {
	last := farthest(reach)
	if last < 2 {
		return nil
	}
	count := len(reach.At(last))
	told := panelFarthest{"The farthest", upTo(len(reach.Paths)-count, len(reach.Paths))}
	if reach.Cut {
		told.Text += " of those found"
	}
	if count > 1 {
		told.Text += fmt.Sprintf(" are %d packages, each %s away. The first of them:", count, stepsInWords(last))
	} else {
		told.Text += " is " + stepsInWords(last) + " away:"
	}
	return &told
}

// pictureOf has every path, or those to the farthest packages when a person could not follow so many. When no package is
// reached through others it has none, as one step alone shows nothing more than the list.
func pictureOf(reach coupling.Reach, told panelImpactDocument) panelImpactPicture {
	all := len(told.Reached)
	switch {
	case all == 0:
		return panelImpactPicture{Couplings: []int{}, Text: "There is no path to draw."}
	case told.Farthest == nil:
		return panelImpactPicture{Couplings: []int{}, Text: "There is no path to draw: each package that was found depends on it directly."}
	case all <= maxLinesOfPicture && widestStep(reach) <= maxInAStep:
		return panelImpactPicture{Couplings: upTo(0, all)}
	}
	lines, ends := linesTo(told.Farthest.Reached, told)
	to := "the path to the farthest"
	switch count := len(told.Farthest.Reached); {
	case ends < count:
		to = fmt.Sprintf("the paths to %d of the %d farthest", ends, count)
	case count > 1:
		to = fmt.Sprintf("the paths to the %d farthest", count)
	}
	return panelImpactPicture{lines, fmt.Sprintf("Nobody could follow a picture of %d packages, so it has only %s. The list has them all.", all, to), to}
}

func widestStep(reach coupling.Reach) int {
	widest := 0
	for steps := 1; steps <= farthest(reach); steps++ {
		widest = max(widest, len(reach.At(steps)))
	}
	return widest
}

// linesTo has the lines of the paths to the first of these packages, and to how many of them, up to what a picture holds.
func linesTo(reached []int, told panelImpactDocument) (lines []int, ends int) {
	// The line at a place starts at the package that is reached at that place.
	lineOf := map[int]int{}
	for line, each := range told.Couplings {
		lineOf[each.From] = line
	}
	drawn := map[int]bool{}
	for _, place := range reached[:min(maxInAStep, len(reached))] {
		with := maps.Clone(drawn)
		for _, node := range told.Reached[place].Path[1:] {
			with[lineOf[node]] = true
		}
		if ends > 0 && len(with) > maxLinesOfPicture {
			break
		}
		drawn, ends = with, ends+1
	}
	return slices.Sorted(maps.Keys(drawn)), ends
}

func (p PanelImpact) attention(reach coupling.Reach) panelAttention {
	told := balance.AttentionTo(p.Project, p.Of, reach)
	return panelAttention{
		Title: fmt.Sprintf("Review attention: %s, %s%d of 100.", told.Level, atLeast(reach.Cut && told.Score < 100), told.Score),
		Text:  capitalized(attentionMeaning) + p.basis() + ".",
	}
}

// kept has the command that prints the document of --impact about the same package, up to the same limit.
func (p PanelImpact) kept() panelKept {
	if p.IsPast {
		return panelKept{Text: "No command keeps this answer: --impact tells what a change of the project as it is now may reach."}
	}
	changed := p.Project.DisplayName(p.Of)
	for _, each := range []struct{ what, word string }{{"name", changed}, {"path", p.Path}} {
		if !canBeShown(each.word) {
			return panelKept{Text: "No command that keeps this answer is shown, as the " + each.what + " " + legible.Name(each.word) + " has a character that cannot be written in one."}
		}
	}
	command := commandLine{arguments: []string{"golang-coupling", "--impact", changed, "--json"}}
	if p.MaxDepth > 0 {
		command.arguments = append(command.arguments, "--max-depth", strconv.Itoa(p.MaxDepth))
	}
	if p.Path != "" && p.Path != "." {
		command.arguments = append(command.arguments, NotAFlag(p.Path))
	}
	return panelKept{aboutShells([]commandLine{command}) + "To keep this answer in a file, run this where the panel was started, with the same options, and write there what it prints:", command.String()}
}

// notRead counts the notes of the run that are about the code: what they left out may depend on the package.
func (p PanelImpact) notRead() string {
	switch count := len(slices.DeleteFunc(slices.Clone(p.Manifest.Notes), manifest.Note.OnlyForFindings)); count {
	case 0:
		return ""
	case 1:
		return "A note of this run tells what was not read of the code: more packages may depend on it there."
	default:
		return fmt.Sprintf("%d notes of this run tell what was not read of the code: more packages may depend on it there.", count)
	}
}
