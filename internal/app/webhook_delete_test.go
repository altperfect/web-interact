package app

import (
	"context"
	"os"
	"testing"
)

// TEST_DATABASE_URL must point to a disposable PostgreSQL database. These tests
// create and drop their own owners, so they can be re-run against the same one.
func openDeleteTestStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	store, err := OpenStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return store, ctx
}

func countRows(t *testing.T, store *Store, ctx context.Context, query string, args ...any) int {
	t.Helper()
	var n int
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Deleting every webhook of one owner must remove all of them with their
// captured requests, leave other owners untouched, and be safe to repeat.
func TestDeleteAllWebhooks(t *testing.T) {
	store, ctx := openDeleteTestStore(t)
	mine, err := store.EnsureOwner(ctx, "delete-all-mine")
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.EnsureOwner(ctx, "delete-all-other")
	if err != nil {
		t.Fatal(err)
	}
	for _, owner := range []int64{mine.ID, other.ID} {
		if _, err := store.db.ExecContext(ctx, `DELETE FROM webhooks WHERE owner_id = $1`, owner); err != nil {
			t.Fatal(err)
		}
	}

	create := func(ownerID int64) Webhook {
		t.Helper()
		webhook, err := store.CreateWebhook(ctx, ownerID)
		if err != nil {
			t.Fatal(err)
		}
		return webhook
	}
	first, second, third := create(mine.ID), create(mine.ID), create(mine.ID)
	survivor := create(other.ID)

	captured, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: first.ID, PublicID: "delete-all-probe", Method: "GET", Path: "/",
		Body: []byte{}, Headers: map[string][]string{}, ResponseHeaders: []ResponseHeader{}, ResponseStatusCode: 200,
	})
	if err != nil {
		t.Fatal(err)
	}

	deleted, err := store.DeleteAllWebhooks(ctx, mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 3 {
		t.Fatalf("deleted %d webhooks, want 3", deleted)
	}
	if n := countRows(t, store, ctx, `SELECT count(*) FROM webhooks WHERE owner_id = $1`, mine.ID); n != 0 {
		t.Errorf("%d webhooks left for the owner, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT count(*) FROM captured_requests WHERE id = $1`, captured.ID); n != 0 {
		t.Error("captured requests of deleted webhooks must go with them")
	}
	if n := countRows(t, store, ctx, `SELECT count(*) FROM webhooks WHERE id = $1`, survivor.ID); n != 1 {
		t.Error("another owner's webhook must survive")
	}

	// Idempotent: running it again is a no-op, not an error.
	again, err := store.DeleteAllWebhooks(ctx, mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again != 0 {
		t.Errorf("second call deleted %d webhooks, want 0", again)
	}
	_ = second
	_ = third
}
