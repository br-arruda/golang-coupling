package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"
)

// nameOf is the whole name of the commit with this number.
func nameOf(number int) string { return fmt.Sprintf("%02d%038d", number, 0) }

// pastOfTests has so many commits, of which each one with an even number is a point. Its analyses are held until they are let go,
// where it holds them.
type pastOfTests struct {
	commits int
	why     error
	lost    map[string]error
	// began has each commit whose analysis began, and lets lets one end: both nil where none is held.
	began chan string
	lets  chan struct{}
	// each does what an analysis does beside its answer.
	each func(commit string)

	sync.Mutex
	analyzed      []string
	atOnce, mosts int
}

func (p *pastOfTests) Read() ([]Commit, error) {
	var all []Commit
	for i := range p.commits {
		all = append(all, Commit{nameOf(i), time.Date(2026, time.May, i+1, 23, 0, 0, 0, time.FixedZone("", -3*3600)), i%2 == 0})
	}
	return all, p.why
}

func (p *pastOfTests) Analyze(commit string) (Analyzed, error) {
	p.Lock()
	p.analyzed = append(p.analyzed, commit)
	p.atOnce++
	p.mosts = max(p.mosts, p.atOnce)
	p.Unlock()
	defer func() {
		p.Lock()
		defer p.Unlock()
		p.atOnce--
	}()
	if p.began != nil {
		p.began <- commit
		<-p.lets
	}
	if p.each != nil {
		p.each(commit)
	}
	told := []byte(`{"revision":"` + commit + `"}`)
	return Analyzed{Document: told, Report: told, Impact: func(string, int, bool) ([]byte, error) { return told, nil }}, p.lost[commit]
}

func (p *pastOfTests) History() ([]byte, error) {
	p.Lock()
	defer p.Unlock()
	return json.Marshal(p.analyzed)
}

func (p *pastOfTests) done() []string {
	p.Lock()
	defer p.Unlock()
	return slices.Clone(p.analyzed)
}

func held(commits int) *pastOfTests {
	return &pastOfTests{commits: commits, began: make(chan string), lets: make(chan struct{})}
}

func serverOf(past *pastOfTests) panel {
	return handler(address, Analyzed{Document: []byte(document), Past: past}).(panel)
}

func historyFrom(t *testing.T, server http.Handler) (told historyAnswer) {
	t.Helper()
	answer := askAt(server, "/api/history")
	if err := json.Unmarshal(answer.Body.Bytes(), &told); err != nil || answer.Code != http.StatusOK {
		t.Fatalf("the history answers %d and %s (error %v)", answer.Code, answer.Body, err)
	}
	return told
}

// whenRead waits until it is known which commits there are.
func whenRead(server panel) panel {
	<-server.past.isRead
	return server
}

// eventually waits for what another goroutine does, with no limit but that of all the tests.
func eventually(is func() bool) {
	for !is() {
		time.Sleep(time.Millisecond)
	}
}

// waitingFor is how many requests wait for a commit.
func waitingFor(server panel, commit string) int {
	server.past.Lock()
	defer server.past.Unlock()
	for _, each := range []*job{server.past.running, server.past.chosen} {
		if each != nil && each.commit == commit {
			return each.waiting
		}
	}
	return 0
}

func isIdle(server panel) bool {
	server.past.Lock()
	defer server.past.Unlock()
	return !server.past.isWorking
}

