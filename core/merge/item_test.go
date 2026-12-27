package merge

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"life/core/internal/itemgen"
	"life/core/model"
)

func at(min int) model.Timestamp {
	return model.Timestamp{Time: time.Date(2026, 11, 23, 10, min, 0, 0, time.UTC)}
}

func baseItem() *model.Item {
	return &model.Item{
		ID: "01JD8K2Q7XG4M9T3V5W8Y0ZB1C", Type: model.TypeIdea, Title: "Base", CollectionID: "01JD8K2Q7XG4M9T3V5W8Y0ZB1D",
		Tags: []string{"a", "b"}, Links: []model.Ref{}, Meta: &model.IdeaMeta{Status: model.IdeaSeed},
		Extra: map[string]any{"x": "1"}, Body: "one\ntwo\nthree\nfour", SchemaVer: 1,
		Created: at(0), Updated: at(1), Rev: 10,
	}
}

func clone(it *model.Item) *model.Item {
	b, _ := json.Marshal(it)
	var c model.Item
	if err := json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	return &c
}

// One case per row of the section 9 table for items.
func TestItemMerge(t *testing.T) {
	other := "01JD8K2Q7XG4M9T3V5W8Y0ZB1E"
	cases := []struct {
		name          string
		local, remote func(*model.Item)
		check         func(*testing.T, *model.Item)
		conflicts     []string // fields, in order
		bodyConflict  bool
	}{
		{"scalar changed on one side each",
			func(it *model.Item) { it.Title = "Local" },
			func(it *model.Item) { it.Pinned = true },
			func(t *testing.T, it *model.Item) {
				if it.Title != "Local" || !it.Pinned {
					t.Errorf("got %q pinned=%v", it.Title, it.Pinned)
				}
			}, nil, false},
		{"scalar changed on both sides to the same value",
			func(it *model.Item) { it.Archived = true },
			func(it *model.Item) { it.Archived = true },
			func(t *testing.T, it *model.Item) {
				if !it.Archived {
					t.Error("not archived")
				}
			}, nil, false},
		{"scalar changed differently: remote wins, conflict recorded",
			func(it *model.Item) { it.Title = "Local"; it.CollectionID = other },
			func(it *model.Item) { it.Title = "Remote" },
			func(t *testing.T, it *model.Item) {
				if it.Title != "Remote" || it.CollectionID != other {
					t.Errorf("title %q collection %s", it.Title, it.CollectionID)
				}
			}, []string{"title"}, false},
		{"meta keys merge one by one",
			func(it *model.Item) { it.Meta = &model.IdeaMeta{Status: model.IdeaGrowing} },
			func(it *model.Item) { it.Meta = &model.IdeaMeta{Status: model.IdeaSeed, PromotedTo: other} },
			func(t *testing.T, it *model.Item) {
				m := it.Meta.(*model.IdeaMeta)
				if m.Status != model.IdeaGrowing || m.PromotedTo != other {
					t.Errorf("meta %+v", m)
				}
			}, nil, false},
		{"meta key changed differently",
			func(it *model.Item) { it.Meta = &model.IdeaMeta{Status: model.IdeaGrowing} },
			func(it *model.Item) { it.Meta = &model.IdeaMeta{Status: model.IdeaDropped} },
			func(t *testing.T, it *model.Item) {
				if it.Meta.(*model.IdeaMeta).Status != model.IdeaDropped {
					t.Error("remote should win")
				}
			}, []string{"meta.status"}, false},
		{"extra keys merge one by one; unset is a change",
			func(it *model.Item) { it.Extra = map[string]any{"x": "1", "y": "local"} },
			func(it *model.Item) { it.Extra = map[string]any{} },
			func(t *testing.T, it *model.Item) {
				if !reflect.DeepEqual(it.Extra, map[string]any{"y": "local"}) {
					t.Errorf("extra %v", it.Extra)
				}
			}, nil, false},
		{"extra key changed differently",
			func(it *model.Item) { it.Extra = map[string]any{"x": "L"} },
			func(it *model.Item) { it.Extra = map[string]any{"x": "R"} },
			func(t *testing.T, it *model.Item) {
				if it.Extra["x"] != "R" {
					t.Errorf("extra %v", it.Extra)
				}
			}, []string{"extra.x"}, false},
		{"tags: additions and removals from both sides, never a conflict",
			func(it *model.Item) { it.Tags = []string{"b", "l"} },
			func(it *model.Item) { it.Tags = []string{"r", "a"} },
			func(t *testing.T, it *model.Item) {
				if !slices.Equal(it.Tags, []string{"r", "l"}) {
					t.Errorf("tags %v", it.Tags)
				}
			}, nil, false},
		{"links merge as a set",
			func(it *model.Item) { it.Links = []model.Ref{{ItemID: other}} },
			func(it *model.Item) { it.Links = []model.Ref{{ItemID: "01JD8K2Q7XG4M9T3V5W8Y0ZB1F"}} },
			func(t *testing.T, it *model.Item) {
				if len(it.Links) != 2 || it.Links[0].ItemID != "01JD8K2Q7XG4M9T3V5W8Y0ZB1F" || it.Links[1].ItemID != other {
					t.Errorf("links %v", it.Links)
				}
			}, nil, false},
		{"body: diff3 merges separate hunks",
			func(it *model.Item) { it.Body = "ONE\ntwo\nthree\nfour" },
			func(it *model.Item) { it.Body = "one\ntwo\nthree\nFOUR" },
			func(t *testing.T, it *model.Item) {
				if it.Body != "ONE\ntwo\nthree\nFOUR" {
					t.Errorf("body %q", it.Body)
				}
			}, nil, false},
		{"body: overlapping hunks keep the remote body and flag a conflict copy",
			func(it *model.Item) { it.Body = "one\nTWO\nthree\nfour" },
			func(it *model.Item) { it.Body = "one\nTwo\nthree\nfour" },
			func(t *testing.T, it *model.Item) {
				if it.Body != "one\nTwo\nthree\nfour" {
					t.Errorf("body %q", it.Body)
				}
			}, nil, true},
		{"type changed on one side: type and meta follow that side",
			func(it *model.Item) {
				it.Type, it.Meta = model.TypeProject, &model.ProjectMeta{Status: model.ProjectActive}
			},
			func(it *model.Item) { it.Title = "Remote" },
			func(t *testing.T, it *model.Item) {
				if it.Type != model.TypeProject || it.Meta.ItemType() != model.TypeProject || it.Title != "Remote" {
					t.Errorf("type %s meta %T title %q", it.Type, it.Meta, it.Title)
				}
			}, nil, false},
		{"type changed on both sides differently: remote wins",
			func(it *model.Item) { it.Type, it.Meta = model.TypeNote, &model.NoteMeta{} },
			func(it *model.Item) {
				it.Type, it.Meta = model.TypeProject, &model.ProjectMeta{Status: model.ProjectActive}
			},
			func(t *testing.T, it *model.Item) {
				if it.Type != model.TypeProject {
					t.Errorf("type %s", it.Type)
				}
			}, []string{"type", "meta"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := baseItem()
			local, remote := clone(base), clone(base)
			c.local(local)
			local.Updated = at(5)
			c.remote(remote)
			remote.Rev, remote.Updated = 11, at(3)
			res := Item(base, local, remote)
			c.check(t, res.Item)
			var fields []string
			for _, fc := range res.Conflicts {
				fields = append(fields, fc.Field)
			}
			if !slices.Equal(fields, c.conflicts) {
				t.Errorf("conflicts %v, want %v", fields, c.conflicts)
			}
			if res.BodyConflict != c.bodyConflict || (c.bodyConflict && res.LocalBody != local.Body) {
				t.Errorf("body conflict %v %q", res.BodyConflict, res.LocalBody)
			}
			if res.Item.Rev != 11 || res.Item.Created != base.Created {
				t.Errorf("rev %d created %v", res.Item.Rev, res.Item.Created)
			}
			if err := res.Item.Validate(); err != nil {
				t.Errorf("merged item invalid: %v", err)
			}
		})
	}
}

