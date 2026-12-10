package xtray

import (
	"errors"
	"fmt"
	"image"
	"log"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/render"
	"github.com/jezek/xgb/xproto"
)

// Click is a mouse button pressed on the icon, with the pointer's position
// on the screen.
type Click struct {
	Button int // 1 left, 2 middle, 3 right
	X, Y   int
}

// Tray is an icon docked, or waiting to dock, in the X11 system tray.
type Tray struct {
	conn    *xgb.Conn
	screen  *xproto.ScreenInfo
	win     xproto.Window
	onClick func(Click)
	icon    image.Image

	atoms struct{ selection, opcode, manager, xembedInfo xproto.Atom }

	// RENDER: the window's picture and the icon's, in ARGB32.
	argb, winFormat render.Pictformat
	winPict         render.Picture
	iconPict        render.Picture
	iconPix         xproto.Pixmap
	size            int // the icon's side in pixels; the tray decides

	closeOnce sync.Once
}

// Request codes of the system tray protocol.
const (
	requestDock  = 0
	defaultSize  = 22
	opOver       = 3 // PictOpOver
	xembedMapped = 1 // XEMBED_MAPPED in _XEMBED_INFO flags
)

// SelectionName is the selection the tray of screen n owns.
func SelectionName(screen int) string { return fmt.Sprintf("_NET_SYSTEM_TRAY_S%d", screen) }

// DockMessage is the data of the client message that asks the tray to
// embed win: time, opcode, window.
func DockMessage(win xproto.Window) []uint32 {
	return []uint32{uint32(xproto.TimeCurrentTime), requestDock, uint32(win), 0, 0}
}

// Start connects to $DISPLAY, creates the icon window and docks it in the
// tray, now or when a tray appears. onClick runs on the tray's goroutine:
// keep it short. Close removes the icon.
func Start(icon image.Image, title string, onClick func(Click)) (*Tray, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, err
	}
	t := &Tray{conn: conn, onClick: onClick, icon: icon, size: defaultSize}
	if err := t.setup(title); err != nil {
		conn.Close()
		return nil, err
	}
	go t.loop()
	return t, nil
}

func (t *Tray) setup(title string) error {
	if err := render.Init(t.conn); err != nil {
		return fmt.Errorf("xtray: no RENDER extension: %w", err)
	}
	setup := xproto.Setup(t.conn)
	t.screen = setup.DefaultScreen(t.conn)
	var err error
	for name, a := range map[string]*xproto.Atom{
		SelectionName(t.conn.DefaultScreen): &t.atoms.selection,
		"_NET_SYSTEM_TRAY_OPCODE":           &t.atoms.opcode,
		"MANAGER":                           &t.atoms.manager,
		"_XEMBED_INFO":                      &t.atoms.xembedInfo,
	} {
		if *a, err = t.atom(name); err != nil {
			return err
		}
	}
	if err := t.formats(); err != nil {
		return err
	}

	// The root window tells us when a tray appears (a MANAGER message).
	if err := xproto.ChangeWindowAttributesChecked(t.conn, t.screen.Root, xproto.CwEventMask,
		[]uint32{xproto.EventMaskStructureNotify}).Check(); err != nil {
		return err
	}

	if t.win, err = xproto.NewWindowId(t.conn); err != nil {
		return err
	}
	s := uint16(t.size)
	// ParentRelative: the window shows the tray's background, the icon is
	// composited over it.
	err = xproto.CreateWindowChecked(t.conn, t.screen.RootDepth, t.win, t.screen.Root, 0, 0, s, s, 0,
		xproto.WindowClassInputOutput, t.screen.RootVisual, xproto.CwBackPixmap|xproto.CwEventMask,
		[]uint32{xproto.BackPixmapParentRelative,
			xproto.EventMaskExposure | xproto.EventMaskButtonPress | xproto.EventMaskStructureNotify}).Check()
	if err != nil {
		return fmt.Errorf("xtray: create window: %w", err)
	}
	t.setString(xproto.AtomWmName, title)
	t.setString(xproto.AtomWmClass, "life-desktop\x00life-desktop\x00")
	xproto.ChangeProperty(t.conn, xproto.PropModeReplace, t.win, t.atoms.xembedInfo, t.atoms.xembedInfo, 32, 2,
		le32(0, xembedMapped))

	if t.winPict, err = render.NewPictureId(t.conn); err != nil {
		return err
	}
	if err := render.CreatePictureChecked(t.conn, t.winPict, xproto.Drawable(t.win), t.winFormat, 0, nil).Check(); err != nil {
		return fmt.Errorf("xtray: window picture: %w", err)
	}
	if err := t.makeIcon(); err != nil {
		return err
	}
	t.dock()
	return nil
}

