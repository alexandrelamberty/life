//go:build !linux && !android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// On Windows and macOS Wails' tray is the system's own.

func sniHost() bool { return true }

func (s *shell) xembedTray() bool { return false }

func focusPoint() (x, y int, ok bool) { return 0, 0, false }

func floatWindow(*application.WebviewWindow) uint32 { return 0 }

func placeWindow(uint32, int, int, int, int) {}

func xWindowID(*application.WebviewWindow) uint32 { return 0 }