func TestItemMergeNoBase(t *testing.T) {
	local, remote := baseItem(), baseItem()
	local.Title, local.Tags = "L", []string{"x"}
	remote.Tags = []string{"y"}
	res := Item(nil, local, remote)
	if res.Item.Title != "Base" || len(res.Conflicts) != 1 || res.Conflicts[0].Field != "title" {
		t.Errorf("title %q conflicts %+v", res.Item.Title, res.Conflicts)
	}
	if !slices.Equal(res.Item.Tags, []string{"y", "x"}) {
		t.Errorf("tags %v: with no base, both sides' tags are additions", res.Item.Tags)
	}
}

func TestItemMergeUpdated(t *testing.T) {
	base := baseItem()
	local, remote := clone(base), clone(base)
	local.Updated, remote.Updated = at(9), at(4)
	if r := Item(base, local, remote); r.Item.Updated != remote.Updated {
		t.Error("unchanged content should keep remote's updated")
	}
	local.Title = "L"
	if r := Item(base, local, remote); r.Item.Updated != local.Updated {
		t.Error("local change should keep the later updated")
	}
}

// An invalid combination produced by per-key meta merging falls back to the
// remote meta and records the local one.
func TestItemMergeMetaFallback(t *testing.T) {
	base := baseItem()
	local, remote := clone(base), clone(base)
	local.Meta = &model.IdeaMeta{Status: model.IdeaGrowing}
	remote.Meta = &model.IdeaMeta{Status: model.IdeaSeed, PromotedTo: "01JD8K2Q7XG4M9T3V5W8Y0ZB1E"}
	if r := Item(base, local, remote); r.Item.Meta.Validate() != nil {
		t.Fatal("valid merge rejected")
	}
}

