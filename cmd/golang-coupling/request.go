package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// request is what a person asks for on the command line.
type request struct {
	help, version, summary, json, blindSpots, all, check, ai bool
	// path is the one to analyze, as the person typed it.
	path string
	// baseline is the revision to compare with, empty for none.
	baseline string
	// baselineTree is the directory where the project prepared that revision, empty when it did not.
	baselineTree string
	// output is the file to write, empty for the standard output.
	output string
	// impact is the name of the package whose change is asked about, empty for none, and maxDepth how many steps away from it
	// to look, 0 for no limit.
	impact   string
	maxDepth int
	// trace is the name to follow, empty when none is.
	trace string
	// hotspots is how many packages to rank, nil when none is asked for and 0 for as many as each output has by itself. With
	// verbose, each of their issues is explained.
	hotspots *int
	verbose  bool
	// deps asks for what the project uses outside it.
	deps bool
	// history is how many commits to take for the series, nil when none is asked for and 0 when no number was given.
	history *int
	// changedSince is the revision from which a change is reviewed, empty for none.
	changedSince string
	// context is the file with the rules that packages share, empty for the nearest one.
	context string
	// agent asks for the document for a coding agent, about the change or about the package in focus, which is empty for none.
	agent bool
	focus string
	// web asks for the panel in the browser, at this port of the machine, and notOpen for the browser to be left alone.
	web, notOpen bool
	port         int
	analysis     analysis.Options
	gate         balance.Gate
}

// newRequest gives a request with every default, and the flags that change it.
func newRequest(present time.Time) (*request, *pflag.FlagSet) {
	asked := &request{path: ".", analysis: analysis.Options{Path: ".", Present: present, NotCompared: true}}
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	flags.SortFlags = false // the help lists them in this order
	flags.BoolVarP(&asked.summary, "summary", "s", false, "print a short summary (default: the whole report)")
	flags.BoolVar(&asked.json, "json", false,
		"print one JSON document with all that is known, the Low issues and the\ndescription of each blind spot too (default: the report)")
	flags.StringVar(&asked.baseline, "baseline", "",
		"print what changed from `REF`: a commit, a tag or a branch, as origin/main\n(default: the report)")
	flags.Func("baseline-tree", "with --baseline, read what git does not have of REF, as generated code, from `DIR`,\n"+
		"where the project prepared REF: checked out, with that code made again\n(default: that code is taken as it is now)", asked.readBaselineFrom)
	flags.BoolVar(&asked.all, "all", false,
		"list the Low issues too, and the whole lists of the history\n(default: the number of those issues, and the first ten of each list);\n"+
			"with --impact, list every path and every package of the second order\n"+
			"(default: the first twenty paths and the first five of those packages);\n"+
			"with --hotspots, list the issues that do not count for the grade\n(default: their number);\n"+
			"with --deps, list every package that uses each module (default: the first five);\n"+
			"with --changed-since, name what no other package sees, the packages reached\nthrough others and every file (default: their number, and the first five files)")
	flags.BoolVar(&asked.blindSpots, "blind-spots", false, "describe each thing that no analysis can see (default: only their number)")
	flags.StringVarP(&asked.output, "output", "o", "", "write to `FILE` (default: the standard output)")
	flags.StringVarP(&asked.analysis.ConfigurationFile, "config", "c", "",
		"read the configuration in `FILE` (default: the nearest .coupling.toml or\ncoupling.toml, from the path upward)")
	flags.Var(number{1, func(n int) { asked.analysis.Months = n }}, "git-months",
		fmt.Sprintf("read the last `N` months of the history of git (default: %d)", churn.DefaultMonths))
	flags.BoolVar(&asked.analysis.WithoutHistory, "no-git", false, "do not read the history of git (default: it is read)")
	flags.Var(limit(1, &asked.analysis.MaxDependencies), "max-deps",
		"report a package that depends on more than `N` others of the project\n(default: the limit of the configuration, or 30)")
	flags.Var(limit(1, &asked.analysis.MaxDependents), "max-dependents",
		"report a package that more than `N` others of the project depend on\n(default: the limit of the configuration, or 20)")
	asked.addGate(flags)
	asked.addImpact(flags)
	flags.Func("trace", "follow this `NAME` across the packages: where it is declared, what it uses and\nwhat uses it (default: the report)",
		asked.follow)
	flags.BoolVar(&asked.ai, "ai", false,
		"print a short text for a coding agent: the ten worst issues, each with its problem\nand its fix, and a prompt to copy (default: the report)")
	asked.addHotspots(flags)
	flags.BoolVar(&asked.deps, "deps", false,
		"print the modules outside the project that its packages use, the one that the most of\nthem use first (default: the report)")
	asked.addHistory(flags)
	asked.addReview(flags)
	asked.addAgent(flags)
	asked.addWeb(flags)
	flags.BoolVarP(&asked.help, "help", "h", false, "print this help and exit")
	flags.BoolVarP(&asked.version, "version", "V", false, "print the version, with its commit and the date of it, and exit")
	tellRefusals(flags)
	return asked, flags
}

