//go:build !windows

package main

import (
	"os"
	"syscall"
)

// restartSelf replaces the current process image with the newly installed binary.
// The single-instance lock file is close-on-exec, so it is released on successful exec.
func restartSelf(exePath string) error {
	return syscall.Exec(exePath, os.Args, os.Environ())
}
