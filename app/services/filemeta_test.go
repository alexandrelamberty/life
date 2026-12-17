package services

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"life/core/client"
)

func TestFileStatus(t *testing.T) {
	app, disk := filesApp(t, nil)
	st := must[*ShareStatus](t)(app.Files.Status("disk"))
	if !st.Online || !st.HasUsage || st.Total <= 0 || st.Used > st.Total {
		t.Errorf("status %+v", st)
	}
	// The folder is gone: offline, not an error.
	os.RemoveAll(disk)
	app.Files.forget("disk")
	st = must[*ShareStatus](t)(app.Files.Status("disk"))
	if st.Online || st.Error == "" {
		t.Errorf("gone %+v", st)
	}
	if _, err := app.Files.Status("nope"); err == nil {
		t.Error("status of a missing share")
	}
}

func TestFileTagsLinksAndPins(t *testing.T) {
	app, disk := filesApp(t, nil)
	os.MkdirAll(filepath.Join(disk, "admin", "insurance", "2024"), 0o755)
	os.WriteFile(filepath.Join(disk, "admin", "insurance", "policy.pdf"), []byte("%PDF"), 0o644)
	os.WriteFile(filepath.Join(disk, "admin", "insurance", "2024", "a.txt"), []byte("a"), 0o644)
	note := must[*Item](t)(app.Items.Create(NewItem{Type: "note", Title: "Home insurance"}))

	info := must[*FileInfo](t)(app.Files.SetTags("disk", "admin/insurance/policy.pdf", []string{"#Insurance", "house"}))
	if !reflect.DeepEqual(info.Tags, []string{"insurance", "house"}) || len(info.Links) != 0 {
		t.Errorf("tags %+v", info)
	}
	if n := must[int](t)(app.Files.Link("disk", []string{"admin/insurance/policy.pdf", "admin/insurance/2024/a.txt"}, note.ID)); n != 2 {
		t.Errorf("linked %d", n)
	}
	if _, err := app.Files.Link("disk", []string{"admin/insurance/policy.pdf"}, "01J00000000000000000000000"); err == nil {
		t.Error("linked to a missing item")
	}
	info = must[*FileInfo](t)(app.Files.Info("disk", "admin/insurance/policy.pdf"))
	if len(info.Links) != 1 || info.Links[0].ID != note.ID || info.Links[0].Kind != "note" || info.Links[0].Title != "Home insurance" {
		t.Errorf("links %+v", info.Links)
	}

	// The listing carries tags and the number of links.
	l := must[*FileListing](t)(app.Files.List("disk", "admin/insurance"))
	for _, e := range l.Entries {
		if e.Name == "policy.pdf" && (len(e.Tags) != 2 || e.Links != 1) {
			t.Errorf("listed %+v", e)
		}
	}
	// Folder counts.
	if c := must[[]FolderCount](t)(app.Files.Counts("disk", "admin/insurance")); !reflect.DeepEqual(c, []FolderCount{{Path: "admin/insurance/2024", Count: 1}}) {
		t.Errorf("counts %+v", c)
	}

	// Download of several: into a folder, numbered names, folders skipped.
	out := t.TempDir()
	os.WriteFile(filepath.Join(out, "policy.pdf"), []byte("old"), 0o644)
	if n := must[int](t)(app.Files.SaveInto("disk", []string{"admin/insurance/policy.pdf", "admin/insurance/2024"}, out)); n != 1 {
		t.Errorf("saved %d", n)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "policy (2).pdf")); string(b) != "%PDF" {
		t.Errorf("saved copy %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "policy.pdf")); string(b) != "old" {
		t.Errorf("replaced %q", b)
	}

	// Pins, then renaming the folder carries tags, links and pins along.
	must[[]client.PinnedFolder](t)(app.Files.SetPinnedFolders([]client.PinnedFolder{{Share: "disk", Path: "admin/insurance"}}))
	must[*FileEntry](t)(app.Files.Rename("disk", "admin/insurance", "cover"))
	info = must[*FileInfo](t)(app.Files.Info("disk", "admin/cover/policy.pdf"))
	if len(info.Tags) != 2 || len(info.Links) != 1 {
		t.Errorf("after rename %+v", info)
	}
	if p := must[[]client.PinnedFolder](t)(app.Files.PinnedFolders()); !reflect.DeepEqual(p, []client.PinnedFolder{{Share: "disk", Path: "admin/cover"}}) {
		t.Errorf("pins after rename %+v", p)
	}
	// Moved, then deleted.
	must[*MoveResult](t)(app.Files.Move("disk", []string{"admin/cover/policy.pdf"}, "admin"))
	if info = must[*FileInfo](t)(app.Files.Info("disk", "admin/policy.pdf")); len(info.Tags) != 2 {
		t.Errorf("after move %+v", info)
	}
	info = must[*FileInfo](t)(app.Files.Unlink("disk", "admin/policy.pdf", note.ID))
	if len(info.Links) != 0 || len(info.Tags) != 2 {
		t.Errorf("after unlink %+v", info)
	}
	if err := app.Files.Remove("disk", "admin"); err != nil {
		t.Fatal(err)
	}
	if info = must[*FileInfo](t)(app.Files.Info("disk", "admin/policy.pdf")); len(info.Tags) != 0 {
		t.Errorf("after delete %+v", info)
	}
	if p := must[[]client.PinnedFolder](t)(app.Files.PinnedFolders()); len(p) != 0 {
		t.Errorf("pins after delete %+v", p)
	}
}
