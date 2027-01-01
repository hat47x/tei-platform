//go:build !windows

package jobflow

import (
	"os"
	"os/exec"
	"syscall"
)

// prepareProcess puts the command in its own process group so a timeout can
// end the whole group.
func prepareProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessTree ends the process group. exec.CommandContext would kill only
// the direct child; a child that started its own children would survive and
// keep writing outputs the runner already reported on.
func killProcessTree(process *os.Process) error {
	if process == nil {
		return nil
	}
	if err := syscall.Kill(-process.Pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return process.Kill()
}
