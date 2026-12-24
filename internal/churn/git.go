package churn

import "os/exec"

// git runs a command of git in a directory and gives what it wrote.
func git(directory string, arguments ...string) (string, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	output, err := command.Output()
	return string(output), err
}
