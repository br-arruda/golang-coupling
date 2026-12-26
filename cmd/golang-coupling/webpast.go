package main

import (
	"bytes"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/output"
	"github.com/br-arruda/golang-coupling/internal/web"
)

// panelPast is the past for the panel, by the path in the code by which --history goes: the point of a commit is what that flag
// prints for it, and its documents are of the same analysis.
type panelPast struct {
	asked *request
	// name is what the project is called now.
	name string

	sync.Mutex
	taken *taken
	// issues are those of each point, by its commit, and history is the document of what was analyzed until now, nil when there is more: a
	// page asks for it each second, and to compare the issues of a large project takes a moment.
	issues  map[string]output.IssuesAt
	history []byte
}

// Read gives the commits of the window, of which the points are those that --history takes with no number.
func (p *panelPast) Read() ([]web.Commit, error) {
	if p.asked.analysis.WithoutHistory {
		return nil, errors.New("the panel was started with --no-git, and git has the commits; start it again without that flag")
	}
	found, err := analysis.SeriesOf(p.asked.analysis, defaultPoints)
	if err != nil {
		return nil, err
	}
	p.Lock()
	defer p.Unlock()
	p.taken, p.issues = takenOf(found), map[string]output.IssuesAt{}
	var all []web.Commit
	for _, each := range found.All {
		all = append(all, web.Commit{Name: each.Name, Date: each.Date, IsPoint: p.taken.isPoint(each)})
	}
	return all, nil
}

// Analyze needs what Read found.
func (p *panelPast) Analyze(commit string) (web.Analyzed, error) {
	p.Lock()
	found := p.taken.found
	p.Unlock()
	moment := found.All[slices.IndexFunc(found.All, func(each analysis.Moment) bool { return each.Name == commit })]
	var made web.Analyzed
	var lost error // is of the commit, and what is returned is of the temporary directory
	err := inTemporaryDirectory(func(directory string) error {
		var got *analysis.Analysis
		if got, lost = moment.Run(directory); lost != nil {
			return nil
		}
		at := &output.CommitAt{Commit: moment.Name, Date: moment.Date}
		if made, lost = panelIn(got, at, ""); lost != nil {
			return nil
		}
		made.Since = time.Now() // the copy is written by now
		made = made.WithLines()
		p.Lock()
		defer p.Unlock()
		p.taken.points[commit], p.history = pointOf(moment, got), nil
		if p.taken.isPoint(moment) {
			p.issues[commit] = output.NewIssuesAt(output.Summary{Project: got.Project, Report: got.Report})
		}
		return nil
	})
	if lost == nil {
		lost = err
	}
	if lost != nil {
		p.Lock()
		defer p.Unlock()
		p.taken.lose(moment, lost)
		p.history = nil
		return web.Analyzed{}, errors.New(p.taken.lost[commit])
	}
	return made, nil
}

// History needs what Read found.
func (p *panelPast) History() ([]byte, error) {
	p.Lock()
	defer p.Unlock()
	if p.history != nil {
		return p.history, nil
	}
	document := output.PanelHistory{Name: p.name, Issues: p.issues, SeriesJSON: output.SeriesJSON{Series: p.taken.series(), Version: ownVersion()}}
	for _, each := range p.taken.found.Moments {
		place := slices.IndexFunc(p.taken.found.All, func(other analysis.Moment) bool { return other.Name == each.Name })
		document.Taken = append(document.Taken, output.CommitTaken{CommitAt: output.CommitAt{Commit: each.Name, Date: each.Date}, Place: place})
	}
	var text bytes.Buffer
	if err := document.Write(&text); err != nil {
		return nil, err
	}
	p.history = text.Bytes()
	return p.history, nil
}