// formats finds the ARGB32 format and the one of the root visual.
func (t *Tray) formats() error {
	r, err := render.QueryPictFormats(t.conn).Reply()
	if err != nil {
		return err
	}
	for _, f := range r.Formats {
		d := f.Direct
		if f.Type == render.PictTypeDirect && f.Depth == 32 && d.AlphaMask == 0xff && d.AlphaShift == 24 &&
			d.RedShift == 16 && d.GreenShift == 8 && d.BlueShift == 0 {
			t.argb = f.Id
		}
	}
	for _, s := range r.Screens {
		for _, d := range s.Depths {
			for _, v := range d.Visuals {
				if v.Visual == t.screen.RootVisual {
					t.winFormat = v.Format
				}
			}
		}
	}
	if t.argb == 0 || t.winFormat == 0 {
		return errors.New("xtray: no ARGB32 or window picture format")
	}
	return nil
}

// makeIcon (re)builds the icon's pixmap at the current size.
func (t *Tray) makeIcon() error {
	if t.iconPict != 0 {
		render.FreePicture(t.conn, t.iconPict)
		xproto.FreePixmap(t.conn, t.iconPix)
	}
	var err error
	if t.iconPix, err = xproto.NewPixmapId(t.conn); err != nil {
		return err
	}
	s := uint16(t.size)
	xproto.CreatePixmap(t.conn, 32, t.iconPix, xproto.Drawable(t.win), s, s)
	gc, err := xproto.NewGcontextId(t.conn)
	if err != nil {
		return err
	}
	xproto.CreateGC(t.conn, gc, xproto.Drawable(t.iconPix), 0, nil)
	xproto.PutImage(t.conn, xproto.ImageFormatZPixmap, xproto.Drawable(t.iconPix), gc, s, s, 0, 0, 0, 32,
		Pixels(t.icon, t.size))
	xproto.FreeGC(t.conn, gc)
	if t.iconPict, err = render.NewPictureId(t.conn); err != nil {
		return err
	}
	return render.CreatePictureChecked(t.conn, t.iconPict, xproto.Drawable(t.iconPix), t.argb, 0, nil).Check()
}

// dock asks the tray, if there is one, to embed the window.
func (t *Tray) dock() {
	owner, err := xproto.GetSelectionOwner(t.conn, t.atoms.selection).Reply()
	if err != nil || owner.Owner == 0 {
		return // no tray yet: a MANAGER message will tell
	}
	ev := xproto.ClientMessageEvent{Format: 32, Window: owner.Owner, Type: t.atoms.opcode,
		Data: xproto.ClientMessageDataUnionData32New(DockMessage(t.win))}
	xproto.SendEvent(t.conn, false, owner.Owner, xproto.EventMaskNoEvent, string(ev.Bytes()))
}

func (t *Tray) draw() {
	s := uint16(t.size)
	xproto.ClearArea(t.conn, false, t.win, 0, 0, 0, 0)
	render.Composite(t.conn, opOver, t.iconPict, 0, t.winPict, 0, 0, 0, 0, 0, 0, s, s)
}

