//go:build windows

package services

import "os/exec"

// ownGroup does nothing on Windows: killGroup ends the program only.
func ownGroup(*exec.Cmd) {}

// killGroup kills cmd's program.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// detach does nothing on Windows; applications open on Linux only.
func detach(*exec.Cmd) {}
