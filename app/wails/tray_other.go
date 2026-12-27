//go:build !linux && !android

package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// On Windows and macOS Wails' tray is the system's own.

func sniHost() bool { return true }

// canNotify: Windows has toasts; the macOS app is not built (decision 0050).
func canNotify() bool { return runtime.GOOS == "windows" }

func (s *shell) xembedTray() bool { return false }

func floatWindow(*application.WebviewWindow) {}

func xWindowID(*application.WebviewWindow) uint32 { return 0 }
