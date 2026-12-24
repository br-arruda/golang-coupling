// Command golang-coupling analyzes the coupling of a Go project.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/spf13/pflag"
)

const name = "golang-coupling"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if err := answer(args, stdout); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}

func answer(args []string, stdout io.Writer) error {
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	showHelp := flags.BoolP("help", "h", false, "print this help and exit")
	showVersion := flags.BoolP("version", "V", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *showHelp {
		_, err := fmt.Fprint(stdout, usage(flags))
		return err
	}
	if *showVersion {
		info, _ := debug.ReadBuildInfo()
		_, err := fmt.Fprintln(stdout, name, versionOf(version, info))
		return err
	}
	return nil
}

func usage(flags *pflag.FlagSet) string {
	return fmt.Sprintf("Usage:\n  %s [flags] [path]\n\nFlags:\n%s", name, flags.FlagUsages())
}
