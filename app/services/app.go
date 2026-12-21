// Package services is the Go side of the desktop and Android apps (section
// 12): the services the Wails frontend calls, as plain Go. It wraps core and
// adds no business logic; it does not import Wails, so it builds without cgo
// and its tests run with `go test ./...`. The Wails program in app/wails
// registers these services and forwards events (decision 0029).
//
// Values cross to the frontend as JSON: times are RFC 3339 strings in the
// local zone, dates are YYYY-MM-DD, and type-specific item fields are a list
// of named fields, so the generated TypeScript stays simple.
package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	gosync "sync"
	"time"

	"life/core/client"
	"life/core/config"
	"life/core/model"
	"life/core/render"
	"life/core/shares"
	"life/internal/buildinfo"
)

// Events sent to the frontend.
const (
	EventSyncStarted  = "sync:started"  // no data
	EventSyncFinished = "sync:finished" // SyncResult
	EventSyncConflict = "sync:conflict" // int: open conflicts after a sync that found new ones
	EventDataChanged  = "data:changed"  // no data: something was written (here or by another process)
)

// Emitter sends events to the frontend. The Wails program implements it.
type Emitter interface {
	Emit(name string, data any)
}

// notifyTap passes the app's events on, and lets the notifications follow
// them: a change makes the notifier look again, a sync result or new
// conflicts may be told (decision 0092).
type notifyTap struct {
	a    *App
	next Emitter
}

func (t notifyTap) Emit(name string, data any) {
	t.next.Emit(name, data)
	if t.a.Notify == nil {
		return
	}
	switch name {
	case EventDataChanged:
		t.a.Notify.poke()
	case EventSyncFinished:
		if res, ok := data.(SyncResult); ok {
			t.a.Notify.syncFinished(res)
		}
	case EventSyncConflict:
		if n, ok := data.(int); ok {
			t.a.Notify.syncConflicts(n)
		}
	}
}

// NotificationsReady tells the app that Options.Poster can post: the
// notifications start (decision 0092). Until then nothing is sent.
func (a *App) NotificationsReady() { a.Notify.once.Do(func() { close(a.Notify.ready) }) }

// NotificationAction handles a notification's button (decision 0092): the
// program passes it what was clicked, and open to show a page.
func (a *App) NotificationAction(id, action string, open func(route string)) error {
	return a.Notify.action(id, action, open)
}

type nopEmitter struct{}

func (nopEmitter) Emit(string, any) {}

// Options configure the app.
type Options struct {
	Config  config.Options // locate config.toml and the database
	Program string         // names the app in edit buffers; "" = "life-desktop"
	Emitter Emitter        // nil = events are dropped
	Auth    client.Auth    // token store and HTTP client; zero = OS keyring
	Now     func() time.Time
	// Schedule overrides the sync timings (tests); zero = DefaultSchedule.
	Schedule Schedule
	// Poll is how often the database is checked for writes by other
	// processes; 0 = 1 s.
	Poll time.Duration
	// OpenFile opens a file in its default program (attachments); nil =
	// xdg-open, open or the Windows shell.
	OpenFile func(path string) error
	// Zone is the device's time zone when Go cannot find it (Android,
	// decision 0034); "" = the system's.
	Zone string
	// Platform says what the app can do here; zero = DesktopPlatform.
	Platform Platform
	// DeviceName names this device when pairing without a name; "" = the
	// host name (on Android that is "localhost", so the app passes the
	// phone's model).
	DeviceName string
	// LogStderr writes the log (app.log, decision 0067) to stderr as well.
	LogStderr bool
	// Secrets keeps network share passwords (decision 0075); nil = the OS
	// keyring.
	Secrets shares.Secrets
	// Poster shows notifications (decision 0092); nil = none on this device.
	Poster Poster
	// SpellDirs are where the system's Hunspell dictionaries are (tests);
	// nil = SystemDictionaryDirs on Linux.
	SpellDirs []string
}