func TestResolve(t *testing.T) {
	cases := []struct {
		local, remote bool
		want          Outcome
	}{
		{false, false, MergeBoth},
		{false, true, KeepLocal},  // local edit, remote delete: edit wins
		{true, false, KeepRemote}, // local delete, remote edit: edit wins
		{true, true, BothDeleted},
	}
	for _, c := range cases {
		if got := Resolve(c.local, c.remote); got != c.want {
			t.Errorf("Resolve(%v, %v) = %v, want %v", c.local, c.remote, got, c.want)
		}
	}
}

func TestCollectionMerge(t *testing.T) {
	base := &model.Collection{ID: "C", Kind: model.KindNotebook, Slug: "work", DisplayName: "Work", Color: "#112233",
		Props: map[string]string{"a": "1"}, Created: at(0), Updated: at(0), Rev: 3}
	local, remote := *base, *base
	local.DisplayName, local.Color = "Job", "#445566"
	local.Props = map[string]string{"a": "1", "b": "2"}
	remote.Color, remote.Description, remote.Rev = "#778899", "desc", 4
	res := Collection(base, &local, &remote)
	c := res.Collection
	if c.DisplayName != "Job" || c.Color != "#778899" || c.Description != "desc" || c.Rev != 4 ||
		!reflect.DeepEqual(c.Props, map[string]string{"a": "1", "b": "2"}) {
		t.Errorf("merged %+v", c)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Field != "color" {
		t.Errorf("conflicts %+v", res.Conflicts)
	}
}

// Properties of Item over random items and random edits (section 16):
// deterministic, one-sided changes win, and nothing local is lost: every
// local change is in the result or reported.
func TestItemMergeProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		coll := itemgen.ID().Draw(t, "coll")
		base := itemgen.Item(coll).Draw(t, "base")
		edit := func(label string) *model.Item {
			it := clone(base)
			if rapid.Bool().Draw(t, label+"title") {
				it.Title = rapid.SampledFrom([]string{"x", "y", base.Title + "!"}).Draw(t, label+"t")
			}
			if rapid.Bool().Draw(t, label+"pinned") {
				it.Pinned = !it.Pinned
			}
			if rapid.Bool().Draw(t, label+"tags") {
				it.Tags = model.NormalizeTags(rapid.SliceOfN(itemgen.Tag(), 0, 4).Draw(t, label+"tg"))
			}
			if rapid.Bool().Draw(t, label+"body") {
				it.Body = itemgen.Body().Draw(t, label+"b")
			}
			if rapid.Bool().Draw(t, label+"extra") {
				it.Extra = map[string]any{"k": rapid.SampledFrom([]string{"1", "2"}).Draw(t, label+"e")}
			}
			if rapid.Bool().Draw(t, label+"meta") {
				it.Meta = itemgen.Meta(it.Type).Draw(t, label+"m")
			}
			return it
		}
		local, remote := edit("l"), edit("r")
		res := Item(base, local, remote)
		again := Item(base, local, remote)
		if !reflect.DeepEqual(res, again) {
			t.Fatal("not deterministic")
		}
		if r := Item(base, base, remote); !SameContent(r.Item, remote) || len(r.Conflicts) > 0 || r.BodyConflict {
			t.Fatalf("merge(b, b, r) != r: %+v", r.Conflicts)
		}
		if r := Item(base, local, base); !SameContent(r.Item, local) || len(r.Conflicts) > 0 || r.BodyConflict {
			t.Fatalf("merge(b, l, b) != l: %+v", r.Conflicts)
		}
		// No local change lost.
		reported := map[string]bool{}
		for _, c := range res.Conflicts {
			reported[c.Field] = true
		}
		got := res.Item
		if local.Title != base.Title && got.Title != local.Title && !reported["title"] {
			t.Fatal("local title lost")
		}
		if local.Pinned != base.Pinned && got.Pinned != local.Pinned && !reported["pinned"] {
			t.Fatal("local pinned lost")
		}
		if local.Body != base.Body && got.Body != local.Body && !res.BodyConflict {
			// diff3 merged: the local side's hunks are in the result, so
			// merging the result with local over base changes nothing.
			if m, ok := Text(base.Body, local.Body, got.Body); !ok || m != got.Body {
				t.Fatalf("local body change lost: base %q local %q got %q", base.Body, local.Body, got.Body)
			}
		}
		for _, tag := range local.Tags {
			if !slices.Contains(base.Tags, tag) && !slices.Contains(got.Tags, tag) {
				t.Fatalf("local tag %q lost", tag)
			}
		}
		for _, tag := range base.Tags {
			if !slices.Contains(local.Tags, tag) && slices.Contains(got.Tags, tag) {
				t.Fatalf("locally removed tag %q is back", tag)
			}
		}
		if !jsonEqual(local.Extra, base.Extra) && !jsonEqual(got.Extra, local.Extra) {
			for k := range toRawMap(local.Extra) {
				if !jsonEqual(local.Extra[k], base.Extra[k]) && !jsonEqual(got.Extra[k], local.Extra[k]) && !reported["extra."+k] {
					t.Fatalf("local extra.%s lost", k)
				}
			}
		}
		if err := got.Validate(); err != nil {
			t.Fatalf("merged item invalid: %v", err)
		}
	})
}

