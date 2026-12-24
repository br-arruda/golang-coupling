package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/analysis"
)

// progress tells a person where a long work is, in one line that is written over and is gone at the end.
type progress struct {
	to    io.Writer
	shown string
}

// newProgress writes to the terminal, and nothing to what is none: a file or a pipe keeps only the errors.
func newProgress(to io.Writer) *progress {
	if !isTerminal(to) {
		to = io.Discard
	}
	return &progress{to: to}
}

func isTerminal(to io.Writer) bool {
	file, isFile := to.(*os.File)
	if !isFile {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&fs.ModeCharDevice != 0
}

// at says that this moment, of so many, is being analyzed. Each line has the length of the one before it, which it covers.
func (p *progress) at(number, of int, moment analysis.Moment) {
	p.say(fmt.Sprintf("analyzing commit %*d of %d, %s", len(fmt.Sprint(of)), number, of, momentName(moment.Commit)))
}

func (p *progress) say(what string) {
	p.shown = name + ": " + what
	_, _ = fmt.Fprint(p.to, "\r"+p.shown)
}

// end leaves the line as it was before the work.
func (p *progress) end() {
	_, _ = fmt.Fprint(p.to, "\r"+strings.Repeat(" ", len(p.shown))+"\r")
}
