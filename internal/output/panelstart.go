package output

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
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
	// Order says what the ranking rests on and what is not in it.
	Order string `json:"order"`
	// Review is what to do about any of the packages, and None is said when there is none. One of the two is absent.
	Review string `json:"review,omitempty"`
	None   string `json:"none,omitempty"`
	// History says what the ranking lacks for want of a whole history, absent when it lacks nothing.
	History  string        `json:"history,omitempty"`
	Total    int           `json:"total"`
	Packages []panelRanked `json:"packages"`
}

type panelRanked struct {
	Package int `json:"package"`
	// Why has the weight of its issues and how far a change of it reaches.
	Why string `json:"why"`
	// Issues are those that count for the grade, and Others the rest of them, of which OthersLeftOut says how many there are.
	Issues        []int  `json:"issues"`
	Others        []int  `json:"others"`
	OthersLeftOut string `json:"others_left_out,omitempty"`
}

// panelTogether has every pair of files that --json has, in its order.
type panelTogether struct {
	// About says what the pairs show and what they do not, and Issues what those that are the evidence of an issue lead to.
	// Each is absent when there is nothing for it to be about.
	About  string `json:"about,omitempty"`
	Issues string `json:"issues,omitempty"`
	// None says why there is no pair.
	None string `json:"none,omitempty"`
	// Notes are what the history lacks and why, and Remedy what to do about it when no note says it.
	Notes  []string `json:"notes"`
	Remedy string   `json:"remedy,omitempty"`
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
	First   string `json:"file_a"`
	Second  string `json:"file_b"`
	Commits string `json:"commits"`
	Ratio   string `json:"ratio"`
	// Issue is the one that has the pair as its evidence, absent for none.
	Issue *int `json:"issue,omitempty"`
}

// whatRanks has the words of the help of --hotspots.
const whatRanks = "those whose issues weigh the most (8 each Critical one, 4 each High one and 2 each Medium one) and, among equals, " +
	"those whose change may reach the most packages"

func (p Panel) ranking(packages []panelPackage) panelRanking {
	ranked := balance.Hotspots(p.Project, p.Report.Issues)
	told := panelRanking{
		Order: "First come " + whatRanks + ". Low issues and diagnostics do not count for the grade and weigh nothing, so a package " +
			"with no other issue is not here.",
		Review: whatToReview, History: p.historyOfRanking(), Total: len(ranked),
	}
	if len(ranked) == 0 {
		told.Review, told.None = "", "No package has an issue that counts for the grade. "+noFinding
	}
	placeOfPackage := map[string]int{}
	for place, pkg := range packages {
		placeOfPackage[pkg.ImportPath] = place
	}
	placeOfIssue := map[balance.Issue]int{}
	for place, issue := range p.Report.Issues {
		placeOfIssue[issue] = place
	}
	places := func(issues []balance.Issue) []int {
		return listOf(issues, func(issue balance.Issue) int { return placeOfIssue[issue] })
	}
	told.Packages = listOf(ranked, func(each balance.Hotspot) panelRanked {
		others := onlyThose(each.Issues, func(issue balance.Issue) bool { return !issue.Graded() })
		why := whyRanked(each)
		return panelRanked{
			Package: placeOfPackage[each.Package.ImportPath], Why: strings.ToUpper(why[:1]) + why[1:],
			Issues: places(onlyThose(each.Issues, balance.Issue.Graded)), Others: places(others), OthersLeftOut: othersLeftOut(len(others)),
		}
	})
	return told
}

func othersLeftOut(count int) string {
	if count == 0 {
		return ""
	}
	return numbered(count, "%d other issue does not", "%d other issues do not") + " count for the grade"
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
			return note.Text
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
		pair := panelPair{First: each.FirstFile, Second: each.SecondFile}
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
		if len(told.Notes) == 0 {
			told.Remedy = "Each package is in a repository of its own below the analyzed directory: analyze the directory of one to have its history read."
		}
	}
	if leading := leadingToIssues(told.Pairs); len(leading) > 0 {
		told.Issues = numbered(len(leading), "%d of the pairs leads to an issue: it is the evidence", "%d of the pairs lead to an issue: each is the evidence") +
			" of a Hidden Coupling, a diagnostic: a place to look into, and no verdict."
		told.Lists = append(told.Lists, panelList{"issues", fmt.Sprintf("%d of %s.", len(leading), pairsInOrder(len(pairs))), len(leading), leading})
	}
	return told
}

// listsOf gives the lists of these pairs, which come from the highest ratio.
func listsOf(pairs []balance.CoChange) []panelList {
	if len(pairs) == 0 {
		return []panelList{}
	}
	places := make([]int, len(pairs))
	for i := range places {
		places[i] = i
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