// App owns the client and every service.
type App struct {
	c      *client.Client
	opts   Options
	render *render.Renderer
	emit   Emitter
	auth   client.Auth

	Items     *ItemService
	Calendar  *CalendarService
	Tasks     *TaskService
	Journal   *JournalService
	Contacts  *ContactService
	Search    *SearchService
	Sync      *SyncService
	Conflicts *ConflictService
	Settings  *SettingsService
	// Collections manages notebooks, calendars, address books and defaults.
	Collections *CollectionService
	// Run runs code blocks (decision 0039), on the desktop.
	Run *RunService
	// Import imports folders of Markdown notes (decision 0041), on the desktop.
	Import *ImportService
	// Site builds the website of published items (decision 0042), on the desktop.
	Site *SiteService
	// Logs shows the app's log (decision 0067).
	Logs *LogService
	// Devices: the server's devices and QR pairing (decisions 0070, 0071).
	Devices *DeviceService
	// Server: the server's backups, for an admin device (decision 0073).
	Server *ServerService
	// Backup: this device's own backups (decision 0074).
	Backup *BackupService
	// Shares: network shares (decision 0075).
	Shares *ShareService
	// Files: the Files screen, over the shares (decision 0076).
	Files *FileService
	// Notify: reminders and sync problems as notifications (decision 0092).
	Notify *NotifyService
	// Spell serves the editor's dictionaries and your words (decision 0094).
	Spell *SpellService
	// Apps: the desktop's applications in the palette (decision 0096).
	Apps *AppsService
	// Bookmarks: adding, importing and exporting bookmarks, and their
	// sites' icons (decision 0114).
	Bookmarks *BookmarkService
	// Feeds: the feeds' entries to read, and their state (decision 0117).
	Feeds *FeedService

	log     *slog.Logger
	logFile *logFile

	mu      gosync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	watcher *client.Watcher

	cfgMu    gosync.Mutex // config.toml: writing it, reading it again
	cfgState configState
}

// New loads the configuration and opens the database.
func New(ctx context.Context, o Options) (*App, error) {
	cfg, err := config.Load(o.Config)
	if err != nil {
		return nil, err
	}
	if o.Program == "" {
		o.Program = "life-desktop"
	}
	if o.Emitter == nil {
		o.Emitter = nopEmitter{}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Poll == 0 {
		o.Poll = time.Second
	}
	if o.Platform == (Platform{}) {
		o.Platform = DesktopPlatform
	}
	if o.Schedule == (Schedule{}) {
		o.Schedule = DefaultSchedule
	}
	c, err := client.Open(ctx, cfg, client.Options{
		Program: o.Program,
		Now:     func() model.Timestamp { return model.Timestamp{Time: o.Now().UTC()} },
		Stdin:   nil, Stdout: os.Stderr, Stderr: os.Stderr,
		Zone: o.Zone,
	})
	if err != nil {
		return nil, err
	}
	c.Flow.Editor = cfg.AppEditor
	if o.Secrets != nil {
		c.Secrets = o.Secrets
	}
	a := &App{c: c, opts: o, render: render.New(), auth: o.Auth}
	a.emit = notifyTap{a: a, next: o.Emitter}
	a.logFile = &logFile{path: filepath.Join(cfg.Paths.StateDir, LogFileName), max: LogMaxBytes}
	var w io.Writer = a.logFile
	if o.LogStderr {
		w = io.MultiWriter(a.logFile, os.Stderr)
	}
	a.log = slog.New(newLineHandler(w, slog.LevelInfo))
	a.noteConfig()
	a.Items = &ItemService{a: a}
	a.Calendar = &CalendarService{a: a}
	a.Tasks = &TaskService{a: a}
	a.Journal = &JournalService{a: a}
	a.Contacts = &ContactService{a: a}
	a.Search = &SearchService{a: a}
	a.Sync = newSyncService(a)
	a.Conflicts = &ConflictService{a: a}
	a.Settings = &SettingsService{a: a}
	a.Collections = &CollectionService{a: a}
	a.Run = newRunService(a)
	a.Import = &ImportService{a: a}
	a.Site = &SiteService{a: a}
	a.Logs = &LogService{a: a}
	a.Devices = &DeviceService{a: a}
	a.Server = &ServerService{a: a}
	a.Backup = &BackupService{a: a}
	a.Shares = &ShareService{a: a}
	a.Files = &FileService{a: a}
	a.Notify = newNotifyService(a)
	a.Spell = &SpellService{a: a}
	a.Apps = newAppsService(a)
	a.Bookmarks = newBookmarkService(a)
	a.Bookmarks.checks = newLinkChecker(a)
	a.Feeds = &FeedService{a: a}
	if q, ok := o.Poster.(*queuePoster); ok {
		q.a = a
	}
	a.log.Info("opened", "program", o.Program, "version", Version())
	return a, nil
}

// Logger is the app's log (app.log in the state directory, decision 0067).
// The program makes it slog's default, so the log package writes there too.
func (a *App) Logger() *slog.Logger { return a.log }

// Services lists what the Wails program registers.
func (a *App) Services() []any {
	return []any{a.Items, a.Calendar, a.Tasks, a.Journal, a.Contacts, a.Search, a.Sync, a.Conflicts, a.Settings}
}

// Client is the opened client, for the Wails program (assets, capture).
func (a *App) Client() *client.Client { return a.c }

// Start begins the background work: watching the database for writes by
// other processes, syncing on start, after changes and periodically
// (section 8, "When clients sync"), and the daily backup (decision 0074).
func (a *App) Start(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		return errors.New("services: already started")
	}
	w, err := a.c.Watch(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	a.watcher, a.cancel, a.done = w, cancel, make(chan struct{})
	go func() {
		defer close(a.done)
		bdone, ndone, ldone := make(chan struct{}), make(chan struct{}), make(chan struct{})
		go func() {
			defer close(ldone)
			if a.opts.Platform.LinkChecks {
				a.Bookmarks.checks.run(ctx)
			}
		}()
		go func() {
			defer close(bdone)
			a.Backup.run(ctx)
		}()
		go func() {
			defer close(ndone)
			a.Notify.run(ctx)
		}()
		a.Sync.run(ctx, w)
		<-bdone
		<-ndone
		<-ldone
	}()
	return nil
}

// Close stops the background work and closes the database.
func (a *App) Close() error {
	a.Run.stopAll()
	a.Site.StopServe()
	a.Files.closeAll()
	a.mu.Lock()
	cancel, done, w := a.cancel, a.done, a.watcher
	a.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
		w.Close()
	}
	err := a.c.Close()
	a.logFile.Close()
	return err
}

