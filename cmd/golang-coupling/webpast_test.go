package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// historyOfPanel is what the page of the history is given.
type historyOfPanel struct {
	Why       string
	IsReading bool `json:"is_reading"`
	Running   string
	Left      int
	History   struct {
		Commits []struct {
			Commit, Short, Day, Why string
			Point                   *int
		}
		Series map[string]any
	}
}

// historyOf asks for the history until all of it is there.
func historyOf(t *testing.T, served served) (told historyOfPanel) {
	t.Helper()
	for {
		told = historyOfPanel{}
		if err := json.Unmarshal([]byte(served.get(t, "/api/history")), &told); err != nil {
			t.Fatal(err)
		}
		if !told.IsReading && told.Left == 0 {
			return told
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// refusedAt gives the status and the words of what has no answer.
func (s served) refusedAt(t *testing.T, path string) (int, string) {
	t.Helper()
	answer, err := http.Get(strings.TrimSuffix(s.address, "/") + path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = answer.Body.Close() }()
	text, err := io.ReadAll(answer.Body)
	if err != nil {
		t.Fatal(err)
	}
	return answer.StatusCode, strings.TrimSpace(string(text))
}

// The grade of a commit is one, wherever it is read: in the document that --history prints, in the history of the panel, and in the panel
// of the project as it was then.
func TestThePanelTellsOfACommitWhatTheHistoryPrintsAndLeavesTheRepositoryAsItWas(t *testing.T) {
	binary, root := built(t), movingShop(t)
	left := temporary(t)
	flags := []string{"--git-months", "600"}
	printed, err := exec.Command(binary, append(flags, "--history", "--json", "shop")...).Output()
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(printed, &want); err != nil {
		t.Fatal(err)
	}

	wantUntouched(t, root, "golang-coupling --web, with its past", func() {
		served := serving(t, exec.Command(binary, append(flags, "--web", "--no-open", "--port", freePort(t), "shop")...))
		told := historyOf(t, served)
		if !reflect.DeepEqual(told.History.Series, want) {
			t.Errorf("the history of the panel is\n%v\nand --history prints\n%v", told.History.Series, want)
		}
		points := want["points"].([]any)
		var shown []string
		for _, each := range told.History.Commits {
			if each.Point == nil {
				if skipped := want["skipped"].([]any)[0].(map[string]any); each.Commit != skipped["commit"] || each.Why != skipped["reason"] {
					t.Errorf("%s has no point for the reason %q, want\n%v", each.Commit, each.Why, skipped)
				}
				continue
			}
			point := points[*each.Point].(map[string]any)
			document := fieldsOf(t, served.get(t, "/at/"+each.Short+"/api/panel"))
			revision := document["revision"].(map[string]any)
			if point["commit"] != each.Commit || revision["commit"] != each.Commit || revision["short"] != each.Short || revision["day"] != each.Day {
				t.Errorf("the project at %v is of %v, and the point of %v", each, revision, point["commit"])
			}
			for _, field := range []string{"summary", "grade_rationale"} {
				if !reflect.DeepEqual(document[field], point[field]) {
					t.Errorf("at %s the panel has as %s\n%v\nand the point has\n%v", each.Short, field, document[field], point[field])
				}
			}
			shown = append(shown, each.Day)
		}
		if days := []string{"2026-08-29", "2026-08-01", "2026-07-02", "2026-05-03"}; !slices.Equal(shown, days) {
			t.Errorf("the panel shows the project at %q, want at %q", shown, days)
		}
		if now := fieldsOf(t, served.get(t, "/api/panel")); now["revision"] != nil {
			t.Errorf("the panel of now is of %v", now["revision"])
		}
		// A commit is told as analyzed once the copy of its files is removed, and as lost when it could not be. So nothing is there from
		// when the history is whole, also while the panel runs, and however it is ended.
		wantEmpty(t, left)
		if runtime.GOOS == "windows" {
			// It has no signal that a program sends to another. The panel runs until the test is over, and what is compared below is as
			// it stays: every commit that was asked for is kept in memory, so no git runs any more.
			if said := served.saidWrong(); said != "" {
				t.Errorf("the command said %q", said)
			}
			return
		}
		if status, said := served.end(t, syscall.SIGTERM); status != 143 || said != "" {
			t.Errorf("the command exited %d and said %q", status, said)
		}
	})
	wantEmpty(t, left)
}

// Every answer about a revision is of the files that it had: the code around its evidence, its report, its couplings and its impacts.
func TestAllThatIsGivenOfARevisionIsAsItWasThen(t *testing.T) {
	root := projectOf(t, shop)
	gittest.Init(t, root)
	gitAt(t, root, present.AddDate(0, 0, -9), "add", "--all")
	gitAt(t, root, present.AddDate(0, 0, -9), "commit", "--quiet", "--message", "the shop")
	name := strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))
	flags := []string{"--git-months", "600"}
	serve := func() served {
		return serving(t, exec.Command(built(t), append(flags, "--web", "--no-open", "--port", freePort(t), root)...))
	}
	then := serve()
	places := placesIn(t, then)
	if len(places) == 0 {
		t.Fatal("the shop has no evidence, so this test shows nothing")
	}
	paths := []string{"/api/report", "/api/graph?modules=shown", "/api/impact?package=internal/web"}
	for _, each := range places {
		paths = append(paths, each.asked())
	}
	want := map[string]string{}
	for _, path := range paths {
		want[path] = then.get(t, path)
	}
	for _, each := range places { // no line of now is where it was
		write(t, filepath.Join(root, filepath.FromSlash(each.File)), "package other\n")
	}
	gitAt(t, root, present, "commit", "--all", "--quiet", "--message", "another shop")

	served := serve()
	for _, path := range paths {
		got := served.get(t, "/at/"+name+path)
		if strings.HasPrefix(path, "/api/impact") {
			wanted, told := fieldsOf(t, want[path]), fieldsOf(t, got)
			if kept := fmt.Sprint(told["kept"]); !strings.Contains(kept, "No command keeps this answer") {
				t.Errorf("the impact at a revision says %s", kept)
			}
			delete(wanted, "kept")
			delete(told, "kept")
			if !reflect.DeepEqual(told, wanted) {
				t.Errorf("%s at the revision is\n%v\nwant\n%v", path, told, wanted)
			}
			continue
		}
		if got != want[path] {
			t.Errorf("%s at the revision is\n%s\nwant\n%s", path, got, want[path])
		}
	}
}

func TestThePastOfThePanelSaysWhyThereIsNone(t *testing.T) {
	t.Parallel()
	alone, empty, old := projectOf(t, shop), projectOf(t, shop), projectOf(t, shop)
	gittest.Init(t, empty)
	gittest.Init(t, old)
	long := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)
	gitAt(t, old, long, "add", "--all")
	gitAt(t, old, long, "commit", "--quiet", "--message", "the shop")
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"--no-git", old}, "the panel was started with --no-git, and git has the commits; start it again without that flag"},
		{[]string{alone}, alone + " is not inside a git repository"},
		{[]string{empty}, "the repository has no commit"},
		{[]string{old}, "the repository has no commit in the last 6 months; the last one is of 2010-01-01"},
	} {
		served := serving(t, exec.Command(built(t), append([]string{"--web", "--no-open", "--port", freePort(t)}, test.args...)...))
		want := "There is no history to show: " + test.says + "."
		if told := historyOf(t, served); told.Why != want || len(told.History.Commits) != 0 {
			t.Errorf("with %v the history says %q, want %q", test.args, told.Why, want)
		}
		if status, said := served.refusedAt(t, "/at/0123456789ab/api/panel"); status != http.StatusNotFound || said != want {
			t.Errorf("with %v a commit answers %d and %q, want %q", test.args, status, said, want)
		}
	}
}

