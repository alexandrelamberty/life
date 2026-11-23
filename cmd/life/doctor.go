package main

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"life/core/store"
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
			case s.MissingSearch > 0 || s.SearchRows != s.Items || s.StaleLinks > 0:
				add("search index", "warn", fmt.Sprintf("%d items, %d indexed, %d missing, %d stale links; run: life doctor --reindex",
					s.Items, s.SearchRows, s.MissingSearch, s.StaleLinks))
			default:
				add("search index", "ok", fmt.Sprintf("%d items indexed, %d links", s.Items, s.Links))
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

			if ps, err := a.flow.Buffers.List(); err != nil {
				add("edit buffers", "warn", err.Error())
			} else if len(ps) > 0 {
				add("edit buffers", "warn", fmt.Sprintf("%d leftover edits; run: life recover", len(ps)))
			} else {
				add("edit buffers", "ok", "none left over")
			}

			ob, err := a.db.Outbox(ctx)
			if err == nil {
				add("outbox", "ok", fmt.Sprintf("%d changes waiting for sync (sync arrives in M2)", len(ob)))
			}
			add("server", "skip", "sync arrives in M2")
			return e.reportChecks(checks)
		},
	}
	cmd.Flags().BoolVar(&reindex, "reindex", false, "rebuild the search index and links first")
	return cmd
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
