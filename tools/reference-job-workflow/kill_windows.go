//go:build windows

package jobflow

import (
	"os"
	"os/exec"
	"strconv"
)

// prepareProcess is a no-op on Windows; taskkill walks the tree by PID.
func prepareProcess(command *exec.Cmd) {}

// killProcessTree ends the process and its descendants with taskkill. Killing
// only the direct child leaves grandchildren writing files after the step was
// recorded.
func killProcessTree(process *os.Process) error {
	if process == nil {
		return nil
	}
	taskkill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(process.Pid))
	if err := taskkill.Run(); err == nil {
		return nil
	}
	return process.Kill()
}
