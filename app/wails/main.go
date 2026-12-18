// Command life-desktop is the Life Suite app (section 12): a Wails v3
// window over app/services, which wraps core. All logic lives there; this
// program only wires Wails to it: services, events and windows, plus the
// tray and quick capture on the desktop (main_desktop.go) and the phone's
// lifecycle on Android (main_android.go, decision 0034).
package main

import (
	"embed"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"life/app/services"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[services.SyncResult](services.EventSyncFinished)
	application.RegisterEvent[int](services.EventSyncConflict)
	application.RegisterEvent[services.RunOutput](services.EventRunOutput)
	application.RegisterEvent[services.RunDone](services.EventRunDone)
	application.RegisterEvent[services.ImportProgress](services.EventImportProgress)
	application.RegisterEvent[string](services.EventSiteServer)
}

// emitter forwards service events to every window. The app it sends to is
// set once on the desktop; on Android each new activity brings a new one
// while the services (and their sync goroutine) live on.
type emitter struct {
	app atomic.Pointer[application.App]
}

func (e *emitter) set(app *application.App) { e.app.Store(app) }

func (e *emitter) Emit(name string, data any) {
	app := e.app.Load()
	if app == nil {
		return
	}
	if data == nil {
		app.Event.Emit(name)
		return
	}
	app.Event.Emit(name, data)
}

// boundServices are the services the frontend calls, on every platform.
func boundServices(svc *services.App, ui *shell) []application.Service {
	return []application.Service{
		application.NewService(svc.Items),
		application.NewService(svc.Calendar),
		application.NewService(svc.Tasks),
		application.NewService(svc.Journal),
		application.NewService(svc.Contacts),
		application.NewService(svc.Search),
		application.NewService(svc.Sync),
		application.NewService(svc.Conflicts),
		application.NewService(svc.Settings),
		application.NewService(svc.Collections),
		application.NewService(svc.Logs),
		application.NewService(svc.Devices),
		application.NewService(svc.Server),
		application.NewService(svc.Backup),
		application.NewService(svc.Shares),
		application.NewService(svc.Files),
		application.NewService(svc.Notify),
		application.NewService(svc.Spell),
		application.NewService(svc.Apps),
		application.NewService(svc.Bookmarks),
		application.NewService(svc.Feeds),
		// Bound everywhere so both platforms generate the same bindings;
		// Start refuses where Platform.RunCode is false (decision 0039).
		application.NewService(svc.Run),
		application.NewService(svc.Import),
		application.NewService(svc.Site),
		application.NewService(ui),
	}
}
