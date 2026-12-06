package client

import (
	"context"
	"path/filepath"
	gosync "sync"
	"sync/atomic"
	"testing"
	"time"

	"life/core/model"
)

// Two clients on one database file stand for the CLI and the desktop app:
// separate connection pools, as two processes have.
func TestWatcherSeesOtherClient(t *testing.T) {
	dir := t.TempDir()
	app := open(t, dir)
	cli := open(t, dir)
	if app.Cfg.DBPath != cli.Cfg.DBPath || filepath.Base(app.Cfg.DBPath) != "life.db" {
		t.Fatal("not one database")
	}
	w, err := app.Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if ok, err := w.Changed(ctx); ok || err != nil {
		t.Fatalf("change before any write: %v %v", ok, err)
	}
	it, _ := cli.Items.NewItem(model.TypeMemo)
	it.Title = "from the CLI"
	if err := cli.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	if ok, _ := w.Changed(ctx); !ok {
		t.Error("CLI write not seen")
	}
	if ok, _ := w.Changed(ctx); ok {
		t.Error("one write reported twice")
	}
	// The app's own writes go through other connections of its pool.
	it2, _ := app.Items.NewItem(model.TypeMemo)
	it2.Title = "from the app"
	if err := app.Items.Save(ctx, it2, ""); err != nil {
		t.Fatal(err)
	}
	if ok, _ := w.Changed(ctx); !ok {
		t.Error("app write not seen")
	}
	if got, err := app.Items.Get(ctx, it.ID); err != nil || got.Title != "from the CLI" {
		t.Errorf("app reads %+v %v", got, err)
	}
}

func TestWatcherRun(t *testing.T) {
	dir := t.TempDir()
	app, cli := open(t, dir), open(t, dir)
	w, err := app.Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var calls atomic.Int32
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { w.Run(rctx, 5*time.Millisecond, func() { calls.Add(1) }); close(done) }()
	it, _ := cli.Items.NewItem(model.TypeMemo)
	it.Title = "x"
	cli.Items.Save(ctx, it, "")
	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if calls.Load() == 0 {
		t.Error("Run never reported the write")
	}
}

// Both clients write at the same time: WAL and the busy timeout make that
// safe, and every write lands with its outbox row.
func TestConcurrentWriters(t *testing.T) {
	dir := t.TempDir()
	clients := []*Client{open(t, dir), open(t, dir)}
	const n = 40
	var wg gosync.WaitGroup
	errs := make(chan error, 2*n)
	for _, c := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range n {
				it, _ := c.Items.NewItem(model.TypeMemo)
				it.Title = "memo"
				if err := c.Items.Save(ctx, it, ""); err != nil {
					errs <- err
					return
				}
				if i%5 == 0 {
					it.Body = "edited"
					if err := c.Items.Save(ctx, it, ""); err != nil {
						errs <- err
						return
					}
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	var items, outbox int
	clients[0].DB.QueryRowContext(ctx, `SELECT count(*) FROM items`).Scan(&items)
	clients[1].DB.QueryRowContext(ctx, `SELECT count(*) FROM outbox`).Scan(&outbox)
	// One outbox row per item (edits collapse into it) plus the inbox
	// notebook, created once although both clients needed it.
	if items != 2*n || outbox != 2*n+1 {
		t.Errorf("items %d, outbox rows %d; want %d and %d", items, outbox, 2*n, 2*n+1)
	}
}
