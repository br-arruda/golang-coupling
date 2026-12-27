package web

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// A picture with more lines than these cannot be followed: with twice as many, each one crosses three times as many others.
// However many the boxes are, they are not limited: pairs that nothing else ties cross nothing. A package has only its own lines,
// which cross none either, so that what limits them is the height.
const (
	mostLines     = 60
	mostNeighbors = 20 // in each direction
	mostBeyond    = 20 // couplings of a directory with the rest of the project
)

const graphVersion = 1

// graph is the answer: the couplings of a part of the project that the filters let through, with all that a page says of them.
type graph struct {
	Version int    `json:"schema_version"`
	Project string `json:"project"`
	Title   string `json:"title"`
	// Name is the one of the scope, with which the title ends.
	Name string `json:"name"`
	// Query asks for this same answer.
	Query string `json:"query"`
	Scope scope  `json:"scope"`
	// Above are the whole project and each directory above the scope, from the outermost.
	Above []upwards `json:"above"`
	// Filters have all their values, each with the couplings that there would be with it.
	Filters []filter `json:"filters"`
	// Nodes are the ends of the couplings and the packages of the scope that have none here.
	Nodes []node `json:"nodes"`
	// Couplings are in the order of the document, which each group says.
	Couplings []line `json:"couplings"`
	// Groups are the parts of the list of the couplings.
	Groups  []group `json:"groups"`
	Summary string  `json:"summary"`
	// Ends are the packages and the modules of all these couplings, and the packages of the scope that have none.
	Ends ends `json:"ends"`
	// LeftOut says what is not here, each with the query that brings it, when one does.
	LeftOut []notice `json:"left_out"`
	Beyond  beyond   `json:"beyond"`
	Picture picture  `json:"picture"`
	// Inside are the directories of the scope, as the ways to a smaller one.
	Inside []way `json:"inside"`
}

// scope is the whole project when it names no directory and no package.
type scope struct {
	Directory string `json:"directory,omitempty"`
	Package   string `json:"package,omitempty"`
}

// upwards is a scope that has the one of the answer in it.
type upwards struct {
	// Path is empty for the whole project.
	Path  string `json:"path,omitempty"`
	Query string `json:"query"`
}

// group is a part of the list, with the places of its couplings there. Text says their order, or why there is none.
type group struct {
	Title     string `json:"title"`
	Text      string `json:"text"`
	Count     int    `json:"count"`
	Couplings []int  `json:"couplings"`
	// ScoresDiffer says that each row has to tell its own score.
	ScoresDiffer bool `json:"scores_differ,omitempty"`
}

// ends has places in the list of the nodes, in the order that Text says.
type ends struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	Count int    `json:"count"`
	Nodes []int  `json:"nodes"`
	// Alone are those with no coupling here.
	Alone []int `json:"alone"`
}

type filter struct {
	Name string `json:"name"`
	// Chosen is empty when the filter lets everything through.
	Chosen string  `json:"chosen,omitempty"`
	Values []value `json:"values"`
}

// value is a choice of a filter. The first one has no name: it is the one with which the filter was not asked for.
type value struct {
	Name  string `json:"name,omitempty"`
	Count int    `json:"count"`
	Query string `json:"query"`
}

type node struct {
	Path string `json:"path"`
	// Name is the one that a person reads in every text of the command.
	Name string `json:"name"`
	// Kind is "package" or "module", which is outside the project.
	Kind    string `json:"kind"`
	NotRead bool   `json:"not_read,omitempty"`
	// Query asks for the couplings of the package alone.
	Query string `json:"query,omitempty"`
}

// line is a coupling, from who relies on the other. Its ends are places in the list of the nodes.
type line struct {
	From int `json:"from"`
	To   int `json:"to"`
	// Direction is of the couplings of one package: "out" to what it depends on, "in" from what depends on it, and "together"
	// with what changed with it.
	Direction      string `json:"direction,omitempty"`
	Strength       string `json:"strength,omitempty"`
	Distance       string `json:"distance,omitempty"`
	Volatility     string `json:"volatility,omitempty"`
	Classification string `json:"classification,omitempty"`
	Score          string `json:"score,omitempty"`
	References     int    `json:"references,omitempty"`
	// History says that no code ties the two, so that there is no direction and no level.
	History bool   `json:"history,omitempty"`
	Issue   *issue `json:"issue,omitempty"`
}

