// Command golang-coupling analyzes the coupling of a Go project.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/output"
)

const name = "golang-coupling"

const (
	exitSuccess  = 0
	exitError    = 1
	exitWrongUse = 2
)

func main() {
	os.Exit(run(os.Args[1:], time.Now(), os.Stdout, os.Stderr))
}

// run answers the command line as at that moment, at which the window of the history ends.
func run(args []string, present time.Time, stdout, stderr io.Writer) int {
	asked, flags := newRequest(present)
	if err := asked.read(flags, args); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\nRun '%s --help' for the flags.\n", name, err, name)
		return exitWrongUse
	}

	var err error
	switch {
	case asked.help:
		_, err = fmt.Fprint(stdout, usage(flags))
	case asked.version:
		info, _ := debug.ReadBuildInfo()
		_, err = fmt.Fprintln(stdout, name, versionOf(version, info))
	default:
		err = analyze(asked, stdout)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return exitError
	}
	return exitSuccess
}

// analyze prints or saves the report of the path, or its summary.
func analyze(asked *request, stdout io.Writer) error {
	found, err := analysis.Run(asked.analysis)
	if err != nil {
		return explain(asked.path, err)
	}
	summary := output.Summary{
		Name:       found.Name,
		Project:    found.Project,
		Report:     found.Report,
		Manifest:   found.Manifest,
		BlindSpots: asked.blindSpots,
	}
	write := output.Report{Summary: summary, Files: found.Files, CoChanges: found.CoChanges, All: asked.analysis.AllIssues}.Write
	if asked.summary {
		write = summary.Write
	}
	if asked.output != "" {
		return save(asked.output, write)
	}
	return write(stdout)
}
