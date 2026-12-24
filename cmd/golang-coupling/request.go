package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/analysis"
)

// request is what a person asks for on the command line.
type request struct {
	help, version, blindSpots bool
	// output is the file to write, empty for the standard output.
	output   string
	analysis analysis.Options
}

// newRequest gives a request with every default, and the flags that change it.
func newRequest(present time.Time) (*request, *pflag.FlagSet) {
	asked := &request{analysis: analysis.Options{Path: ".", Present: present}}
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	// The summary is all that the command prints for now, so there is nothing for this flag to change.
	flags.BoolP("summary", "s", false, "print the summary of the analysis, as with no flag")
	flags.BoolVar(&asked.analysis.AllIssues, "all", false, "list the Low issues too")
	flags.BoolVar(&asked.blindSpots, "blind-spots", false, "describe everything that no analysis can see, in place of its count")
	flags.StringVarP(&asked.output, "output", "o", "", "write to `FILE`")
	flags.StringVarP(&asked.analysis.ConfigurationFile, "config", "c", "", "configuration `FILE`")
	flags.Var(number(func(n int) { asked.analysis.Months = n }), "git-months", "read the last `N` months")
	flags.BoolVar(&asked.analysis.WithoutHistory, "no-git", false, "do not read the history of git")
	flags.Var(limit(&asked.analysis.MaxDependencies), "max-deps", "limit `N`")
	flags.Var(limit(&asked.analysis.MaxDependents), "max-dependents", "limit `N`")
	flags.BoolVarP(&asked.help, "help", "h", false, "print this help and exit")
	flags.BoolVarP(&asked.version, "version", "V", false, "print the version and exit")
	return asked, flags
}

// read takes what the arguments ask for.
func (r *request) read(flags *pflag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	switch flags.NArg() {
	case 0:
		return nil
	case 1:
		r.analysis.Path = flags.Arg(0)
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

// String and Type are for the help of pflag, which this command writes itself.
func (n number) String() string { return "" }
func (n number) Type() string   { return "number" }

func usage(flags *pflag.FlagSet) string {
	return fmt.Sprintf("Usage:\n  %s [flags] [path]\n\nFlags:\n%s", name, flags.FlagUsages())
}