func TestThePastOfThePanelInAShallowCloneAndWithOneCommit(t *testing.T) {
	binary, root := built(t), movingShop(t)
	shallow := filepath.Join(t.TempDir(), "shallow")
	git(t, root, "clone", "--quiet", "--no-local", "--depth", "2", root, shallow)
	one := projectOf(t, shop)
	gittest.Init(t, one)
	gitAt(t, one, present, "add", "--all")
	gitAt(t, one, present, "commit", "--quiet", "--message", "the shop")
	for _, test := range []struct {
		root  string
		notes []string
	}{{filepath.Join(shallow, "shop"), []string{"series-cut"}}, {one, nil}} {
		printed, err := exec.Command(binary, "--history", "--json", "--git-months", "600", test.root).Output()
		if err != nil {
			t.Fatal(err)
		}
		served := serving(t, exec.Command(binary, "--git-months", "600", "--web", "--no-open", "--port", freePort(t), test.root))
		told := historyOf(t, served).History
		if want := fieldsOf(t, string(printed)); !reflect.DeepEqual(told.Series, want) || len(told.Commits) == 0 {
			t.Errorf("the history of the panel is\n%v\nand --history prints\n%v", told.Series, want)
		}
		areas := areasOf(t, told.Series["analysis_manifest"].(map[string]any)["notes"])
		for _, note := range test.notes {
			if !strings.Contains(areas, note) {
				t.Errorf("the notes are of %s, want %s among them", areas, note)
			}
		}
	}
}

