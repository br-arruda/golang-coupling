package output

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// maxOfHistory is how many packages and how many pairs of files the history shows when not all are asked for.
const maxOfHistory = 10

// history tells what the commits of the window show, apart from what was judged of it.
func (r Report) history() string {
	const title = "## Change History\n"
	packages := r.Project.Packages()
	switch {
	case len(packages) == 0:
		return ""
	case !r.hasHistory():
		return title + "\n" + noEvidence + "\n"
	}
	return joined("\n", title,
		"### Packages with High Volatility\n", r.volatile(packages), r.arrivals(packages),
		"### Files That Changed Together\n", r.together())
}

const noEvidence = "The history gives no evidence here, so how often the packages changed, and which files changed together, is not known."

// hasHistory says whether the history gives evidence of a package.
func (s Summary) hasHistory() bool {
	return slices.ContainsFunc(s.Project.Packages(), func(pkg coupling.Package) bool {
		traits, _ := s.Project.Traits(pkg)
		return traits.Volatility.HistoryRead
	})
}

func (r Report) volatile(packages []coupling.Package) string {
	high := slices.DeleteFunc(slices.Clone(packages), func(pkg coupling.Package) bool { return r.evidence(pkg).Volatility() != coupling.HighVolatility })
	if len(high) == 0 {
		return "No package has High volatility.\n"
	}
	// They come by name, which is how those with as many commits stay.
	slices.SortStableFunc(high, func(a, b coupling.Package) int {
		return cmp.Compare(r.evidence(b).Commits, r.evidence(a).Commits)
	})
	var rows [][]string
	for _, pkg := range firstOf(high, r.All) {
		rows = append(rows, append([]string{r.quoted(pkg)}, commitsAndBasis(r.evidence(pkg))...))
	}
	return fmt.Sprintf("%d of %s, from the one with the most commits of the window%s.\n\n", len(rows),
		numbered(len(high), "%d package", "%d packages"), seeAll(len(rows), len(high))) +
		table([]string{"Package", "Commits", "Rests On"}, rows)
}

// arrivals tells the packages whose volatility is another with what their files did where they came from, or would be, and is empty for none.
func (r Report) arrivals(packages []coupling.Package) string {
	var rows [][]string
	for _, pkg := range packages {
		traits, _ := r.Project.Traits(pkg)
		if traits.Arrival == nil {
			continue
		}
		var from []string
		withAll := "the same"
		for _, areCounted := range []bool{true, false} {
			for _, each := range traits.Arrival.From {
				if each = each.Only(areCounted); len(each.Files) == 0 {
					continue
				}
				text := fmt.Sprintf("%d from %s", len(each.Files), asCode(legible.Name(each.Directory)))
				if changed := each.Changed(); changed > 0 {
					text += fmt.Sprintf(" (%d with changes)", changed)
				}
				if !areCounted {
					text += ", not counted"
					withAll = volatilityOf(traits.Arrival.WithAll)
				}
				from = append(from, text)
			}
		}
		rows = append(rows, []string{r.quoted(pkg), fmt.Sprint(traits.Arrival.Files), strings.Join(from, "; "), volatilityOf(traits.Volatility), volatilityOf(traits.Arrival.Without), withAll})
	}
	if len(rows) == 0 {
		return ""
	}
	return "### Packages with Files from Other Directories\n\n" +
		"The volatility of a package, and the grade, count the commits that changed these files where they were, but for those that are not counted. " +
		"That a file is the same is inferred: a commit removed the one and added the other with the same text or, those with changes, the same name and nearly all of the lines. " +
		"One that got another name too counts only with nothing but its package clause and its comments changed, and as the one file that left its directory and the one that came. " +
		"None is counted with fewer lines, though most, or where another file of the project had them too.\n\n" +
		table([]string{"Package", "Files", "Of These, Came Within the Window", "Volatility", "Without Their Commits There", "With Those Not Counted"}, rows)
}

// commitsAndBasis does not repeat the commits when it is them that the volatility rests on. Those of a package that the
// history does not cover are not known.
func commitsAndBasis(evidence coupling.VolatilityEvidence) []string {
	commits := atLeast(evidence.HistoryCut) + fmt.Sprint(evidence.Commits)
	switch {
	case !evidence.HistoryRead:
		return []string{"not known", basisOf(evidence)}
	case evidence.Basis() == coupling.HistoryBasis:
		return []string{commits, "its commits"}
	default:
		return []string{commits, basisOf(evidence)}
	}
}

func (r Report) together() string {
	if len(r.CoChanges) == 0 {
		return noneTogether + "\n"
	}
	var rows [][]string
	for _, each := range firstOf(balance.MostTogether(r.CoChanges), r.All) {
		commits, ratio := commitsAndRatio(each)
		rows = append(rows, []string{asCode(legible.Name(each.FirstFile)), asCode(legible.Name(each.SecondFile)), commits, ratio})
	}
	return whatTogetherShows + "\n\n" +
		fmt.Sprintf("%d of %s%s.\n\n", len(rows), pairsInOrder(len(r.CoChanges)), seeAll(len(rows), len(r.CoChanges))) +
		table([]string{"File", "File", "Commits Together", "Ratio"}, rows)
}

const noneTogether = "No two files of different packages changed together often enough to tell."

const whatTogetherShows = "This is what the history shows, evidence to confirm and not issues: the two files may share knowledge, or have " +
	"changed together by chance. Pairs between packages that refer to each other are listed too."

const whatRatioIs = "the commits that changed both over those of the file that changed less"

func pairsOfFiles(count int) string {
	return numbered(count, "%d pair", "%d pairs") + " of files of different packages"
}

func pairsInOrder(count int) string {
	return pairsOfFiles(count) + ", from the highest ratio: " + whatRatioIs
}

func commitsAndRatio(pair balance.CoChange) (commits, ratio string) {
	return atLeast(pair.HistoryCut) + fmt.Sprint(pair.Commits), fmt.Sprintf("%d%%", pair.Percentage())
}

func firstOf[T any](each []T, all bool) []T {
	if all {
		return each
	}
	return each[:min(maxOfHistory, len(each))]
}

func seeAll(shown, all int) string {
	if shown == all {
		return ""
	}
	return " — see --all"
}
