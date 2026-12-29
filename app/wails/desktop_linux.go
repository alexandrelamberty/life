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
	"unsafe"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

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