// The git of this test stays there in place of the answer that the analysis of a revision waits for, when the copy of its files is there.
func TestThePanelThatIsEndedWhileItAnalyzesThePastLeavesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no signal that a program sends to another")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	binary, root := built(t), changedShop(t)
	commit := "/at/" + strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))
	for path, ending := range map[string]syscall.Signal{"/api/history": syscall.SIGINT, commit + "/api/panel": syscall.SIGTERM} {
		left, tools := temporary(t), t.TempDir()
		held, may := filepath.Join(tools, "held"), filepath.Join(tools, "may")
		script := fmt.Sprintf(`#!/bin/sh
case "$*" in
*rev-list*) if [ -e '%[1]s' ]; then echo $$ >'%[2]s.new'; mv '%[2]s.new' '%[2]s'; exec sleep 600; fi ;;
esac
exec '%[3]s' "$@"
`, may, held, real)
		if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		command := exec.Command(binary, "--web", "--no-open", "--git-months", "600", "--port", freePort(t), root)
		command.Env = append(os.Environ(), "PATH="+tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
		served := serving(t, command)
		served.get(t, commit+"/api/commit") // from then on it is known which commits there are
		write(t, may, "")
		go func() {
			if answer, err := http.Get(strings.TrimSuffix(served.address, "/") + path); err == nil {
				_ = answer.Body.Close()
			}
		}()
		waitFor(t, held, func() string { return "" })
		if goFilesIn(t, left) == 0 {
			t.Error("the files of the revision are not among the temporary ones, so this test shows nothing")
		}
		began := time.Now()

		status, said := served.end(t, ending)

		if status != 128+int(ending) || said != "" || time.Since(began) > 30*time.Second {
			t.Errorf("a panel that got %v exited %d after %v and said %q, want %d at once and nothing", ending, status, time.Since(began), said, 128+int(ending))
		}
		text, unread := os.ReadFile(held)
		process, isNone := strconv.Atoi(strings.TrimSpace(string(text)))
		if err := errors.Join(unread, isNone); err != nil {
			t.Fatal(err)
		}
		if exec.Command("kill", "-0", strconv.Itoa(process)).Run() == nil {
			_ = exec.Command("kill", "-9", strconv.Itoa(process)).Run()
			t.Error("the git that ran is there when the panel has ended")
		}
		wantEmpty(t, left)
	}
}

// A repository has no pipe, and may have a link to one of the machine, which is one in the copy of a revision too.
func TestThePastOfThePanelWaitsForNoPipeThatARevisionLeadsTo(t *testing.T) {
	root := projectOf(t, shop)
	pipe := pipeAt(t, t.TempDir(), "pipe")
	gittest.Init(t, root)
	if err := os.Symlink(pipe, filepath.Join(root, "internal", "web", "piped.go")); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a link to a pipe")
	served := serving(t, exec.Command(built(t), "--git-months", "600", "--web", "--no-open", "--port", freePort(t), root))
	ended := make(chan historyOfPanel, 1)
	go func() { ended <- historyOf(t, served) }()
	select {
	case told := <-ended:
		if commits := told.History.Commits; len(commits) != 1 || commits[0].Point == nil {
			t.Errorf("the history has the commits %+v, want one with its point", commits)
		}
	case <-time.After(time.Minute):
		t.Fatal("the pipe is waited for")
	}
	got := fieldsOf(t, served.get(t, "/at/"+strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))+"/api/panel"))
	if want := fieldsOf(t, served.get(t, "/api/panel")); got["total_issues"] != want["total_issues"] {
		t.Errorf("the revision has %v issues, and now has %v", got["total_issues"], want["total_issues"])
	}
}

func TestTheHistoryOfThePanelGrowsAsItsCommitsAreAnalyzed(t *testing.T) {
	movingShop(t)
	want := fieldsOf(t, succeed(t, "--history", "--json", "shop"))
	past := &panelPast{asked: &request{analysis: analysis.Options{Path: "shop", Present: present, AllIssues: true}}, name: "shop"}
	commits, err := past.Read()
	if err != nil {
		t.Fatal(err)
	}
	history := func() (told struct {
		Commits []struct {
			Why   string
			Point *int
		}
		Series map[string]any
	}) {
		text, err := past.History()
		if err := errors.Join(err, json.Unmarshal(text, &told)); err != nil {
			t.Fatal(err)
		}
		return told
	}
	if told := history(); told.Series != nil || len(told.Commits) != len(commits) {
		t.Errorf("before the first analysis the history is %+v, want its %d commits alone", told, len(commits))
	}
	lost := 0
	for i, each := range slices.Backward(commits) {
		if _, err := past.Analyze(each.Name); err != nil {
			lost++
		}
		told := history()
		slices.Reverse(told.Commits) // they come from the newest
		for at, commit := range told.Commits {
			if isThere := commit.Point != nil || commit.Why != ""; isThere != (at >= i) || commit.Point != nil && commit.Why != "" {
				t.Errorf("once the last %d are analyzed the commit %d is told as %+v", len(commits)-i, at, commit)
			}
		}
	}
	if told := history(); lost != 1 || !reflect.DeepEqual(told.Series, want) {
		t.Errorf("with %d lost the series is\n%v\nwant\n%v", lost, told.Series, want)
	}
	if _, err := (&panelPast{asked: &request{analysis: analysis.Options{WithoutHistory: true}}}).Read(); err == nil {
		t.Error("the past is read with --no-git")
	}
}
