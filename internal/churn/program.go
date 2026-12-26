package churn

import (
	"bytes"
	"errors"
	"os/exec"
	"slices"
	"sync"
	"syscall"
	"time"
)

// gitProgram is a git, the only program that this package starts. Those that run are known, so that none stays after this process
// when a signal ends it.
type gitProgram struct {
	command *exec.Cmd
	// reads is the root of the repository whose rules git reads in the working tree, and empty when it reads none.
	reads string
}

// running are the programs that were started and not waited for.
var running struct {
	// open is held to read by who starts a program or is done with one, and for ever by the end of the process.
	open     sync.RWMutex
	programs sync.Map
}

// start is the one of exec.Cmd. When the process is ending, it waits for ever.
func (p gitProgram) start() error {
	running.open.RLock()
	defer running.open.RUnlock()
	err := p.command.Start()
	if err == nil {
		running.programs.Store(p, nil)
	}
	return err
}

// toHear is how long this process has to hear a signal that ended git, when both had it.
const toHear = time.Second

// wait is the one of exec.Cmd. When the process is ending, which may be why git ended, it does not return: nobody takes that for
// an answer or a mistake of git. A terminal sends its signal to both, and git may be gone before this process has heard it, so
// after a git that such a signal ended it is given the time to.
func (p gitProgram) wait() error {
	err := p.command.Wait()
	if isEndedFromOutside(err) {
		time.Sleep(toHear)
	}
	running.open.RLock()
	defer running.open.RUnlock()
	running.programs.Delete(p)
	return err
}

// isEndedFromOutside says whether what ended git is a signal that ends this process too, when it is sent to both.
func isEndedFromOutside(err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return false
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		// SIGPIPE is not one: git has it when nobody reads the rest of what it writes.
		return slices.Contains([]syscall.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGABRT, syscall.SIGTERM}, status.Signal())
	}
	// Windows has no signals: these are what a program exits with that Ctrl+C ended, by the system and by the code of git itself.
	const byTheConsole, byGit = 0xC000013A, 130
	return uint32(exit.ExitCode()) == byTheConsole || exit.ExitCode() == byGit
}

// output is the one of exec.Cmd, of a program whose output and errors go nowhere else.
func (p gitProgram) output() ([]byte, error) {
	var output, said bytes.Buffer
	p.command.Stdout, p.command.Stderr = &output, &said
	if err := p.start(); err != nil {
		return nil, err
	}
	waited := p.endWhenItWaits()
	err := p.wait()
	if pipe := waited(); pipe != "" && err != nil {
		return nil, waitedFor(pipe)
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		exit.Stderr = said.Bytes()
	}
	return output.Bytes(), err
}

// How long a git that was asked to end has for it, and then the system to end it. Both, with the removal of the temporary
// files, are within the five seconds that Windows gives when a terminal closes.
const (
	toEnd     = time.Second
	toBeEnded = 2 * time.Second
)

// endPrograms ends each git that runs, and starts no other. It returns when all are gone, or when their time is over: one that
// the system cannot end, as while a disk does not answer, holds nobody.
//
// Only the program that was started is known. Where the git of the PATH is a script that starts the real one, and does not become
// it with exec, a signal to this process alone ends the script and leaves the other to end by itself.
func endPrograms() {
	running.open.Lock()
	gone := make(chan struct{})
	var waited sync.WaitGroup
	each := func(do func(gitProgram)) {
		running.programs.Range(func(key, _ any) bool {
			do(key.(gitProgram))
			return true
		})
	}
	each(func(p gitProgram) {
		waited.Go(func() { _, _ = p.command.Process.Wait() }) // who reads the output of git may not be waiting for it
		// From a terminal it had the signal already, as every program of the group, and from a supervisor only this process had it.
		// Windows sends no signal to one program: what this process hears there, git hears from the console too.
		_ = p.command.Process.Signal(syscall.SIGTERM)
	})
	go func() {
		waited.Wait()
		close(gone)
	}()
	select {
	case <-gone:
		return
	case <-time.After(toEnd):
	}
	each(func(p gitProgram) { _ = p.command.Process.Kill() })
	select {
	case <-gone:
	case <-time.After(toBeEnded):
	}
}
