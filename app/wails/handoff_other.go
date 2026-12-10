//go:build !linux && !android

package main

// On Windows and macOS Wails' single-instance check hands a second launch
// over (main_desktop.go).
func handOff([]string) bool { return false }
