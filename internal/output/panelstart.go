package output

import (
	"cmp"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// panelStart is where to start: the packages to look at first, and what the history shows of the files. An issue and a package
// are told by their places in the lists of the document, from 0.
type panelStart struct {
	Ranking  panelRanking  `json:"ranking"`
	Together panelTogether `json:"changed_together"`
}

// panelRanking has every package that the command ranks for --hotspots, in its order.
type panelRanking struct {
	// Order says in a sentence what the ranking rests on, NotHere what is not in it, and Review what to do about any of the
	// packages. When there is none, only None is told, which says why.
	Order   string `json:"order,omitempty"`
	NotHere string `json:"not_here,omitempty"`
	Review  string `json:"review,omitempty"`
	None    string `json:"none,omitempty"`
	// History says what the ranking lacks for want of a whole history, absent when it lacks nothing.
	History  string `json:"history,omitempty"`
	Total    int    `json:"total"`
	Packages []int  `json:"packages"`
}

// panelRanked is why a package is in the ranking: its place, from 1, the weight of its issues and how far a change of it reaches.
type panelRanked struct {
	Place int    `json:"place"`
	Why   string `json:"why"`
}

// panelIssuesOf are the issues that have a package as their source or their target, by their places. Counted are those that
// count for the grade, and OthersLeftOut says how many the rest are.
type panelIssuesOf struct {
	Counted       []int  `json:"counted"`
	Others        []int  `json:"others"`
	OthersLeftOut string `json:"others_left_out,omitempty"`
}

// panelTogether has every pair of files that --json has, in its order.
type panelTogether struct {
	// About says what the pairs show and what they do not, and Issues how many are the evidence of an issue and what it is, which
	// the list of those says itself.
	// Each is absent when there is nothing for it to be about.
	About  string `json:"about,omitempty"`
	Issues string `json:"issues,omitempty"`
	// None says why there is no pair.
	None string `json:"none,omitempty"`
	// Notes are what the history lacks and why, and Remedy what to do about it when no note says it.
	Notes  []string `json:"notes"`
	Remedy string   `json:"remedy,omitempty"`
	// BaseSeverity says what the severities rest on when the history is no evidence.
	BaseSeverity string `json:"base_severity,omitempty"`
	// Total is absent when the history is no evidence.
	Total *int        `json:"total,omitempty"`
	Pairs []panelPair `json:"pairs"`
	// Lists are the ways to read the pairs, the first of them the order that --json has. There is none with no pair.
	Lists []panelList `json:"lists"`
}

// panelList is the pairs in an order, by their places. Order says how many they are and which order it is.
type panelList struct {
	Name  string `json:"name"`
	Order string `json:"order"`
	Total int    `json:"total"`
	Pairs []int  `json:"pairs"`
}

type panelPair struct {
	First  string `json:"file_a"`
	Second string `json:"file_b"`
	// FirstName and SecondName are what the terminal prints for a file, where it is another text.
	FirstName  string `json:"name_a,omitempty"`
	SecondName string `json:"name_b,omitempty"`
	Commits    string `json:"commits"`
	Ratio      string `json:"ratio"`
	// Issue is the one that has the pair as its evidence, absent for none.
	Issue *int `json:"issue,omitempty"`
}

// whatRanks has the words of the help of --hotspots.
const whatRanks = "those whose issues weigh the most (8 each Critical one, 4 each High one and 2 each Medium one) and, among equals, " +
	"those whose change may reach the most packages"

// rank gives each of these packages its issues, and its place to those that are ranked.
func (p Panel) rank(packages []panelPackage) panelRanking {
	placeOfIssue := map[balance.Issue]int{}
	for place, issue := range p.Report.Issues {
		placeOfIssue[issue] = place
	}
	issuesOf, placeOfPackage := balance.ByPackage(p.Report.Issues), map[string]int{}
	for place := range packages {
		pkg := &packages[place]
		placeOfPackage[pkg.is.ImportPath] = place
		pkg.Issues = issuesIn(issuesOf[pkg.is.ImportPath], placeOfIssue)
	}
	ranked := balance.Hotspots(p.Project, p.Report.Issues)
	told := panelRanking{Total: len(ranked), Packages: []int{}}
	switch {
	case len(ranked) > 0:
		told.Order = "First come " + whatRanks + "."
		told.NotHere = "Low issues and diagnostics do not count for the grade and weigh nothing, so a package with no other issue is not here."
		told.Review, told.History = "What to review: "+whatToReview, p.historyOfRanking()
	case len(p.Report.Issues) > 0:
		told.None = "No package is ranked, because no issue counts for the grade: Low issues and diagnostics weigh nothing."
	default:
		told.None = "No package is ranked, because no issue was found. " + noFinding
	}
	for i, each := range ranked {
		place, why := placeOfPackage[each.Package.ImportPath], whyRanked(each)
		packages[place].Ranked = &panelRanked{Place: i + 1, Why: strings.ToUpper(why[:1]) + why[1:]}
		told.Packages = append(told.Packages, place)
	}
	return told
}

// issuesIn is nil for no issue.
func issuesIn(issues []balance.Issue, places map[balance.Issue]int) *panelIssuesOf {
	if len(issues) == 0 {
		return nil
	}
	placesOf := func(isWanted func(balance.Issue) bool) []int {
		return listOf(onlyThose(issues, isWanted), func(issue balance.Issue) int { return places[issue] })
	}
	told := &panelIssuesOf{
		Counted: placesOf(balance.Issue.Graded),
		Others:  placesOf(func(issue balance.Issue) bool { return !issue.Graded() }),
	}
	switch others := len(told.Others); {
	case others > 0 && len(told.Counted) > 0:
		told.OthersLeftOut = numbered(others, "%d other issue does not", "%d other issues do not") + " count for the grade"
	case others > 0:
		told.OthersLeftOut = numbered(others, "%d issue does not", "%d issues do not") + " count for the grade"
	}
	return told
}

// historyOfRanking has the words of the notes of the manifest.
func (p Panel) historyOfRanking() string {
	switch {
	case !p.hasHistory():
		return "The history gives no evidence here, so the order rests on the code alone: " + manifest.OnlyDeclared + "."
	case p.noteOf("shallow-history") != "":
		return "The history lacks commits: " + manifest.AtWorstCase + "."
	default:
		return ""
	}
}

func (p Panel) noteOf(name string) string {
	for _, note := range p.Manifest.Notes {
		if note.Name == name {
			return legible.Words(note.Marked())
		}
	}
	return ""
}

func (p Panel) together() panelTogether {
	pairs := balance.MostTogether(p.CoChanges)
	told := panelTogether{Notes: []string{}, Lists: listsOf(pairs), Remedy: p.Manifest.ToReadHistory}
	if total := len(pairs); total > 0 || p.hasHistory() {
		told.Total = &total
	}
	for _, name := range []string{"history-not-read", "shallow-history", "mostly-wide-history", "wide-commits"} {
		if note := p.noteOf(name); note != "" {
			told.Notes = append(told.Notes, note)
		}
	}
	shownBy := p.shownByPairs()
	told.Pairs = listOf(pairs, func(each balance.CoChange) panelPair {
		pair := panelPair{
			First: textOf(each.FirstFile), FirstName: nameIfOther(each.FirstFile), Second: textOf(each.SecondFile), SecondName: nameIfOther(each.SecondFile),
		}
		pair.Commits, pair.Ratio = commitsAndRatio(each)
		if place, isShown := shownBy[bothFiles(each)]; isShown {
			pair.Issue = &place
		}
		return pair
	})
	switch {
	case len(pairs) > 0:
		told.About = whatTogetherShows
	case p.hasHistory():
		told.None = noneTogether
	default:
		told.None = noEvidence
		told.BaseSeverity = "Where the volatility is not known, the base severity of a finding that it weighs is its worst case: a volatility only " +
			"lowers a severity, and only when it is known."
		if len(told.Notes) == 0 {
			told.Remedy = "Each package is in a repository of its own below the analyzed directory: analyze the directory of one to have its history read."
		}
	}
	const evidence = " the evidence of a Hidden Coupling, a diagnostic: a place to look into, and no verdict."
	switch leading := leadingToIssues(told.Pairs); {
	case len(leading) == 0:
	case len(pairs) == 1:
		told.Issues = "It leads to an issue: it is" + evidence
	default:
		told.Issues = numbered(len(leading), "%d of the pairs leads to an issue: it is", "%d of the pairs lead to an issue: each is") + evidence
		all := pairsInOrder(len(pairs))
		told.Lists = append(told.Lists, panelList{
			"issues", numbered(len(leading), "%d of "+all+". It is", "%d of "+all+". Each is") + evidence, len(leading), leading,
		})
	}
	return told
}

// listsOf gives the lists of these pairs, which come from the highest ratio. A single pair has no other order.
func listsOf(pairs []balance.CoChange) []panelList {
	if len(pairs) == 0 {
		return []panelList{}
	}
	places := make([]int, len(pairs))
	for i := range places {
		places[i] = i
	}
	if len(pairs) == 1 {
		return []panelList{{"ratio", pairsInOrder(1) + ".", 1, places}}
	}
	byCommits := slices.Clone(places)
	slices.SortStableFunc(byCommits, func(a, b int) int { return cmp.Compare(pairs[b].Commits, pairs[a].Commits) })
	return []panelList{
		{"ratio", pairsInOrder(len(pairs)) + ". That is not the order of the commits together: a pair with more of them may be further down.", len(pairs), places},
		{"commits", pairsOfFiles(len(pairs)) + ", from the most commits together and, among equals, from the highest ratio: " + whatRatioIs + ".", len(pairs), byCommits},
	}
}

func leadingToIssues(pairs []panelPair) []int {
	var places []int
	for place, pair := range pairs {
		if pair.Issue != nil {
			places = append(places, place)
		}
	}
	return places
}

// shownByPairs are the places of the issues that have a pair of files as their evidence, by its files.
func (p Panel) shownByPairs() map[[2]string]int {
	places := map[[2]string]int{}
	for place, issue := range p.Report.Issues {
		if pair, ok := issue.FilesTogether(p.CoChanges); ok {
			places[bothFiles(pair)] = place
		}
	}
	return places
}

// bothFiles are the files of a pair, whichever it has first.
func bothFiles(pair balance.CoChange) [2]string {
	files := []string{pair.FirstFile, pair.SecondFile}
	slices.Sort(files)
	return [2]string(files)
}
