//go:build !android

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"life/core/model"
)

// The small windows (decisions 0030, 0047, 0048): quick capture, the quick
// list of one item type, the quick viewer of one item and the command
// palette, which `--capture`, `--list`, `--view`, `--palette`, the tray and
// the palette open without the main window.
//
// A web view takes a while to start, so each is made once, hidden, soon
// after the app starts (warmQuick), and then only hidden and shown: showing
// one changes its route in place and tells its page (the event life:shown,
// on which it starts afresh), marks it for the window manager and centres
// it on the screen the user works on.

// quickSpec describes a small window.
type quickSpec struct {
	name          string // the Wails window name
	title         string // its title until the page sets one
	width, height int
	route         string // the route it is made on
	fixed         bool   // quick capture: fixed size, kept on top
	hideOnBlur    bool   // the palette: hides when it loses the focus, like a launcher
}

var quickSpecs = map[string]quickSpec{
	"capture": {name: "capture", title: "Quick capture", width: 520, height: 260, route: "#/capture", fixed: true},
	"list":    {name: "quicklist", title: "Memos — Life", width: 640, height: 560, route: "#/quick-list/memo"},
	"viewer":  {name: "quickview", title: "Life", width: 600, height: 680, route: "#/quick-view/"},
	"palette": {name: "quickpalette", title: "Search — Life", width: 640, height: 460, route: "#/quick-palette", hideOnBlur: true},
}

// listTitles name the quick list's window by what it lists, for the window
// manager (its bar, Alt+Tab); the page sets the same (QuickList.svelte), and
// the viewer the item's title.
var listTitles = map[string]string{"memo": "Memos", "note": "Notes", "project": "Projects", "idea": "Ideas", "article": "Articles"}

// warmQuick makes the small windows ahead of use, a moment after the app
// starts so that it does not slow the start.
func (s *shell) warmQuick() {
	time.AfterFunc(2*time.Second, func() {
		for key := range quickSpecs {
			s.quickWindow(key)
		}
	})
}

// quickWindow is the small window key, made hidden on first use.
func (s *shell) quickWindow(key string) *application.WebviewWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.quickWins[key]; w != nil {
		return w
	}
	sp := quickSpecs[key]
	w := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             sp.name,
		Title:            sp.title,
		Width:            sp.width,
		Height:           sp.height,
		AlwaysOnTop:      sp.fixed,
		DisableResize:    sp.fixed,
		URL:              "/" + sp.route,
		Hidden:           true,
		BackgroundColour: s.background(true),
	})
	// Closing it (the window manager's close) hides it: it is reused.
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		s.hideQuick(key)
	})
	if sp.hideOnBlur {
		w.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { s.hideQuick(key) })
	}
	if s.quickWins == nil {
		s.quickWins = map[string]*application.WebviewWindow{}
	}
	s.quickWins[key] = w
	return w
}

// showQuick shows the small window key at route ("#/…"), with title when
// not "".
func (s *shell) showQuick(key, route, title string) {
	w := s.quickWindow(key)
	sp := quickSpecs[key]
	if title != "" {
		w.SetTitle(title)
	}
	// The page moves to the route and starts afresh (life:shown); Wails
	// keeps the script until the page has loaded.
	js, _ := json.Marshal(route)
	w.ExecJS("location.hash=" + string(js) + ";dispatchEvent(new Event('life:shown'))")
	if w.IsVisible() {
		w.Focus()
		return
	}
	// GTK gives a hidden window a new X window each time it shows: mark it
	// again (a dialog, which i3 floats) and place it.
	xid := floatWindow(w)
	w.SetSize(sp.width, sp.height)
	x, y, ok := s.centre(sp.width, sp.height)
	if ok {
		w.SetPosition(x, y)
	}
	w.Show()
	if ok {
		placeWindow(xid, x, y, sp.width, sp.height)
	}
	w.Focus()
}

// centre is where a window of w×h is centred on the screen the user works
// on; ok is false when that screen is unknown.
func (s *shell) centre(w, h int) (x, y int, ok bool) {
	sc := s.workScreen()
	if sc == nil {
		return 0, 0, false
	}
	a := sc.PhysicalWorkArea
	if a.Width == 0 {
		a = sc.PhysicalBounds
	}
	return a.X + (a.Width-w)/2, a.Y + (a.Height-h)/2, true
}

