package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Past is the project at commits of its branch.
type Past interface {
	// Read finds the commits of the window that can be analyzed, from the oldest. The error says why there is none.
	Read() ([]Commit, error)
	// Analyze analyzes the project as it was at one of them, by its whole name. It is called for one at a time, and never twice at
	// once. What it gives can be shown when the files that it read are there no more.
	Analyze(commit string) (Analyzed, error)
	// History is the document of the page of the history, with what was analyzed so far.
	History() ([]byte, error)
}

// Commit is one that can be analyzed.
type Commit struct {
	Name string
	Date time.Time
	// IsPoint says that the history has it, among all of the window.
	IsPoint bool
}

const (
	// mostKept is how many revisions stay in memory once they are analyzed, without the project itself: those that were used last.
	mostKept = 24
	// shortName is the least of the name of a commit that an address may have, which is what every text shows of it.
	shortName = 12
)

// revisions analyzes the past when a page asks for it: one commit at a time, as one analysis of a large project takes most of a
// gigabyte. What a person chose goes before what is left of the history, and only one choice waits.
type revisions struct {
	past Past
	// isRead is closed once the commits are known, or why there is none.
	isRead chan struct{}

	sync.Mutex
	commits []Commit
	why     error
	// isAsked says that a page of the history was opened, toDo are the points that it still lacks, the next one last.
	isAsked, isQueued bool
	toDo              []string
	// running is the one that is analyzed since began, and chosen the one that waits for it to end.
	running, chosen *job
	began           time.Time
	isWorking       bool
	// kept are the last ones used, from the first of them, and whole is the one of them that still has its project.
	kept  []*revision
	whole string
	// done is for each commit that was analyzed why it could not be, or nil.
	done map[string]error
	// spent is the time that the analyses of them took.
	spent time.Duration
}

// job is the analysis of a commit, that so many requests wait for.
type job struct {
	commit  string
	waiting int
	// isOver is closed when there is a result, or the error that says why there is none.
	isOver chan struct{}
	result *revision
	err    error
}

// revision is what is shown of the project at a commit. It does not change once it is made.
type revision struct {
	commit string
	answers
}

// revisionsOf begins to read which commits there are, so that they are those of when the command started.
func revisionsOf(past Past) *revisions {
	r := &revisions{past: past, isRead: make(chan struct{}), done: map[string]error{}}
	go func() {
		commits, err := past.Read()
		r.Lock()
		defer r.Unlock()
		r.commits, r.why = commits, err
		close(r.isRead)
		r.queue()
	}()
	return r
}

// queue has the points of the history analyzed, once a page asked for them and it is known which they are. The caller holds the lock,
// as it does for each function below that says nothing of it.
func (r *revisions) queue() {
	if !r.isAsked || r.isQueued || r.commits == nil {
		return
	}
	r.isQueued = true
	for _, each := range r.commits {
		if _, isDone := r.done[each.Name]; each.IsPoint && !isDone {
			r.toDo = append(r.toDo, each.Name)
		}
	}
	r.work()
}

func (r *revisions) work() {
	if !r.isWorking {
		r.isWorking = true
		go r.analyzeAll()
	}
}

// analyzeAll analyzes one commit after another until none is asked for. It is the only one that analyzes.
func (r *revisions) analyzeAll() {
	for next := r.start(); next != nil; next = r.start() {
		r.analyze(next)
		// What this one took goes before the next one takes as much, and is not held while nothing is asked.
		debug.FreeOSMemory()
	}
}

func (r *revisions) analyze(asked *job) {
	analyzed, err := r.past.Analyze(asked.commit)
	r.end(asked, analyzed, err)
}

// start takes what is analyzed next, or nil when there is nothing. It takes the lock.
func (r *revisions) start() *job {
	r.Lock()
	defer r.Unlock()
	next := r.chosen
	r.chosen = nil
	for next == nil && len(r.toDo) > 0 {
		last := len(r.toDo) - 1
		commit := r.toDo[last]
		r.toDo = r.toDo[:last]
		if _, isDone := r.done[commit]; !isDone {
			next = &job{commit: commit, isOver: make(chan struct{})}
		}
	}
	r.running, r.began, r.isWorking = next, time.Now(), next != nil
	return next
}

// end tells whoever waits, and keeps the result. It takes the lock.
func (r *revisions) end(ended *job, analyzed Analyzed, err error) {
	r.Lock()
	defer r.Unlock()
	r.done[ended.commit], ended.err = err, err
	r.spent += time.Since(r.began)
	if err == nil {
		ended.result = &revision{ended.commit, answersOfPast(analyzed)}
		r.keep(ended.result, ended.waiting > 0)
	}
	r.running = nil
	close(ended.isOver)
}

