//go:build !windows

package opencode

import (
	"os/exec"
	"syscall"
)

// alone gives a program a process group of its own, so that keys pressed in the terminal
// don't reach it.
func alone(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
