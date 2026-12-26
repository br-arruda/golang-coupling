package main

import (
	"strings"
	"testing"
)

func TestAWrongUseIsToldInALineWithHowToSeeTheFlags(t *testing.T) {
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"--version", "--bogus"}, "unknown flag: --bogus"},
		{[]string{"-z"}, "unknown shorthand flag: 'z' in -z"},
		{[]string{"--git-months", "six"}, `"six" for "--git-months"`},
		{[]string{"--git-months", "0"}, `"0" for "--git-months"`},
		{[]string{"--git-months", "-1", "--no-git"}, `"-1" for "--git-months"`},
		{[]string{"--git-months=1.5"}, `"1.5" for "--git-months"`},
		{[]string{"--git-months=9000000000"}, `"9000000000" for "--git-months"`},
		{[]string{"--max-deps", "many"}, `"many" for "--max-deps"`},
		{[]string{"--max-deps", "0"}, `"0" for "--max-deps"`},
		{[]string{"--max-dependents", "0"}, `"0" for "--max-dependents"`},
		{[]string{"--max-dependents", "-3"}, `"-3" for "--max-dependents"`},
		{[]string{"--max-deps"}, "--max-deps"},

		{[]string{"--check", "--min-grade", "E"}, `"E" for "--min-grade" flag: it takes a grade: A, B, C, D or F`},
		{[]string{"--check", "--min-grade="}, `"" for "--min-grade" flag: it takes a grade: A, B, C, D or F`},
		{[]string{"--check", "--fail-on", "severe"}, `"severe" for "--fail-on" flag: it takes a severity: critical, high, medium or low`},
		{[]string{"--check", "--max-critical", "-1"}, `"-1" for "--max-critical" flag: it takes a whole number from 0 to 2147483647`},
		{[]string{"--check", "--max-critical", "none"}, `"none" for "--max-critical" flag: it takes a whole number from 0 to 2147483647`},
		{[]string{"--min-grade", "C"}, "--min-grade goes only with --check"},
		{[]string{"--max-critical", "0"}, "--max-critical goes only with --check"},
		{[]string{"--fail-on", "high", "--check=false"}, "--fail-on goes only with --check"},
		{[]string{"--check", "--no-git"}, "--check does not go with --no-git: a gate does not pass on what it was asked not to look at"},
		{[]string{"--check", "--summary"}, "--check does not go with --summary: the command prints one of the two"},
		{[]string{"-s", "--check"}, "--check does not go with --summary: the command prints one of the two"},
		{[]string{"--check", "--json"}, "--check does not go with --json: the command prints one of the two"},
		{[]string{"--json", "--check", "--all"}, "--check does not go with --json: the command prints one of the two"},
		{[]string{"--check", "--all"}, "--check does not go with --all: it prints the gate alone"},

		{[]string{"--baseline-tree", "../base"}, "--baseline-tree goes only with --baseline"},
		{[]string{"--changed-since", "main", "--baseline-tree", "../base"}, "--baseline-tree goes only with --baseline"},
		{[]string{"--baseline", "main", "--baseline-tree="}, `"" for "--baseline-tree" flag: it takes the directory where the revision was prepared`},

		{[]string{"--impact", "store", "--summary"}, "--impact does not go with --summary: the command prints one of the two"},
		{[]string{"--impact", "store", "--baseline", "main"}, "--impact does not go with --baseline: the command prints one of the two"},
		{[]string{"--impact", "store", "--check"}, "--impact does not go with --check: the command prints one of the two"},
		{[]string{"--impact", "store", "--check", "--no-git"}, "--check does not go with --no-git: a gate does not pass on what it was asked not to look at"},
		{[]string{"--impact", "store", "--json", "--max-deps", "9"}, "--impact does not go with --max-deps: it prints the impact alone"},
		{[]string{"--impact", "store", "--max-dependents", "9"}, "--impact does not go with --max-dependents: it prints the impact alone"},
		{[]string{"--impact", "store", "--min-grade", "C"}, "--min-grade goes only with --check"},
		{[]string{"--impact="}, `"" for "--impact" flag: it takes the name of a package`},
		{[]string{"--impact"}, "--impact"},
		{[]string{"--max-depth", "2"}, "--max-depth goes only with --impact"},
		{[]string{"--impact", "store", "--max-depth", "0"}, `"0" for "--max-depth"`},
		{[]string{"--impact", "store", "--max-depth", "all"}, `"all" for "--max-depth"`},

		{[]string{"--trace"}, "--trace"},
		{[]string{"--trace", ""}, `"" for "--trace" flag: it takes the name of a declaration`},
		{[]string{"--trace", "New", "--summary"}, "--trace does not go with --summary: the command prints one of the two"},
		{[]string{"--json", "--trace", "New"}, "--trace does not go with --json: the command prints one of the two"},
		{[]string{"--trace", "New", "--all"}, "--trace does not go with --all: it lists every place"},
		{[]string{"--trace", "New", "--max-deps", "3"}, "--trace does not go with --max-deps: it lists no issue"},
		{[]string{"--trace", "New", "--max-dependents", "3"}, "--trace does not go with --max-dependents: it lists no issue"},
		{[]string{"--trace", "New", "--check"}, "--trace does not go with --check: the command prints one of the two"},
		{[]string{"--trace", "New", "--baseline", "main"}, "--trace does not go with --baseline: the command prints one of the two"},
		{[]string{"--trace", "New", "--impact", "main"}, "--trace does not go with --impact: the command prints one of the two"},

		{[]string{"--context", "a.toml"}, "--context goes only with --changed-since or --focus: no other output reads the declared rules, decisions and components"},
		{[]string{"--check", "--context", "a.toml"}, "--context goes only with --changed-since or --focus: no other output reads the declared rules, decisions and components"},
		{[]string{"--context="}, `"" for "--context" flag: it takes the name of a file`},

		{[]string{"--changed-since"}, "--changed-since"},
		{[]string{"--changed-since", ""}, `"" for "--changed-since" flag: it takes a revision of git: a commit, a branch or a tag`},
		{[]string{"--changed-since", "main", "--summary"}, "--changed-since does not go with --summary: the command prints one of the two"},
		{[]string{"--changed-since", "main", "--baseline", "main"}, "--changed-since does not go with --baseline: the command prints one of the two"},
		{[]string{"--changed-since", "main", "--check"}, "--changed-since does not go with --check: the command prints one of the two"},
		{[]string{"--changed-since", "main", "--impact", "store"}, "--changed-since does not go with --impact: the command prints one of the two"},
		{[]string{"--json", "--history", "--changed-since", "main"}, "--changed-since does not go with --history: the command prints one of the two"},
		{[]string{"--changed-since", "main", "--no-git"}, "--changed-since does not go with --no-git: git has the revision"},

		{[]string{"--agent"}, "--agent goes with --changed-since REF or --focus PACKAGE: of the whole project, --ai prints a short text for an agent and --json all that is known"},
		{[]string{"--agent", "--focus", ""}, `"" for "--focus" flag: it takes the name of a package`},
		{[]string{"--agent", "--focus"}, "flag needs an argument: --focus"},
		{[]string{"--focus", "store"}, "--focus goes only with --agent"},
		{[]string{"--changed-since", "main", "--focus", "store"}, "--focus goes only with --agent"},
		{[]string{"--agent", "--changed-since", "main", "--focus", "store"}, "--focus does not go with --changed-since: the document is of a change or of a package"},
		{[]string{"--agent", "--changed-since", "main", "--json"}, "--agent does not go with --json: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--summary"}, "--agent does not go with --summary: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--baseline", "main"}, "--agent does not go with --baseline: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--check"}, "--agent does not go with --check: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--impact", "store"}, "--agent does not go with --impact: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--trace", "New"}, "--agent does not go with --trace: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--ai"}, "--agent does not go with --ai: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--hotspots"}, "--agent does not go with --hotspots: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--deps"}, "--agent does not go with --deps: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--history"}, "--agent does not go with --history: the command prints one of the two"},
		{[]string{"--agent", "--focus", "store", "--web"}, "--web does not go with --agent: the command prints one of the two"},
		{[]string{"--agent", "--changed-since", "main", "--all"}, "--agent does not go with --all: each of its lists has a limit"},
		{[]string{"--agent", "--focus", "store", "--all"}, "--agent does not go with --all: each of its lists has a limit"},

		{[]string{"--ai", "--summary"}, "--ai does not go with --summary: the command prints one of the two"},
		{[]string{"--json", "--ai"}, "--ai does not go with --json: the command prints one of the two"},
		{[]string{"--ai", "--baseline", "main"}, "--ai does not go with --baseline: the command prints one of the two"},
		{[]string{"--ai", "--check"}, "--ai does not go with --check: the command prints one of the two"},
		{[]string{"--ai", "--impact", "store"}, "--ai does not go with --impact: the command prints one of the two"},
		{[]string{"--ai", "--trace", "New"}, "--ai does not go with --trace: the command prints one of the two"},
		{[]string{"--ai", "--all"}, "--ai does not go with --all: it gives the ten worst issues at most"},
		{[]string{"--hotspots", "--summary"}, "--hotspots does not go with --summary: the command prints one of the two"},
		{[]string{"--hotspots", "--check"}, "--hotspots does not go with --check: the command prints one of the two"},
		{[]string{"--hotspots=3", "--baseline", "main"}, "--hotspots does not go with --baseline: the command prints one of the two"},
		{[]string{"--hotspots", "--impact", "store"}, "--hotspots does not go with --impact: the command prints one of the two"},
		{[]string{"--hotspots", "--trace", "New"}, "--hotspots does not go with --trace: the command prints one of the two"},
		{[]string{"--hotspots", "--ai"}, "--hotspots does not go with --ai: the command prints one of the two"},
		{[]string{"--hotspots=0"}, `"0" for "--hotspots"`},
		{[]string{"--hotspots=-2"}, `"-2" for "--hotspots"`},
		{[]string{"--hotspots=many"}, `"many" for "--hotspots"`},
		{[]string{"--hotspots="}, `"" for "--hotspots"`},
		{[]string{"--verbose"}, "--verbose goes only with --hotspots"},
		{[]string{"--json", "--verbose"}, "--verbose goes only with --hotspots"},
		{[]string{"--hotspots", "--verbose", "--json"}, "--verbose does not go with --json: the document has no explanation to add"},
		{[]string{"--deps", "--summary"}, "--deps does not go with --summary: the command prints one of the two"},
		{[]string{"--baseline", "main", "--deps"}, "--deps does not go with --baseline: the command prints one of the two"},
		{[]string{"--deps", "--check"}, "--deps does not go with --check: the command prints one of the two"},
		{[]string{"--deps", "--json", "--impact", "store"}, "--deps does not go with --impact: the command prints one of the two"},
		{[]string{"--deps", "--trace", "New"}, "--deps does not go with --trace: the command prints one of the two"},
		{[]string{"--deps", "--ai"}, "--deps does not go with --ai: the command prints one of the two"},
		{[]string{"--deps", "--hotspots"}, "--deps does not go with --hotspots: the command prints one of the two"},
		{[]string{"--deps", "--max-deps", "3"}, "--deps does not go with --max-deps: it lists no issue"},
		{[]string{"--deps", "--max-dependents", "3"}, "--deps does not go with --max-dependents: it lists no issue"},

		{[]string{"--json", "--summary"}, "--json does not go with --summary: the command prints one of the two"},
		{[]string{"-s", "--json", "--all"}, "--json does not go with --summary: the command prints one of the two"},
		{[]string{"--baseline"}, "flag needs an argument: --baseline"},
		{[]string{"--baseline=", "."}, "--baseline takes a revision of git: a commit, a branch or a tag"},
		{[]string{"--baseline", "main", "--summary"}, "--baseline does not go with --summary: the command prints one of the two"},
		{[]string{"--baseline", "main", "-s", "--check"}, "--baseline does not go with --summary: the command prints one of the two"},
		{[]string{"--baseline", "main", "--no-git"}, "--baseline does not go with --no-git: git has the revision"},
		{[]string{"--baseline", "main", "--check", "--min-grade", "C"}, "--baseline does not go with --min-grade: its gate looks only at what is new or rose in severity"},
		{[]string{"--baseline", "main", "--check", "--max-critical", "0"}, "--baseline does not go with --max-critical: its gate looks only at what is new or rose in severity"},
		{[]string{"--baseline", "main", "--max-critical", "0"}, "--baseline does not go with --max-critical: its gate looks only at what is new or rose in severity"},
		{[]string{"--baseline", "main", "--fail-on", "low"}, "--fail-on goes only with --check"},

		{[]string{"--baseline", "false", "-s"}, "--baseline does not go with --summary: the command prints one of the two"},

		{[]string{"--trace", "New", "--no-git"}, "--trace does not go with --no-git: it does not read the history"},
		{[]string{"--trace", "New", "--git-months", "3"}, "--trace does not go with --git-months: it does not read the history"},
		{[]string{"--deps", "--no-git"}, "--deps does not go with --no-git: it does not read the history"},
		{[]string{"--deps", "--json", "--git-months=3"}, "--deps does not go with --git-months: it does not read the history"},
		{[]string{"--history=0"}, `"0" for "--history"`},
		{[]string{"--history=-3"}, `"-3" for "--history"`},
		{[]string{"--history=many"}, `"many" for "--history"`},
		{[]string{"--history="}, `"" for "--history"`},
		{[]string{"--history", "--summary"}, "--history does not go with --summary: the command prints one of the two"},
		{[]string{"--history=3", "--baseline", "main"}, "--history does not go with --baseline: the command prints one of the two"},
		{[]string{"--history", "--check"}, "--history does not go with --check: the command prints one of the two"},
		{[]string{"--history", "--impact", "store"}, "--history does not go with --impact: the command prints one of the two"},
		{[]string{"--history", "--trace", "New"}, "--history does not go with --trace: the command prints one of the two"},
		{[]string{"--history", "--ai"}, "--history does not go with --ai: the command prints one of the two"},
		{[]string{"--history=3", "--hotspots=3"}, "--history does not go with --hotspots: the command prints one of the two"},
		{[]string{"--history", "--deps", "--json"}, "--history does not go with --deps: the command prints one of the two"},
		{[]string{"--history", "--no-git"}, "--history does not go with --no-git: git has the commits"},
		{[]string{"--history", "--all"}, "--history does not go with --all: it counts every issue, and lists none"},

		{[]string{"--web", "--summary"}, "--web does not go with --summary: the command prints one of the two"},
		{[]string{"--json", "--web"}, "--web does not go with --json: the command prints one of the two"},
		{[]string{"--web", "--baseline", "main"}, "--web does not go with --baseline: the command prints one of the two"},
		{[]string{"--web", "--check"}, "--web does not go with --check: the command prints one of the two"},
		{[]string{"--web", "--history=3"}, "--web does not go with --history: the command prints one of the two"},
		{[]string{"--web", "--output", "panel.html"}, "--web does not go with --output: it shows the analysis in the browser"},
		{[]string{"--web", "--all"}, "--web does not go with --all: the panel lists every issue"},
		{[]string{"--web", "--blind-spots"}, "--web does not go with --blind-spots: the panel has everything"},
		{[]string{"--port", "3001"}, "--port goes only with --web"},
		{[]string{"--no-open"}, "--no-open goes only with --web"},
		{[]string{"--web", "--port", "0"}, `"0" for "--port" flag: it takes a port from 1 to 65535`},
		{[]string{"--web", "--port", "65536"}, `"65536" for "--port" flag: it takes a port from 1 to 65535`},
		{[]string{"--web", "--port", "http"}, `"http" for "--port" flag: it takes a port from 1 to 65535`},

		{[]string{"one", "two"}, "one path at most, and it got 2: one two"},
	} {
		var stdout, stderr strings.Builder

		status := run(test.args, present, &stdout, &stderr)

		if status != 2 || stdout.Len() != 0 {
			t.Errorf("golang-coupling %v exited %d and printed %q, want 2 and nothing", test.args, status, stdout.String())
		}
		said, isFollowed := strings.CutSuffix(stderr.String(), "\nRun 'golang-coupling --help' for the flags.\n")
		if !isFollowed || !strings.HasPrefix(said, "golang-coupling: ") || !strings.Contains(said, test.says) || strings.Contains(said, "\n") {
			t.Errorf("golang-coupling %v says %q, want one line with %q and then how to see the flags", test.args, stderr.String(), test.says)
		}
		if strings.HasSuffix(test.says, `"`) && !strings.HasSuffix(said, ": it takes a whole number from 1 to 2147483647") {
			t.Errorf("golang-coupling %v says %q, want it to say what the flag takes", test.args, said)
		}
	}
}