// keep puts it as the last one used. The project of one alone stays, which is the last that somebody waited for.
func (r *revisions) keep(made *revision, isWaitedFor bool) {
	without := func(whole *revision) *revision {
		less := *whole
		less.impacts = nil
		return &less
	}
	if isWaitedFor {
		for i, each := range r.kept {
			if each.commit == r.whole {
				r.kept[i] = without(each)
			}
		}
		r.whole = made.commit
	} else {
		made = without(made)
	}
	r.kept = append(slices.DeleteFunc(r.kept, func(each *revision) bool { return each.commit == made.commit }), made)
	if len(r.kept) > mostKept {
		r.kept = slices.Delete(r.kept, 0, 1)
	}
}

// at gives the project at a commit, once it is analyzed, with its project when the request needs it. It takes the lock, and waits
// for no longer than the request.
func (r *revisions) at(ctx context.Context, name string, needsProject bool) (*revision, *refusal) {
	commit, refused := r.find(ctx, name)
	if refused != nil {
		return nil, refused
	}
	made, waited, refused := r.join(commit.Name, needsProject)
	if waited == nil {
		return made, refused
	}
	select {
	case <-waited.isOver:
		r.leave(waited)
		if waited.err != nil {
			return nil, notAnalyzed(waited.commit, waited.err)
		}
		return waited.result, nil
	case <-ctx.Done():
		r.leave(waited)
		return nil, &refusal{http.StatusServiceUnavailable, "The request was left before its answer."}
	}
}

func notAnalyzed(commit string, why error) *refusal {
	return &refusal{http.StatusNotFound, fmt.Sprintf("The project at %s could not be analyzed: %s.", commit[:shortName], legible.Words(why.Error()))}
}

// find gives the commit with this name, or with the start of it that every text shows. It takes the lock.
func (r *revisions) find(ctx context.Context, name string) (Commit, *refusal) {
	select {
	case <-r.isRead:
	case <-ctx.Done():
		return Commit{}, &refusal{http.StatusServiceUnavailable, "The request was left before its answer."}
	}
	r.Lock()
	defer r.Unlock()
	if r.why != nil {
		return Commit{}, &refusal{http.StatusNotFound, noHistory(r.why)}
	}
	var found []Commit
	for _, each := range r.commits {
		if len(name) >= shortName && strings.HasPrefix(each.Name, name) {
			found = append(found, each)
		}
	}
	if len(found) != 1 {
		return Commit{}, &refusal{http.StatusNotFound, fmt.Sprintf(
			"%s is none of the %d commits that can be shown: those of the branch, in the window of the history, that changed the code.", legible.Repeated(name), len(r.commits))}
	}
	return found[0], nil
}

func noHistory(why error) string {
	return "There is no history to show: " + legible.Words(why.Error()) + "."
}

// join gives what is kept of a commit, or the job that a request then waits for: the one that runs or that waits already when it is
// for the same commit, or a new one. It takes the lock.
func (r *revisions) join(commit string, needsProject bool) (*revision, *job, *refusal) {
	r.Lock()
	defer r.Unlock()
	if why := r.done[commit]; why != nil {
		return nil, nil, notAnalyzed(commit, why)
	}
	if at := slices.IndexFunc(r.kept, func(each *revision) bool { return each.commit == commit }); at >= 0 && (!needsProject || r.kept[at].impacts != nil) {
		made := r.kept[at]
		r.kept = append(slices.Delete(r.kept, at, at+1), made)
		return made, nil, nil
	}
	for _, each := range []*job{r.running, r.chosen} {
		if each != nil && each.commit == commit {
			each.waiting++
			return nil, each, nil
		}
	}
	if r.chosen != nil {
		return nil, nil, &refusal{http.StatusServiceUnavailable, fmt.Sprintf(
			"The panel analyzes one commit at a time, and %s waits already for the one that runs. Ask again when it is done.", r.chosen.commit[:shortName])}
	}
	r.chosen = &job{commit: commit, waiting: 1, isOver: make(chan struct{})}
	waited := r.chosen
	r.work()
	return nil, waited, nil
}

// leave takes a request away from a job. One that did not begin and that nobody waits for is not done. It takes the lock.
func (r *revisions) leave(left *job) {
	r.Lock()
	defer r.Unlock()
	if left.waiting--; left.waiting == 0 && r.chosen == left {
		r.chosen = nil
	}
}

