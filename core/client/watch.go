package client

import (
	"context"
	"database/sql"
	"time"
)

// Watcher notices commits to the database made through other connections:
// another process (the CLI next to the desktop app), or another connection
// of this process's pool. It polls SQLite's PRAGMA data_version on one
// connection it holds, which changes whenever any other connection commits.
// The app refreshes what it shows and schedules a sync from it.
type Watcher struct {
	conn *sql.Conn
	last int64
}

// Watch opens a watcher. Close it before closing the client.
func (c *Client) Watch(ctx context.Context) (*Watcher, error) {
	conn, err := c.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	w := &Watcher{conn: conn}
	if w.last, err = w.version(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return w, nil
}

func (w *Watcher) version(ctx context.Context) (int64, error) {
	var v int64
	err := w.conn.QueryRowContext(ctx, `PRAGMA data_version`).Scan(&v)
	return v, err
}

// Changed reports whether anything was committed since the last call.
func (w *Watcher) Changed(ctx context.Context) (bool, error) {
	v, err := w.version(ctx)
	if err != nil {
		return false, err
	}
	changed := v != w.last
	w.last = v
	return changed, nil
}

// Run calls fn after each poll that found a change, until ctx ends.
func (w *Watcher) Run(ctx context.Context, every time.Duration, fn func()) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if ok, err := w.Changed(ctx); err == nil && ok {
				fn()
			}
		}
	}
}

// Close releases the connection.
func (w *Watcher) Close() error { return w.conn.Close() }
