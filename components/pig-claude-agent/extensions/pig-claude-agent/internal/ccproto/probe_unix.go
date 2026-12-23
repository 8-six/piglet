//go:build unix

package ccproto

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// killGroup runs cmd in a process group of its own and has the end of its context kill the whole group: claude is
// often a script, and killing only that leaves the program it started running.
func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}

		return err
	}
}
