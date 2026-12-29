//go:build !android

// The desktop program: quick capture and a second launch handing
// its request to the running app.
//
// `life-desktop --capture` opens the quick-capture window. When the app is
// already running, the second process hands the request to it and exits;
// bind it to a key in your desktop's shortcut settings (decision 0030).
// `life-desktop --open <page>` opens a page, e.g. calendar, tasks or
// item/<id>, the same way; `--list <type>` the quick list of a type and
// `--view <id>` an item in the quick viewer (decision 0047), `--palette` the
// command palette (decision 0048).
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"life/app/services"
	"life/core/config"
	"life/core/model"
)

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
	// A second launch hands its request to the running app at once, before
	// the database and Wails start (handoff_linux.go); Wails' own check below
	// is the fallback.
	if handOff(os.Args) {
		return
	}
	if err := checkSystem(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := run(l); err != nil {
		log.Fatal(err)
	}
}

// uniqueID names the app for Wails' single instance (a D-Bus name on Linux).
const uniqueID = "org.lifesuite.desktop"

// launch is what the command line asks for. A second launch passes its
// arguments to the running app, which reads them with parseLaunch too.
type launch struct {
	capture bool
	list    string // an item type: the quick list of it
	view    string // an item id: the quick viewer on it
	palette bool   // the quick command palette
	open    string // a page: the frontend route without "#/"
	db      string
	version bool
}

func parseLaunch(args []string) (launch, error) {
	var l launch
	fs := flag.NewFlagSet("life-desktop", flag.ContinueOnError)
	fs.BoolVar(&l.capture, "capture", false, "open the quick-capture window")
	fs.StringVar(&l.list, "list", "", "open the quick list of a type: memo, note, project, idea, article")
	fs.StringVar(&l.view, "view", "", "open an item in the quick viewer, by its id")
	fs.BoolVar(&l.palette, "palette", false, "open the command palette window: commands and search")
	fs.StringVar(&l.open, "open", "", "open a page: today, tasks, calendar, journal, contacts, item/<id>…")
	fs.StringVar(&l.db, "db", "", "database path (default: as for life)")
	fs.BoolVar(&l.version, "version", false, "print the version")
	if err := fs.Parse(args); err != nil {
		return l, err
	}
	l.open = strings.TrimLeft(strings.TrimPrefix(strings.TrimSpace(l.open), "#"), "/")
	l.list, l.view = strings.TrimSpace(l.list), strings.TrimSpace(l.view)
	if l.list != "" && !model.ItemType(l.list).Valid() {
		return l, fmt.Errorf("--list: unknown item type %q (memo, note, project, idea, article)", l.list)
	}
	return l, nil
}

// quick is whether the launch opens a small window only (capture, quick
// list or viewer): the main window then starts hidden.
func (l launch) quick() bool { return l.capture || l.list != "" || l.view != "" || l.palette }

// showQuick opens the small windows the launch asks for.
func (l launch) showQuick(ui *shell) {
	if l.capture {
		ui.showCapture()
	}
	if l.list != "" {
		ui.showList(l.list)
	}
	if l.view != "" {
		ui.showViewer(l.view)
	}
	if l.palette {
		ui.showPalette()
	}
}

// route is the hash route of the page to open ("" = the default page).
func (l launch) route() string {
	if l.open == "" {
		return ""
	}
	return "#/" + l.open
}

func run(l launch) error {
	dbPath := l.db
	ctx := context.Background()
	em := &emitter{}
	var app *application.App
	openFile := func(path string) error { return app.Browser.OpenFile(path) }
	opts := services.Options{Emitter: em, Config: config.Options{DBFlag: dbPath, Getenv: os.Getenv},
		OpenFile: openFile, LogStderr: true}
	var poster *desktopPoster
	if canNotify() {
		poster = newDesktopPoster()
		opts.Poster = poster
	}
	svc, err := services.New(ctx, opts)
	if err != nil {
		return err
	}
	// The windows' log.Printf go to app.log too (decision 0067).
	slog.SetDefault(svc.Logger())
	ui := &shell{svc: svc}
	bound := boundServices(svc, ui)
	if poster != nil {
		bound = append(bound, poster.service())
	}
	app = application.New(application.Options{
		Name:        "life-desktop",
		Description: "Life Suite",
		// Running code blocks is the desktop's only (decision 0039).
		Services: bound,
		Assets:   application.AssetOptions{Handler: assetHandler(svc)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: uniqueID,
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				args := d.Args
				if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
					args = args[1:] // the program
				}
				sl, _ := parseLaunch(args)
				switch {
				case sl.quick():
					sl.showQuick(ui)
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
	em.set(app)
	ui.app = app
	ui.main = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:   "main",
		Title:  "Life",
		Width:  1200,
		Height: 780,
		Hidden: l.quick(),
		// The theme's colour until the page paints.
		BackgroundColour: ui.background(false),
		URL:              "/" + l.route(),
		// Files dropped from the file manager come as paths (the webview's
		// own drop gives no files on Linux); see filesDropped.
		EnableFileDrop: true,
	})
	ui.main.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		app.Event.Emit("files:dropped", filesDropped(e.Context().DroppedFiles(), e.Context().DropTargetDetails()))
	})
	// Closing the main window hides it: the app keeps syncing and reminding.
	// Starting it again shows the window; Quit Life (the palette, Ctrl+Q)
	// ends it (decision 0142).
	ui.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		ui.main.Hide()
	})
	// Once the app runs: marking a window for the window manager needs
	// GTK's main loop. The small windows are then made ahead of use
	// (quick_desktop.go).
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		l.showQuick(ui)
		ui.warmQuick()
		if poster != nil {
			poster.start(svc, ui.OpenMain)
		}
	})
	if err := svc.Start(ctx); err != nil {
		return err
	}
	return app.Run()
}