// addGate declares the flags of the gate.
func (r *request) addGate(flags *pflag.FlagSet) {
	flags.BoolVar(&r.check, "check", false,
		"print the quality gate (default: the report)")
	flags.Func("min-grade", fmt.Sprintf("with --check, ask for this `GRADE` or a better one: A, B, C, D or F (default: %v)",
		balance.DefaultMinGrade), named(&r.gate.MinGrade, balance.ParseGrade, "a grade: A, B, C, D or F"))
	flags.Var(limit(0, &r.gate.MaxCritical), "max-critical",
		fmt.Sprintf("with --check, allow up to `N` Critical issues (default: %d)", balance.DefaultMaxCritical))
	flags.Func("fail-on", "with --check, fail on any issue of this `SEVERITY` or above: critical, high, medium\nor low (default: none); with --baseline, on one that is new or rose to it\n(default: high)",
		named(&r.gate.FailOn, balance.ParseSeverity, "a severity: critical, high, medium or low"))
}

// read takes what the arguments ask for.
func (r *request) read(flags *pflag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.Changed("baseline") && r.baseline == "" {
		return errors.New("--baseline takes a revision of git: a commit, a branch or a tag")
	}
	if err := refuse(flags); err != nil {
		return err
	}
	if r.agent && r.changedSince == "" && r.focus == "" {
		return errors.New("--agent goes with --changed-since REF or --focus PACKAGE: of the whole project, --ai prints a short text for an " +
			"agent and --json all that is known")
	}
	if r.context != "" && r.changedSince == "" && r.focus == "" {
		return errors.New("--context goes only with --changed-since or --focus: no other output reads the declared rules")
	}
	// The document has each issue with its severity, for the program to choose. A gate judges the Low ones too, and shows them
	// only when they block. In a comparison, one that became a Medium one is worsened, and not new. A hotspot
	// and a series count them, and so does the panel.
	r.analysis.AllIssues = r.all || r.json || r.check || r.baseline != "" || r.changedSince != "" || r.focus != "" || r.hotspots != nil || r.history != nil || r.web
	// Neither shows a finding nor a score, which are all that the history bears on, and reading it takes long.
	r.analysis.WithoutHistory = r.analysis.WithoutHistory || r.trace != "" || r.deps
	switch flags.NArg() {
	case 0:
		return nil
	case 1:
		r.path = flags.Arg(0)
		r.analysis.Path, r.analysis.Typed = directoryOf(r.path), r.path
		return nil
	default:
		each := flags.Args()
		for at := range each {
			each[at] = legible.Name(each[at])
		}
		return fmt.Errorf("the command takes one path at most, and it got %d: %s", flags.NArg(), strings.Join(each, " "))
	}
}

// readBaselineFrom takes the directory where the revision was prepared.
func (r *request) readBaselineFrom(directory string) error {
	if directory == "" {
		return errors.New("it takes the directory where the revision was prepared")
	}
	r.baselineTree = directory
	return nil
}

// follow takes the name to trace.
func (r *request) follow(name string) error {
	if name == "" {
		return errors.New("it takes the name of a declaration")
	}
	r.trace = name
	return nil
}

// named reads the value of a flag that takes one of a few names.
func named[T any](into *T, parse func(string) (T, bool), names string) func(string) error {
	return func(text string) error {
		value, ok := parse(text)
		if !ok {
			return fmt.Errorf("it takes %s", names)
		}
		*into = value
		return nil
	}
}

// number is the value of a flag that takes a whole number, the least one or above, given to this function.
type number struct {
	least int
	take  func(int)
}

// limit is the value of a flag that sets a limit, which stays nil without the flag.
func limit(least int, of **uint) number {
	return number{least, func(n int) {
		given := uint(n)
		*of = &given
	}}
}

// Set is called by pflag with what follows the flag, and its error is told with the name of the flag.
func (n number) Set(text string) error {
	value, err := strconv.ParseInt(text, 10, 32)
	if err != nil || int(value) < n.least {
		return fmt.Errorf("it takes a whole number from %d to %d", n.least, math.MaxInt32)
	}
	n.take(int(value))
	return nil
}

// String and Type are for the help of pflag, which this command does not use.
func (n number) String() string { return "" }
func (n number) Type() string   { return "number" }
