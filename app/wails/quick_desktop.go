//go:build !android

package main

import (
	"crypto/sha256"
	"encoding/hex"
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
	"viewer":  {name: "quickview", title: "Life", width: viewerWidth, height: viewerHeight, route: "#/quick-view/"},
	"palette": {name: "quickpalette", title: "Search — Life", width: 640, height: 460, route: "#/quick-palette", hideOnBlur: true},
}

// quickTitles are the catalog keys of the windows' first titles, in the
// apps' language (decision 0097); the page then sets its own: the quick list
// by what it lists, the viewer the item's title.
var quickTitles = map[string]string{"capture": "window.capture", "palette": "window.search"}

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
	title := sp.title
	if k, ok := quickTitles[key]; ok {
		title = s.svc.T(k)
	} else if key == "list" {
		title = s.svc.T("window.list", "type", s.svc.T("types.memo"))
	}
	w := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             sp.name,
		Title:            title,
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
	s.showQuick("list", "#/quick-list/"+url.PathEscape(typ), s.svc.T("window.list", "type", s.svc.T("types."+typ)))
}

// showViewer opens the reusable quick viewer on an item.
func (s *shell) showViewer(id string) {
	s.mu.Lock()
	s.viewerItem = id
	s.mu.Unlock()
	s.showQuick("viewer", "#/quick-view/"+url.PathEscape(id), "")
}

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

// viewerPlace is where an item opens in the quick viewers (decision 0068).
type viewerPlace int

const (
	inMainViewer viewerPlace = iota // the reusable viewer, made ahead
	inOwnViewer                     // the viewer of its own that already shows it
	inNewViewer                     // a new viewer of its own
)

// chooseViewer says where item id opens. A viewer of its own that shows it
// comes to the front. Otherwise, unless viewers are kept, the reusable
// viewer shows it. Kept, nothing shown is replaced: the reusable viewer
// shows it when hidden or already on it, else a new viewer does.
func chooseViewer(keep, mainVisible bool, mainItem, id string, ownOpen bool) viewerPlace {
	switch {
	case ownOpen:
		return inOwnViewer
	case !keep, !mainVisible, mainItem == id:
		return inMainViewer
	}
	return inNewViewer
}

// viewerWidth and viewerHeight are a quick viewer's size; viewerStep moves
// each new viewer of its own down and right, so they do not cover each other.
const viewerWidth, viewerHeight, viewerStep = 600, 680, 32

func (s *shell) openViewer(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("no item to view")
	}
	keep := false
	if p, err := s.svc.Settings.Prefs(); err == nil {
		keep = p.KeepViewers
	}
	s.mu.Lock()
	own, main, mainItem := s.viewerWins[id], s.quickWins["viewer"], s.viewerItem
	s.mu.Unlock()
	switch chooseViewer(keep, main != nil && main.IsVisible(), mainItem, id, own != nil) {
	case inOwnViewer:
		own.Show()
		own.Focus()
	case inMainViewer:
		s.showViewer(id)
	case inNewViewer:
		s.newViewer(id)
	}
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
	return s.popFile(v.ID, "file-"+v.ID, v.Filename, "/#/quick-file/"+url.PathEscape(v.ID))
}

// openShareFile pops a file of a share out (the Files screen, decision
// 0076), as openFile an attachment.
func (s *shell) openShareFile(share, p string) error {
	e, err := s.svc.Files.Stat(share, p)
	if err != nil {
		return err
	}
	if e.Dir {
		return fmt.Errorf("%s is a folder", e.Name)
	}
	key := share + ":" + e.Path
	sum := sha256.Sum256([]byte(key))
	segs := []string{url.PathEscape(share)}
	for _, seg := range strings.Split(e.Path, "/") {
		segs = append(segs, url.PathEscape(seg))
	}
	return s.popFile(key, "sharefile-"+hex.EncodeToString(sum[:8]), e.Name, "/#/quick-sharefile/"+strings.Join(segs, "/"))
}

// popFile shows the file window key, making it when there is none.
func (s *shell) popFile(key, name, filename, route string) error {
	s.mu.Lock()
	w := s.fileWins[key]
	s.mu.Unlock()
	if w != nil {
		w.Show()
		w.Focus()
		return nil
	}
	w = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             name,
		Title:            fileWindowTitle(filename),
		Width:            fileWinWidth,
		Height:           fileWinHeight,
		URL:              route,
		Hidden:           true,
		BackgroundColour: s.background(false),
	})
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		s.mu.Lock()
		delete(s.fileWins, key)
		s.mu.Unlock()
	})
	s.mu.Lock()
	if s.fileWins == nil {
		s.fileWins = map[string]*application.WebviewWindow{}
	}
	s.fileWins[key] = w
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

// newViewer opens a quick viewer of its own on item id (decision 0068):
// made when asked, floating like the reusable one, a step below and right
// of the last, and closed for good. Its page knows it by ?own=1 and closes
// its own window on Escape.
func (s *shell) newViewer(id string) {
	w := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "view-" + id,
		Title:            "Life",
		Width:            viewerWidth,
		Height:           viewerHeight,
		URL:              "/#/quick-view/" + url.PathEscape(id) + "?own=1",
		Hidden:           true,
		BackgroundColour: s.background(true),
	})
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		s.mu.Lock()
		delete(s.viewerWins, id)
		s.mu.Unlock()
	})
	s.mu.Lock()
	if s.viewerWins == nil {
		s.viewerWins = map[string]*application.WebviewWindow{}
	}
	s.viewerWins[id] = w
	n := len(s.viewerWins)
	s.mu.Unlock()
	xid := floatWindow(w)
	x, y, ok := s.centre(viewerWidth, viewerHeight)
	if ok {
		x, y = x+n*viewerStep, y+n*viewerStep
		w.SetPosition(x, y)
	}
	w.Show()
	if ok {
		placeWindow(xid, x, y, viewerWidth, viewerHeight)
	}
	w.Focus()
}
