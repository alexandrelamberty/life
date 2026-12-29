//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 x11
#include <gtk/gtk.h>
#include <gdk/x11/gdkx.h>
#include <X11/Xatom.h>

// life_dialog realizes a GtkWindow (it stays unmapped) and marks it a
// dialog for the window manager; nothing when the display is not X11.
static void life_dialog(void *w) {
	GtkWidget *win = GTK_WIDGET(w);
	gtk_widget_realize(win);
	GdkSurface *s = gtk_native_get_surface(GTK_NATIVE(win));
	if (s == NULL || !GDK_IS_X11_SURFACE(s)) return;
	// Deprecated with the rest of GDK's X11 API, which still works.
	G_GNUC_BEGIN_IGNORE_DEPRECATIONS
	Display *d = gdk_x11_display_get_xdisplay(gdk_surface_get_display(s));
	Window xid = gdk_x11_surface_get_xid(s);
	G_GNUC_END_IGNORE_DEPRECATIONS
	Atom dialog = XInternAtom(d, "_NET_WM_WINDOW_TYPE_DIALOG", False);
	XChangeProperty(d, xid, XInternAtom(d, "_NET_WM_WINDOW_TYPE", False), XA_ATOM, 32,
		PropModeReplace, (unsigned char *)&dialog, 1);
}
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// gtkMinor is the GTK 4 release Wails needs: it calls gdk_monitor_get_scale,
// which came with 4.14.
const gtkMinor = 14

// checkSystem says why the app cannot run here. Without it an older GTK ends
// the app at the first call it lacks ("undefined symbol").
func checkSystem() error {
	return checkGTK(int(C.gtk_get_major_version()), int(C.gtk_get_minor_version()))
}

func checkGTK(major, minor int) error {
	if major > 4 || major == 4 && minor >= gtkMinor {
		return nil
	}
	return fmt.Errorf("life-desktop needs GTK 4.%d or newer, this system has %d.%d: use Debian 13, Ubuntu 24.04, Fedora 40 or newer", gtkMinor, major, minor)
}

// floatWindow makes a small window float under a tiling window manager such
// as i3 (decision 0047): GTK4 cannot say that a window is a dialog. Call it
// on a hidden window, then show it. Off X11 it does nothing. GTK runs on
// the main thread.
func floatWindow(w *application.WebviewWindow) {
	application.InvokeSync(func() {
		if p := w.NativeWindow(); p != nil {
			C.life_dialog(unsafe.Pointer(p))
		}
	})
}

// canNotify reports whether notifications can be shown: Wails' service
// needs the session bus, and fails the app's start without one (decision
// 0092). A notification server need not run: a notification then fails
// alone, and the log says so.
func canNotify() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
