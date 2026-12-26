package output

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// Point is what is kept of the analysis of a commit: its numbers, and not the project, so that a series takes the memory of
// one analysis.
type Point struct {
	commit    string
	date      time.Time
	name      string
	totals    totalsDocument
	rationale rationaleDocument
	history   historyDocument
	// unknown is the number of internal couplings whose volatility is not known, and diagnostics is among the issues above
	// Low.
	unknown, diagnostics int
	// notCheckedOut is the number of files that a sparse checkout leaves out.
	notCheckedOut int
	// isSparseNotAsked says that git could not be asked what a sparse checkout leaves out.
	isSparseNotAsked bool
	// submodulesNotRead is the number of those with code of the project.
	submodulesNotRead int
	// packagesNotRead is the number of the other packages of the project that are imported and were not read.
	packagesNotRead int
	// isOfAnother says that an import may be of a package that one of two modules with its path lacks.
	isOfAnother bool
	// isNotReadWhole says that code of the project could not be read whole.
	isNotReadWhole bool
	// lacking says that the grade is what it is for lack of evidence too, in the words of its reason, and is empty when it is not.
	lacking string
	unseen  manifest.Manifest
}

// NewPoint gives the point of a commit, with its whole name and its date. The report of its analysis has to list all the
// issues.
func NewPoint(commit string, date time.Time, found Summary, history balance.History) Point {
	outside := found.Project.CountedOutside()
	return Point{
		commit: commit, date: date.UTC(), name: found.Name,
		totals:      found.totals(len(outside)),
		rationale:   found.rationale(),
		history:     historyOf(history),
		unknown:     found.Report.UnknownVolatility,
		diagnostics: found.diagnostics(),

		notCheckedOut: found.Report.NotCheckedOut, submodulesNotRead: found.Report.SubmodulesNotRead,
		packagesNotRead: found.Report.PackagesNotRead, isOfAnother: found.Report.PackagesOfAnother > 0, isNotReadWhole: len(found.Report.NotReadWhole) > 0, isSparseNotAsked: found.Report.IsSparseNotAsked || found.Report.SparseNotAskedBelow > 0,
		lacking: strings.TrimSpace(found.Report.Reason.WorstCaseNote + " " + found.Report.Cap()),
		unseen:  found.Manifest,
	}
}

// Skipped is a commit that could not be analyzed.
type Skipped struct {
	Commit string
	Date   time.Time
	// Reason is a sentence with no full stop.
	Reason string
}

