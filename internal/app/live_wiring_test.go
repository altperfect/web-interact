package app

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// An HTTP callback is pushed to the consoles as it is stored, carrying the
// webhook it belongs to and the row the list endpoint would have returned.
func TestCapturePublishesToTheLiveStream(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "live-capture")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	stored, err := store.GetWebhookBySlug(ctx, webhook.Slug)
	if err != nil {
		t.Fatalf("read webhook: %v", err)
	}
	a := New(Config{DNSZone: "oob.altperfect.com", MaxBodyBytes: 4096, StaticDir: t.TempDir()}, store)
	events, stop := a.live.subscribe()
	defer stop()

	req := httptest.NewRequest(http.MethodPost, "/hook?x=1", strings.NewReader("body"))
	req.Host = stored.Slug + ".oob.altperfect.com"
	a.ServeHTTP(httptest.NewRecorder(), req)

	ev := recv(t, events)
	if ev.OwnerID != owner.ID {
		t.Fatalf("owner = %d want %d", ev.OwnerID, owner.ID)
	}
	if ev.Slug != stored.Slug || ev.Protocol != "http" {
		t.Fatalf("event = %s/%s want %s/http", ev.Slug, ev.Protocol, stored.Slug)
	}
	if ev.Item.PublicID == "" || ev.Item.Path != "/hook" || ev.Item.Method != http.MethodPost {
		t.Fatalf("item = %+v want the stored request", ev.Item)
	}
}

// A DNS query is pushed the same way, so one stream carries both protocols.
func TestDNSIngestPublishesToTheLiveStream(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "live-dns")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	a := New(Config{
		DNSZone:      "oob.altperfect.com",
		DNSSecret:    []byte("test-secret"),
		MaxBodyBytes: 4096,
		StaticDir:    t.TempDir(),
	}, store)
	events, stop := a.live.subscribe()
	defer stop()

	body := []byte(`{"qname":"x.` + webhook.Slug + `.oob.altperfect.com","qtype":"A","remote_ip":"203.0.113.9","channel":"` + webhook.Slug + `","public_id":"evt-1","at":"2026-12-12T17:21:53Z","answer":"A 72.62.95.211","ttl":60}`)
	req := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(body)))
	req.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, body))
	req.RemoteAddr = net.JoinHostPort("127.0.0.1", "5000")
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("ingest status = %d want 204", rec.Code)
	}

	ev := recv(t, events)
	if ev.Slug != webhook.Slug || ev.Protocol != "dns" {
		t.Fatalf("event = %s/%s want %s/dns", ev.Slug, ev.Protocol, webhook.Slug)
	}
	if ev.Item.QName != "x."+webhook.Slug+".oob.altperfect.com" || ev.Item.QType != "A" {
		t.Fatalf("item = %+v want the stored query", ev.Item)
	}
}

// A repeated DNS delivery is stored once, so it is announced once: the stream
// must not raise a second alert for a row the console already has.
func TestDNSReplayPublishesNothing(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "live-dns-replay")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	a := New(Config{
		DNSZone:      "oob.altperfect.com",
		DNSSecret:    []byte("test-secret"),
		MaxBodyBytes: 4096,
		StaticDir:    t.TempDir(),
	}, store)

	body := []byte(`{"qname":"y.` + webhook.Slug + `.oob.altperfect.com","qtype":"A","remote_ip":"203.0.113.9","channel":"` + webhook.Slug + `","public_id":"evt-2","at":"2026-12-12T17:21:53Z","ttl":60}`)
	post := func() {
		req := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(body)))
		req.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, body))
		req.RemoteAddr = net.JoinHostPort("127.0.0.1", "5000")
		a.ServeHTTP(httptest.NewRecorder(), req)
	}
	post()
	events, stop := a.live.subscribe()
	defer stop()
	post()

	select {
	case ev := <-events:
		t.Fatalf("a replayed query was announced again: %+v", ev)
	case <-time.After(200 * time.Millisecond):
	}
}