func TestTheProjectAtACommitIsAnalyzedOnceForAllThatAskForIt(t *testing.T) {
	past := held(3)
	server := whenRead(serverOf(past))
	const requests = 8
	answers := make(chan *httptest.ResponseRecorder, requests)
	for i := range requests {
		name := []string{nameOf(1), nameOf(1)[:shortName]}[i%2] // the two names of one commit
		go func() { answers <- askAt(server, "/at/"+name+"/api/panel") }()
	}
	<-past.began
	eventually(func() bool { return waitingFor(server, nameOf(1)) == requests })
	past.lets <- struct{}{}
	for range requests {
		if answer := <-answers; answer.Code != http.StatusOK || answer.Body.String() != `{"revision":"`+nameOf(1)+`"}` {
			t.Errorf("the project at a commit is answered %d and %s", answer.Code, answer.Body)
		}
	}

	for _, path := range []string{"/api/panel", "/api/report", "/api/impact?package=a", "/api/graph"} {
		if answer := askWithQuery(server, "/at/"+nameOf(1)+path); answer.Code != http.StatusOK {
			t.Errorf("%s of a commit that is there answers %d and %s", path, answer.Code, answer.Body)
		}
	}
	if got := past.done(); !slices.Equal(got, []string{nameOf(1)}) {
		t.Errorf("the analyses are of %q, want one", got)
	}
}

func askWithQuery(server http.Handler, asked string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, asked, nil)
	request.Host = address
	answer := httptest.NewRecorder()
	server.ServeHTTP(answer, request)
	return answer
}

func TestTheHistoryIsAnalyzedFromTheNewestOnceAPageOfItIsOpenedAndWhatAPersonChoosesGoesFirst(t *testing.T) {
	past := held(7) // of which 0, 2, 4 and 6 are points
	server := whenRead(serverOf(past))
	if !isIdle(server) {
		t.Fatal("the past is analyzed before anybody asked")
	}
	if told := historyFrom(t, server); told.Left != 4 || told.IsReading || told.Seconds != 0 || told.IsLate {
		t.Errorf("at first the history says %+v, want four left, and no time before one is analyzed", told)
	}
	first := <-past.began
	if told := historyFrom(t, server); told.Running != nameOf(6) || first != nameOf(6) || told.Left != 4 {
		t.Errorf("while the first runs the history says %+v", told)
	}

	chosen := make(chan *httptest.ResponseRecorder, 2)
	go func() { chosen <- askAt(server, "/at/"+nameOf(1)+"/api/panel") }()
	eventually(func() bool { return waitingFor(server, nameOf(1)) == 1 })
	if answer := askAt(server, "/at/"+nameOf(3)+"/api/panel"); answer.Code != http.StatusServiceUnavailable || !strings.Contains(answer.Body.String(), nameOf(1)[:shortName]+" waits already") {
		t.Errorf("a second choice that would wait answers %d and %s, want 503 and why", answer.Code, answer.Body)
	}
	past.lets <- struct{}{}
	if next := <-past.began; next != nameOf(1) {
		t.Errorf("after the first point %s is analyzed, want what the person chose", next)
	}
	go func() { chosen <- askAt(server, "/at/"+nameOf(4)+"/api/panel") }() // a point that was to come
	eventually(func() bool { return waitingFor(server, nameOf(4)) == 1 })
	past.lets <- struct{}{}
	for range 3 {
		<-past.began
		past.lets <- struct{}{}
	}
	for range 2 {
		if answer := <-chosen; answer.Code != http.StatusOK {
			t.Errorf("a choice while the history is analyzed answers %d and %s", answer.Code, answer.Body)
		}
	}
	eventually(func() bool { return isIdle(server) })

	want := []string{nameOf(6), nameOf(1), nameOf(4), nameOf(2), nameOf(0)}
	if got := past.done(); !slices.Equal(got, want) || past.mosts != 1 {
		t.Errorf("%q are analyzed, %d at once, want each once in the order %q, and one at a time", got, past.mosts, want)
	}
	if told := historyFrom(t, server); told.Left != 0 || told.Seconds != 0 || told.Running != "" {
		t.Errorf("at the end the history says %+v, want nothing left", told)
	}
	if got := len(past.done()); got != len(want) || !isIdle(server) {
		t.Errorf("a page that is opened again has %d analyses made, want %d", got, len(want))
	}
}