// Series tells how a project moved across the commits of its branch. It closes as the summary does.
type Series struct {
	// Points are at least one, from the oldest, and Skipped are the commits that were taken too and gave none.
	Points  []Point
	Skipped []Skipped
	// Months is the window, and Commits the number of commits of the branch in it that changed the code, among which the points
	// and the skipped ones are.
	Months, Commits int
	// Behind is how many commits of the branch came after the newest of those.
	Behind int
	// IsFirstAssumed says that nothing tells whether the first of those commits changed the code, as a shallow clone starts there.
	IsFirstAssumed bool
	// Notes are those of the series itself.
	Notes []manifest.Note
	// BlindSpots asks for the description of each blind spot, in place of their number.
	BlindSpots bool
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (s Series) Write(w io.Writer) error {
	shared := s.shared()
	closing := Summary{Manifest: shared, BlindSpots: s.BlindSpots}
	return writeText(w, joined("\n",
		s.heading(), s.table(), linesOf(append(s.legend(), s.held())...), s.change(),
		section("Skipped Revisions:", listOf(s.Skipped, func(each Skipped) string {
			return fmt.Sprintf("- %s %s: %s", dayOf(each.Date), ShortCommit(each.Commit), legible.Words(each.Reason))
		})...),
		closing.notAnalyzed(plain, s.ofSomePoints(shared)),
	))
}

// ShortCommit is the name of a commit as every text shows it, with the same length in every repository.
func ShortCommit(name string) string { return name[:min(12, len(name))] }

// dayOf is the day of a moment in UTC, the same wherever the series is made.
func dayOf(moment time.Time) string { return moment.UTC().Format(time.DateOnly) }

func (s Series) last() Point { return s.Points[len(s.Points)-1] }

func (s Series) heading() string {
	return fmt.Sprintf("Coupling History: %s\n"+
		"═══════════════════════════════════════════════════════════\n%s",
		legible.Name(s.last().name), linesOf(s.whatTheyAre(len(s.Points)+len(s.Skipped))...))
}

// whatTheyAre says which commits the series took, how many they are, and how each is analyzed. What does not apply is empty.
func (s Series) whatTheyAre(taken int) []string {
	months := "month"
	if s.Months > 1 {
		months = fmt.Sprintf("%d months", s.Months)
	}
	lost := ""
	if len(s.Skipped) > 0 {
		lost = fmt.Sprintf("; %d could not be analyzed", len(s.Skipped))
	}
	assumed := ""
	if s.IsFirstAssumed {
		assumed = "The first of them is counted, although it may have changed none of these files: this shallow clone starts there, " +
			"and does not have what it changed."
	}
	behind := ""
	if s.Behind > 0 {
		behind = "The newest of them is " + numbered(s.Behind, "%d commit", "%d commits") + " behind HEAD, with no such change since."
	}
	return []string{fmt.Sprintf("%d of %s of the branch in the last %s that changed a Go file or a go.mod, tests aside, "+
		"each analyzed with the configuration of now and the %s of history before it%s.",
		taken, numbered(s.Commits, "%d commit", "%d commits"), months, months, lost), assumed, behind}
}

// counts are the numbers of a point that are compared, by the titles that they have in the text.
var counts = []struct {
	title string
	of    func(Point) int
}{
	{"Packages", func(p Point) int { return p.totals.Packages }},
	{"Couplings", func(p Point) int { return p.totals.InternalCouplings }},
	{"Unknown", func(p Point) int { return p.unknown }},
	{"Critical", func(p Point) int { return p.totals.Critical }},
	{"High", func(p Point) int { return p.totals.High }},
	{"Medium", func(p Point) int { return p.totals.Medium }},
	{"Low", func(p Point) int { return p.totals.Low }},
	{"Diagnostics", func(p Point) int { return p.diagnostics }},
}

// scoreDecimals are more than those of the score of one analysis, as a change from one to another is often small.
const scoreDecimals = 3

func (s Series) table() string {
	const start = "  %-10s  %-12s  %-5s  %5s"
	lines := []string{fmt.Sprintf(start, "Date", "Commit", "Grade", "Score")}
	for _, point := range s.Points {
		lines = append(lines, fmt.Sprintf(start, dayOf(point.date), ShortCommit(point.commit), point.grade(), scoreWith(float64(point.totals.Score), scoreDecimals)))
	}
	for _, column := range counts {
		width := max(5, len(column.title)) // for a project with many issues
		lines[0] += fmt.Sprintf("  %*s", width, column.title)
		for i, point := range s.Points {
			lines[i+1] += fmt.Sprintf("  %*d", width, column.of(point))
		}
	}
	return linesOf(lines...)
}

func (p Point) isHeldDown() bool { return p.lacking != "" }

// grade is the letter, with a mark when it is held down.
func (p Point) grade() string {
	if p.isHeldDown() {
		return p.totals.Grade + "*"
	}
	return p.totals.Grade
}

// legend tells what the titles of the table mean. What does not apply is empty.
func (s Series) legend() []string {
	diagnostics := ""
	if slices.ContainsFunc(s.Points, func(p Point) bool { return p.diagnostics > 0 }) {
		diagnostics = "Diagnostics is how many of the issues above Low are places to look into, and no verdict: they do not count for the grade."
	}
	return []string{"Couplings are those between packages of the project, and Unknown is how many of them have a volatility that is not known.", diagnostics}
}

// held tells what the mark of a grade means, and is empty when none has it.
func (s Series) held() string {
	held := ""
	if slices.ContainsFunc(s.Points, Point.isHeldDown) {
		lacking := []string{"with few couplings", "with a volatility that is not known"}
		if slices.ContainsFunc(s.Points, func(p Point) bool { return p.notCheckedOut > 0 }) {
			lacking = append(lacking, "with files that a sparse checkout leaves out")
		}
		if slices.ContainsFunc(s.Points, func(p Point) bool { return p.isSparseNotAsked }) {
			lacking = append(lacking, "with a sparse checkout that git could not be asked about")
		}
		if slices.ContainsFunc(s.Points, func(p Point) bool { return p.submodulesNotRead > 0 }) {
			lacking = append(lacking, "with code in a submodule that was not read")
		}
		if slices.ContainsFunc(s.Points, func(p Point) bool { return p.packagesNotRead > 0 }) {
			lacking = append(lacking, "with a package or a module with which the project is built and that was not read")
		}
		if slices.ContainsFunc(s.Points, func(p Point) bool { return p.isOfAnother }) {
			lacking = append(lacking, "with an import that may be of a package that one of two modules with its path lacks")
		}
		if slices.ContainsFunc(s.Points, func(p Point) bool { return p.isNotReadWhole }) {
			lacking = append(lacking, "with code that could not be read whole")
		}
		lacking[len(lacking)-1] = "or " + lacking[len(lacking)-1]
		held = "* Too little is known for a better grade: " + strings.Join(lacking, ", ") + ", it is a B at best, " +
			"and an issue that such a volatility weighs is at its worst case."
	}
	return held
}

// otherUnknown is said of two points of which that number is not the same.
const otherUnknown = "Unknown is not the same at the two, so a part of the difference may be in what is known of the project, and not in its code."

// change tells the first point and the last one side by side, in the numbers of the table.
func (s Series) change() string {
	first, last := s.Points[0], s.last()
	if len(s.Points) == 1 {
		return "There is one point, so there is no change to tell.\n"
	}
	lines := []string{
		fmt.Sprintf("Grade: %s -> %s", first.grade(), last.grade()),
		scoreName + ": " + scoreChange(float64(first.totals.Score), float64(last.totals.Score)),
	}
	for _, each := range counts {
		before, after := each.of(first), each.of(last)
		difference := "0"
		if before != after {
			difference = fmt.Sprintf("%+d", after-before)
		}
		lines = append(lines, fmt.Sprintf("%s: %d -> %d (%s)", each.title, before, after, difference))
	}
	if first.unknown != last.unknown {
		lines = append(lines, otherUnknown)
	}
	return section("From the first point to the last:", lines...)
}

// scoreChange tells two scores and the difference of the numbers that are shown, which a person can check.
func scoreChange(before, after float64) string {
	one, other, decimals := scoreWith(before, scoreDecimals), scoreWith(after, scoreDecimals), scoreDecimals
	if math.Abs(after-before) > 1e-9 { // less is of the order in which the scores were added
		one, other, decimals = apartFrom(scoreDecimals, before, after)
	}
	from, _ := strconv.ParseFloat(one, 64)
	to, _ := strconv.ParseFloat(other, 64)
	return fmt.Sprintf("%s -> %s (%s)", one, other, deltaText(to-from, decimals))
}

// shared is what was not analyzed of the whole series: the blind spots, the notes of its own and those that every point has
// in the same words.
func (s Series) shared() manifest.Manifest {
	notes, last := slices.Clone(s.Notes), s.last().unseen
	for _, note := range last.Notes {
		isOfAll := !slices.ContainsFunc(s.Points, func(p Point) bool {
			return !slices.Contains(p.unseen.Notes, note) || !slices.Equal(p.unseen.Names[note.Name], last.Names[note.Name])
		})
		if isOfAll {
			notes = append(notes, note)
		}
	}
	return manifest.Manifest{BlindSpots: last.BlindSpots, Notes: notes, Names: last.Names}
}

// own are the notes of the point that are not of the whole series.
func (p Point) own(shared manifest.Manifest) []manifest.Note {
	return slices.DeleteFunc(slices.Clone(p.unseen.Notes), func(note manifest.Note) bool { return slices.Contains(shared.Notes, note) })
}

// ofSomePoints tells each other note once, as most have a number that is another at each point.
func (s Series) ofSomePoints(shared manifest.Manifest) string {
	type kept struct {
		points int
		last   Point
		text   string
	}
	var names []string
	byName := map[string]kept{}
	for _, point := range slices.Backward(s.Points) {
		for _, note := range point.own(shared) {
			found, isThere := byName[note.Name]
			if !isThere {
				names = append(names, note.Name)
				found = kept{last: point, text: note.Text}
			}
			found.points++
			byName[note.Name] = found
		}
	}
	return section("Notes of some points, or not the same at each, as the last point with each has it (--json has all):",
		listOf(names, func(name string) string {
			note := byName[name]
			return fmt.Sprintf("- %d of %d points, the last %s: %s", note.points, len(s.Points), ShortCommit(note.last.commit), note.text)
		})...)
}
