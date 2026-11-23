package doc

import (
	"bytes"
	"testing"
	"time"

	"pgregory.net/rapid"

	"life/core/internal/itemgen"
	"life/core/model"
)

// Render → parse gives the item back, and render → parse → render gives the
// same bytes (section 16, round trip).
func TestRoundTripProperty(t *testing.T) {
	zones := []*time.Location{time.UTC, time.FixedZone("A", -9*3600-30*60), time.FixedZone("B", 13*3600+45*60)}
	rapid.Check(t, func(t *rapid.T) {
		it := itemgen.Item(itemgen.ID().Draw(t, "coll")).Draw(t, "item")
		if err := it.Validate(); err != nil {
			t.Fatalf("generator made an invalid item: %v", err)
		}
		opt := Options{Location: rapid.SampledFrom(zones).Draw(t, "zone")}
		coll := rapid.StringMatching(`[a-z0-9-]{1,12}`).Draw(t, "slug")
		b1, err := Render(it, coll, opt)
		if err != nil {
			t.Fatal(err)
		}
		p, err := Parse(b1, "")
		if err != nil {
			t.Fatalf("parse: %v\n%s", err, b1)
		}
		p.Item.CollectionID = it.CollectionID
		if p.Collection != coll {
			t.Fatalf("collection %q, want %q", p.Collection, coll)
		}
		assertSameItemRapid(t, &p.Item, it, b1)
		b2, err := Render(&p.Item, p.Collection, opt)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("second render differs:\n%s\n---\n%s", b1, b2)
		}
	})
}

func assertSameItemRapid(t *rapid.T, got, want *model.Item, src []byte) {
	g, _ := jsonOf(got)
	w, _ := jsonOf(want)
	if !bytes.Equal(g, w) {
		t.Fatalf("item differs:\n got  %s\n want %s\nsource:\n%s", g, w, src)
	}
}