func TestAChoiceThatNobodyWaitsForIsNotAnalyzedUnlessItBegan(t *testing.T) {
	past := held(5)
	server := whenRead(serverOf(past))
	asks := func(commit, waiting int) (leave func()) {
		ctx, cancel := context.WithCancel(context.Background())
		request := httptest.NewRequest(http.MethodGet, "/at/"+nameOf(commit)+"/api/panel", nil).WithContext(ctx)
		request.Host = address
		ended := make(chan struct{})
		go func() {
			server.ServeHTTP(httptest.NewRecorder(), request)
			close(ended)
		}()
		eventually(func() bool { return waitingFor(server, nameOf(commit)) == waiting })
		return func() {
			cancel()
			<-ended
		}
	}
	leaveFirst := asks(0, 1)
	<-past.began
	leaveSecond := asks(1, 1)
	leaveSecond()
	leaveFirst()
	leaveThird := asks(2, 1) // for which the second made room
	leaveFourth := asks(2, 2)
	leaveFourth()
	past.lets <- struct{}{}
	if next := <-past.began; next != nameOf(2) {
		t.Errorf("after the one that ran %s is analyzed, want the one that somebody waits for", next)
	}
	past.lets <- struct{}{}
	eventually(func() bool { return isIdle(server) })
	leaveThird()

	if got := past.done(); !slices.Equal(got, []string{nameOf(0), nameOf(2)}) {
		t.Errorf("%q are analyzed, want the one that had begun and the last", got)
	}
	if answer := askAt(server, "/at/"+nameOf(0)+"/api/panel"); answer.Code != http.StatusOK || len(past.done()) != 2 {
		t.Errorf("the one that was left while it ran is answered %d, and %d were analyzed, want it to be there", answer.Code, len(past.done()))
	}
}

func TestWhatCannotBeShownOfThePastIsSaidAndHasNothingAnalyzed(t *testing.T) {
	past := &pastOfTests{commits: 3, lost: map[string]error{nameOf(2): errors.New("it has no go.mod")}}
	server := whenRead(serverOf(past))
	for path, want := range map[string]struct {
		status int
		says   string
	}{
		"/at/" + nameOf(9) + "/api/panel":                {404, `"` + nameOf(9) + `" is none of the 3 commits that can be shown: those of the branch, in the window of the history, that changed the code.`},
		"/at/" + nameOf(1)[:shortName-1] + "/api/panel":  {404, "is none of the 3 commits"},
		"/at/HEAD/api/panel":                             {404, `"HEAD" is none of the 3 commits`},
		"/at//api/panel":                                 {404, `"" is none of the 3 commits`},
		"/at/" + nameOf(1) + "/api/none":                 {404, "The panel has no such page."},
		"/at/" + nameOf(1) + "/api/history":              {404, "The panel has no such page."},
		"/at/" + nameOf(1):                               {404, "The panel has no such page."},
		"/at/" + nameOf(1) + "/":                         {404, "The panel has no such page."},
		"/at/" + nameOf(1) + "/at/" + nameOf(0) + "/api": {404, "The panel has no such page."},
	} {
		if answer := askAt(server, path); answer.Code != want.status || !strings.Contains(answer.Body.String(), want.says) {
			t.Errorf("%s answers %d and %s, want %d and %s", path, answer.Code, answer.Body, want.status, want.says)
		}
	}
	if got := past.done(); len(got) != 0 {
		t.Errorf("%q were analyzed", got)
	}

	for range 2 {
		if answer := askAt(server, "/at/"+nameOf(2)+"/api/report"); answer.Code != 404 || answer.Body.String() != "The project at 020000000000 could not be analyzed: it has no go.mod.\n" {
			t.Errorf("a commit that cannot be analyzed answers %d and %s", answer.Code, answer.Body)
		}
	}
	if got := past.done(); len(got) != 1 {
		t.Errorf("a commit that cannot be analyzed was tried %d times, want once", len(got))
	}
}

