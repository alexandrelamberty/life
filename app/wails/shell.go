package main

import (
	"encoding/base64"
	gosync "sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"life/app/services"
	"life/core/model"
)

// shell is the platform around the services: windows, opening links and
// files, and on the desktop the tray. Its methods are bound too (UIService
// in the frontend). The bound methods are declared here only, so the
// bindings are the same whichever platform generates them; the work is in
// shell_desktop.go and shell_android.go.
type shell struct {
	svc  *services.App
	app  *application.App
	main *application.WebviewWindow

	mu gosync.Mutex
	// The small windows of the desktop, made hidden once and reused:
	// capture, list, viewer, palette (quick_desktop.go, decision 0047).
	quickWins map[string]*application.WebviewWindow
	// Attachments popped out of the text, one window each, by attachment
	// ID (decision 0063); closed for real, not reused.
	fileWins map[string]*application.WebviewWindow
	// Quick viewers beyond the reusable one, by item ID, while viewers are
	// kept open (decision 0068); closed for real. viewerItem is the item the
	// reusable viewer shows.
	viewerWins map[string]*application.WebviewWindow
	viewerItem string
	menu       *application.WebviewWindow // the XEmbed tray's menu (tray_linux.go)
}

// ServiceName names the service in the bindings.
func (s *shell) ServiceName() string { return "UIService" }

// OpenMain shows the main window, at a route of the frontend ("" = keep).
func (s *shell) OpenMain(route string) {
	if route != "" {
		s.app.Event.Emit("ui:navigate", route)
	}
	s.showMain()
}

// CloseCapture closes the quick-capture window (after saving or Escape).
func (s *shell) CloseCapture() { s.closeCapture() }

// OpenViewer shows an item in the quick viewer window (decision 0047). Not
// on Android: ErrNotOnPlatform.
func (s *shell) OpenViewer(id string) error { return s.openViewer(id) }

// Quick opens a small window: "capture" (arg: memo, task, idea, note or ""),
// "list" (arg: an item type),
// "viewer" (arg: an item id) or "palette" (decision 0048: the palette's
// commands). Not on Android: ErrNotOnPlatform.
func (s *shell) Quick(window, arg string) error { return s.quick(window, arg) }

// OpenFile pops an attachment out of the text into a floating window of
// its own that shows it with the app's viewer (decision 0063); the window
// of a file already open comes to the front. Not on Android:
// ErrNotOnPlatform.
func (s *shell) OpenFile(attID string) error { return s.openFile(attID) }

// CloseQuick closes a quick window: "list", "viewer" or "palette". Closing
// the viewer gives the focus back to the quick list when it is open.
func (s *shell) CloseQuick(name string) { s.closeQuick(name) }

// TrayMenu runs an entry of the tray menu window and hides the window:
// palette, capture, memos, notes, open, sync or quit (decisions 0046 to
// 0048). Not on Android:
// ErrNotOnPlatform.
func (s *shell) TrayMenu(action string) error { return s.trayMenu(action) }

// OpenURL opens a web, mail or phone link in the program the system
// chooses; the app's own window never navigates away.
func (s *shell) OpenURL(url string) error { return s.openURL(url) }

// AttachFiles asks for files and attaches them to an item. With insert, a
// reference to each is added at the end of the body. Cancelling attaches
// nothing. Not on Android: ErrNotOnPlatform (the frontend uses a file input
// and ItemService.AttachData there).
func (s *shell) AttachFiles(itemID string, insert bool) ([]services.Attachment, error) {
	return s.attachFiles(itemID, insert)
}

// SaveAttachment asks where to save an attached file and copies it there.
// It reports false when the dialog was cancelled. Not on Android:
// ErrNotOnPlatform.
func (s *shell) SaveAttachment(attID, filename string) (bool, error) {
	return s.saveAttachment(attID, filename)
}

// SaveShareFile asks where to save a file of a share (the Files screen,
// decision 0076) and copies it there. It reports false when the dialog was
// cancelled. Not on Android: ErrNotOnPlatform.
func (s *shell) SaveShareFile(share, path string) (bool, error) { return s.saveShareFile(share, path) }

// OpenShareFile pops a file of a share out into a window of its own, as
// OpenFile does an attachment. Not on Android: ErrNotOnPlatform.
func (s *shell) OpenShareFile(share, path string) error { return s.openShareFile(share, path) }

// SaveVCard asks where to save a contact's vCard (Share vCard, decision
// 0102) and writes it there byte for byte. It reports false when the
// dialog was cancelled. Not on Android: ErrNotOnPlatform (the app copies
// the vCard instead).
func (s *shell) SaveVCard(id, filename string) (bool, error) { return s.saveVCard(id, filename) }

// SaveData asks where to save a file the app made (a whiteboard's export,
// decision 0108), with filename proposed, and writes data, base64, there.
// It reports false when the dialog was cancelled. Not on Android:
// ErrNotOnPlatform (the app attaches the export to the board instead).
func (s *shell) SaveData(filename, data string) (bool, error) {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return false, &model.ValidationError{Field: "data", Msg: "not base64"}
	}
	return s.saveData(filename, b)
}

// SaveServerBackup asks where to save the server's backup name and
// downloads it there as a tar (decision 0073). It reports false when the
// dialog was cancelled. Not on Android: ErrNotOnPlatform.
func (s *shell) SaveServerBackup(name string) (bool, error) { return s.saveServerBackup(name) }

// ChooseFolder asks for a folder (the Markdown import, decision 0041). ""
// when cancelled. Not on Android: ErrNotOnPlatform.
func (s *shell) ChooseFolder(title string) (string, error) { return s.chooseFolder(title) }

// ChooseFile asks for one file (a theme archive for the website, decision
// 0042). "" when cancelled. Not on Android: ErrNotOnPlatform.
func (s *shell) ChooseFile(title string) (string, error) { return s.chooseFile(title) }

// ChooseFiles asks for files (a website page's files, decision 0042); none
// when cancelled. Not on Android: ErrNotOnPlatform.
func (s *shell) ChooseFiles(title string) ([]string, error) {
	fs, err := s.chooseFiles(title)
	if fs == nil {
		fs = []string{}
	}
	return fs, err
}

// Insets are the sizes of the system bars drawn over the window, in device
// pixels (the frontend divides by devicePixelRatio).
type Insets struct {
	Top    int `json:"top"`
	Bottom int `json:"bottom"`
	Left   int `json:"left"`
	Right  int `json:"right"`
}

// SafeArea is the room the phone's status and navigation bars take over the
// app, which Android 15 draws edge to edge; zero on the desktop.
func (s *shell) SafeArea() Insets { return s.safeArea() }
