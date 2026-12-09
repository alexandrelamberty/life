//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>
#include <gdk/x11/gdkx.h>

// life_xid realizes a GtkWindow (it stays unmapped) and returns the X11
// window id of its surface; 0 when the display is not X11 (Wayland).
static unsigned long life_xid(void *w) {
	GtkWidget *win = GTK_WIDGET(w);
	gtk_widget_realize(win);
	GdkSurface *s = gtk_native_get_surface(GTK_NATIVE(win));
	if (s == NULL || !GDK_IS_X11_SURFACE(s)) return 0;
	// Deprecated with the rest of GDK's X11 API, which still works.
	G_GNUC_BEGIN_IGNORE_DEPRECATIONS
	return gdk_x11_surface_get_xid(s);
	G_GNUC_END_IGNORE_DEPRECATIONS
}
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// xWindowID realizes w and returns its X11 window id; 0 on another display.
// GTK runs on the main thread.
func xWindowID(w *application.WebviewWindow) uint32 {
	return application.InvokeSyncWithResult(func() uint32 {
		p := w.NativeWindow()
		if p == nil {
			return 0
		}
		return uint32(C.life_xid(unsafe.Pointer(p)))
	})
}
