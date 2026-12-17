package client

import (
	"reflect"
	"testing"

	"life/core/model"
	"life/core/shares"
)

func TestMovedPath(t *testing.T) {
	for _, c := range []struct {
		p, from, to, want string
		ok                bool
	}{
		{"a/b", "a/b", "c", "c", true},
		{"a/b/x.pdf", "a/b", "c/d", "c/d/x.pdf", true},
		{"a/bc", "a/b", "c", "", false},
		{"a", "a/b", "c", "", false},
		{"a/b/x", "a/b", "", "", true},
		{"a/b", "", "c", "", false},
	} {
		got, ok := movedPath(c.p, c.from, c.to)
		if got != c.want || ok != c.ok {
			t.Errorf("movedPath(%q, %q, %q) = %q, %v", c.p, c.from, c.to, got, ok)
		}
	}
}

func TestMovePins(t *testing.T) {
	pins := []PinnedFolder{{"nas", "admin/insurance"}, {"nas", "admin/insurance/2024"}, {"nas", "taxes"}, {"disk", "admin/insurance"}}
	for _, c := range []struct {
		name, from, to string
		want           []PinnedFolder
	}{
		{"rename", "admin/insurance", "admin/cover", []PinnedFolder{{"nas", "admin/cover"}, {"nas", "admin/cover/2024"}, {"nas", "taxes"}, {"disk", "admin/insurance"}}},
		{"delete", "admin/insurance", "", []PinnedFolder{{"nas", "taxes"}, {"disk", "admin/insurance"}}},
		{"onto another pin", "admin/insurance/2024", "taxes", []PinnedFolder{{"nas", "admin/insurance"}, {"nas", "taxes"}, {"disk", "admin/insurance"}}},
		{"unrelated", "photos", "pics", pins},
	} {
		if got := movePins(pins, "nas", c.from, c.to); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestFileMeta(t *testing.T) {
	c := open(t, t.TempDir())
	c.Secrets = shares.Memory{}
	disk := t.TempDir()
	if _, err := c.SaveShare(ctx, shares.Share{Name: "nas", URL: disk}, "", false); err != nil {
		t.Fatal(err)
	}
	note := model.Ref{ItemID: model.NewID()}
	task := model.Ref{Kind: model.KindCalendar, Slug: "personal", UID: "t1"}

	m, err := c.SetFileMeta(ctx, "nas", "admin/insurance/policy.pdf", FileMeta{Tags: []string{"#Insurance", "house", "insurance"}, Links: []model.Ref{note, task, note}})
	if err != nil {
		t.Fatal(err)
	}
	if want := (FileMeta{Tags: []string{"insurance", "house"}, Links: []model.Ref{note, task}}); !reflect.DeepEqual(m, want) {
		t.Errorf("kept %+v", m)
	}
	if _, err := c.SetFileMeta(ctx, "nas", "x", FileMeta{Tags: []string{"two words"}}); err == nil {
		t.Error("bad tag kept")
	}
	if _, err := c.SetFileMeta(ctx, "nope", "x", FileMeta{Tags: []string{"a"}}); err == nil {
		t.Error("meta on a missing share")
	}
	if _, err := c.SetFileMeta(ctx, "nas", "../x", FileMeta{Tags: []string{"a"}}); err == nil {
		t.Error("meta on ..")
	}
	c.SetFileMeta(ctx, "nas", "admin/insurance2/other.pdf", FileMeta{Tags: []string{"other"}})

	// Pins: cleaned, repeats dropped, only this device's shares.
	pins, err := c.SetPinnedFolders(ctx, []PinnedFolder{{"nas", "/admin/insurance/"}, {"nas", "admin/insurance"}, {"nas", ""}})
	if err != nil || !reflect.DeepEqual(pins, []PinnedFolder{{"nas", "admin/insurance"}, {"nas", ""}}) {
		t.Fatalf("pins %+v %v", pins, err)
	}
	if _, err := c.SetPinnedFolders(ctx, []PinnedFolder{{"gone", ""}}); err == nil {
		t.Error("pin on a missing share")
	}

	// The folder is renamed: the file's meta and the pin follow it, the
	// sibling whose name starts the same stays.
	if err := c.MoveFileMeta(ctx, "nas", "admin/insurance", "admin/cover"); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.FileMeta(ctx, "nas", "admin/cover/policy.pdf"); len(got.Tags) != 2 {
		t.Errorf("moved meta %+v", got)
	}
	if got, _ := c.FileMeta(ctx, "nas", "admin/insurance/policy.pdf"); !got.Empty() {
		t.Errorf("old meta left %+v", got)
	}
	if got, _ := c.FileMeta(ctx, "nas", "admin/insurance2/other.pdf"); len(got.Tags) != 1 {
		t.Errorf("sibling lost %+v", got)
	}
	if got, _ := c.PinnedFolders(ctx); !reflect.DeepEqual(got, []PinnedFolder{{"nas", "admin/cover"}, {"nas", ""}}) {
		t.Errorf("pins after move %+v", got)
	}
	all, _ := c.FileMetas(ctx, "nas")
	if len(all) != 2 {
		t.Errorf("metas %+v", all)
	}

	// Deleted: gone with its pin.
	if err := c.DropFileMeta(ctx, "nas", "admin/cover"); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.FileMeta(ctx, "nas", "admin/cover/policy.pdf"); !got.Empty() {
		t.Errorf("dropped meta %+v", got)
	}
	if got, _ := c.PinnedFolders(ctx); !reflect.DeepEqual(got, []PinnedFolder{{"nas", ""}}) {
		t.Errorf("pins after delete %+v", got)
	}

	// An empty meta forgets the file.
	c.SetFileMeta(ctx, "nas", "admin/insurance2/other.pdf", FileMeta{})
	if all, _ := c.FileMetas(ctx, "nas"); len(all) != 0 {
		t.Errorf("metas %+v", all)
	}

	// Removing the share forgets its pins and metas.
	c.SetFileMeta(ctx, "nas", "a.txt", FileMeta{Tags: []string{"a"}})
	if err := c.RemoveShare(ctx, "nas"); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.PinnedFolders(ctx); len(got) != 0 {
		t.Errorf("pins after remove %+v", got)
	}
	if all, _ := c.FileMetas(ctx, "nas"); len(all) != 0 {
		t.Errorf("metas after remove %+v", all)
	}
}
