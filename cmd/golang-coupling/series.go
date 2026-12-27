package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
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
		"print how the coupling moved: grade, balance score and issues at up to `N` commits\n"+
			"of the branch that changed the code, spread evenly across the window of --git-months,\n"+
			"each analyzed as on its day (default: the report; without N, %d commits)", defaultPoints))
	flags.Lookup("history").NoOptDefVal = noNumber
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
	series := takenOf(found)
	var last error // is that of the last commit that could not be analyzed
	defer progress.end()
	for i, moment := range found.Moments {
		progress.at(i+1, len(found.Moments), moment)
		var lost error // is of the commit, and what is returned is of the temporary directory
		err := inTemporaryDirectory(func(directory string) error {
			var got *analysis.Analysis
			if got, lost = moment.Run(directory); lost == nil {
				series.points[moment.Name] = pointOf(moment, got)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if lost != nil {
			series.lose(moment, lost)
			last = lost
		}
	}
	if len(series.points) == 0 {
		at := found.Moments[len(found.Moments)-1]
		return nil, fmt.Errorf("none of the commits of the window could be analyzed; at the last one, %s, %w", momentName(at.Commit), last)
	}
	told := series.series()
	told.BlindSpots = asked.blindSpots
	if asked.json {
		return output.SeriesJSON{Series: told, Version: ownVersion()}.Write, nil
	}
	return told.Write, nil
}

func pointOf(moment analysis.Moment, found *analysis.Analysis) output.Point {
	summary := output.Summary{Name: found.Name, Project: found.Project, Report: found.Report, Manifest: found.Manifest}
	return output.NewPoint(moment.Name, moment.Date, summary, found.History)
}

// taken is what was found of the commits of a series, by their names.
type taken struct {
	found  *analysis.Series
	points map[string]output.Point
	// lost has why each other one could not be analyzed, and lacking says which of them a partial clone does not have.
	lost    map[string]string
	lacking map[string]bool
}

func takenOf(found *analysis.Series) *taken {
	return &taken{found, map[string]output.Point{}, map[string]string{}, map[string]bool{}}
}

func (t *taken) lose(moment analysis.Moment, why error) {
	t.lost[moment.Name] = why.Error()
	if partial, ok := errors.AsType[churn.Partial](why); ok {
		t.lost[moment.Name], t.lacking[moment.Name] = partial.Reason(), true // one note has the remedy of all
	}
}

func (t *taken) isPoint(commit analysis.Moment) bool {
	return slices.ContainsFunc(t.found.Moments, func(each analysis.Moment) bool { return each.Name == commit.Name })
}

// series is that of the points that the history takes, from the oldest, with those that were analyzed so far.
func (t *taken) series() output.Series {
	made := output.Series{Months: t.found.Months, Commits: t.found.Commits, Behind: t.found.Behind, IsFirstAssumed: t.found.IsOldestAssumed}
	lacking := 0
	for _, each := range t.found.Moments {
		if point, isThere := t.points[each.Name]; isThere {
			made.Points = append(made.Points, point)
		} else if why, isLost := t.lost[each.Name]; isLost {
			made.Skipped = append(made.Skipped, output.Skipped{Commit: each.Name, Date: each.Date, Reason: why})
			if t.lacking[each.Name] {
				lacking++
			}
		}
	}
	made.Notes = notesOf(t.found, lacking)
	return made
}

// momentName is a commit with its day.
func momentName(commit churn.Commit) string {
	return output.ShortCommit(commit.Name) + " of " + commit.Date.Format(time.DateOnly)
}

func notesOf(series *analysis.Series, lacking int) []manifest.Note {
	facts := manifest.SeriesFacts{Commits: series.Commits, Taken: len(series.Moments), Lacking: lacking, Uncommitted: series.Uncommitted}
	if series.IsCut {
		facts.CutAt = momentName(series.Oldest)
	}
	return manifest.OfSeries(facts)
}
