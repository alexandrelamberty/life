//go:build android

package main

import (
	"encoding/json"

	"github.com/wailsapp/wails/v3/pkg/application"

	"life/app/services"
)

// On the phone there is one window, always shown, and no quick-capture
// window.
func (s *shell) showMain()     {}
func (s *shell) closeCapture() {}

func (s *shell) trayMenu(string) error { return services.ErrNotOnPlatform }

func (s *shell) openViewer(string) error    { return services.ErrNotOnPlatform }
func (s *shell) openFile(string) error      { return services.ErrNotOnPlatform }
func (s *shell) quick(string, string) error { return services.ErrNotOnPlatform }
func (s *shell) closeQuick(string)          {}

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

func (s *shell) chooseFolder(string) (string, error) { return "", services.ErrNotOnPlatform }

func (s *shell) chooseFile(string) (string, error) { return "", services.ErrNotOnPlatform }

func (s *shell) chooseFiles(string) ([]string, error) { return nil, services.ErrNotOnPlatform }

func (s *shell) saveAttachment(string, string) (bool, error) {
	return false, services.ErrNotOnPlatform
}

func (s *shell) saveServerBackup(string) (bool, error) { return false, services.ErrNotOnPlatform }

func (s *shell) saveVCard(string, string) (bool, error) { return false, services.ErrNotOnPlatform }

func (s *shell) saveData(string, []byte) (bool, error) { return false, services.ErrNotOnPlatform }

func (s *shell) saveShareFile(string, string) (bool, error) { return false, services.ErrNotOnPlatform }

func (s *shell) openShareFile(string, string) error { return services.ErrNotOnPlatform }

func (s *shell) safeArea() Insets {
	var in Insets
	json.Unmarshal([]byte(application.Mobile.SafeAreaJSON()), &in) // zero on error
	return in
}
