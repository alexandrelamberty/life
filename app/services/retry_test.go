package services

import (
	"context"
	"testing"

	"life/core/model"
	"life/core/store"
)

// Send again clears the server's rejections, as `life sync retry` does
// (decision 0121).
func TestRetryRejected(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	ctx := context.Background()
	it, err := a.c.Items.NewItem(model.TypeNote)
	if err != nil {
		t.Fatal(err)
	}
	it.Title = "Refused"
	if err := a.c.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	ob, err := a.c.DB.Outbox(ctx)
	if err != nil || len(ob) == 0 {
		t.Fatalf("outbox %d, %v", len(ob), err)
	}
	if err := a.c.DB.Update(ctx, func(tx *store.Tx) error {
		return tx.RejectOutbox(ob[len(ob)-1].OpID, `invalid: item: type: unknown item type "note"`)
	}); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.Sync.Status(); len(st.Rejected) != 1 {
		t.Fatalf("rejected %+v", st.Rejected)
	}
	if n, err := a.Sync.RetryRejected(); n != 1 || err != nil {
		t.Errorf("RetryRejected = %d, %v", n, err)
	}
	if st, _ := a.Sync.Status(); len(st.Rejected) != 0 || st.Pending == 0 {
		t.Errorf("after: rejected %d, pending %d", len(st.Rejected), st.Pending)
	}
	if n, err := a.Sync.RetryRejected(); n != 0 || err != nil {
		t.Errorf("again = %d, %v", n, err)
	}
}
