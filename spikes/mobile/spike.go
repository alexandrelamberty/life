// Package mobilespike is the Go half of the M2 mobile spike (section 12,
// "Mobile specifics"): what a Wails v3 app must be able to do on Android
// before M6 builds on it. It opens the local SQLite database
// (pure Go, D10) in the app's private storage and runs one sync cycle
// against lifed. The Wails service in README.md wraps Run; everything here
// also runs in a normal test, so only the platform glue is left to the
// device run.
package mobilespike

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"life/core/store"
	lsync "life/core/sync"
)

// Result is what the spike screen shows.
type Result struct {
	DBPath     string        `json:"db_path"`
	OpenTime   time.Duration `json:"open_time"`
	SyncTime   time.Duration `json:"sync_time"`
	Pulled     int           `json:"pulled"`
	Pushed     int           `json:"pushed"`
	Items      int           `json:"items"`
	SchemaVer  int           `json:"schema_version"`
	ServerInfo string        `json:"server"`
}

func (r Result) String() string {
	return fmt.Sprintf("db %s (schema %d) opened in %s; sync in %s: %d received, %d sent; %d items; server %s",
		r.DBPath, r.SchemaVer, r.OpenTime.Round(time.Millisecond), r.SyncTime.Round(time.Millisecond),
		r.Pulled, r.Pushed, r.Items, r.ServerInfo)
}

// Run opens (creating if needed) dataDir/life.db and syncs once with the
// server. client may be nil (http.DefaultClient).
func Run(ctx context.Context, dataDir, serverURL, token string, client *http.Client) (Result, error) {
	var r Result
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return r, err
	}
	r.DBPath = filepath.Join(dataDir, "life.db")
	start := time.Now()
	db, err := store.Open(ctx, r.DBPath, store.RoleClient)
	if err != nil {
		return r, fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	r.OpenTime = time.Since(start)
	if r.SchemaVer, err = db.SchemaVersion(ctx); err != nil {
		return r, err
	}

	tr := &lsync.HTTP{BaseURL: serverURL, Token: token, Client: client}
	h, err := tr.Health(ctx)
	if err != nil {
		return r, fmt.Errorf("health: %w", err)
	}
	r.ServerInfo = fmt.Sprintf("lifed %s, epoch %s", h.Version, h.Epoch)

	start = time.Now()
	rep, err := (&lsync.Engine{DB: db, T: tr, DeviceName: "mobile-spike"}).Sync(ctx, false)
	r.SyncTime = time.Since(start)
	if err != nil {
		return r, fmt.Errorf("sync: %w", err)
	}
	r.Pulled, r.Pushed = rep.Pulled, rep.Pushed
	its, err := db.Items(ctx, store.ItemFilter{Archived: store.ArchivedInclude})
	if err != nil {
		return r, err
	}
	r.Items = len(its)
	return r, nil
}
