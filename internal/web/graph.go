package web

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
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
	// Query asks for this same answer.
	Query string `json:"query"`
	Scope scope  `json:"scope"`
	// Filters have all their values, each with the couplings that there would be with it.
	Filters []filter `json:"filters"`
	// Nodes are the ends of the couplings and the packages of the scope that have none here.
	Nodes []node `json:"nodes"`
	// Couplings are the worst balanced first, and what only the history ties after them.
	Couplings []line `json:"couplings"`
	Summary   string `json:"summary"`
	// Alone are the packages of the scope with no coupling here.
	Alone []int `json:"alone"`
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
	Text  string `json:"text"`
	Query string `json:"query,omitempty"`
}

// beyond is what ties a directory to the rest of the project: how many they are, and the first of them.
type beyond struct {
	Text      string `json:"text,omitempty"`
	Count     int    `json:"count"`
	Couplings []line `json:"couplings"`
}

// picture has the couplings to draw, by their places in the list, or none. Text says why there is none, or what it lacks.
type picture struct {
	Couplings []int  `json:"couplings"`
	Text      string `json:"text,omitempty"`
}

type way struct {
	Path      string `json:"path"`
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
	give(w, file{"application/json", text})
}

// questionIn takes each name once, with one of the values that it may have.
func (g graphs) questionIn(query string) (question, *refusal) {
	asked := question{chosen: map[string]string{}}
	wrong := func(format string, a ...any) (question, *refusal) {
		return question{}, &refusal{http.StatusBadRequest, fmt.Sprintf(format, a...) + " A request is as /api/graph?directory=internal&strength=Functional"}
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return wrong("The request cannot be read.")
	}
	for name, given := range values {
		if len(given) != 1 || given[0] == "" {
			return wrong("%q has to have one value.", name)
		}
		switch {
		case name == "directory":
			asked.Directory = given[0]
		case name == "package":
			asked.Package = given[0]
		case !slices.Contains(filterNames, name):
			return wrong("Nothing is asked by the name %q.", name)
		case !slices.Contains(g.values[name], given[0]):
			return wrong("The filter %q has no value %q: it has %s.", name, given[0], strings.Join(g.values[name], ", "))
		default:
			asked.chosen[name] = given[0]
		}
	}
	switch {
	case asked.Directory != "" && asked.Package != "":
		return wrong("The couplings are of a directory or of a package, and not of both.")
	case asked.Directory != "" && !g.hasDirectory(asked.Directory):
		return question{}, &refusal{http.StatusNotFound, fmt.Sprintf("No directory %q of this analysis has more than one package below it.", asked.Directory)}
	case asked.Package != "" && g.placeOf(asked.Package) < 0:
		return question{}, &refusal{http.StatusNotFound, fmt.Sprintf("No package %q is in this analysis.", asked.Package)}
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
		Version: graphVersion, Project: g.document.Project, Title: asked.title(), Query: asked.query(), Scope: asked.scope,
		Nodes: []node{}, Couplings: []line{}, Alone: []int{}, LeftOut: []notice{}, Inside: []way{},
	}, map[node]int{}}
	shown := g.passing(asked, all)
	d.Filters = d.filtersOn(all)
	for _, each := range shown {
		d.Couplings = append(d.Couplings, d.lineOf(each))
	}
	linked := len(d.Nodes)
	d.addAlone()
	d.Summary = d.summary(linked)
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

func (q question) title() string {
	switch {
	case q.Package != "":
		return "The couplings of " + q.Package
	case q.Directory != "":
		return "The couplings inside " + q.Directory
	default:
		return "The couplings of the whole project"
	}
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
	return d.nodeOf(node{pkg.Path, "package", pkg.NotRead, d.of(scope{Package: pkg.Path})})
}

func (d *drawing) lineOf(each tie) line {
	told := line{
		From: d.packageAt(each.Source), Strength: each.Strength, Distance: each.Distance, Volatility: volatilityOf(each),
		Classification: each.Classification, Score: each.Score, References: each.References, History: each.History,
	}
	if each.Module != nil {
		told.To = d.nodeOf(node{Path: d.document.Modules[*each.Module].Path, Kind: "module"})
	} else {
		told.To = d.packageAt(each.Target)
	}
	if each.Issue != nil {
		found := d.document.Issues[*each.Issue]
		told.Issue = &issue{found.ID, found.Kind, found.Severity}
	}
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

func (d *drawing) addAlone() {
	linked := len(d.Nodes)
	for place := range d.document.Packages {
		if !d.has(d.scope, place) {
			continue
		}
		if at := d.packageAt(place); at >= linked {
			d.Alone = append(d.Alone, at)
		}
	}
}

func (d *drawing) summary(linked int) string {
	if len(d.Couplings) == 0 {
		return "No coupling is here."
	}
	order, history := ", the worst balance first", 0
	for _, each := range d.Couplings {
		if each.History {
			history++
		}
	}
	switch {
	case history == len(d.Couplings):
		order = ", which no code ties: the same commits changed them"
	case history > 0:
		order += fmt.Sprintf(", with %d that only the history shows at the end", history)
	}
	return fmt.Sprintf("%s between %s%s.", counted(len(d.Couplings), "coupling"), d.ends(linked), order)
}

// ends counts the packages and the modules among the first nodes, which are those of the couplings.
func (d *drawing) ends(linked int) string {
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
	for _, each := range across {
		switch {
		case each.History:
		case d.has(d.scope, each.Source):
			out++
		default:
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
	if len(across) > mostBeyond {
		d.Beyond.Text += fmt.Sprintf(" These are the %d with the worst balance.", mostBeyond)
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
		told.Text = fmt.Sprintf("%s would make a picture that nobody can follow: it has at most %d. Choose a directory, a package or a filter.",
			counted(count, "coupling"), mostLines)
	default:
		for place := range d.Couplings {
			told.Couplings = append(told.Couplings, place)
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
		{"out", "that it depends on"}, {"in", "that depend on it"}, {"together", "that changed together with it"},
	} {
		if count := counts[each.direction]; count > mostNeighbors {
			lacking = append(lacking, fmt.Sprintf("%d of the %d %s", mostNeighbors, count, each.what))
		}
	}
	switch {
	case len(told.Couplings) == 0:
		told.Text = "There is no coupling to draw."
	case len(lacking) > 0:
		told.Text = fmt.Sprintf("The picture has only %s, those with the worst balance. The list has all.", strings.Join(lacking, " and "))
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
		d.LeftOut = append(d.LeftOut, notice{fmt.Sprintf("The filters leave out %d of %s.", hidden, counted(considered, "coupling")), plain.query()})
	}
	if modules > 0 {
		d.LeftOut = append(d.LeftOut, notice{notHere(modules, "to modules outside the project"), d.with("modules", modulesShown)})
	}
	if d.Package == "" {
		return
	}
	if place := d.placeOf(d.Package); d.document.Packages[place].NotRead {
		d.LeftOut = append(d.LeftOut, notice{Text: "What it depends on is not known, as the analysis did not read it."})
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
				d.Inside = append(d.Inside, d.wayTo(scope{Directory: d.document.Directories[*entry.Directory].Path}))
			}
		}
	}
}

func (d *drawing) wayTo(other scope) way {
	told := way{Path: other.Directory, Query: d.of(other)}
	for place := range d.document.Packages {
		if d.has(other, place) {
			told.Packages++
		}
	}
	inside, _ := d.split(other)
	told.Couplings = len(d.passing(d.question, inside))
	told.Picture = fits(told.Couplings)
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
