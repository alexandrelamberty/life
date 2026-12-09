//go:build !linux && !android

package main

// On Windows and macOS Wails' tray is the system's own.

func sniHost() bool { return true }

func (s *shell) xembedTray() bool { return false }
