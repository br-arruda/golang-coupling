package main

import "syscall"

// apart puts a program out of the group of this one, whose programs Ctrl+C ends together: the browser may be one of them.
func apart() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
