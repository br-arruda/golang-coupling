package analysis_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

// In each project the packages of the test use the hub in thirty commits, and a file of it is read, left out by the
// configuration, left out by the checkout, or built only with a tag. The configuration leaves it out for
// every case, and the others for one of each kind: a name of a function, a type that another rests on, and a variable whose
// file changes or not.
func TestWhatOthersUseOfAFileThatWasNotReadLowersNoSeverity(t *testing.T) {
	t.Parallel()
	const (
		dependents = "21 other packages of the project depend on this one (threshold: 20). The package changed in 30 commits of the " +
			"window of the history, wide ones included, and "
		used    = " of them changed a declaration that another package uses today"
		offered = " of them changed a declaration that it offers; any such change counts, as 1 name that others use of it was not found in what was read"
		low     = ": the volatility of what they use is Low, so this is acceptable, and only risky if what they use becomes volatile."
		medium  = ": the volatility of what they use is Medium, so the severity is Medium at most."

		writes    = "unctional coupling to a distant package: writes the variable Now at w/w.go:5 ("
		ofHub     = "F" + writes + "high volatility of example.com/shop/hub, commits in the window of the history: 30"
		busy      = ofHub + "; 25 commits of the window "
		altered   = busy + "changed the type or the initial value of the variable"
		unchanged = "Acceptable: f" + writes + "no commit of the window, the wide ones included, changed the type or the initial value of the variable"
		neutral   = ": its volatility is Low, which neutralizes the distance)."
		untold    = "; nothing tells every type that the write goes through, so the two packages weigh it)."
		lacks     = "1 name that others use of the other package was not found in what was read"

		client = "\ntype Client struct{}\n\nfunc New() *Client { return nil }\n"
	)
	// The declaration changes in 25 of the commits, and the inside of the hub in all.
	changing := func(commit int) int { return min(max(commit, 0), 25) }
	gone := func(size int) string { return fmt.Sprintf("\nfunc Gone() [%d]int { panic(0) }\n", size) }
	kept := func(commit int) string { return fmt.Sprintf("package hub\n\nfunc Kept() int { return %d }\n", commit) }
	both := map[string]string{"both/both.go": "package both\n\nimport \"example.com/shop/hub\"\n\nvar X, Y = hub.Kept(), hub.Gone()\n"}
	calls := usersOfHub(21, "var X = hub.Gone()")
	cases := map[string]struct {
		users     map[string]string
		read, not func(commit int) string // the two files of the hub, the second one left out
		is        [2]balance.Severity     // with the file and without it
		says      [2]string
		inEachWay bool
	}{
		"a function that changes": {calls,
			kept, func(commit int) string { return "package hub\n" + gone(changing(commit)) },
			[2]balance.Severity{balance.Medium, balance.Medium}, [2]string{dependents + "25" + used + medium, dependents + "25" + offered + medium}, true},
		"a function that changes, beside one that was found": {together(usersOfHub(20, "var X = hub.Gone()"), both),
			kept, func(commit int) string { return "package hub\n" + gone(changing(commit)) },
			[2]balance.Severity{balance.Medium, balance.Medium}, [2]string{dependents + "25" + used + medium, dependents + "25" + offered + medium}, false},
		"a function that a commit takes away and another brings back": {calls,
			kept, func(commit int) string { return "package hub\n" + map[bool]string{false: gone(1)}[commit == 3] },
			[2]balance.Severity{balance.Low, balance.Low}, [2]string{dependents + "none" + used + low, dependents + "1" + offered + low}, false},
		"a function beside others that come and go": {calls,
			kept, func(commit int) string {
				return "package hub\n" + gone(1) + constantsFrom(commit+1) + fmt.Sprintf("\ntype inside%d struct{ N int }\n", commit+1)
			},
			[2]balance.Severity{balance.Low, balance.Low}, [2]string{dependents + "none" + used + low, dependents + "none" + offered + low}, false},
		"a function that gets another name": {calls,
			kept, func(commit int) string {
				return "package hub\n" + strings.Replace(gone(1), "Gone", map[bool]string{true: "Old", false: "Gone"}[commit < 3], 1)
			},
			[2]balance.Severity{balance.Low, balance.Low}, [2]string{dependents + "1" + used + low, dependents + "1" + offered + low}, false},
		"a function, with versions that cannot be parsed": {calls,
			kept, func(commit int) string {
				return "package hub\n" + gone(changing(commit)/5) + map[bool]string{true: "<<<<<<<\n"}[commit == 28]
			},
			[2]balance.Severity{balance.Medium, balance.Medium}, [2]string{
				dependents + "7" + used + ", counting 2 that may have, as a version of a file could not be parsed" + medium,
				dependents + "7 of them changed a declaration that it offers, counting 2 that may have, as a version of a file could not be parsed; " +
					"any such change counts, as 1 name that others use of it was not found in what was read" + medium}, false},
		"a function of which only the inside changes": {calls,
			kept, func(commit int) string { return fmt.Sprintf("package hub\n\nfunc Gone() int { return %d }\n", commit) },
			[2]balance.Severity{balance.Low, balance.Low}, [2]string{dependents + "none" + used + low, dependents + "none" + offered + low}, false},
		"a method of a type that a function gives": {usersOfHub(21, "var X = hub.New().Do()"),
			func(commit int) string { return kept(commit) + "\nfunc New() *Client { return nil }\n" },
			func(commit int) string {
				return fmt.Sprintf("package hub\n\ntype Client struct{}\n\nfunc (*Client) Do() [%d]int { panic(0) }\n", changing(commit))
			},
			[2]balance.Severity{balance.Medium, balance.Medium}, [2]string{dependents + "25" + used + medium, dependents + "25 of them changed a declaration that it offers; " +
				"any such change counts, as 1 declaration that others use of it (New) rests on a type that was not found in what was read" + medium}, true},
		"a field of what an iterator that is written as a function gives": {usersOfHub(21, "func F() {\n\tfor t := range hub.All() {\n\t\t_ = t.F\n\t}\n}"),
			func(commit int) string {
				return kept(commit) + "\nfunc All() func(yield func(*Client) bool) { return nil }\n"
			},
			func(commit int) string {
				return fmt.Sprintf("package hub\n\ntype Client struct{ F [%d]int }\n", changing(commit))
			},
			[2]balance.Severity{balance.Medium, balance.Medium}, [2]string{dependents + "25" + used + medium, dependents + "25 of them changed a declaration that it offers; " +
				"any such change counts, as 1 declaration that others use of it (All) rests on a type that was not found in what was read" + medium}, false},
		"a method, in a file of its own, of a type that was read": {usersOfHub(21, "var X = hub.New().Do()"),
			func(commit int) string { return kept(commit) + client },
			func(commit int) string {
				return fmt.Sprintf("package hub\n\nfunc (*Client) Do() [%d]int { panic(0) }\n", changing(commit))
			},
			[2]balance.Severity{balance.Medium, balance.Medium}, [2]string{dependents + "25" + used + medium, dependents + "25" + offered + medium}, false},
		"a method that a commit takes away and another brings back": {usersOfHub(21, "var X = hub.New().Do()"),
			func(commit int) string { return kept(commit) + client },
			func(commit int) string {
				return "package hub\n" + map[bool]string{false: "\nfunc (*Client) Do() int { panic(0) }\n"}[commit == 3]
			},
			[2]balance.Severity{balance.Low, balance.Low}, [2]string{dependents + "none" + used + low, dependents + "1" + offered + low}, false},
		"a method of a type that embeds one from outside the project": {usersOfHub(21, "var X = hub.New().Do()"),
			func(commit int) string {
				return "package hub\n\nimport \"example.org/outside\"\n\ntype Client struct{ outside.Meta }\n\nfunc New() *Client { return nil }\n" +
					fmt.Sprintf("\nvar inside = %d\n", commit)
			},
			func(commit int) string {
				return fmt.Sprintf("package hub\n\nfunc (*Client) Do() [%d]int { panic(0) }\n", changing(commit))
			},
			[2]balance.Severity{balance.Medium, balance.Medium}, [2]string{dependents + "25" + used + medium, dependents + "25" + offered + medium}, false},
		"a variable that changes": {writerOfHub,
			kept, func(commit int) string { return fmt.Sprintf("package hub\n\nvar Now = %d\n", changing(commit)) },
			[2]balance.Severity{balance.High, balance.High}, [2]string{altered + ").", altered + untold}, true},
		"a variable that does not change, in the file of a function that does": {writerOfHub,
			kept, func(commit int) string { return "package hub\n\nvar Now = 1\n" + gone(changing(commit)) },
			[2]balance.Severity{balance.Low, balance.High}, [2]string{unchanged + neutral, ofHub + untold}, false},
		"a variable that gets its name, in the file of a function that changes": {writerOfHub,
			kept, func(commit int) string {
				return "package hub\n\nvar " + map[bool]string{true: "Old", false: "Now"}[commit < 20] + " = 1\n" + gone(changing(commit))
			},
			[2]balance.Severity{balance.Low, balance.High}, [2]string{unchanged + neutral, ofHub + untold}, false},
		"a variable that a commit adds, in the file of a function that changes": {writerOfHub,
			kept, func(commit int) string {
				return "package hub\n" + map[bool]string{false: "\nvar Now = 1\n"}[commit < 0] + gone(changing(commit))
			},
			[2]balance.Severity{balance.Low, balance.High}, [2]string{unchanged + neutral, ofHub + untold}, false},
		"a variable that does not change, beside the file of a function that does": {writerOfHub,
			func(commit int) string {
				return "package hub\n" + gone(changing(commit)) + fmt.Sprintf("\nvar inside = %d\n", commit)
			},
			func(int) string { return "package hub\n\nvar Now = 1\n" },
			[2]balance.Severity{balance.Low, balance.High}, [2]string{unchanged + neutral, busy + "may have changed the variable, as " + lacks + untold}, true},
	}
	directories, projects := inDirectories(cases), map[string]thirtyCommits{}
	tagged, forPlatform := map[string]thirtyCommits{}, map[string]thirtyCommits{} // those of the cases that are in each way
	leftOut, patterns := []string{}, []string{"/*"}
	for name, test := range cases {
		directory := directories[name]
		hub := func(commit int) map[string]string {
			return map[string]string{"hub/hub.go": test.read(commit), "hub/gone.go": test.not(commit)}
		}
		projects[directory] = thirtyCommits{first: together(hub(-1), test.users), change: hub}
		leftOut = append(leftOut, "'"+directory+"/hub/gone.go'")
		if !test.inEachWay {
			continue
		}
		patterns = append(patterns, "!/"+directory+"/hub/gone.go")
		tagged[directory] = thirtyCommits{first: test.users, change: func(commit int) map[string]string {
			files := hub(commit)
			files["hub/gone.go"] = "//go:build enterprise\n\n" + files["hub/gone.go"]
			return files
		}}
		forPlatform[directory] = thirtyCommits{first: test.users, change: func(commit int) map[string]string {
			return map[string]string{"hub/hub.go": test.read(commit), "hub/gone_linux.go": "//go:build enterprise\n\n" + test.not(commit)}
		}}
	}
	repository := repositoryOfProjects(t, projects)
	settings := filepath.Join(repository, "settings.toml")
	write(t, settings, "[analysis]\nexclude = ["+strings.Join(leftOut, ", ")+"]\n")
	sparse := checkoutOf(t, repository, "--sparse")
	git(t, sparse, "sparse-checkout", "init", "--no-cone") // git 2.34 takes this option of "set" for a pattern
	git(t, sparse, append([]string{"sparse-checkout", "set"}, patterns...)...)
	for how, way := range map[string]struct {
		options  analysis.Options
		at       int  // of what is expected
		isForAll bool // or for those in each way
	}{
		"read":                         {analysis.Options{Path: repository}, 0, true},
		"left out":                     {analysis.Options{Path: repository, ConfigurationFile: settings}, 1, true},
		"not checked out":              {analysis.Options{Path: sparse}, 1, false},
		"behind a tag":                 {analysis.Options{Path: repositoryOfProjects(t, tagged)}, 1, false},
		"behind a tag, for a platform": {analysis.Options{Path: repositoryOfProjects(t, forPlatform)}, 1, false},
	} {
		way.options.AllIssues = true

		got := run(t, way.options)

		for name, test := range cases {
			if !way.isForAll && !test.inEachWay {
				continue
			}
			t.Run(name+", with the file "+how, func(t *testing.T) {
				of := slices.IndexFunc(got.Report.Issues, func(issue balance.Issue) bool {
					return slices.Contains([]balance.Kind{balance.HighAfferentCoupling, balance.GlobalComplexity, balance.CascadingChangeRisk}, issue.Kind) &&
						strings.Contains(issue.Source+" "+issue.Target, directories[name])
				})
				if of < 0 {
					t.Fatalf("there is no issue of the hub in %s among %+v", directories[name], got.Report.Issues)
				}
				issue := got.Report.Issues[of]
				if says := strings.ReplaceAll(issue.Description, directories[name]+"/", ""); issue.Severity != test.is[way.at] || says != test.says[way.at] {
					t.Errorf("the issue is %s and says\n%q, want a %s one that says\n%q", issue.Severity, says, test.is[way.at], test.says[way.at])
				}
			})
		}
	}
}

