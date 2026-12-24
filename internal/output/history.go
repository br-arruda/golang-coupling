package output

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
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
	case !slices.ContainsFunc(packages, func(pkg coupling.Package) bool { return r.evidence(pkg).HistoryRead }):
		return title + "\nThe history gives no evidence here, so how often the packages changed, and which files changed together, is not known.\n"
	}
	return joined("\n", title,
		"### Packages with High Volatility\n", r.volatile(packages),
		"### Files That Changed Together\n", r.together())
}

func (r Report) volatile(packages []coupling.Package) string {
	high := slices.DeleteFunc(packages, func(pkg coupling.Package) bool { return r.evidence(pkg).Volatility() != coupling.HighVolatility })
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
		return "No two files of different packages changed together often enough to tell.\n"
	}
	var rows [][]string
	for _, each := range firstOf(balance.MostTogether(r.CoChanges), r.All) {
		rows = append(rows, []string{
			"`" + each.FirstFile + "`", "`" + each.SecondFile + "`",
			atLeast(each.HistoryCut) + fmt.Sprint(each.Commits), fmt.Sprintf("%d%%", each.Percentage()),
		})
	}
	return "This is what the history shows, evidence to confirm and not issues: the two files may share knowledge, or have " +
		"changed together by chance. Pairs between packages that refer to each other are listed too.\n\n" +
		fmt.Sprintf("%d of %s of files of different packages, from the highest ratio: the commits that changed both over "+
			"those of the file that changed less%s.\n\n", len(rows),
			numbered(len(r.CoChanges), "%d pair", "%d pairs"), seeAll(len(rows), len(r.CoChanges))) +
		table([]string{"File", "File", "Commits Together", "Ratio"}, rows)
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
