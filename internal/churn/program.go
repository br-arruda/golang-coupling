package churn

import (
	"bytes"
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// gitProgram is a git, the only program that this package starts. Those that run are known, so that none stays after this process
// when a signal ends it.
type gitProgram struct{ command *exec.Cmd }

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

// wait is the one of exec.Cmd. When the process is ending, which may be why git ended, it does not return: nobody takes that for
// an answer or a mistake of git.
func (p gitProgram) wait() error {
	err := p.command.Wait()
	running.open.RLock()
	defer running.open.RUnlock()
	running.programs.Delete(p)
	return err
}

// output is the one of exec.Cmd, of a program whose output and errors go nowhere else.
func (p gitProgram) output() ([]byte, error) {
	var output, said bytes.Buffer
	p.command.Stdout, p.command.Stderr = &output, &said
	if err := p.start(); err != nil {
		return nil, err
	}
	err := p.wait()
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
