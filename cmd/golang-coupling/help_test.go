package main

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
)

const help = `Usage:
  golang-coupling [flags] [path]

Analyzes the coupling between the packages of a Go project and prints a report in Markdown: a grade,
and each issue with why it matters and what to do about it. With --summary, it prints a short text, and
with --json a document for a program.
The path is a directory in a Go module, or with modules below it (default: the current directory).
It may end in /... as for the go command: ./... is the current directory with all that is below it.

With --check, it prints a quality gate, for a pipeline: it exits with 0 when the project passes and with 1
when it does not. The gate asks for a grade of C or better and for no Critical issue. Each of --min-grade,
--max-critical and --fail-on changes only what it names; --min-grade F accepts every grade.

Flags:
  -s, --summary            print a short summary (default: the whole report)
      --json               print one JSON document with all that is known, the Low issues and the
                           description of each blind spot too (default: the report)
      --all                list the Low issues too, and the whole lists of the history
                           (default: the number of those issues, and the first ten of each list);
                           with --impact, list every path and every package of the second order
                           (default: the first twenty paths and the first five of those packages)
      --blind-spots        describe each thing that no analysis can see (default: only their number)
  -o, --output FILE        write to FILE (default: the standard output)
  -c, --config FILE        read the configuration in FILE (default: the nearest .coupling.toml or
                           coupling.toml, from the path upward)
      --git-months N       read the last N months of the history of git (default: 6)
      --no-git             do not read the history of git (default: it is read)
      --max-deps N         report a package that depends on more than N others of the project
                           (default: the limit of the configuration, or 30)
      --max-dependents N   report a package that more than N others of the project depend on
                           (default: the limit of the configuration, or 20)
      --check              print the quality gate (default: the report); it does not go with --no-git,
                           --summary nor --json
      --min-grade GRADE    with --check, ask for this GRADE or a better one: A, B, C, D or F (default: C)
      --max-critical N     with --check, allow up to N Critical issues (default: 0)
      --fail-on SEVERITY   with --check, fail on any issue of this SEVERITY or above: critical, high, medium
                           or low (default: none)
      --impact PACKAGE     print what a change of this PACKAGE would reach (default: the report); it is named as
                           the report names it, by its import path or by the end of either, and the flag does
                           not go with --summary, --check, --max-deps nor --max-dependents
      --max-depth N        with --impact, look up to N steps away from the package (default: no limit)
  -h, --help               print this help and exit
  -V, --version            print the version and exit
`

func TestTheHelpShowsTheUsageAndEachFlagOnStandardOutput(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		if printed := succeed(t, flag); printed != help {
			t.Errorf("golang-coupling %s printed\n%s\nwant\n%s", flag, printed, help)
		}
	}
}

func TestTheDefaultsInTheHelpAreThoseOfTheAnalysis(t *testing.T) {
	settings, err := config.Load(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if churn.DefaultMonths != 6 || settings.Thresholds != (config.Thresholds{MaxDependencies: 30, MaxDependents: 20}) {
		t.Errorf("the defaults are %d months and %+v, which the help does not say", churn.DefaultMonths, settings.Thresholds)
	}
}
