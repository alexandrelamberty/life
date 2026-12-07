package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/render"
	"life/core/store"
	lsync "life/core/sync"
)

var errNotFound = store.ErrNotFound

type check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok | warn | fail | skip
	Detail string `json:"detail"`
}

func (e *env) doctorCommand() *cobra.Command {
	var reindex bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check the configuration, database, search index and editor",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			var checks []check
			add := func(name, status, detail string) { checks = append(checks, check{name, status, detail}) }

			cfg, err := e.loadConfig()
			if err != nil {
				add("config", "fail", err.Error())
				return e.reportChecks(checks)
			}
			if len(cfg.Warnings) > 0 {
				add("config", "warn", cfg.File+": "+strings.Join(cfg.Warnings, "; "))
			} else {
				add("config", "ok", cfg.File)
			}

			a, err := e.open(ctx)
			if err != nil {
				add("database", "fail", err.Error())
				return e.reportChecks(checks)
			}
			var integrity string
			if err := a.db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&integrity); err != nil || integrity != "ok" {
				add("database", "fail", fmt.Sprintf("%s: quick_check: %s %v", cfg.DBPath, integrity, err))
			} else {
				v, _ := a.db.SchemaVersion(ctx)
				add("database", "ok", fmt.Sprintf("%s (schema %d)", cfg.DBPath, v))
			}

			if reindex {
				if err := a.db.Reindex(ctx); err != nil {
					add("reindex", "fail", err.Error())
				} else {
					add("reindex", "ok", "search index and links rebuilt")
				}
			}
			s, err := a.db.CheckIndex(ctx)
			switch {
			case err != nil:
				add("search index", "fail", err.Error())
			case s.MissingSearch > 0 || s.SearchRows != s.Items+s.DavObjects || s.StaleLinks > 0:
				add("search index", "warn", fmt.Sprintf("%d items, %d calendar and contact objects, %d indexed, %d missing, %d stale links; run: life doctor --reindex",
					s.Items, s.DavObjects, s.SearchRows, s.MissingSearch, s.StaleLinks))
			default:
				add("search index", "ok", fmt.Sprintf("%d items and %d calendar and contact objects indexed, %d links", s.Items, s.DavObjects, s.Links))
			}

			editor := strings.Fields(cfg.Editor)
			if len(editor) == 0 {
				add("editor", "fail", "no editor configured")
			} else if path, err := exec.LookPath(strings.Trim(editor[0], `"'`)); err != nil {
				detail := fmt.Sprintf("%q not found in PATH", editor[0])
				if runtime.GOOS != "windows" {
					detail += " (it may still work as a shell command)"
				}
				add("editor", "warn", detail)
			} else {
				add("editor", "ok", cfg.Editor+" → "+path)
			}

			switch {
			case a.dav.ZoneName() == "":
				add("time zone", "warn", "no zone name found ($TZ, /etc/localtime, /etc/timezone): times you type are saved floating; set timezone in "+cfg.File)
			case cfg.Config.Timezone != "":
				add("time zone", "ok", a.dav.ZoneName()+" (config)")
			default:
				add("time zone", "ok", a.dav.ZoneName())
			}

			if ps, err := a.flow.Buffers.List(); err != nil {
				add("edit buffers", "warn", err.Error())
			} else if len(ps) > 0 {
				add("edit buffers", "warn", fmt.Sprintf("%d leftover edits; run: life recover", len(ps)))
			} else {
				add("edit buffers", "ok", "none left over")
			}

			if st, err := a.db.OutboxStats(ctx); err != nil {
				add("outbox", "fail", err.Error())
			} else if st.Rejected > 0 {
				add("outbox", "warn", fmt.Sprintf("%d changes waiting, %d rejected by the server; see: life sync status", st.Pending, st.Rejected))
			} else {
				add("outbox", "ok", fmt.Sprintf("%d changes waiting for sync", st.Pending))
			}
			e.checkAttachments(ctx, a, add)
			e.checkAttachmentRefs(ctx, a, add)
			e.checkServer(ctx, a, add)
			return e.reportChecks(checks)
		},
	}
	cmd.Flags().BoolVar(&reindex, "reindex", false, "rebuild the search index and links first")
	return cmd
}

