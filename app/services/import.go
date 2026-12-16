package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	gosync "sync"

	"life/core/mdimport"
	"life/core/model"
)

// Importing a folder of Markdown files from the desktop app (decisions
// 0041, 0084): Preview reads the folder and says what would happen, Import
// writes, with progress events. The files become items of the type chosen
// ("" = notes).

// EventImportProgress carries ImportProgress while an import writes.
const EventImportProgress = "import:progress"

// ImportProgress is how far an import is.
type ImportProgress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// ImportService imports folders of Markdown notes.
type ImportService struct {
	a       *App
	mu      gosync.Mutex
	running bool
}

// ErrImportRunning: an import is already running.
var ErrImportRunning = errors.New("an import is already running")

// Preview reads dir and returns what importing it as items of type typ
// into the notebook would do, writing nothing.
func (s *ImportService) Preview(dir, notebook string, typ model.ItemType) (*mdimport.Report, error) {
	return s.run(dir, notebook, typ, true)
}

// Import imports dir as items of type typ into the notebook (created when
// missing). Files imported before are left alone.
func (s *ImportService) Import(dir, notebook string, typ model.ItemType) (*mdimport.Report, error) {
	return s.run(dir, notebook, typ, false)
}

func (s *ImportService) run(dir, notebook string, typ model.ItemType, dry bool) (*mdimport.Report, error) {
	if !s.a.opts.Platform.ImportFolder {
		return nil, ErrNotOnPlatform
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil, s.a.fail(ErrImportRunning, "import.err.running")
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()
	dir = expandHome(strings.TrimSpace(dir))
	opts := mdimport.Options{Dir: dir, Notebook: notebook, Type: typ, NotebookName: notebook, DryRun: dry, Loc: s.a.loc(),
		Now: s.a.opts.Now}
	if !dry {
		opts.Progress = func(done, total int) {
			s.a.emit.Emit(EventImportProgress, ImportProgress{Done: done, Total: total})
		}
	}
	rep, err := mdimport.Import(context.Background(), s.a.c.DB, s.a.c.Blobs, opts)
	if err != nil {
		return nil, err
	}
	if !dry && rep.Added > 0 {
		s.a.emit.Emit(EventDataChanged, nil)
		s.a.changed()
	}
	return rep, nil
}

// expandHome turns a leading "~" into the home folder, as a shell would.
func expandHome(dir string) string {
	if dir != "~" && !strings.HasPrefix(dir, "~/") {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return dir
	}
	return filepath.Join(home, dir[1:])
}
