package mobilespike

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"life/core/model"
	"life/core/store"
	"life/server/api"
	"life/server/auth"
)

// The Go half of the spike against a real server: a fresh device database
// receives the server's items in one sync call.
func TestRun(t *testing.T) {
	ctx := context.Background()
	sdb, err := store.Open(ctx, filepath.Join(t.TempDir(), "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer sdb.Close()
	token, hash := auth.NewToken()
	now := model.Now()
	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "inbox", DisplayName: "inbox", Created: now, Updated: now}
	it := &model.Item{ID: model.NewID(), Type: model.TypeMemo, CollectionID: nb.ID, Tags: []string{}, Links: []model.Ref{},
		Meta: &model.MemoMeta{}, Body: "from the server", SchemaVer: 1, Created: now, Updated: now}
	err = sdb.ServerUpdate(ctx, func(tx *store.Tx) error {
		if _, err := tx.CreateDevice("phone", hash, "app"); err != nil {
			return err
		}
		if err := tx.PutCollection(nb); err != nil {
			return err
		}
		return tx.PutItem(it)
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(api.New(sdb, api.Options{Version: "test"}))
	defer srv.Close()

	r, err := Run(ctx, filepath.Join(t.TempDir(), "app-data"), srv.URL, token, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if r.Items != 1 || r.Pulled != 2 || r.SchemaVer != store.LatestVersion(store.RoleClient) {
		t.Errorf("result %+v", r)
	}
	if !strings.Contains(r.String(), "1 items") {
		t.Errorf("summary %q", r)
	}
}
