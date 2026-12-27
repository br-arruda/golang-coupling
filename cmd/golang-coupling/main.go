// Command golang-coupling analyzes the coupling of a Go project.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/output"
)

const name = "golang-coupling"

const (
	exitSuccess   = 0
	exitError     = 1
	exitNotPassed = 1 // told from an error by the gate or the trace, which is on the standard output
	exitWrongUse  = 2
)

// standardError is the one of the process. What this program says goes to it, and not to the variable of the package os, which main changes.
var standardError = os.Stderr

func main() {
	quietGo()
	os.Exit(run(os.Args[1:], time.Now(), os.Stdout, standardError))
}

// quietGo gives the packages of Go no standard error, before any goroutine starts: the checker of types writes the whole paths of the
// files there before it panics, also where that panic is held and told in a note. A panic that nothing holds is still written, as that is
// not done through the variable.
func quietGo() {
	if nowhere, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		os.Stderr = nowhere
	}
}

// run answers the command line as at that moment, at which the window of the history ends.
func run(args []string, present time.Time, stdout, stderr io.Writer) int {
	asked, flags := newRequest(present)
	if err := asked.read(flags, args); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %s\nRun '%s --help' for the flags.\n", name, legible.Words(err.Error()), name)
		return exitWrongUse
	}

	passed := true
	var err error
	switch {
	case asked.help:
		_, err = fmt.Fprint(stdout, usage(flags))
	case asked.version:
		info, _ := debug.ReadBuildInfo()
		_, err = fmt.Fprintln(stdout, name, identityOf(version, info))
	default:
		passed, err = untilEnded(func() (bool, error) { return analyze(asked, stdout, stderr) })
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %s\n", name, inLines(err))
		return exitError
	}
	if !passed {
		return exitNotPassed
	}
	return exitSuccess
}

// inLines are the lines of an error, which may have the words of git or of the system, with the names that these have in them.
func inLines(err error) string {
	lines := strings.Split(err.Error(), "\n")
	for at := range lines {
		lines[at] = legible.Words(lines[at])
	}
	return strings.Join(lines, "\n")
}

// ownVersion is the one of this build.
func ownVersion() string {
	info, _ := debug.ReadBuildInfo()
	return versionOf(version, info)
}

// analyze prints or saves what was asked for of the path. Only a gate, or a name that was not found, is not passed.
func analyze(asked *request, stdout, stderr io.Writer) (passed bool, err error) {
	if asked.history != nil {
		write, err := seriesOf(asked, newProgress(stderr))
		if err != nil {
			return false, explain(asked, err)
		}
		return true, writeTo(asked.output, stdout, write)
	}
	if asked.changedSince != "" {
		write, err := reviewOf(asked)
		if err != nil {
			return false, explain(asked, err)
		}
		return true, writeTo(asked.output, stdout, write)
	}
	if asked.focus != "" {
		write, err := focusOf(asked)
		if err != nil {
			return false, explain(asked, err)
		}
		return true, writeTo(asked.output, stdout, write)
	}
	if asked.web {
		return true, serve(asked, stdout, stderr)
	}
	found, baseline, err := analyzed(asked)
	if err != nil {
		return false, explain(asked, err)
	}
	var changed coupling.Package
	if asked.impact != "" {
		if changed, err = output.PackageNamed(found.Project, asked.impact); err != nil {
			return false, err
		}
	}
	write, passed := answer(asked, found, baseline, changed)
	return passed, writeTo(asked.output, stdout, write)
}

// writeTo writes in this file, or to the standard output when there is none. The temporary files are removed first: a command
// that is being ended waits there, and does not write an answer that was made without them.
func writeTo(file string, stdout io.Writer, write func(io.Writer) error) error {
	if err := removeTemporary(); err != nil {
		return err
	}
	if file != "" {
		return save(file, write)
	}
	return write(stdout)
}

// answer is what writes the text that was asked for, and whether the project passes or has the name to trace. The baseline
// is the one to compare with, nil for none, and the package is the one of an impact.
func answer(asked *request, found *analysis.Analysis, baseline *output.Baseline, changed coupling.Package) (write func(io.Writer) error, passed bool) {
	summary := output.Summary{
		Name:       found.Name,
		Project:    found.Project,
		Report:     found.Report,
		Manifest:   found.Manifest,
		BlindSpots: asked.blindSpots,
	}
	switch {
	case asked.impact != "":
		return impactOf(asked, summary, changed), true
	case asked.hotspots != nil:
		return hotspotsOf(asked, summary), true
	case asked.deps:
		return outsideOf(asked, output.Dependencies{Summary: summary, Outside: found.Outside, All: asked.all}), true
	case asked.json:
		return output.JSON{
			Summary: summary, Version: ownVersion(), History: found.History, CoChanges: found.CoChanges,
			Outside: found.Outside, Baseline: baseline,
		}.Write, true
	case baseline != nil:
		return compared(asked, output.Comparison{Summary: summary, Baseline: *baseline, All: asked.all})
	case asked.check:
		verdict := asked.gate.Judge(found.Report)
		return output.Gate{Summary: summary, Verdict: verdict}.Write, verdict.Passed()
	case asked.trace != "":
		traces := found.Project.Trace(asked.trace)
		return output.Trace{Summary: summary, Of: asked.trace, Found: traces}.Write, len(traces) > 0
	case asked.ai:
		return output.AI{Summary: summary, CoChanges: found.CoChanges}.Write, true
	case asked.summary:
		return summary.Write, true
	default:
		return reportOf(summary, found, asked.all).Write, true
	}
}

// reportOf is the whole report, the same in the terminal and in the panel.
func reportOf(summary output.Summary, found *analysis.Analysis, all bool) output.Report {
	return output.Report{Summary: summary, Files: found.Files, CoChanges: found.CoChanges, All: all}
}

// outsideOf is what writes the dependencies outside the project, as a text or as a document.
func outsideOf(asked *request, dependencies output.Dependencies) func(io.Writer) error {
	if asked.json {
		return output.DependenciesJSON{Dependencies: dependencies, Version: ownVersion()}.Write
	}
	return dependencies.Write
}

// compared is the answer about what changed: the comparison, or the gate that it gives.
func compared(asked *request, comparison output.Comparison) (write func(io.Writer) error, passed bool) {
	if !asked.check {
		return comparison.Write, true
	}
	verdict := comparison.Baseline.Comparison.Ratchet(asked.gate.FailOn)
	return output.Ratchet{Comparison: comparison, Verdict: verdict}.Write, verdict.Passed()
}