type issue struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
}

type notice struct {
	Text string `json:"text"`
	// Link says what the query does; both are absent when nothing brings it.
	Link  string  `json:"link,omitempty"`
	Query *string `json:"query,omitempty"`
}

// beyond is what ties a directory to the rest of the project: how many they are, and the first of them.
type beyond struct {
	Text      string `json:"text,omitempty"`
	Count     int    `json:"count"`
	Couplings []line `json:"couplings"`
	// ScoresDiffer says that each row has to tell its own score.
	ScoresDiffer bool `json:"scores_differ,omitempty"`
}

// picture has the couplings to draw, by their places in the list, or none. Text says why there is none, or what it lacks.
type picture struct {
	Couplings []int  `json:"couplings"`
	Text      string `json:"text,omitempty"`
	// Only says what alone it has of the couplings of a direction that it lacks some of, and under "beyond" when it has none of
	// those with the rest of the project: the words after "the picture has only".
	Only map[string]string `json:"only,omitempty"`
}

type way struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Text says how much there is in it, and whether that makes a picture.
	Text      string `json:"text"`
	Packages  int    `json:"packages"`
	Couplings int    `json:"couplings"`
	// Picture says whether there is one for the directory with the same filters.
	Picture bool   `json:"picture"`
	Query   string `json:"query"`
}

// question is what a request asks for.
type question struct {
	scope
	chosen map[string]string
}

// The filters, in the order in which a person reads them. The name of each is the one of its levels in the document.
var filterNames = []string{"issue", "strength", "distance", "volatility", "modules"}

const (
	anyIssue     = "any"
	modulesShown = "shown"
	notKnown     = "Not known"
)

// graphs answers for one analysis.
type graphs struct {
	document analyzed
	values   map[string][]string
}

func graphsOf(document []byte) graphs {
	g := graphs{values: map[string][]string{"modules": {modulesShown}}}
	_ = json.Unmarshal(document, &g.document) // one that cannot be read has no coupling
	for name, levels := range g.document.Levels {
		for _, level := range levels {
			g.values[name] = append(g.values[name], level.Name)
		}
	}
	g.values["issue"] = append([]string{anyIssue}, g.values["issue"]...)
	return g
}

func (g graphs) answer(w http.ResponseWriter, query string) {
	asked, refused := g.questionIn(query)
	if refused != nil {
		refuse(w, refused.status, refused.why)
		return
	}
	text, _ := json.Marshal(g.graphFor(asked)) // it has only texts and numbers
	give(w, file{asJSON, text})
}

// questionIn refuses the first mistake of an address in the order that valuesIn has.
func (g graphs) questionIn(query string) (question, *refusal) {
	wrong := func(status int, format string, a ...any) (question, *refusal) {
		return question{}, &refusal{status, fmt.Sprintf(format, a...)}
	}
	names := append([]string{"directory", "package"}, filterNames...)
	values, refused := valuesIn(query, names, "which is neither a part of the project nor a filter: these are "+strings.Join(names, ", ")+".")
	if refused != nil {
		return question{}, refused
	}
	asked := question{scope{values["directory"], values["package"]}, map[string]string{}}
	for _, name := range filterNames {
		chosen, isAsked := values[name]
		if !isAsked {
			continue
		}
		if !slices.Contains(g.values[name], chosen) {
			return wrong(http.StatusBadRequest, "The filter %q has no value %s: it has %s.", name, legible.Repeated(chosen), strings.Join(g.values[name], ", "))
		}
		asked.chosen[name] = chosen
	}
	switch {
	case asked.Directory != "" && asked.Package != "":
		return wrong(http.StatusBadRequest, "The address has to say a directory or a package, and not both.")
	case asked.Directory != "" && !g.hasDirectory(asked.Directory):
		return wrong(http.StatusNotFound, "No directory %s of this analysis has more than one package below it.", legible.Repeated(asked.Directory))
	case asked.Package != "" && g.placeOf(asked.Package) < 0:
		return wrong(http.StatusNotFound, "No package %s is in this analysis.", legible.Repeated(asked.Package))
	}
	return asked, nil
}

func (g graphs) hasDirectory(path string) bool {
	for _, each := range g.document.Directories {
		if each.Path == path {
			return true
		}
	}
	return false
}