// Foreground tells the app it came back to the screen (true) or left it
// (false). The Android program calls it on the activity's resume and pause:
// resume syncs at once; while paused only a waiting change is synced and
// the database is not polled (decision 0034).
func (a *App) Foreground(on bool) { a.Sync.foreground(on) }

// NetworkChanged tells the app the device's network changed: after a failed
// sync, it tries again at once.
func (a *App) NetworkChanged() { a.Sync.network() }

// SetZone changes the time zone to the device's new one (a phone that
// travels) unless config.toml names the zone. When it changes, the screens
// refresh.
func (a *App) SetZone(name string) error {
	changed, err := a.c.SetZone(name)
	if changed {
		a.emit.Emit(EventDataChanged, nil)
	}
	return err
}

// changed is called after every write through a service: the frontend
// refreshes and the scheduler plans a sync. Writes by other processes reach
// the same place through the watcher.
func (a *App) changed() {
	a.Sync.localChange()
}

func (a *App) loc() *time.Location { return a.c.Location() }

// ts formats a timestamp for the frontend.
func (a *App) ts(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(a.loc()).Format(time.RFC3339)
}

func (a *App) tsPtr(t *model.Timestamp) string {
	if t == nil {
		return ""
	}
	return a.ts(t.Time)
}

// parseDay reads a YYYY-MM-DD date as the start of that day, local time.
func (a *App) parseDay(s string) (time.Time, error) {
	d, err := time.ParseInLocation("2006-01-02", s, a.loc())
	if err != nil {
		return time.Time{}, &model.ValidationError{Field: "date", Msg: fmt.Sprintf("%q: want YYYY-MM-DD", s)}
	}
	return d, nil
}

// day is the user's current day, as a website status reads it.
func (a *App) day() model.Date { return model.DateOf(a.today()) }

func (a *App) today() time.Time {
	y, m, d := a.opts.Now().In(a.loc()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, a.loc())
}

// notPaired reports the "not logged in" error.
func notPaired(err error) bool { return errors.Is(err, client.ErrNotLoggedIn) }

// Version is the build's version string (as `life version`).
func Version() string { return buildinfo.String() }