// hideQuick hides a small window. Hiding the viewer gives the focus back to
// the quick list when it is open.
func (s *shell) hideQuick(key string) {
	s.mu.Lock()
	w, list := s.quickWins[key], s.quickWins["list"]
	s.mu.Unlock()
	if w == nil || !w.IsVisible() {
		return
	}
	w.Hide()
	if key == "viewer" && list != nil && list.IsVisible() {
		list.Focus()
	}
}

func (s *shell) closeQuick(name string) { s.hideQuick(name) }

func (s *shell) closeCapture() { s.hideQuick("capture") }

// showCapture opens quick capture.
func (s *shell) showCapture() { s.showCaptureKind("") }

// showCaptureKind opens quick capture set to a kind: memo, task, idea or
// note ("" = memo).
func (s *shell) showCaptureKind(kind string) {
	route := "#/capture"
	if kind != "" {
		route += "?kind=" + url.QueryEscape(kind)
	}
	s.showQuick("capture", route, "")
}

// showList opens the quick list of an item type.
func (s *shell) showList(typ string) {
	s.showQuick("list", "#/quick-list/"+url.PathEscape(typ), listTitles[typ]+" — Life")
}

// showViewer opens the quick viewer on an item.
func (s *shell) showViewer(id string) { s.showQuick("viewer", "#/quick-view/"+url.PathEscape(id), "") }

// showPalette opens the command palette window (decision 0048).
func (s *shell) showPalette() { s.showQuick("palette", "#/quick-palette", "") }

func (s *shell) quick(window, arg string) error {
	switch window {
	case "capture":
		switch arg {
		case "", "memo", "task", "idea", "note":
		default:
			return fmt.Errorf("quick capture has no kind %q", arg)
		}
		s.showCaptureKind(arg)
	case "list":
		if !model.ItemType(arg).Valid() {
			return fmt.Errorf("no quick list of %q", arg)
		}
		s.showList(arg)
	case "viewer":
		return s.openViewer(arg)
	case "palette":
		s.showPalette()
	default:
		return fmt.Errorf("unknown quick window %q", window)
	}
	return nil
}

func (s *shell) openViewer(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("no item to view")
	}
	s.showViewer(id)
	// The list closes once it has opened an item, unless Settings keeps it.
	if p, err := s.svc.Settings.Prefs(); err == nil && !p.KeepQuickList {
		s.hideQuick("list")
	}
	return nil
}

// The window an attachment pops out into (decision 0063): one per file, made
// when asked (a file is opened now and then, unlike the quick windows), a
// floating dialog like them, at a size that suits most viewers. Closing it
// closes it for good.
const fileWinWidth, fileWinHeight = 960, 760

func (s *shell) openFile(attID string) error {
	v, err := s.svc.Items.FileView(attID)
	if err != nil {
		return err
	}
	s.mu.Lock()
	w := s.fileWins[v.ID]
	s.mu.Unlock()
	if w != nil {
		w.Show()
		w.Focus()
		return nil
	}
	w = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "file-" + v.ID,
		Title:            fileWindowTitle(v.Filename),
		Width:            fileWinWidth,
		Height:           fileWinHeight,
		URL:              "/#/quick-file/" + url.PathEscape(v.ID),
		Hidden:           true,
		BackgroundColour: s.background(false),
	})
	id := v.ID
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		s.mu.Lock()
		delete(s.fileWins, id)
		s.mu.Unlock()
	})
	s.mu.Lock()
	if s.fileWins == nil {
		s.fileWins = map[string]*application.WebviewWindow{}
	}
	s.fileWins[id] = w
	s.mu.Unlock()
	xid := floatWindow(w)
	x, y, ok := s.centre(fileWinWidth, fileWinHeight)
	if ok {
		w.SetPosition(x, y)
	}
	w.Show()
	if ok {
		placeWindow(xid, x, y, fileWinWidth, fileWinHeight)
	}
	w.Focus()
	return nil
}

// fileWindowTitle names a popped-out file's window by the file, for the
// window manager's bar and Alt+Tab.
func fileWindowTitle(name string) string {
	if r := []rune(name); len(r) > 60 {
		name = string(r[:59]) + "…"
	}
	return name + " — Life"
}