func (g graphs) placeOf(path string) int {
	for place, each := range g.document.Packages {
		if each.Path == path {
			return place
		}
	}
	return -1
}

// with gives the query with another value for a filter; an empty one takes the filter away.
func (q question) with(filter, value string) string {
	query := url.Values{}
	for name, chosen := range q.chosen {
		query.Set(name, chosen)
	}
	query.Del(filter)
	if value != "" {
		query.Set(filter, value)
	}
	return q.encoded(query)
}

func (q question) query() string { return q.with("", "") }

func (q question) encoded(query url.Values) string {
	if q.Directory != "" {
		query.Set("directory", q.Directory)
	}
	if q.Package != "" {
		query.Set("package", q.Package)
	}
	return query.Encode()
}

// of gives the query with the same filters for another scope.
func (q question) of(other scope) string { return question{other, q.chosen}.query() }

// allows says whether a filter lets a tie through. What only the history ties has no level, so a filter by one hides it, and
// nothing but the strength is known of a module.
func (g graphs) allows(name, chosen string, each tie) bool {
	switch name {
	case "modules":
		return each.Module == nil || chosen == modulesShown
	case "issue":
		return chosen == "" || each.Issue != nil && (chosen == anyIssue || g.document.Issues[*each.Issue].Kind == chosen)
	case "strength":
		return chosen == "" || each.Strength == chosen
	case "distance":
		return chosen == "" || each.Distance == chosen
	default:
		return chosen == "" || volatilityOf(each) == chosen
	}
}

func volatilityOf(each tie) string {
	if each.History {
		return ""
	}
	return cmp.Or(each.Volatility, notKnown)
}

// passes says whether all the filters but one, which may be none, let the tie through.
func (g graphs) passes(q question, each tie, but string) bool {
	for _, name := range filterNames {
		if name != but && !g.allows(name, q.chosen[name], each) {
			return false
		}
	}
	return true
}

// split gives the ties of the scope apart from those of a directory with the rest of the project.
func (g graphs) split(of scope) (inside, across []tie) {
	for _, each := range g.document.Couplings {
		if of.Package != "" {
			if g.has(of, each.Source) || each.Module == nil && g.has(of, each.Target) {
				inside = append(inside, each)
			}
			continue
		}
		source, target := g.has(of, each.Source), each.Module == nil && g.has(of, each.Target)
		switch {
		case source && (target || each.Module != nil):
			inside = append(inside, each)
		case source || target:
			across = append(across, each)
		}
	}
	return inside, across
}

func (g graphs) has(of scope, place int) bool {
	path := g.document.Packages[place].Path
	switch {
	case of.Package != "":
		return path == of.Package
	case of.Directory != "":
		return path == of.Directory || strings.HasPrefix(path, of.Directory+"/")
	default:
		return true
	}
}

// drawing puts in the answer what the filters let through.
type drawing struct {
	graphs
	question
	graph
	places map[node]int
}

func (g graphs) graphFor(asked question) graph {
	all, across := g.split(asked.scope)
	d := drawing{g, asked, graph{
		Version: graphVersion, Project: g.document.Project, Query: asked.query(), Scope: asked.scope, Above: g.above(asked),
		Nodes: []node{}, Couplings: []line{}, LeftOut: []notice{}, Inside: []way{},
	}, map[node]int{}}
	d.Title, d.Name = g.titleOf(asked.scope)
	shown := g.passing(asked, all)
	d.Filters = d.filtersOn(all)
	for _, each := range shown {
		d.Couplings = append(d.Couplings, d.lineOf(each))
	}
	linked := len(d.Nodes)
	d.Ends = d.allEnds(linked)
	d.Summary = d.summary(linked)
	d.Groups = d.groups()
	d.addBeyond(g.passing(asked, across))
	d.Picture = d.pictureOf()
	d.addLeftOut(all, shown)
	d.addInside()
	return d.graph
}

func (g graphs) passing(q question, ties []tie) []tie {
	var passing []tie
	for _, each := range ties {
		if g.passes(q, each, "") {
			passing = append(passing, each)
		}
	}
	return passing
}

func (g graphs) titleOf(of scope) (title, name string) {
	before := "The couplings of "
	switch {
	case of.Package != "":
		if name = g.document.Packages[g.placeOf(of.Package)].Name; name == "." {
			name = "the package at the root of the project"
		}
	case of.Directory != "":
		at := slices.IndexFunc(g.document.Directories, func(each directoryRead) bool { return each.Path == of.Directory })
		before, name = "The couplings inside ", directoryName(g.document.Directories[at])
	default:
		name = "the whole project"
	}
	return before + name, name
}

