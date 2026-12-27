package main

import (
	"cmp"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// inProgress is the number of commands that this process runs: one, and more only in the tests, which run several side by side.
// What they write among the temporary files is in one directory of the process, so only one that is alone, as the last to end is, removes it.
var inProgress struct {
	sync.Mutex
	number int
}

// untilEnded does this, and leaves nothing among the temporary files afterward, nor when the person or the system ends the
// command meanwhile. Then it does not return, and no git that it started goes on.
func untilEnded(do func() (passed bool, err error)) (passed bool, err error) {
	ended := hearEnding() // before there is a file to leave behind
	defer signal.Stop(ended)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case received := <-ended:
			churn.End()
			os.Exit(exitCodeOf(received))
		case <-done:
		}
	}()
	addInProgress(1)
	defer addInProgress(-1)
	passed, err = do()
	return passed, cmp.Or(err, removeTemporary())
}

func addInProgress(number int) {
	inProgress.Lock()
	defer inProgress.Unlock()
	inProgress.number += number
}

// removeTemporary removes what is left among the temporary files.
func removeTemporary() error {
	inProgress.Lock()
	defer inProgress.Unlock()
	if inProgress.number > 1 {
		return nil
	}
	return churn.RemoveTemporary()
}

// hearEnding gives the signals with which the person or the system ends the command, which from then on do not end it by
// themselves.
func hearEnding() chan os.Signal {
	ended := make(chan os.Signal, 1)
	for _, each := range endingSignals {
		// One that the command was started to pass over, as nohup does with that of a closed terminal, does not end it.
		if !signal.Ignored(each) {
			signal.Notify(ended, each)
		}
	}
	return ended
}

// exitCodeOf is the one that a shell gives to a program that the signal ended.
func exitCodeOf(received os.Signal) int {
	number, _ := received.(syscall.Signal)
	return 128 + int(number)
}

// inTemporaryDirectory calls the function with a new empty directory, which it removes afterward.
func inTemporaryDirectory(use func(directory string) error) error {
	directory, remove, err := churn.Temporary("revision")
	if err != nil {
		return err
	}
	err = use(directory)
	return cmp.Or(err, remove())
}
