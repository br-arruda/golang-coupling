package main

import (
	"fmt"
	"time"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/analysis"
)

// request is what a person asks for on the command line.
type request struct {
	help, version bool
	analysis      analysis.Options
}

// newRequest gives a request with every default, and the flags that change it.
func newRequest(present time.Time) (*request, *pflag.FlagSet) {
	asked := &request{analysis: analysis.Options{Path: ".", Present: present}}
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	// The summary is all that the command prints for now, so there is nothing for this flag to change.
	flags.BoolP("summary", "s", false, "print the summary of the analysis, as with no flag")
	flags.BoolVarP(&asked.help, "help", "h", false, "print this help and exit")
	flags.BoolVarP(&asked.version, "version", "V", false, "print the version and exit")
	return asked, flags
}

// read takes what the arguments ask for.
func (r *request) read(flags *pflag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		r.analysis.Path = flags.Arg(0)
	}
	return nil
}

func usage(flags *pflag.FlagSet) string {
	return fmt.Sprintf("Usage:\n  %s [flags] [path]\n\nFlags:\n%s", name, flags.FlagUsages())
}