// directoryName is as the pages and the terminal have it.
func directoryName(directory directoryRead) string {
	return cmp.Or(directory.Name, "./"+directory.Path+"/")
}

func (g graphs) above(asked question) []upwards {
	if asked.scope == (scope{}) {
		return []upwards{}
	}
	var all []upwards
	path := cmp.Or(asked.Package, asked.Directory)
	for _, each := range g.document.Directories { // each of them comes after those that it is in
		if each.Path == "" || strings.HasPrefix(path, each.Path+"/") {
			all = append(all, upwards{each.Path, asked.of(scope{Directory: each.Path})})
		}
	}
	return all
}

// groups are the directions of a package, or what the code ties apart from what only the history does.
func (d *drawing) groups() []group {
	const byHistory = "No code ties the two, and the same commits changed them. It is evidence of the history, to confirm: it may be a chance."
	of := func(direction string) []int {
		places := []int{}
		for place, each := range d.Couplings {
			if each.History == (direction == "together") && (each.History || each.Direction == direction) {
				places = append(places, place)
			}
		}
		return places
	}
	told := func(title, direction, none string) group {
		places := of(direction)
		if len(places) == 0 {
			return group{title, none, 0, places, false}
		}
		lines := make([]line, len(places))
		for i, place := range places {
			lines[i] = d.Couplings[place]
		}
		order, differ := orderOf(lines, false)
		return group{title, order, len(places), places, differ}
	}
	groups := []group{}
	if d.Package == "" {
		if code := told("Couplings of the code", "", ""); code.Count > 0 {
			groups = append(groups, code)
		}
	} else {
		none := "No coupling that is here starts at it."
		if d.document.Packages[d.placeOf(d.Package)].NotRead {
			none = "Not known, as the analysis did not read this package."
		}
		groups = append(groups, told("Depends on", "out", none), told("Used by", "in", "No coupling that is here leads to it."))
	}
	if together := of("together"); len(together) > 0 {
		groups = append(groups, group{"Changed together, with no code between them", byHistory, len(together), together, false})
	}
	return groups
}

func (d *drawing) filtersOn(ties []tie) []filter {
	var filters []filter
	for _, name := range filterNames {
		told := filter{Name: name, Chosen: d.chosen[name]}
		for _, each := range append([]string{""}, d.values[name]...) {
			count := 0
			for _, coupling := range ties {
				if d.passes(d.question, coupling, name) && d.allows(name, each, coupling) {
					count++
				}
			}
			told.Values = append(told.Values, value{each, count, d.with(name, each)})
		}
		filters = append(filters, told)
	}
	return filters
}

func (d *drawing) nodeOf(told node) int {
	place, isThere := d.places[told]
	if !isThere {
		place = len(d.Nodes)
		d.places[told] = place
		d.Nodes = append(d.Nodes, told)
	}
	return place
}

func (d *drawing) packageAt(place int) int {
	pkg := d.document.Packages[place]
	return d.nodeOf(node{pkg.Path, pkg.Name, "package", pkg.NotRead, d.of(scope{Package: pkg.Path})})
}

func (d *drawing) lineOf(each tie) line {
	told := line{
		From: d.packageAt(each.Source), Strength: each.Strength, Distance: each.Distance, Volatility: volatilityOf(each),
		Classification: each.Classification, Score: each.Score, References: each.References, History: each.History,
	}
	if each.Module != nil {
		module := d.document.Modules[*each.Module]
		told.To = d.nodeOf(node{Path: module.Path, Name: cmp.Or(module.Name, module.Path), Kind: "module"})
	} else {
		told.To = d.packageAt(each.Target)
	}
	told.Issue = d.issueOf(each)
	if d.Package != "" {
		switch {
		case each.History:
			told.Direction = "together"
		case d.document.Packages[each.Source].Path == d.Package:
			told.Direction = "out"
		default:
			told.Direction = "in"
		}
	}
	return told
}

func (d *drawing) issueOf(each tie) *issue {
	if each.Issue == nil {
		return nil
	}
	found := d.document.Issues[*each.Issue]
	return &issue{found.ID, found.Kind, found.Severity}
}

