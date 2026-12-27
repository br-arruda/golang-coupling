package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/output"
	"github.com/br-arruda/golang-coupling/internal/web"
)

const defaultPort = 3000

// addWeb declares the flags of the panel.
func (r *request) addWeb(flags *pflag.FlagSet) {
	r.port = defaultPort
	flags.BoolVar(&r.web, "web", false,
		"show the analysis in the browser, from this machine alone, until Ctrl+C\n(default: the report)")
	flags.Func("port", fmt.Sprintf("with --web, serve the panel at this port `N` (default: %d)", defaultPort), func(text string) error {
		port, err := strconv.ParseUint(text, 10, 16)
		if err != nil || port == 0 {
			return errors.New("it takes a port from 1 to 65535")
		}
		r.port = int(port)
		return nil
	})
	flags.BoolVar(&r.notOpen, "no-open", false, "with --web, print the address and do not open the browser (default: it is opened)")
}

// serve shows the analysis in the browser until the person or the system ends the command. The port is taken before the
// analysis, which may take long, and after the look at the path, which takes none: a path that is wrong is told whatever
// has the port.
func serve(asked *request, stdout, stderr io.Writer) error {
	if err := wrongPath(asked); err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", asked.port))
	if err != nil {
		return fmt.Errorf("the port %d cannot be used: %w; choose another with --port", asked.port, causeOfListening(err))
	}
	defer func() { _ = listener.Close() }()
	analyzed, err := panelOf(asked, newProgress(stderr))
	if err != nil {
		return explain(asked, err)
	}

	failed := make(chan error, 2)
	go func() { failed <- web.Serve(listener, analyzed) }()
	address := fmt.Sprintf("http://%s/", listener.Addr()) // NOSONAR go:S5332: served to this machine alone, for whose address no browser trusts a certificate (ADR-009)
	if _, err := fmt.Fprintf(stdout, "The panel is at %s\nPress Ctrl+C to end it.\n", address); err != nil {
		return err
	}
	if !asked.notOpen {
		go func() {
			if err := open(address); err != nil {
				_, _ = fmt.Fprintf(stderr, "%s: the browser was not opened: %s; open the address yourself\n", name, legible.Words(err.Error()))
			}
		}()
	}
	return <-failed
}

// causeOfListening leaves out of an error the address and the name of the system call.
func causeOfListening(err error) error {
	if failed, ok := errors.AsType[*os.SyscallError](err); ok {
		return failed.Err
	}
	return err
}

// panelOf analyzes the project. The panel has all that --all and --blind-spots ask for, so it takes neither.
func panelOf(asked *request, progress *progress) (web.Analyzed, error) {
	defer progress.end()
	since := time.Now()
	progress.say("analyzing " + legible.Name(cmp.Or(asked.path, ".")))
	found, err := analysis.Run(asked.analysis)
	if err != nil {
		return web.Analyzed{}, err
	}
	made, err := panelIn(found, nil, asked.path)
	made.Since, made.Past = since, &panelPast{asked: asked, name: found.Name}
	return made, err
}

// panelIn is what the panel shows of an analysis: of the project now, or at a commit.
func panelIn(found *analysis.Analysis, at *output.CommitAt, path string) (web.Analyzed, error) {
	var document, report bytes.Buffer
	summary := output.Summary{Name: found.Name, Project: found.Project, Report: found.Report, Manifest: found.Manifest, BlindSpots: true}
	err := errors.Join(
		output.Panel{Summary: summary, Version: ownVersion(), CoChanges: found.CoChanges, Outside: found.Outside, Months: found.History.Months, MostPackages: churn.MaxDirectories, At: at}.Write(&document),
		output.PanelReport{Report: reportOf(summary, found, true)}.Write(&report),
	)
	return web.Analyzed{Document: document.Bytes(), Report: report.Bytes(), Impact: impactsIn(summary, path, at != nil), Root: found.Root}, err
}

// impactsIn answers as --impact does, for the same names. The links of the pages have the address of a package, which goes first: a
// "\" is twice in it, so that it may read as the name of another.
func impactsIn(summary output.Summary, path string, isPast bool) func(string, int, bool) ([]byte, error) {
	ties := sync.OnceValue(func() output.Ties { return output.TiesOf(summary.Project) })
	return func(name string, maxDepth int, strongestFirst bool) ([]byte, error) {
		var document bytes.Buffer
		changed, err := packageOf(summary.Project, name)
		if err != nil {
			if err := (output.PanelNotNamed{Project: summary.Project, Name: name}).Write(&document); err != nil {
				return nil, err
			}
			return nil, web.NotNamed{Document: document.Bytes()}
		}
		err = output.PanelImpact{Impact: output.Impact{Summary: summary, Of: changed, MaxDepth: maxDepth}, Ties: ties(), StrongestFirst: strongestFirst, Path: path, IsPast: isPast}.Write(&document)
		return document.Bytes(), err
	}
}

func packageOf(project *coupling.Project, addressOrName string) (coupling.Package, error) {
	if pkg, isThere := output.PackageAt(project, addressOrName); isThere {
		return pkg, nil
	}
	return output.PackageNamed(project, addressOrName)
}

// open opens the browser of the person, and waits for the program that does it to end.
func open(address string) error {
	words := opener(runtime.GOOS, address)
	command := exec.Command(words[0], words[1:]...)
	command.SysProcAttr = apart()
	err := command.Run()
	if missing, ok := errors.AsType[*exec.Error](err); ok {
		return fmt.Errorf("%s: %w", missing.Name, missing.Err)
	}
	return err
}

// opener is the program with which this system opens an address, and what it is given.
func opener(system, address string) []string {
	switch system {
	case "darwin":
		return []string{"open", address}
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", address}
	default:
		return []string{"xdg-open", address}
	}
}