func TestWithNoHistoryThePagesOfThePastSayWhy(t *testing.T) {
	server := whenRead(serverOf(&pastOfTests{why: errors.New("the repository has no commit")}))
	const why = "There is no history to show: the repository has no commit."
	if told := historyFrom(t, server); told.Why != why || told.IsReading || told.Left != 0 || told.History != nil {
		t.Errorf("the history says %+v, want %q", told, why)
	}
	if answer := askAt(server, "/at/"+nameOf(0)+"/api/panel"); answer.Code != 404 || answer.Body.String() != why+"\n" {
		t.Errorf("a commit answers %d and %s, want 404 and %q", answer.Code, answer.Body, why)
	}
	if answer := askAt(handler(address, Analyzed{}), "/api/history"); answer.Code != 404 {
		t.Errorf("a panel with no past answers %d", answer.Code)
	}
}

// slowToRead is a past whose commits are not known until it is told.
type slowToRead struct {
	*pastOfTests
	may chan struct{}
}

func (s slowToRead) Read() ([]Commit, error) {
	<-s.may
	return s.pastOfTests.Read()
}

func TestThePageOfTheHistoryOpensBeforeItIsKnownWhichCommitsThereAre(t *testing.T) {
	past := slowToRead{&pastOfTests{commits: 3}, make(chan struct{})}
	server := handler(address, Analyzed{Document: []byte(document), Past: past}).(panel)
	if told := historyFrom(t, server); !told.IsReading || told.History != nil || told.Why != "" {
		t.Errorf("the history says %+v, want that it is being read", told)
	}
	if answer := askAt(server, "/api/panel"); answer.Body.String() != document {
		t.Errorf("the document of now is %s", answer.Body)
	}
	close(past.may)
	eventually(func() bool { return len(past.done()) == 2 && isIdle(server) })
	if told := historyFrom(t, server); told.IsReading || string(told.History) != fmt.Sprintf(`["%s","%s"]`, nameOf(2), nameOf(0)) {
		t.Errorf("the history says %+v, want the two points that were asked for before", told)
	}
}

// The name of the site is the one that the browser writes, and no page can change it.
func TestNoPageOfAnotherSiteHasThePastAnalyzed(t *testing.T) {
	past := &pastOfTests{commits: 3}
	server := whenRead(serverOf(past))
	for _, path := range []string{"/api/history", "/at/" + nameOf(1) + "/api/panel", "/at/" + nameOf(1) + "/api/impact", "/at/" + nameOf(1) + "/api/commit"} {
		for _, site := range []string{"cross-site", "same-site", "anything"} {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Host = address
			request.Header.Set("Sec-Fetch-Site", site)
			answer := httptest.NewRecorder()
			server.ServeHTTP(answer, request)
			if answer.Code != http.StatusForbidden || answer.Body.String() != "Only the pages of the panel may ask for the past of the project.\n" {
				t.Errorf("%s asked from %s answers %d and %s", path, site, answer.Code, answer.Body)
			}
		}
		for _, wrong := range []struct {
			method, host string
			status       int
		}{{http.MethodGet, "evil.example:3000", http.StatusMisdirectedRequest}, {http.MethodPost, address, http.StatusMethodNotAllowed}} {
			if answer := askTo(server, wrong.method, wrong.host, path); answer.Code != wrong.status {
				t.Errorf("%s %s of the host %s answers %d, want %d", wrong.method, path, wrong.host, answer.Code, wrong.status)
			}
		}
	}
	if got := past.done(); len(got) != 0 || !isIdle(server) {
		t.Errorf("%q were analyzed", got)
	}
	for _, site := range []string{"same-origin", "none"} {
		request := httptest.NewRequest(http.MethodGet, "/at/"+nameOf(1)+"/api/panel", nil)
		request.Host = address
		request.Header.Set("Sec-Fetch-Site", site)
		answer := httptest.NewRecorder()
		if server.ServeHTTP(answer, request); answer.Code != http.StatusOK {
			t.Errorf("a request from %s answers %d", site, answer.Code)
		}
	}
}

