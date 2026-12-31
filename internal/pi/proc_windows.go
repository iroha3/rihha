//go:build windows

package pi

import (
	"os/exec"
	"strconv"
)

func configureProcAttr(cmd *exec.Cmd) {
	// No extra SysProcAttr needed on Windows; taskkill /T handles the full tree.
}

func killProcessTree(pid int) error {
	if pid <= 0 {
		return nil
	}
	return exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
}
