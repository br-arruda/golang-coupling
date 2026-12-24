package main

import (
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/output"
)

// defaultPoints is how many commits --history takes when it is given no number.
const defaultPoints = 12

// addHistory declares the flag of the series.
func (r *request) addHistory(flags *pflag.FlagSet) {
	flags.Var(optional{number{1, func(n int) { r.history = &n }}}, "history", fmt.Sprintf(
		"print how the coupling moved: the grade, the score and the issues at up to `N` commits\n"+
			"of the branch spread evenly across the window of --git-months, each analyzed as on\n"+
			"its day (default: the report; without N, %d commits)", defaultPoints))
	flags.Lookup("history").NoOptDefVal = noNumber
}

// optional is the value of a flag that may go without its number, which is then told as 0.
type optional struct{ number }

// noNumber is what pflag gives to the flag when nothing follows it.
const noNumber = "true"

// Set is called by pflag with what follows the flag, if anything does.
func (o optional) Set(text string) error {
	if text == noNumber {
		o.take(0)
		return nil
	}
	return o.number.Set(text)
}

// takesNumberForPath says whether the path reads as the number that --history was left without, as "--history 8" gives it.
func (r *request) takesNumberForPath() bool {
	number, err := strconv.ParseUint(r.path, 10, 31)
	return err == nil && number > 0 && r.history != nil && *r.history == 0
}

// seriesOf is what writes how the directory moved, as a text or as a document. It analyzes one commit at a time and keeps
// of each only its numbers.
func seriesOf(asked *request, progress *progress) (func(io.Writer) error, error) {
	points := *asked.history
	if points == 0 {
		points = defaultPoints
	}
	found, err := analysis.SeriesOf(asked.analysis, points)
	if err != nil {
		return nil, err
	}
	series := output.Series{Months: found.Months, Commits: found.Commits, Notes: notesOf(found), BlindSpots: asked.blindSpots}
	defer progress.end()
	for i, moment := range found.Moments {
		progress.at(i+1, len(found.Moments), moment)
		var point output.Point
		var lost error // is of the commit, and what is returned is of the temporary directory
		err := inTemporaryDirectory(func(directory string) error {
			point, lost = pointOf(moment, directory)
			return nil
		})
		switch {
		case err != nil:
			return nil, err
		case lost != nil:
			series.Skipped = append(series.Skipped, output.Skipped{Commit: moment.Name, Date: moment.Date, Reason: lost.Error()})
		default:
			series.Points = append(series.Points, point)
		}
	}
	if len(series.Points) == 0 {
		last := series.Skipped[len(series.Skipped)-1]
		return nil, fmt.Errorf("none of the commits of the window could be analyzed; at the last one, %s, %s",
			momentName(churn.Commit{Name: last.Commit, Date: last.Date}), last.Reason)
	}
	if asked.json {
		return output.SeriesJSON{Series: series, Version: ownVersion()}.Write, nil
	}
	return series.Write, nil
}

func pointOf(moment analysis.Moment, directory string) (output.Point, error) {
	found, err := moment.Run(directory)
	if err != nil {
		return output.Point{}, err
	}
	summary := output.Summary{Name: found.Name, Project: found.Project, Report: found.Report, Manifest: found.Manifest}
	return output.NewPoint(moment.Name, moment.Date, summary, found.History), nil
}

// momentName is a commit with its day.
func momentName(commit churn.Commit) string {
	return output.ShortCommit(commit.Name) + " of " + commit.Date.Format(time.DateOnly)
}

func notesOf(series *analysis.Series) []manifest.Note {
	facts := manifest.SeriesFacts{Commits: series.Commits, Taken: len(series.Moments), Uncommitted: series.Uncommitted}
	if series.IsCut {
		facts.CutAt = momentName(series.Oldest)
	}
	return manifest.OfSeries(facts)
}
