//go:build android

// The Android program (decision 0034): one window over the services, the
// app's private storage for the database, the Keystore for the token, the
// device's time zone, and sync that follows the activity's lifecycle.
package main

import (
	"context"
	"log"
	"log/slog"
	"os/exec"
	"strings"
	gosync "sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"life/app/services"
	"life/core/client"
	"life/core/config"
)

// Wails calls main from the activity's onCreate (build/android registers
// it), again for every new activity in the same process.
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// The services live as long as the process: a new activity (the user came
// back after Back) reuses them, and so does the background job. Closing
// is left to the process's end; SQLite's WAL makes that safe.
var (
	procMu  gosync.Mutex
	procSvc *services.App
	procEm  = &emitter{}
)

// process opens the services once per process.
func process(root string) (*services.App, error) {
	procMu.Lock()
	defer procMu.Unlock()
	if procSvc != nil {
		return procSvc, nil
	}
	ctx := context.Background()
	zone := deviceZone()
	if zone != "" {
		// Go on Android keeps time.Local at UTC.
		if loc, err := time.LoadLocation(zone); err == nil {
			time.Local = loc
		}
	}
	svc, err := services.New(ctx, services.Options{
		Config:     config.Options{Root: root},
		Program:    "life-android",
		Emitter:    procEm,
		Auth:       client.Auth{Tokens: services.SecureTokens{Store: application.Mobile}},
		Secrets:    services.SecureShares{Store: application.Mobile},
		Zone:       zone,
		Platform:   services.AndroidPlatform,
		DeviceName: deviceName(),
		Poster:     services.QueuePoster(planKick), // Reminders.java posts them (decision 0093)
	})
	if err != nil {
		return nil, err
	}
	if err := svc.Start(ctx); err != nil {
		svc.Close()
		return nil, err
	}
	slog.SetDefault(svc.Logger()) // app.log (decision 0067)
	procSvc = svc
	return svc, nil
}

// deviceName is the phone's name for pairing, e.g. "Redmi Note 14 Pro+ 5G"
// (the host name is "localhost" on Android).
func deviceName() string {
	for _, prop := range []string{"ro.product.marketname", "ro.product.model"} {
		if out, err := exec.Command("/system/bin/getprop", prop).Output(); err == nil {
			if name := strings.TrimSpace(string(out)); name != "" {
				return name
			}
		}
	}
	return "Android"
}

// deviceZone is the device's time zone ("" when unknown).
func deviceZone() string {
	out, err := exec.Command("/system/bin/getprop", "persist.sys.timezone").Output()
	if err != nil {
		return ""
	}
	return services.ParseZone(string(out))
}

func run() error {
	svc, err := process(application.Mobile.StoragePath())
	if err != nil {
		return err
	}
	ui := &shell{svc: svc}
	app := application.New(application.Options{
		Name:        "life-android",
		Description: "Life Suite",
		Services:    boundServices(svc, ui),
		Assets:      application.AssetOptions{Handler: assetHandler(svc)},
		// The activity is gone; the services stay for the next one and the
		// background job, but send no more events to this app.
		OnShutdown: func() {
			procEm.set(nil)
			svc.Foreground(false)
		},
	})
	procEm.set(app)
	ui.app = app
	ui.main = app.Window.NewWithOptions(application.WebviewWindowOptions{Name: "main", Title: "Life", URL: "/"})

	app.Event.OnApplicationEvent(events.Android.ActivityResumed, func(*application.ApplicationEvent) {
		svc.SetZone(deviceZone()) // a phone that travels
		svc.Foreground(true)
		// The app draws edge to edge (Android 15), so the keyboard no longer
		// resizes the page: "common:keyboard" gives its height to the
		// frontend, which keeps the editor's toolbar above it. Once only.
		application.Mobile.SetKeyboardWatch(true)
	})
	app.Event.OnApplicationEvent(events.Android.ActivityPaused, func(*application.ApplicationEvent) {
		svc.Foreground(false)
	})
	app.Event.OnApplicationEvent(events.Android.NetworkChanged, func(*application.ApplicationEvent) {
		svc.NetworkChanged()
	})
	return app.Run()
}
