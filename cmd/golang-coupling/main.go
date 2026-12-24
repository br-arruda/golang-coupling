// Command golang-coupling analyzes the coupling of a Go project.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/spf13/pflag"
)

const name = "golang-coupling"

const (
	exitSuccess  = 0
	exitError    = 1
	exitWrongUse = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	showHelp := flags.BoolP("help", "h", false, "print this help and exit")
	showVersion := flags.BoolP("version", "V", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n\n%s", name, err, usage(flags))
		return exitWrongUse
	}

	var err error
	switch {
	case *showHelp:
		_, err = fmt.Fprint(stdout, usage(flags))
	case *showVersion:
		info, _ := debug.ReadBuildInfo()
		_, err = fmt.Fprintln(stdout, name, versionOf(version, info))
	default:
		err = errors.New("the analysis is not available in this build yet")
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return exitError
	}
	return exitSuccess
}

func usage(flags *pflag.FlagSet) string {
	return fmt.Sprintf("Usage:\n  %s [flags] [path]\n\nFlags:\n%s", name, flags.FlagUsages())
}
