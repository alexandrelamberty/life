//go:build android

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"life/app/services"
)

// On the phone there is one window, always shown, and no quick-capture
// window.
func (s *shell) showMain()     {}
func (s *shell) closeCapture() {}

// openURL hands a link to the app Android chooses (browser, mail, dialer).
func (s *shell) openURL(url string) error {
	application.Mobile.OpenURL(url)
	return nil
}

// The phone has no file dialog here: the frontend's file input sends files
// with ItemService.AttachData. Saving elsewhere needs Android's document
// picker: later (decision 0034).
func (s *shell) attachFiles(string, bool) ([]services.Attachment, error) {
	return nil, services.ErrNotOnPlatform
}

func (s *shell) saveAttachment(string, string) (bool, error) {
	return false, services.ErrNotOnPlatform
}