// allEnds adds to the nodes, of which the first have couplings here, the packages of the scope that have none.
func (d *drawing) allEnds(linked int) ends {
	told := ends{Title: "Packages", Nodes: []int{}, Alone: []int{}}
	isHere := map[string]bool{}
	for _, each := range d.Nodes {
		isHere[each.Path] = each.Kind == "package" || isHere[each.Path]
	}
	for place, pkg := range d.document.Packages { // which are in the order of their names
		if !isHere[pkg.Path] && !d.has(d.scope, place) {
			continue
		}
		at := d.packageAt(place)
		told.Nodes = append(told.Nodes, at)
		if at >= linked {
			told.Alone = append(told.Alone, at)
		}
	}
	for at, each := range d.Nodes[:linked] {
		if each.Kind == "module" {
			told.Title = "Packages, and then modules outside the project"
			told.Nodes = append(told.Nodes, at)
		}
	}
	told.Count, told.Text = len(told.Nodes), "In the order of their names."
	if told.Title != "Packages" {
		told.Text = "The packages are in the order of their names."
	}
	if count := len(told.Alone); count > 0 {
		verb := "have"
		if count == 1 {
			verb = "has"
		}
		told.Text += fmt.Sprintf(" %s no coupling here.", counted(count, "package")+" "+verb)
	}
	return told
}

func (d *drawing) summary(linked int) string {
	if len(d.Couplings) == 0 {
		return "No coupling is here, so there is no picture."
	}
	how, history := "", 0
	for _, each := range d.Couplings {
		if each.History {
			history++
		}
	}
	switch {
	case history == len(d.Couplings):
		how = ", which no code ties: the same commits changed them"
	case history > 0:
		how = fmt.Sprintf(", %d of them only in the history", history)
	}
	return fmt.Sprintf("%s between %s%s.", counted(len(d.Couplings), "coupling"), d.linkedEnds(linked), how)
}

// linkedEnds counts the packages and the modules among the first nodes, which are those of the couplings.
func (d *drawing) linkedEnds(linked int) string {
	modules := 0
	for _, each := range d.Nodes[:linked] {
		if each.Kind == "module" {
			modules++
		}
	}
	packages := counted(linked-modules, "package")
	if modules == 0 {
		return packages
	}
	return packages + " and " + counted(modules, "module")
}

func (d *drawing) addBeyond(across []tie) {
	d.Beyond = beyond{Count: len(across), Couplings: []line{}}
	if len(across) == 0 {
		return
	}
	out, in := 0, 0
	var code []line
	for _, each := range across {
		if each.History {
			continue
		}
		code = append(code, line{Score: each.Score, Issue: d.issueOf(each)})
		if d.has(d.scope, each.Source) {
			out++
		} else {
			in++
		}
	}
	var parts []string
	for _, part := range []struct {
		count int
		where string
	}{{out, "from it"}, {in, "to it"}, {len(across) - out - in, "only in the history"}} {
		if part.count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", part.count, part.where))
		}
	}
	d.Beyond.Text = fmt.Sprintf("%s with the rest of the project: %s.", counted(len(across), "coupling"), strings.Join(parts, ", "))
	if len(code) > 0 {
		order, differ := orderOf(code, len(code) < len(across))
		d.Beyond.Text, d.Beyond.ScoresDiffer = d.Beyond.Text+" "+order, differ
		if len(code) < len(across) {
			d.Beyond.Text += " What only the history shows comes last."
		}
	}
	if len(across) > mostBeyond {
		d.Beyond.Text += fmt.Sprintf(" These are the first %d.", mostBeyond)
	}
	for _, each := range across[:min(len(across), mostBeyond)] {
		d.Beyond.Couplings = append(d.Beyond.Couplings, d.lineOf(each))
	}
}

func (d *drawing) pictureOf() picture {
	if d.Package != "" {
		return d.pictureOfPackage()
	}
	told := picture{Couplings: []int{}}
	switch count := len(d.Couplings); {
	case count == 0:
		told.Text = "There is no coupling to draw."
	case !fits(count):
		told.Text = fmt.Sprintf("%s would make a picture that nobody can follow: it has at most %d.",
			counted(count, "coupling"), mostLines)
	default:
		for place := range d.Couplings {
			told.Couplings = append(told.Couplings, place)
		}
		if d.Beyond.Count > 0 {
			told.Only = map[string]string{"beyond": "the couplings inside " + d.Name}
		}
	}
	return told
}