func TestACommitIsToldWithTheTimeThatItsAnalysisMayTakeAndIsNotAnalyzedForThat(t *testing.T) {
	past := &pastOfTests{commits: 3}
	server := whenRead(serverOf(past))
	about := func(name string) (told commitAnswer) {
		_ = json.Unmarshal(askAt(server, "/at/"+name+"/api/commit").Body.Bytes(), &told)
		return told
	}
	want := commitAnswer{nameOf(1), nameOf(1)[:shortName], "2026-05-03", nameOf(0)[:shortName], nameOf(2)[:shortName], false, false, 0}
	if got := about(nameOf(1)[:shortName]); got != want || len(past.done()) != 0 {
		t.Errorf("a commit is told as %+v, with %d analyses, want %+v and none", got, len(past.done()), want)
	}
	askAt(server, "/at/"+nameOf(1)+"/api/panel")
	if want.IsReady = true; about(nameOf(1)) != want {
		t.Errorf("a commit that is there is told as %+v, want that it is ready", about(nameOf(1)))
	}
	if got := about(nameOf(2)); got.Seconds != 1 {
		t.Errorf("after a fast analysis the next one is to take %d seconds, want 1", got.Seconds)
	}
	for number, want := range map[int][2]string{0: {"", nameOf(2)[:shortName]}, 1: {nameOf(0)[:shortName], nameOf(2)[:shortName]}, 2: {nameOf(0)[:shortName], ""}} {
		if got := about(nameOf(number)); got.Earlier != want[0] || got.Later != want[1] {
			t.Errorf("the points beside the commit %d are %q and %q, want %q", number, got.Earlier, got.Later, want)
		}
	}
}

func TestTheTimeThatIsLeftFollowsTheAnalysesOfTheHistoryAndGrowsWithTheOneThatRuns(t *testing.T) {
	const slack = time.Second // of the test itself
	running := &job{}
	for what, test := range map[string]struct {
		past *revisions
		ran  time.Duration
		left int
		want time.Duration
	}{
		"nothing is left":                                    {&revisions{spent: time.Minute, done: map[string]error{"a": nil}, running: running}, time.Second, 0, 0},
		"the first runs, and nothing is known":               {&revisions{running: running}, 5 * time.Minute, 3, 0},
		"one was made, and another runs":                     {&revisions{spent: time.Minute, done: map[string]error{"a": nil}, running: running}, 20 * time.Second, 3, 160 * time.Second},
		"it was so fast that it rounds to nothing":           {&revisions{spent: time.Millisecond, done: map[string]error{"a": nil}}, 0, 3, time.Second},
		"two were made, and none runs":                       {&revisions{spent: 4 * time.Minute, done: map[string]error{"a": nil, "b": nil}}, 0, 3, 6 * time.Minute},
		"the last runs for longer than the ones before took": {&revisions{spent: 4 * time.Minute, done: map[string]error{"a": nil, "b": nil}, running: running}, 5 * time.Minute, 1, 30 * time.Second},
	} {
		test.past.began = time.Now().Add(-test.ran)
		got := time.Duration(test.past.seconds(test.left)) * time.Second
		if got > test.want+slack || got < test.want-slack || (got == 0) != (test.want == 0) {
			t.Errorf("when %s, %v are left, want %v", what, got, test.want)
		}
	}
}

