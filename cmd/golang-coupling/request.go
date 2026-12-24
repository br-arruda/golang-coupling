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
)

// request is what a person asks for on the command line.
type request struct {
	help, version, summary, json, blindSpots, check bool
	// path is the one to analyze, as the person typed it.
	path string
	// output is the file to write, empty for the standard output.
	output string
	// trace is the name to follow, empty when none is.
	trace    string
	analysis analysis.Options
	gate     balance.Gate
}

// newRequest gives a request with every default, and the flags that change it.
func newRequest(present time.Time) (*request, *pflag.FlagSet) {
	asked := &request{path: ".", analysis: analysis.Options{Path: ".", Present: present}}
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	flags.SortFlags = false // the help lists them in this order
	flags.BoolVarP(&asked.summary, "summary", "s", false, "print a short summary (default: the whole report)")
	flags.BoolVar(&asked.json, "json", false,
		"print one JSON document with all that is known, the Low issues and the\ndescription of each blind spot too (default: the report)")
	flags.BoolVar(&asked.analysis.AllIssues, "all", false,
		"list the Low issues too, and the whole lists of the history\n(default: the number of those issues, and the first ten of each list)")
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
	flags.Func("trace", "follow this `NAME` across the packages: where it is declared, what it uses and\nwhat uses it (default: the report)",
		asked.follow)
	flags.BoolVarP(&asked.help, "help", "h", false, "print this help and exit")
	flags.BoolVarP(&asked.version, "version", "V", false, "print the version and exit")
	return asked, flags
}

// addGate declares the flags of the gate.
func (r *request) addGate(flags *pflag.FlagSet) {
	flags.BoolVar(&r.check, "check", false,
		"print the quality gate (default: the report); it does not go with --no-git,\n--summary nor --json")
	flags.Func("min-grade", fmt.Sprintf("with --check, ask for this `GRADE` or a better one: A, B, C, D or F (default: %v)",
		balance.DefaultMinGrade), named(&r.gate.MinGrade, balance.ParseGrade, "a grade: A, B, C, D or F"))
	flags.Var(limit(0, &r.gate.MaxCritical), "max-critical",
		fmt.Sprintf("with --check, allow up to `N` Critical issues (default: %d)", balance.DefaultMaxCritical))
	flags.Func("fail-on", "with --check, fail on any issue of this `SEVERITY` or above: critical, high, medium\nor low (default: none)",
		named(&r.gate.FailOn, balance.ParseSeverity, "a severity: critical, high, medium or low"))
}

// read takes what the arguments ask for.
func (r *request) read(flags *pflag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := r.checkGate(flags); err != nil {
		return err
	}
	if err := r.checkTrace(); err != nil {
		return err
	}
	if r.json {
		if r.summary {
			return errors.New("--json does not go with --summary: the command prints one of the two")
		}
		r.analysis.AllIssues = true // the document has each issue with its severity, for the program to choose
	}
	switch flags.NArg() {
	case 0:
		return nil
	case 1:
		r.path = flags.Arg(0)
		r.analysis.Path = directoryOf(r.path)
		return nil
	default:
		return fmt.Errorf("the command takes one path at most, and it got %d: %s", flags.NArg(), strings.Join(flags.Args(), " "))
	}
}

// checkGate refuses what a gate cannot go with, and the flags of a gate where none is asked for.
func (r *request) checkGate(flags *pflag.FlagSet) error {
	if !r.check {
		for _, each := range []string{"min-grade", "max-critical", "fail-on"} {
			if flags.Changed(each) {
				return fmt.Errorf("--%s goes only with --check", each)
			}
		}
		return nil
	}
	const alone = "it prints the gate alone"
	if err := goesWithout("check", []companion{
		{"no-git", r.analysis.WithoutHistory, "a gate does not pass on what it was asked not to look at"},
		{"summary", r.summary, alone},
		{"json", r.json, alone},
		{"all", r.analysis.AllIssues, alone},
		{"trace", r.trace != "", alone},
	}); err != nil {
		return err
	}
	r.analysis.AllIssues = true // the gate judges the Low ones too, and shows them only when they block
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

// checkTrace refuses what a trace cannot go with.
func (r *request) checkTrace() error {
	if r.trace == "" {
		return nil
	}
	const alone, noIssue = "it prints the trace alone", "it lists no issue"
	return goesWithout("trace", []companion{
		{"summary", r.summary, alone},
		{"json", r.json, alone},
		{"all", r.analysis.AllIssues, "it lists every place"},
		{"max-deps", r.analysis.MaxDependencies != nil, noIssue},
		{"max-dependents", r.analysis.MaxDependents != nil, noIssue},
	})
}

// companion is a flag that another cannot go with, whether it was asked for, and why the two do not go together.
type companion struct {
	name  string
	asked bool
	why   string
}

// goesWithout is the error of a flag that was asked for with one of these.
func goesWithout(flag string, others []companion) error {
	for _, other := range others {
		if other.asked {
			return fmt.Errorf("--%s does not go with --%s: %s", flag, other.name, other.why)
		}
	}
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
