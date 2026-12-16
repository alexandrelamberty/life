package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportFolder(t *testing.T) {
	e := newEnv(t)
	a, rec := newApp(t, e, nil)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "linux"), 0o755)
	os.WriteFile(filepath.Join(dir, "linux", "README.md"), []byte("---\ntitle: Linux\ncategory: Systems/Linux\n---\nText\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "vim.md"), []byte("# Vim\n\nSee [Linux](linux/README.md).\n"), 0o644)

	rep, err := a.Import.Preview(dir, "notes", "")
	if err != nil || rep.Added != 2 || rep.Links != 1 {
		t.Fatalf("preview: %+v, %v", rep, err)
	}
	if rec.count(EventImportProgress) != 0 {
		t.Error("progress during a preview")
	}
	rep, err = a.Import.Import(dir, "notes", "")
	if err != nil || rep.Added != 2 {
		t.Fatalf("import: %+v, %v", rep, err)
	}
	if rec.count(EventImportProgress) != 2 || rec.count(EventDataChanged) == 0 {
		t.Errorf("events: %v", rec.names())
	}
	list, err := a.Items.List(ItemFilter{Type: "note", Category: "systems"})
	if err != nil || len(list) != 1 || list[0].Category != "Systems / Linux" || list[0].Notebook != "notes" {
		t.Fatalf("list by category: %+v, %v", list, err)
	}
	cats, _ := a.Items.Categories("note")
	if len(cats) != 1 || cats[0].Name != "Systems / Linux" || cats[0].Count != 1 {
		t.Errorf("categories: %+v", cats)
	}
	// Each type lists its own; ideas have none (decision 0080).
	if got, err := a.Items.Categories("project"); err != nil || len(got) != 0 {
		t.Errorf("project categories: %+v %v", got, err)
	}
	if all, err := a.Items.Categories(""); err != nil || len(all) != 1 {
		t.Errorf("every category: %+v %v", all, err)
	}
	if _, err := a.Items.Categories("idea"); err == nil {
		t.Error("idea categories listed")
	}

	phone, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = Platform{Name: "android"} })
	if _, err := phone.Import.Preview(dir, "notes", ""); err != ErrNotOnPlatform {
		t.Errorf("android: %v", err)
	}
}

// The files become items of the type chosen (decision 0084).
func TestImportFolderAsType(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "home", "garden"), 0o755)
	os.MkdirAll(filepath.Join(dir, "work"), 0o755)
	os.WriteFile(filepath.Join(dir, "home", "garden", "pond.md"), []byte("# Pond\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "work", "desk.md"), []byte("# Desk\n"), 0o644)
	rep, err := a.Import.Import(dir, "notes", "idea")
	if err != nil || rep.Added != 2 || rep.Type != "idea" {
		t.Fatalf("import: %+v, %v", rep, err)
	}
	list, err := a.Items.List(ItemFilter{Type: "idea", Tags: []string{"home/garden"}})
	if err != nil || len(list) != 1 || list[0].Title != "Pond" {
		t.Fatalf("ideas: %+v, %v", list, err)
	}
	if _, err := a.Import.Preview(dir, "notes", "board"); err == nil {
		t.Error("unknown type accepted")
	}
}
