package app

import (
	"database/sql"
	"testing"
)

// A rule set is replaced wholesale and every write moves the version the
// resolver watches, including the write that empties the set.
func TestDNSResponsesRoundTrip(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "dns-rules-owner")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}

	rules, err := normalizeDNSResponses([]DNSResponse{
		{Name: "abc", QType: "A", TTL: 30, Values: []string{"10.0.0.1", "10.0.0.2"}, Strategy: "all"},
		{Name: "*", QType: "TXT", Values: []string{"hello"}},
	})
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if err := store.SetDNSResponses(ctx, owner.ID, webhook.Slug, rules); err != nil {
		t.Fatalf("set: %v", err)
	}

	got, err := store.ListDNSResponses(ctx, owner.ID, webhook.Slug)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("listed %d rules, want 2", len(got))
	}
	if got[0].Name != "*" || got[0].QType != "TXT" {
		t.Fatalf("rules are not ordered by name/type: %+v", got)
	}
	if len(got[1].Values) != 2 || got[1].TTL != 30 {
		t.Fatalf("A rule lost its values or ttl: %+v", got[1])
	}

	_, v1, err := store.AllDNSResponses(ctx)
	if err != nil {
		t.Fatalf("all: %v", err)
	}
	channels, v2, err := store.AllDNSResponses(ctx)
	if err != nil {
		t.Fatalf("all: %v", err)
	}
	if v2 != v1 {
		t.Fatalf("version moved without a write: %d then %d", v1, v2)
	}
	if len(channels[webhook.Slug]) != 2 {
		t.Fatalf("channel %s has %d rules, want 2", webhook.Slug, len(channels[webhook.Slug]))
	}

	// An empty set is still a change: the rules that answered a minute ago
	// must stop answering now.
	if err := store.SetDNSResponses(ctx, owner.ID, webhook.Slug, nil); err != nil {
		t.Fatalf("clear: %v", err)
	}
	channels, v3, err := store.AllDNSResponses(ctx)
	if err != nil {
		t.Fatalf("all after clear: %v", err)
	}
	if v3 <= v2 {
		t.Fatalf("version did not move on clear: %d then %d", v2, v3)
	}
	if len(channels[webhook.Slug]) != 0 {
		t.Fatalf("channel still has %d rules after clear", len(channels[webhook.Slug]))
	}
}

func TestDNSResponsesRejectUnknownWebhook(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "dns-rules-stranger")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	err = store.SetDNSResponses(ctx, owner.ID, "no-such-webhook", nil)
	if err != sql.ErrNoRows {
		t.Fatalf("error = %v, want sql.ErrNoRows", err)
	}
}

// Deleting the webhook must take its answers with it: a stale channel would
// otherwise keep answering for a name nobody owns any more.
func TestDNSResponsesCascadeOnWebhookDelete(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "dns-rules-cascade")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	rules, err := normalizeDNSResponses([]DNSResponse{{Name: "*", QType: "A", Values: []string{"10.0.0.9"}}})
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if err := store.SetDNSResponses(ctx, owner.ID, webhook.Slug, rules); err != nil {
		t.Fatalf("set: %v", err)
	}
	if _, err := store.DeleteWebhook(ctx, owner.ID, webhook.Slug); err != nil {
		t.Fatalf("delete: %v", err)
	}
	channels, _, err := store.AllDNSResponses(ctx)
	if err != nil {
		t.Fatalf("all: %v", err)
	}
	if _, ok := channels[webhook.Slug]; ok {
		t.Fatalf("channel %s survived its webhook", webhook.Slug)
	}
}
