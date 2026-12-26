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

// arrivals tells the packages whose volatility would be another with what their files did where they came from, and is empty for none.
func (r Report) arrivals(packages []coupling.Package) string {
	var rows [][]string
	for _, pkg := range packages {
		traits, _ := r.Project.Traits(pkg)
		if traits.Arrival == nil {
			continue
		}
		from := listOf(traits.Arrival.From, func(each coupling.Origin) string {
			text := fmt.Sprintf("%d from %s", len(each.Files), asCode(legible.Name(each.Directory)))
			if changed := each.Changed(); changed > 0 {
				text += fmt.Sprintf(" (%d with changes)", changed)
			}
			return text
		})
		rows = append(rows, []string{r.quoted(pkg), fmt.Sprint(traits.Arrival.Files), strings.Join(from, ", "), volatilityOf(traits.Volatility), volatilityOf(traits.Arrival.Volatility)})
	}
	if len(rows) == 0 {
		return ""
	}
	return "### Packages with Files from Other Directories\n\n" +
		"The commits that changed these files where they were count for the directory that had them, and neither for the volatility of the package nor for the grade. " +
		"That these are the same files is inferred: they have the same text or, those with changes, all of it but the package clause, or the same name and most of the lines.\n\n" +
		table([]string{"Package", "Files", "Of These, Came Within the Window", "Volatility", "With Their Commits There"}, rows)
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
