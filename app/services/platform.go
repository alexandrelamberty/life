package services

import "errors"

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
}

// The platforms the app runs on.
var (
	DesktopPlatform = Platform{Name: "desktop", ExternalEditor: true, OpenFiles: true}
	AndroidPlatform = Platform{Name: "android", Mobile: true}
)

// ErrNotOnPlatform: the action does not exist on this device.
var ErrNotOnPlatform = errors.New("not available on this device")
