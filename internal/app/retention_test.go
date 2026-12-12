package app

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TEST_DATABASE_URL must point to a disposable PostgreSQL database.
func TestRetention(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	store, err := OpenStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Public IDs are unique across the whole table, so each run needs its own
	// prefix or the second run on the same database collides with the first.
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	owner, err := store.EnsureOwner(ctx, "retention-test")
	if err != nil {
		t.Fatal(err)
	}
	create := func() Webhook {
		t.Helper()
		w, err := store.CreateWebhook(ctx, owner.ID)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	capture := func(w Webhook, publicID string) CapturedRequest {
		t.Helper()
		r, err := store.CreateRequest(ctx, RequestInput{WebhookID: w.ID, PublicID: publicID, Method: "GET", Path: "/", Body: []byte{}, Headers: map[string][]string{}, ResponseHeaders: []ResponseHeader{}, ResponseStatusCode: 200})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	fresh, inactive, active, deletedRequest, legacy, settings := create(), create(), create(), create(), create(), create()
	for _, w := range []Webhook{inactive, active, deletedRequest, legacy, settings} {
		exec("UPDATE webhooks SET created_at = now() - interval '40 days', updated_at = now() - interval '40 days' WHERE id = $1", w.ID)
	}
	old := capture(inactive, tag+"-old")
	exec("UPDATE captured_requests SET created_at = now() - interval '40 days' WHERE id = $1", old.ID)
	exec("UPDATE webhooks SET updated_at = now() - interval '40 days' WHERE id = $1", inactive.ID)
	capture(active, tag+"-active")
	removed := capture(deletedRequest, tag+"-removed")
	if _, err := store.DeleteRequest(ctx, deletedRequest.ID, removed.PublicID); err != nil {
		t.Fatal(err)
	}
	capture(legacy, tag+"-legacy")
	exec("UPDATE webhooks SET updated_at = now() - interval '40 days' WHERE id = $1", legacy.ID)
	if _, err := store.SetWebhookName(ctx, owner.ID, settings.Slug, "renamed"); err != nil {
		t.Fatal(err)
	}
	// A failed capture must not refresh activity.
	if _, err := store.CreateRequest(ctx, RequestInput{WebhookID: inactive.ID, PublicID: tag + "-active", Body: []byte{}}); err == nil {
		t.Fatal("expected duplicate public ID to fail")
	}
	for i := 0; i < 2; i++ {
		if err := store.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		if err := store.Cleanup(ctx, 30); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []Webhook{fresh, active, deletedRequest, legacy, settings} {
		var count int
		if err := store.db.QueryRowContext(ctx, "SELECT count(*) FROM webhooks WHERE id = $1", w.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Errorf("webhook %s should survive", w.Slug)
		}
	}
	var count int
	if err := store.db.QueryRowContext(ctx, "SELECT count(*) FROM webhooks WHERE id = $1", inactive.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Error("inactive webhook should be deleted")
	}
	if err := store.db.QueryRowContext(ctx, "SELECT count(*) FROM captured_requests WHERE id = $1", old.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Error("expired request should be deleted")
	}
}