// historyAnswer is what the page of the history asks for again until nothing is left.
type historyAnswer struct {
	// Why is why there is no history.
	Why string `json:"why,omitempty"`
	// IsReading says that it is not known yet which commits there are.
	IsReading bool `json:"is_reading,omitempty"`
	// Running is the commit that is analyzed now, and Left is how many points of the history are not there yet, with that one.
	Running string `json:"running,omitempty"`
	Left    int    `json:"left"`
	// Seconds is about how long they take, by the time that the others took, and is absent while no other was analyzed.
	Seconds int `json:"seconds,omitempty"`
	// IsLate says that the one that is analyzed now takes longer than it was to take.
	IsLate bool `json:"is_late,omitempty"`
	// History has the commits, and the points that are there.
	History json.RawMessage `json:"history,omitempty"`
}

// history gives the history as far as it is known, and has the rest of it analyzed. It takes the lock.
func (r *revisions) history() (historyAnswer, error) {
	r.Lock()
	r.isAsked = true
	r.queue()
	told := historyAnswer{IsReading: r.commits == nil && r.why == nil}
	if r.why != nil {
		told.Why = noHistory(r.why)
	}
	if r.running != nil {
		told.Running = r.running.commit
	}
	for _, each := range r.commits {
		if _, isDone := r.done[each.Name]; each.IsPoint && !isDone {
			told.Left++
		}
	}
	told.Seconds, told.IsLate = r.seconds(told.Left), told.Left > 0 && r.isLate()
	r.Unlock()
	if told.IsReading || told.Why != "" {
		return told, nil
	}
	var err error
	told.History, err = r.past.History()
	return told, err
}

// seconds is wait as an answer has it: at least one, and none where nothing is left or where no analysis was made to go by. That of now says
// nothing of the others: in one project it took twice as long as each of them, and in another far less.
func (r *revisions) seconds(count int) int {
	if count == 0 || len(r.done) == 0 {
		return 0
	}
	return max(1, int(r.wait(count).Round(time.Second).Seconds()))
}

// wait is about how long so many analyses take from now, of which one may run already, by the time that the others took. One that runs for longer than that says that the machine has more to do, or the project was larger, so what is left
// grows with it.
func (r *revisions) wait(count int) time.Duration {
	each, done := r.each(), time.Duration(len(r.done))
	if r.running == nil {
		return each * time.Duration(count)
	}
	runs := time.Since(r.began)
	if runs > each {
		each = (r.spent + runs) / (done + 1)
	}
	return each*time.Duration(count-1) + max(each-runs, runs/10)
}

// each is about how long one analysis takes, once there was one.
func (r *revisions) each() time.Duration {
	return r.spent / time.Duration(len(r.done))
}

// notMissed is a time in which nobody misses that it is longer than was said.
const notMissed = 5 * time.Second

func (r *revisions) isLate() bool {
	return r.running != nil && len(r.done) > 0 && time.Since(r.began) > max(notMissed, r.each())
}

// commitAnswer is what a page says of a revision while it waits for it.
type commitAnswer struct {
	Commit string `json:"commit"`
	Short  string `json:"short"`
	Day    string `json:"day"`
	// Earlier and Later are the points of the history on each side of it, by the names that an address has, and empty at each end.
	Earlier string `json:"earlier,omitempty"`
	Later   string `json:"later,omitempty"`
	// IsPoint says that the history has it too.
	IsPoint bool `json:"is_point,omitempty"`
	// IsReady says that its analysis is there.
	IsReady bool `json:"is_ready,omitempty"`
	// Seconds is about how long its analysis takes, and is absent when it is there or when no other was made to go by.
	Seconds int `json:"seconds,omitempty"`
}

// about tells of a commit and has nothing analyzed. It takes the lock.
func (r *revisions) about(ctx context.Context, name string) (commitAnswer, *refusal) {
	commit, refused := r.find(ctx, name)
	if refused != nil {
		return commitAnswer{}, refused
	}
	r.Lock()
	defer r.Unlock()
	told := commitAnswer{Commit: commit.Name, Short: commit.Name[:shortName], Day: commit.Date.UTC().Format(time.DateOnly), IsPoint: commit.IsPoint}
	isAfter := false
	for _, each := range r.commits {
		switch {
		case each.Name == commit.Name:
			isAfter = true
		case each.IsPoint && !isAfter:
			told.Earlier = each.Name[:shortName]
		case each.IsPoint && told.Later == "":
			told.Later = each.Name[:shortName]
		}
	}
	if slices.ContainsFunc(r.kept, func(each *revision) bool { return each.commit == commit.Name }) {
		told.IsReady = true
		return told, nil
	}
	before := 1
	if r.running != nil && r.running.commit != commit.Name {
		before++
	}
	told.Seconds = r.seconds(before)
	return told, nil
}