func TestAnAnalysisThatTakesLongerThanItWasToTakeIsTold(t *testing.T) {
	for what, test := range map[string]struct {
		took, ran time.Duration
		isLate    bool
	}{
		"it took less than the ones before":     {time.Minute, 50 * time.Second, false},
		"it took more":                          {time.Minute, 70 * time.Second, true},
		"it took more, and only a few seconds":  {time.Second, 3 * time.Second, false},
		"it took more, and more than a few too": {time.Second, 8 * time.Second, true},
	} {
		past := &revisions{spent: 2 * test.took, done: map[string]error{"a": nil, "b": nil}, running: &job{}, began: time.Now().Add(-test.ran)}
		if got := past.isLate(); got != test.isLate {
			t.Errorf("when %s it is late: %t, want %t", what, got, test.isLate)
		}
	}
	if (&revisions{spent: time.Second, done: map[string]error{"a": nil}}).isLate() || (&revisions{running: &job{}}).isLate() {
		t.Error("with nothing that runs, or nothing to go by, something is late")
	}
}

func TestOnlyTheLastRevisionsStayInMemoryAndTheProjectOfOneAlone(t *testing.T) {
	past := &pastOfTests{commits: mostKept + 3}
	server := whenRead(serverOf(past))
	for i := range mostKept + 1 {
		askAt(server, "/at/"+nameOf(i)+"/api/panel")
	}
	count := func(i int, path string) int {
		eventually(func() bool { return isIdle(server) })
		before := len(past.done())
		if answer := askWithQuery(server, "/at/"+nameOf(i)+path); answer.Code != http.StatusOK {
			t.Errorf("%s at %d answers %d", path, i, answer.Code)
		}
		return len(past.done()) - before
	}
	for _, test := range []struct {
		commit int
		path   string
		want   int
	}{
		{1, "/api/panel", 0}, {mostKept, "/api/impact?package=a", 0}, {1, "/api/impact?package=a", 1}, {1, "/api/impact?package=a", 0},
		{mostKept, "/api/impact?package=a", 1}, {mostKept, "/api/report", 0}, {0, "/api/panel", 1}, {2, "/api/panel", 1}, {1, "/api/panel", 0},
	} {
		if got := count(test.commit, test.path); got != test.want {
			t.Errorf("%s of the commit %d has %d analyses made, want %d", test.path, test.commit, got, test.want)
		}
	}
	if got := len(server.past.kept); got != mostKept {
		t.Errorf("%d revisions are kept, want %d", got, mostKept)
	}
}

// What an analysis takes has to go before the next one takes as much, which is of the largest projects most of a gigabyte.
func TestTheMemoryOfAnAnalysisIsFreeBeforeTheNextOneBegins(t *testing.T) {
	past := &pastOfTests{commits: 12}
	var last weak.Pointer[[1 << 20]byte]
	left := 0
	past.each = func(string) {
		if last.Value() != nil {
			left++
		}
		project := new([1 << 20]byte)
		last = weak.Make(project)
		runtime.KeepAlive(project)
	}
	server := whenRead(serverOf(past))
	historyFrom(t, server)
	eventually(func() bool { return isIdle(server) })
	if len(past.done()) != 6 || left != 0 {
		t.Errorf("of %d analyses %d began with the memory of the one before", len(past.done()), left)
	}
}

func TestTheLinesOfARevisionAreGivenWhenItsFilesAreThereNoMore(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "store/store.go", numberedLines(30))
	for _, line := range []int{1, 12, 30} {
		analyzed := naming(root, "store/store.go", line)
		want := given(t, askLines(analyzed, "store/store.go", line))
		kept := analyzed.WithLines()
		kept.Root = root + "-gone"
		if got := given(t, askLines(kept, "store/store.go", line)); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("the lines around %d are %+v, want %+v", line, got, want)
		}
		wantRefused(t, askLines(kept, "store/store.go", line+1), http.StatusNotFound, root)
	}
	for file, line := range map[string]int{"store/none.go": 1, "store/store.go": 31} {
		analyzed := naming(root, file, line)
		answer := askLines(analyzed.WithLines(), file, line)
		wantRefused(t, answer, http.StatusNotFound, root)
		if want := askLines(analyzed, file, line).Body.String(); file == "store/none.go" && answer.Body.String() != want {
			t.Errorf("a file that was not there is refused with %q, want %q", answer.Body, want)
		}
	}
}