// The hub has a type that embeds one from outside, and what thirty commits change is in the file beside it.
func TestAFileForAnotherPlatformRaisesNoSeverityOfAHub(t *testing.T) {
	t.Parallel()
	users := usersOfHub(21, "var X = hub.New().Close()")
	hub := "package hub\n\nimport \"os\"\n\ntype File struct{ *os.File }\n\nfunc New() *File { return nil }\n"
	for beside, want := range map[string]balance.Severity{
		"":                                     balance.Low,
		"//go:build windows\n\n":               balance.Low,
		"//go:build windows || enterprise\n\n": balance.Medium,
		"\ufeff//go:build enterprise\n\n":      balance.Medium,
		"/*\npackage hub, as it was\n*/\n//go:build enterprise\n\n": balance.Medium,
	} {
		repository := repositoryThatChanged(t, together(users, map[string]string{"hub/hub.go": hub}), func(commit int) map[string]string {
			if beside == "" {
				return map[string]string{"hub/more.go": fmt.Sprintf("package hub\n\nvar inside = %d\n", commit)}
			}
			return map[string]string{"hub/more.go": beside + fmt.Sprintf("package hub\n\nfunc Lock() [%d]int { panic(0) }\n", commit+2)}
		})

		got := run(t, analysis.Options{Path: repository, AllIssues: true})

		at := slices.IndexFunc(got.Report.Issues, func(issue balance.Issue) bool { return issue.Kind == balance.HighAfferentCoupling })
		if at < 0 || got.Report.Issues[at].Severity != want {
			t.Errorf("beside a file that starts with %q the issues are %+v, want a %s one of the hub", beside, got.Report.Issues, want)
		}
	}
}