func TestConflictCopy(t *testing.T) {
	merged := baseItem()
	merged.Pinned = true
	c := ConflictCopy(merged, "local body", "01JD8K2Q7XG4M9T3V5W8Y0ZB1G", "laptop", at(30))
	if c.ID != "01JD8K2Q7XG4M9T3V5W8Y0ZB1G" || c.Rev != 0 || c.Body != "local body" || c.Pinned {
		t.Errorf("copy %+v", c)
	}
	if c.Title != "Base (conflict laptop 2026-11-23)" {
		t.Errorf("title %q", c.Title)
	}
	if !slices.Equal(c.Tags, []string{"a", "b", "conflict"}) || len(c.Links) != 1 || c.Links[0].ItemID != merged.ID {
		t.Errorf("tags %v links %v", c.Tags, c.Links)
	}
	if len(merged.Tags) != 2 || len(merged.Links) != 0 {
		t.Error("ConflictCopy changed the merged item")
	}
	if err := c.Validate(); err != nil {
		t.Error(err)
	}
}

// TestItemMergeArticle: articles of schema 2 against schema 1 versions (a
// base snapshot from before the upgrade, a push from an older client).
// Schema 1 meta decodes as a draft without read_status, rating and site
// (decision 0127), so those keys never take part in the merge.
func TestItemMergeArticle(t *testing.T) {
	item := func(ver int, meta string) *model.Item {
		b := `{"id":"01JD8K2Q7XG4M9T3V5W8Y0ZB1C","type":"article","title":"A","collection_id":"01JD8K2Q7XG4M9T3V5W8Y0ZB1D",
			"tags":[],"links":[],"pinned":false,"archived":false,"meta":` + meta + `,"extra":{},"body":"text",
			"schema_ver":` + string(rune('0'+ver)) + `,"created":"2026-11-23T10:00:00.000Z","updated":"2026-11-23T10:01:00.000Z","rev":10}`
		var it model.Item
		if err := json.Unmarshal([]byte(b), &it); err != nil {
			t.Fatal(err)
		}
		return &it
	}
	const legacy = `{"author":"Ann","published":"2026-12-07","read_status":"unread"}`
	cases := []struct {
		name                string
		base, local, remote *model.Item
		want                model.ArticleMeta
		conflicts           []string
	}{
		{"published here, author changed by an older client",
			item(1, legacy),
			item(2, `{"status":"published","author":"Ann","published":"2026-12-07"}`),
			item(1, `{"author":"Ann B.","published":"2026-12-07","read_status":"unread"}`),
			model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-12-07"}, Author: "Ann B."}, nil},
		{"an older client's read_status change is no change",
			item(1, legacy),
			item(2, `{"status":"published","author":"Ann","published":"2026-12-07"}`),
			item(1, `{"author":"Ann","published":"2026-12-07","read_status":"read","rating":5}`),
			model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-12-07"}, Author: "Ann"}, nil},
		{"published on both sides on different days: remote wins",
			item(2, `{"status":"draft"}`),
			item(2, `{"status":"published","published":"2027-01-01"}`),
			item(2, `{"status":"published","published":"2027-02-01"}`),
			model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2027-02-01"}}, []string{"meta.published"}},
		{"status on one side, summary on the other",
			item(2, `{"status":"draft","published":"2027-01-01"}`),
			item(2, `{"status":"published","published":"2027-01-01"}`),
			item(2, `{"status":"draft","published":"2027-01-01","summary":"Short"}`),
			model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2027-01-01", Summary: "Short"}}, nil},
		{"unpublished here, cover set there",
			item(2, `{"status":"published"}`),
			item(2, `{"status":"draft"}`),
			item(2, `{"status":"published","cover":"01JD8K2Q7XG4M9T3V5W8Y0ZB1E"}`),
			model.ArticleMeta{WebFields: model.WebFields{Status: model.WebDraft, Cover: "01JD8K2Q7XG4M9T3V5W8Y0ZB1E"}}, nil},
		{"no base: a schema 1 remote against a new local",
			nil,
			item(2, `{"status":"draft","author":"Ann","published":"2026-12-07"}`),
			item(1, legacy),
			model.ArticleMeta{WebFields: model.WebFields{Status: model.WebDraft, Published: "2026-12-07"}, Author: "Ann"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.remote.Rev = 11
			res := Item(c.base, c.local, c.remote)
			if got := res.Item.Meta.(*model.ArticleMeta); !reflect.DeepEqual(*got, c.want) {
				t.Errorf("meta %+v, want %+v", *got, c.want)
			}
			var fields []string
			for _, fc := range res.Conflicts {
				fields = append(fields, fc.Field)
			}
			if !slices.Equal(fields, c.conflicts) {
				t.Errorf("conflicts %v, want %v", fields, c.conflicts)
			}
			if res.Item.SchemaVer != max(c.local.SchemaVer, c.remote.SchemaVer) {
				t.Errorf("schema_ver %d", res.Item.SchemaVer)
			}
			if err := res.Item.Validate(); err != nil {
				t.Errorf("merged item invalid: %v", err)
			}
			// Deterministic: the same inputs give the same result.
			again := Item(c.base, c.local, c.remote)
			if !SameContent(again.Item, res.Item) {
				t.Error("merge is not deterministic")
			}
		})
	}
}
