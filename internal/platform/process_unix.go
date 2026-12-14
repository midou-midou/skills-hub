//go:build !windows

package platform

import (
	"errors"
	"syscall"
)

// ProcessAlive reports whether a process with the given PID is currently running.
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
