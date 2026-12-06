// Command life-desktop is the Life Suite desktop app (section 12): a Wails v3
// window over app/services, which wraps core. All logic lives there; this
// program only wires Wails to it: services, events, windows, the tray and
// quick capture.
//
// `life-desktop --capture` opens the quick-capture window. When the app is
// already running, the second process hands the request to it and exits;
// bind it to a key in your desktop's shortcut settings (decision 0030).
// `life-desktop --open <page>` opens a page, e.g. calendar, tasks or
// item/<id>, the same way.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"life/app/services"
	"life/core/config"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[services.SyncResult](services.EventSyncFinished)
	application.RegisterEvent[int](services.EventSyncConflict)
}

// emitter forwards service events to every window.
type emitter struct{ app *application.App }

func (e *emitter) Emit(name string, data any) {
	if e.app == nil {
		return
	}
	if data == nil {
		e.app.Event.Emit(name)
		return
	}
	e.app.Event.Emit(name, data)
}

func main() {
	l, err := parseLaunch(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if l.version {
		fmt.Println("life-desktop", services.Version())
		return
	}
	if err := run(l); err != nil {
		log.Fatal(err)
	}
}

// launch is what the command line asks for. A second launch passes its
// arguments to the running app, which reads them with parseLaunch too.
type launch struct {
	capture bool
	open    string // a page: the frontend route without "#/"
	db      string
	version bool
}

func parseLaunch(args []string) (launch, error) {
	var l launch
	fs := flag.NewFlagSet("life-desktop", flag.ContinueOnError)
	fs.BoolVar(&l.capture, "capture", false, "open the quick-capture window")
	fs.StringVar(&l.open, "open", "", "open a page: today, tasks, calendar, journal, contacts, item/<id>…")
	fs.StringVar(&l.db, "db", "", "database path (default: as for life)")
	fs.BoolVar(&l.version, "version", false, "print the version")
	if err := fs.Parse(args); err != nil {
		return l, err
	}
	l.open = strings.TrimLeft(strings.TrimPrefix(strings.TrimSpace(l.open), "#"), "/")
	return l, nil
}

// route is the hash route of the page to open ("" = the default page).
func (l launch) route() string {
	if l.open == "" {
		return ""
	}
	return "#/" + l.open
}

func run(l launch) error {
	capture, dbPath := l.capture, l.db
	ctx := context.Background()
	em := &emitter{}
	var app *application.App
	openFile := func(path string) error { return app.Browser.OpenFile(path) }
	svc, err := services.New(ctx, services.Options{Emitter: em, Config: config.Options{DBFlag: dbPath, Getenv: os.Getenv},
		OpenFile: openFile})
	if err != nil {
		return err
	}
	ui := &shell{svc: svc}
	app = application.New(application.Options{
		Name:        "life-desktop",
		Description: "Life Suite",
		Services: []application.Service{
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
			application.NewService(ui),
		},
		Assets: application.AssetOptions{Handler: assetHandler(svc)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "org.lifesuite.desktop",
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				args := d.Args
				if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
					args = args[1:] // the program
				}
				sl, _ := parseLaunch(args)
				switch {
				case sl.capture:
					ui.showCapture()
				case sl.open != "":
					ui.OpenMain(sl.route())
				default:
					ui.showMain()
				}
			},
		},
		Linux:      application.LinuxOptions{ProgramName: "life-desktop"},
		OnShutdown: func() { svc.Close() },
	})
	em.app = app
	ui.app = app
	ui.main = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:   "main",
		Title:  "Life",
		Width:  1200,
		Height: 780,
		Hidden: capture,
		URL:    "/" + l.route(),
	})
	// Closing the main window hides it: the app keeps syncing from the tray,
	// whose Quit ends it (decision 0030).
	ui.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		ui.main.Hide()
	})
	ui.tray()
	if capture {
		ui.showCapture()
	}
	if err := svc.Start(ctx); err != nil {
		return err
	}
	return app.Run()
}
