//go:build windows

package player

import "os/exec"

// detach does nothing on Windows: a started program already outlives its
// parent.
func detach(*exec.Cmd) {}