func (t *Tray) loop() {
	for {
		ev, err := t.conn.WaitForEvent()
		if ev == nil && err == nil {
			return // the connection is closed
		}
		if err != nil {
			log.Printf("xtray: %v", err)
			continue
		}
		switch e := ev.(type) {
		case xproto.ExposeEvent:
			if e.Count == 0 {
				t.draw()
			}
		case xproto.ConfigureNotifyEvent:
			if e.Window != t.win {
				continue
			}
			if s := int(min(e.Width, e.Height)); s > 0 && s != t.size {
				t.size = s
				if err := t.makeIcon(); err != nil {
					log.Printf("xtray: icon: %v", err)
				}
				t.draw()
			}
		case xproto.ButtonPressEvent:
			if e.Detail <= 3 && t.onClick != nil {
				t.onClick(Click{Button: int(e.Detail), X: int(e.RootX), Y: int(e.RootY)})
			}
		case xproto.ReparentNotifyEvent:
			// The tray went away and its X server gave the window back to
			// the root: hide it until a tray takes it again.
			if e.Window == t.win && e.Parent == t.screen.Root {
				xproto.UnmapWindow(t.conn, t.win)
			}
		case xproto.ClientMessageEvent:
			// A tray started (or restarted): dock again.
			if e.Type == t.atoms.manager && xproto.Atom(e.Data.Data32[1]) == t.atoms.selection {
				t.dock()
			}
		}
	}
}

// Close removes the icon and closes the X connection.
func (t *Tray) Close() {
	t.closeOnce.Do(func() {
		xproto.DestroyWindow(t.conn, t.win)
		t.conn.Sync()
		t.conn.Close()
	})
}

func (t *Tray) atom(name string) (xproto.Atom, error) {
	r, err := xproto.InternAtom(t.conn, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0, fmt.Errorf("xtray: atom %s: %w", name, err)
	}
	return r.Atom, nil
}

func (t *Tray) setString(prop xproto.Atom, s string) {
	xproto.ChangeProperty(t.conn, xproto.PropModeReplace, t.win, prop, xproto.AtomString, 8, uint32(len(s)), []byte(s))
}