func fits(lines int) bool { return lines > 0 && lines <= mostLines }

// pictureOfPackage has the first of each direction.
func (d *drawing) pictureOfPackage() picture {
	told, counts := picture{Couplings: []int{}}, map[string]int{}
	for place, each := range d.Couplings {
		if counts[each.Direction]++; counts[each.Direction] <= mostNeighbors {
			told.Couplings = append(told.Couplings, place)
		}
	}
	var lacking []string
	for _, each := range []struct{ direction, what string }{
		{"out", "that %s depends on"}, {"in", "that depend on %s"}, {"together", "that changed together with %s"},
	} {
		if count := counts[each.direction]; count > mostNeighbors {
			first := fmt.Sprintf("the first %d of the %d ", mostNeighbors, count)
			lacking = append(lacking, first+fmt.Sprintf(each.what, "it"))
			if told.Only == nil {
				told.Only = map[string]string{}
			}
			told.Only[each.direction] = first + fmt.Sprintf(each.what, d.Name)
		}
	}
	switch {
	case len(told.Couplings) == 0:
		told.Text = "There is no coupling to draw."
	case len(lacking) > 0:
		told.Text = fmt.Sprintf("The picture has only %s, in the order of the list, which has all.", strings.Join(lacking, " and "))
	}
	return told
}

func (d *drawing) addLeftOut(all, shown []tie) {
	modules, considered := 0, 0
	for _, each := range all {
		if d.allows("modules", d.chosen["modules"], each) {
			considered++
		} else {
			modules++
		}
	}
	if hidden := considered - len(shown); hidden > 0 {
		plain := question{d.scope, map[string]string{}}
		if chosen := d.chosen["modules"]; chosen != "" {
			plain.chosen["modules"] = chosen
		}
		d.LeftOut = append(d.LeftOut, notice{fmt.Sprintf("The filters leave out %d of %s.", hidden, counted(considered, "coupling")), "Take the filters away", new(plain.query())})
	}
	if modules > 0 {
		d.LeftOut = append(d.LeftOut, notice{notHere(modules, "to modules outside the project"), "Show the modules", new(d.with("modules", modulesShown))})
	}
	if d.Package == "" {
		return
	}
	near, among := map[int]bool{}, 0
	for _, each := range shown {
		if each.Module == nil {
			near[each.Source], near[each.Target] = true, true
		}
	}
	for _, each := range d.document.Couplings {
		if each.Module == nil && near[each.Source] && near[each.Target] && !d.has(d.scope, each.Source) && !d.has(d.scope, each.Target) {
			among++
		}
	}
	if among > 0 {
		d.LeftOut = append(d.LeftOut, notice{Text: notHere(among, "of these packages with each other")})
	}
}

// addInside tells the directories that are entries of the one of the scope.
func (d *drawing) addInside() {
	if d.Package != "" {
		return
	}
	for _, directory := range d.document.Directories {
		if directory.Path != d.Directory {
			continue
		}
		for _, entry := range directory.Entries {
			if entry.Directory != nil {
				d.Inside = append(d.Inside, d.wayTo(d.document.Directories[*entry.Directory]))
			}
		}
	}
}

func (d *drawing) wayTo(directory directoryRead) way {
	other := scope{Directory: directory.Path}
	told := way{Path: directory.Path, Name: directoryName(directory), Query: d.of(other)}
	for place := range d.document.Packages {
		if d.has(other, place) {
			told.Packages++
		}
	}
	inside, _ := d.split(other)
	told.Couplings = len(d.passing(d.question, inside))
	told.Picture = fits(told.Couplings)
	told.Text = fmt.Sprintf("%s, %s: ", counted(told.Packages, "package"), counted(told.Couplings, "coupling"))
	switch {
	case told.Picture:
		told.Text += "has a picture"
	case told.Couplings == 0:
		told.Text = counted(told.Packages, "package") + ", no coupling here"
	default:
		told.Text += "too many for a picture"
	}
	return told
}

func notHere(count int, which string) string {
	verb := "are"
	if count == 1 {
		verb = "is"
	}
	return fmt.Sprintf("%s %s %s not here.", counted(count, "coupling"), which, verb)
}

func counted(count int, what string) string {
	if count == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", count, what)
}
