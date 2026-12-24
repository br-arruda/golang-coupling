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
	"github.com/br-arruda/golang-coupling/internal/churn"
)

// request is what a person asks for on the command line.
type request struct {
	help, version, summary, json, blindSpots bool
	// path is the one to analyze, as the person typed it.
	path string
	// output is the file to write, empty for the standard output.
	output   string
	analysis analysis.Options
}

// newRequest gives a request with every default, and the flags that change it.
func newRequest(present time.Time) (*request, *pflag.FlagSet) {
	asked := &request{path: ".", analysis: analysis.Options{Path: ".", Present: present}}
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	flags.SortFlags = false // the help lists them in this order
	flags.BoolVarP(&asked.summary, "summary", "s", false, "print a short summary (default: the whole report)")
	flags.BoolVar(&asked.json, "json", false,
		"print one JSON document with all that is known, the Low issues and the\ndescription of each blind spot too (default: the report)")
	flags.BoolVar(&asked.analysis.AllIssues, "all", false, "list the Low issues too (default: only their number)")
	flags.BoolVar(&asked.blindSpots, "blind-spots", false, "describe each thing that no analysis can see (default: only their number)")
	flags.StringVarP(&asked.output, "output", "o", "", "write to `FILE` (default: the standard output)")
	flags.StringVarP(&asked.analysis.ConfigurationFile, "config", "c", "",
		"read the configuration in `FILE` (default: the nearest .coupling.toml or\ncoupling.toml, from the path upward)")
	flags.Var(number(func(n int) { asked.analysis.Months = n }), "git-months",
		fmt.Sprintf("read the last `N` months of the history of git (default: %d)", churn.DefaultMonths))
	flags.BoolVar(&asked.analysis.WithoutHistory, "no-git", false, "do not read the history of git (default: it is read)")
	flags.Var(limit(&asked.analysis.MaxDependencies), "max-deps",
		"report a package that depends on more than `N` others of the project\n(default: the limit of the configuration, or 30)")
	flags.Var(limit(&asked.analysis.MaxDependents), "max-dependents",
		"report a package that more than `N` others of the project depend on\n(default: the limit of the configuration, or 20)")
	flags.BoolVarP(&asked.help, "help", "h", false, "print this help and exit")
	flags.BoolVarP(&asked.version, "version", "V", false, "print the version and exit")
	return asked, flags
}

// read takes what the arguments ask for.
func (r *request) read(flags *pflag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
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

// number is the value of a flag that takes a whole number above zero, given to this function.
type number func(int)

// limit is the value of a flag that sets a limit, which stays nil without the flag.
func limit(of **uint) number {
	return func(n int) {
		given := uint(n)
		*of = &given
	}
}

// Set is called by pflag with what follows the flag, and its error is told with the name of the flag.
func (n number) Set(text string) error {
	value, err := strconv.ParseInt(text, 10, 32)
	if err != nil || value < 1 {
		return fmt.Errorf("it takes a whole number from 1 to %d", math.MaxInt32)
	}
	n(int(value))
	return nil
}

// String and Type are for the help of pflag, which this command does not use.
func (n number) String() string { return "" }
func (n number) Type() string   { return "number" }
