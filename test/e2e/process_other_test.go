//go:build e2e && !windows

package e2e

import (
	"os"
	"os/exec"
	"syscall"
)

const extension = ""

func separate(*exec.Cmd) {}

// interrupt asks a program to end.
func interrupt(process *os.Process) error { return process.Signal(syscall.SIGTERM) }
