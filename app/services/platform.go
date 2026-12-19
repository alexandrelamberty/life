package services

import (
	"errors"
	"runtime"
)

// Platform is what the app can do on this device. Settings returns it, so
// the frontend shows only what works here (decision 0034).
type Platform struct {
	Name   string `json:"name"`   // desktop, android
	Mobile bool   `json:"mobile"` // touch layout: tabs, sheets, the plain editor
	// ExternalEditor: "Edit in $EDITOR" (OpenExternal).
	ExternalEditor bool `json:"external_editor"`
	// OpenFiles: attachments open in another program (OpenAttachment).
	// Android needs a FileProvider for that: later.
	OpenFiles bool `json:"open_files"`
	// RunCode: code blocks marked "<language> run" can run (decision 0039).
	RunCode bool `json:"run_code"`
	// ImportFolder: a folder of Markdown notes can be imported (decision 0041).
	ImportFolder bool `json:"import_folder"`
	// Website: the Website page builds a Hugo site (decision 0042); it
	// needs the hugo program.
	Website bool `json:"website"`
	// Apps: the desktop's applications can open from the command palette
	// (decision 0096); Linux only.
	Apps bool `json:"apps"`
	// Browsers: bookmarks can be imported from the browsers installed here
	// and from a file (decision 0114).
	Browsers bool `json:"browsers"`
	// LinkChecks: bookmarked links are checked in the background while the
	// app is open (decision 0119); the desktop only.
	LinkChecks bool `json:"link_checks"`
	// Player: feed videos and podcasts play in a local player such as mpv
	// (decision 0120); the desktop only.
	Player bool `json:"player"`
}

// The platforms the app runs on.
var (
	DesktopPlatform = Platform{Name: "desktop", ExternalEditor: true, OpenFiles: true, RunCode: true, ImportFolder: true, Website: true,
		Apps: runtime.GOOS == "linux", Browsers: true, LinkChecks: true, Player: true}
	AndroidPlatform = Platform{Name: "android", Mobile: true}
)

// ErrNotOnPlatform: the action does not exist on this device.
var ErrNotOnPlatform = errors.New("not available on this device")
