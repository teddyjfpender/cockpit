package opencode

import (
	"os/exec"
	"syscall"
)

// alone gives a program a process group of its own, so that keys pressed in the terminal
// don't reach it.
func alone(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