// checkServer reports whether the paired server is reachable, accepts this
// device's token, and has a clock close to this machine's.
func (e *env) checkServer(ctx context.Context, a *app, add func(name, status, detail string)) {
	s, err := e.session(ctx, a)
	switch {
	case err != nil:
		add("server", "fail", err.Error())
		return
	case s == nil:
		add("server", "skip", "not logged in (life login <server-url>)")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	h, at, err := s.Transport.HealthAt(ctx)
	if err != nil {
		add("server", "fail", fmt.Sprintf("%s: %v", s.URL, err))
		return
	}
	add("server", "ok", fmt.Sprintf("%s (lifed %s, protocol %d–%d)", s.URL, h.Version, h.ProtocolMin, h.ProtocolMax))
	if !at.IsZero() {
		skew := time.Since(at).Round(time.Second)
		if skew < 0 {
			skew = -skew
		}
		if skew > time.Minute {
			add("clock", "warn", fmt.Sprintf("this clock differs from the server's by %s; timestamps will look odd (sync order does not use clocks)", skew))
		} else {
			add("clock", "ok", fmt.Sprintf("within %s of the server", max(skew, time.Second)))
		}
	}
	cursor, _ := a.db.SyncState(ctx, store.StateCursor)
	var since int64
	fmt.Sscan(cursor, &since)
	if _, err := s.Transport.Pull(ctx, since, 1); errors.Is(err, lsync.ErrUnauthorized) {
		add("device token", "fail", err.Error())
	} else if err != nil && !errors.Is(err, lsync.ErrGone) {
		add("device token", "warn", err.Error())
	} else {
		add("device token", "ok", "accepted")
	}
}

var errChecksFailed = errors.New("some checks failed")

func (e *env) reportChecks(checks []check) error {
	failed := false
	for _, c := range checks {
		failed = failed || c.Status == "fail"
	}
	if e.format == "json" {
		if err := writeJSON(e.stdout, checks); err != nil {
			return err
		}
	} else {
		tb := e.newTable("CHECK", "STATUS", "DETAIL")
		for _, c := range checks {
			tb.row(c.Name, c.Status, c.Detail)
		}
		tb.flush()
	}
	if failed {
		return errChecksFailed
	}
	return nil
}

// checkAttachments counts the attachments, the files on this device, and
// attachments whose item is gone (deleting an item keeps them, decision 0032).
func (e *env) checkAttachments(ctx context.Context, a *app, add func(name, status, detail string)) {
	all, err := a.db.Attachments(ctx)
	if err != nil {
		add("attachments", "fail", err.Error())
		return
	}
	here := 0
	for _, att := range all {
		if ok, _ := a.c.Blobs.Has(att.SHA256); ok {
			here++
		}
	}
	orphans, err := a.db.OrphanAttachments(ctx)
	if err != nil {
		add("attachments", "fail", err.Error())
		return
	}
	detail := fmt.Sprintf("%d attachments, %d of their files on this device (%s)", len(all), here, a.c.Blobs.Dir())
	if len(orphans) > 0 {
		ids := make([]string, 0, len(orphans))
		for _, o := range orphans {
			ids = append(ids, shortID(o.ID))
		}
		add("attachments", "warn", fmt.Sprintf("%s; %d belong to deleted items: %s (life attachment rm <id>)", detail, len(orphans), strings.Join(ids, ", ")))
		return
	}
	add("attachments", "ok", detail)
}

// checkAttachmentRefs finds items whose body names an attachment that does
// not exist (deleted, while a shortcode or link to it stayed): the note
// shows "Missing attachment" there.
func (e *env) checkAttachmentRefs(ctx context.Context, a *app, add func(name, status, detail string)) {
	all, err := a.db.Attachments(ctx)
	if err != nil {
		add("attachment refs", "fail", err.Error())
		return
	}
	items, err := a.db.Items(ctx, store.ItemFilter{Archived: store.ArchivedInclude})
	if err != nil {
		add("attachment refs", "fail", err.Error())
		return
	}
	exists := make(map[string]bool, len(all))
	for _, att := range all {
		exists[att.ID] = true
	}
	r := render.New()
	var broken []string
	for _, it := range items {
		if !strings.Contains(it.Body, render.AttachmentScheme) && !strings.Contains(it.Body, "{{<") {
			continue // no reference: skip the parse
		}
		var missing []string
		for _, id := range r.AttachmentRefs(it.Body) {
			if !exists[id] {
				missing = append(missing, shortID(id))
			}
		}
		if len(missing) > 0 {
			broken = append(broken, fmt.Sprintf("%s %s %q (%s)", it.Type, shortID(it.ID), it.DisplayTitle(), strings.Join(missing, ", ")))
		}
	}
	if len(broken) == 0 {
		add("attachment refs", "ok", "every attachment the items name exists")
		return
	}
	const shown = 5
	list := strings.Join(broken[:min(len(broken), shown)], "; ")
	if len(broken) > shown {
		list += fmt.Sprintf("; and %d more", len(broken)-shown)
	}
	what := fmt.Sprintf("%d items name attachments", len(broken))
	if len(broken) == 1 {
		what = "1 item names attachments"
	}
	add("attachment refs", "warn", what+" that no longer exist: "+list+" (edit the item to remove the reference)")
}
