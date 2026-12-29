//go:build !linux && !android

package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// canNotify: Windows has toasts; the macOS app is not built (decision 0050).
func canNotify() bool { return runtime.GOOS == "windows" }

func checkSystem() error { return nil }

// floatWindow is for X11's tiling window managers (desktop_linux.go).
func floatWindow(*application.WebviewWindow) {}
