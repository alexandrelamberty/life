//go:build !windows

package player

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in a session of its own: it gets no signal of the
// terminal or the app that started it.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