// le32 encodes 32-bit property values (the X server takes the client's
// byte order, and xgb clients are little-endian).
func le32(vs ...uint32) []byte {
	out := make([]byte, 0, 4*len(vs))
	for _, v := range vs {
		out = append(out, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	}
	return out
}

// ScreenSize is the size of the screen the tray is on, in pixels.
func (t *Tray) ScreenSize() (w, h int) {
	return int(t.screen.WidthInPixels), int(t.screen.HeightInPixels)
}

// PlaceMenu puts a w×h menu next to a click at (x, y) on a screenW×screenH
// screen: below the pointer when it is in the top half (a bar at the top),
// above it otherwise, its left edge at the pointer, and never past an edge.
func PlaceMenu(x, y, w, h, screenW, screenH int) (int, int) {
	const gap = 6
	mx := min(x, screenW-w)
	my := y + gap
	if y > screenH/2 {
		my = y - gap - h
	}
	return max(0, mx), max(0, min(my, screenH-h))
}

// Popup makes the top-level window xid of this process a popup the window
// manager floats instead of tiling (i3 floats utility windows): type
// utility, kept above, out of the taskbar and pager. Call it
// while the window is unmapped; MovePopup places it once it shows.
func (t *Tray) Popup(xid uint32) error {
	names := []string{"_NET_WM_WINDOW_TYPE", "_NET_WM_WINDOW_TYPE_UTILITY", "_NET_WM_STATE",
		"_NET_WM_STATE_ABOVE", "_NET_WM_STATE_SKIP_TASKBAR", "_NET_WM_STATE_SKIP_PAGER"}
	a := map[string]xproto.Atom{}
	for _, n := range names {
		v, err := t.atom(n)
		if err != nil {
			return err
		}
		a[n] = v
	}
	win := xproto.Window(xid)
	xproto.ChangeProperty(t.conn, xproto.PropModeReplace, win, a["_NET_WM_WINDOW_TYPE"], xproto.AtomAtom, 32, 1,
		le32(uint32(a["_NET_WM_WINDOW_TYPE_UTILITY"])))
	xproto.ChangeProperty(t.conn, xproto.PropModeReplace, win, a["_NET_WM_STATE"], xproto.AtomAtom, 32, 3,
		le32(uint32(a["_NET_WM_STATE_ABOVE"]), uint32(a["_NET_WM_STATE_SKIP_TASKBAR"]), uint32(a["_NET_WM_STATE_SKIP_PAGER"])))
	t.conn.Sync()
	return nil
}

// MovePopup asks the window manager to put the popup at (x, y).
func (t *Tray) MovePopup(xid uint32, x, y int) {
	xproto.ConfigureWindow(t.conn, xproto.Window(xid), xproto.ConfigWindowX|xproto.ConfigWindowY,
		[]uint32{uint32(int32(x)), uint32(int32(y))})
	t.conn.Sync()
}

// FocusPoint is the centre of the focused window (_NET_ACTIVE_WINDOW), or
// else the pointer, in root coordinates: where the user is working, for
// placing a new window on that screen. ok is false without an X display.
func FocusPoint() (x, y int, ok bool) {
	conn, err := xgb.NewConn()
	if err != nil {
		return 0, 0, false
	}
	defer conn.Close()
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	if a, err := xproto.InternAtom(conn, true, uint16(len("_NET_ACTIVE_WINDOW")), "_NET_ACTIVE_WINDOW").Reply(); err == nil && a.Atom != 0 {
		p, err := xproto.GetProperty(conn, false, root, a.Atom, xproto.AtomWindow, 0, 1).Reply()
		if err == nil && p.ValueLen == 1 && len(p.Value) >= 4 {
			win := xproto.Window(uint32(p.Value[0]) | uint32(p.Value[1])<<8 | uint32(p.Value[2])<<16 | uint32(p.Value[3])<<24)
			if win != 0 {
				g, err := xproto.GetGeometry(conn, xproto.Drawable(win)).Reply()
				if err == nil {
					t, err := xproto.TranslateCoordinates(conn, win, root, 0, 0).Reply()
					if err == nil {
						return int(t.DstX) + int(g.Width)/2, int(t.DstY) + int(g.Height)/2, true
					}
				}
			}
		}
	}
	q, err := xproto.QueryPointer(conn, root).Reply()
	if err != nil {
		return 0, 0, false
	}
	return int(q.RootX), int(q.RootY), true
}

// Dialog marks the window xid as a dialog (_NET_WM_WINDOW_TYPE_DIALOG),
// which tiling window managers such as i3 float, on a connection of its
// own: for small windows of the app that are not the tray's. Call it
// while the window is unmapped.
func Dialog(xid uint32) error {
	conn, err := xgb.NewConn()
	if err != nil {
		return err
	}
	defer conn.Close()
	atom := func(name string) (xproto.Atom, error) {
		r, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0, err
		}
		return r.Atom, nil
	}
	typ, err := atom("_NET_WM_WINDOW_TYPE")
	if err != nil {
		return err
	}
	dialog, err := atom("_NET_WM_WINDOW_TYPE_DIALOG")
	if err != nil {
		return err
	}
	return xproto.ChangePropertyChecked(conn, xproto.PropModeReplace, xproto.Window(xid), typ, xproto.AtomAtom, 32, 1,
		le32(uint32(dialog))).Check()
}

// Place asks the window manager to put the window xid at (x, y) with the
// size w×h, on a connection of its own.
func Place(xid uint32, x, y, w, h int) error {
	conn, err := xgb.NewConn()
	if err != nil {
		return err
	}
	defer conn.Close()
	mask := uint16(xproto.ConfigWindowX | xproto.ConfigWindowY | xproto.ConfigWindowWidth | xproto.ConfigWindowHeight)
	return xproto.ConfigureWindowChecked(conn, xproto.Window(xid), mask,
		[]uint32{uint32(int32(x)), uint32(int32(y)), uint32(w), uint32(h)}).Check()
}
