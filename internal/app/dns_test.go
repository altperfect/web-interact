package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHostSlug(t *testing.T) {
	const zone = "oob.altperfect.com"
	ok := map[string]string{
		"abc12.oob.altperfect.com":     "abc12",
		"ABC12.OOB.AltPerfect.COM":     "abc12",
		"abc12.oob.altperfect.com:443": "abc12",
		"abc12.oob.altperfect.com.":    "abc12",
	}
	for host, want := range ok {
		got, fine := hostSlug(host, zone)
		if !fine || got != want {
			t.Fatalf("hostSlug(%q) = %q,%v want %q", host, got, fine, want)
		}
	}

	bad := []string{
		"oob.altperfect.com",
		"a.b.oob.altperfect.com",
		"abc12.oob.altperfect.com.evil.com",
		"abc12.example.com",
		"",
		"ab.oob.altperfect.com", // too short to be a slug
	}
	for _, host := range bad {
		if got, fine := hostSlug(host, zone); fine {
			t.Fatalf("hostSlug(%q) accepted as %q", host, got)
		}
	}
}

func TestHostSlugDisabledWithoutZone(t *testing.T) {
	if _, ok := hostSlug("abc12.oob.altperfect.com", ""); ok {
		t.Fatal("empty zone must never match")
	}
}

func TestSignatureMatchesDNSOOBCounterpart(t *testing.T) {
	// Same vector as dnsoob/forward_test.go: signBody("test-secret", `{"a":1}`).
	body := []byte(`{"a":1}`)
	want := "179bf20a8b9040a32368814a68b0dc270823b5968498e0a73796c4202708ed8d"
	if got := signBody([]byte("test-secret"), body); got != want {
		t.Fatalf("signBody = %s, want %s", got, want)
	}
	mac := hmac.New(sha256.New, []byte("test-secret"))
	mac.Write(body)
	if hex.EncodeToString(mac.Sum(nil)) != want {
		t.Fatal("vector is inconsistent with hmac-sha256")
	}
}

func TestParseDNSEventValidates(t *testing.T) {
	good := []byte(`{"qname":"x.abc12.oob.altperfect.com","qtype":"A","remote_ip":"203.0.113.9","channel":"abc12","public_id":"4aaee4ce4b3c50fd01ea","at":"2026-12-12T17:21:53Z"}`)
	ev, err := parseDNSEvent(good)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if ev.Channel != "abc12" || ev.QType != "A" || ev.PublicID == "" {
		t.Fatalf("unexpected event: %+v", ev)
	}

	if _, err := parseDNSEvent([]byte(`{"qname":"x","channel":""}`)); err == nil {
		t.Fatal("empty channel accepted")
	}
	if _, err := parseDNSEvent([]byte(`{"qname":"x","channel":"abc12","qtype":""}`)); err == nil {
		t.Fatal("empty qtype accepted")
	}
	if _, err := parseDNSEvent([]byte(`{"qname":"x","channel":"abc12","qtype":"A","remote_ip":"nope"}`)); err == nil {
		t.Fatal("invalid ip accepted")
	}
	if _, err := parseDNSEvent([]byte(`{"qname":"x","channel":"abc12","qtype":"A","remote_ip":"203.0.113.9","public_id":""}`)); err == nil {
		t.Fatal("empty public_id accepted")
	}
}

func TestDNSIngestRejectsBadSignature(t *testing.T) {
	a := &App{cfg: Config{DNSZone: "oob.altperfect.com", DNSSecret: []byte("k")}}
	req := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(`{}`))
	req.Header.Set("X-DNSOOB-Signature", strings.Repeat("0", 64))
	rec := httptest.NewRecorder()
	if a.dnsSignatureValid(req, []byte(`{}`)) {
		t.Fatal("bad signature accepted")
	}
	_ = rec
}

// The ingest path decides membership with the same host comparison the capture
// path uses, so a name that differs only in case or a trailing dot belongs to
// the channel too.
func TestDNSIngestAcceptsACaseVariedName(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "dns-ingest-case")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	a := &App{cfg: Config{
		DNSZone:      "oob.altperfect.com",
		DNSSecret:    []byte("test-secret"),
		MaxBodyBytes: 4096,
	}, store: store}

	body := []byte(`{"qname":"X.` + strings.ToUpper(webhook.Slug) + `.OOB.AltPerfect.com.","qtype":"A","remote_ip":"203.0.113.20","channel":"` + webhook.Slug + `","public_id":"evt-case","at":"2026-12-12T17:30:00Z"}`)
	req := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(body)))
	req.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, body))
	rec := httptest.NewRecorder()

	a.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("case-varied name status = %d body=%s", rec.Code, rec.Body.String())
	}
	rows, err := store.ListDNSQueries(ctx, webhook.ID, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("case-varied name not stored: %d rows", len(rows))
	}
}

func TestInteractionTargetsAndKinds(t *testing.T) {
	httpIn := Interaction{Protocol: "http", Method: "POST", Path: "/x", RemoteIP: "1.2.3.4", PublicID: "p"}
	if got := httpIn.Target(); got != "/x" {
		t.Fatalf("http target = %q", got)
	}
	dnsIn := Interaction{Protocol: "dns", QType: "A", QName: "a.abc12.oob.", RemoteIP: "1.2.3.4", PublicID: "p"}
	if got := dnsIn.Target(); got != "a.abc12.oob." {
		t.Fatalf("dns target = %q", got)
	}
}

func TestDNSIngestStoresAgainstChannel(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "dns-ingest")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	a := &App{cfg: Config{
		DNSZone:      "oob.altperfect.com",
		DNSSecret:    []byte("test-secret"),
		MaxBodyBytes: 4096,
	}, store: store}

	body := []byte(`{"qname":"x.` + webhook.Slug + `.oob.altperfect.com","qtype":"A","remote_ip":"203.0.113.9","channel":"` + webhook.Slug + `","public_id":"evt-1","at":"2026-12-12T17:21:53Z","answer":"A 72.62.95.211","ttl":60}`)
	req := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(body)))
	req.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, body))
	req.RemoteAddr = net.JoinHostPort("127.0.0.1", "5000")
	rec := httptest.NewRecorder()

	a.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}

	rows, err := store.ListDNSQueries(ctx, webhook.ID, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 1 || rows[0].QType != "A" || rows[0].RemoteIP != "203.0.113.9" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	if rows[0].Answer != "A 72.62.95.211" || rows[0].TTL != 60 {
		t.Fatalf("answer not stored: %+v", rows[0])
	}

	// Retry with the same source id must not duplicate.
	a.ServeHTTP(rec, req)
	rows, _ = store.ListDNSQueries(ctx, webhook.ID, 10)
	if len(rows) != 1 {
		t.Fatalf("retry duplicated the row: %d", len(rows))
	}

	// The bare host itself belongs to the channel, like the HTTP capture host.
	bare := []byte(`{"qname":"` + webhook.Slug + `.oob.altperfect.com","qtype":"A","remote_ip":"203.0.113.10","channel":"` + webhook.Slug + `","public_id":"evt-3","at":"2026-12-12T17:22:30Z","answer":"A 72.62.95.211","ttl":60}`)
	req3 := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(bare)))
	req3.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, bare))
	rec3 := httptest.NewRecorder()
	a.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNoContent {
		t.Fatalf("bare host status = %d body=%s", rec3.Code, rec3.Body.String())
	}
	if rows, _ = store.ListDNSQueries(ctx, webhook.ID, 10); len(rows) != 2 {
		t.Fatalf("bare host not stored: %d rows", len(rows))
	}

	// A neighbour's name is not this channel's business.
	foreign := []byte(`{"qname":"x.other-slug.oob.altperfect.com","qtype":"A","remote_ip":"203.0.113.11","channel":"` + webhook.Slug + `","public_id":"evt-4","at":"2026-12-12T17:23:00Z"}`)
	req4 := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(foreign)))
	req4.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, foreign))
	rec4 := httptest.NewRecorder()
	a.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusAccepted {
		t.Fatalf("foreign subtree status = %d, want 202", rec4.Code)
	}

	// Unknown channel: accepted but dropped.
	unknown := []byte(`{"qname":"x.nosuch.oob.altperfect.com","qtype":"A","remote_ip":"203.0.113.9","channel":"nosuch","public_id":"evt-2","at":"2026-12-12T17:22:00Z"}`)
	req2 := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(unknown)))
	req2.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, unknown))
	rec2 := httptest.NewRecorder()
	a.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("unknown channel status = %d", rec2.Code)
	}
}

func TestDNSIngestIsNotFoundWithoutDNSConfiguration(t *testing.T) {
	a := &App{cfg: Config{}}
	req := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 when the DNS zone and secret are unset", rec.Code)
	}
}

func TestDNSIngestRejectsAMethodOtherThanPost(t *testing.T) {
	a := &App{cfg: Config{DNSZone: "oob.altperfect.com", DNSSecret: []byte("k")}}
	req := httptest.NewRequest(http.MethodGet, "/internal/dns-events", nil)
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405 for a GET", rec.Code)
	}
}

func TestDNSIngestRejectsAMalformedEvent(t *testing.T) {
	store, _ := openDNSTestStore(t)
	a := &App{cfg: Config{DNSZone: "oob.altperfect.com", DNSSecret: []byte("k"), MaxBodyBytes: 4096}, store: store}
	body := []byte(`{"qname":"x"}`) // no channel
	req := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(body)))
	req.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, body))
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for a signed event without a channel", rec.Code)
	}
}

func TestDNSIngestRejectsOversizeBody(t *testing.T) {
	store, _ := openDNSTestStore(t)
	a := &App{cfg: Config{DNSZone: "oob.altperfect.com", DNSSecret: []byte("k"), MaxBodyBytes: 64}, store: store}
	body := []byte(`{"channel":"` + strings.Repeat("a", 200) + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/internal/dns-events", strings.NewReader(string(body)))
	req.Header.Set("X-DNSOOB-Signature", signBody(a.cfg.DNSSecret, body))
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestInteractionsMergeHTTPAndDNS(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "dns-interactions")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	if _, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: webhook.ID, PublicID: strings.Repeat("a", 32), Method: "GET", Path: "/x", RemoteIP: "1.1.1.1",
	}); err != nil {
		t.Fatalf("create request: %v", err)
	}
	if _, err := store.CreateDNSQuery(ctx, DNSQueryInput{
		WebhookID: webhook.ID, PublicID: strings.Repeat("b", 32), SourceID: "s1",
		QName: "x." + webhook.Slug + ".oob.altperfect.com", QType: "A", RemoteIP: "2.2.2.2", Channel: webhook.Slug, At: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create dns: %v", err)
	}

	all, err := store.ListInteractions(ctx, webhook.ID, nil, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("want 2 interactions, got %d", len(all))
	}
	dnsOnly, _ := store.ListInteractions(ctx, webhook.ID, []string{"dns"}, 10)
	if len(dnsOnly) != 1 || dnsOnly[0].Protocol != "dns" {
		t.Fatalf("kinds filter failed: %+v", dnsOnly)
	}
}

// openDNSTestStore mirrors openDeleteTestStore: a disposable PostgreSQL
// database, migrations applied, skipped when TEST_DATABASE_URL is unset.
func openDNSTestStore(t *testing.T) (*Store, context.Context) {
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
	// The disposable database survives between runs; rows keyed by fixed
	// source/public ids would otherwise collide and hide inserts.
	if _, err := store.db.ExecContext(ctx, `TRUNCATE dns_queries, captured_requests RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return store, ctx
}

// A share page must be able to read DNS interactions; the token that guards it
// is the same one that guards the HTTP requests.
func TestShareAPIListsDNSQueries(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "share-dns")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	if _, err := store.SetShareEnabled(ctx, owner.ID, webhook.Slug, true); err != nil {
		t.Fatalf("share: %v", err)
	}
	if _, err := store.CreateDNSQuery(ctx, DNSQueryInput{
		WebhookID: webhook.ID,
		SourceID:  "share-1",
		QName:     "tok1." + webhook.Slug + ".oob.test",
		QType:     "A",
		Channel:   webhook.Slug,
		RemoteIP:  "198.51.100.4",
	}); err != nil {
		t.Fatalf("query: %v", err)
	}

	app := New(Config{AppSecret: []byte("0123456789abcdef0123456789abcdef"), DNSZone: "oob.test"}, store)
	fresh, err := store.GetWebhookBySlug(ctx, webhook.Slug)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	token := app.shareToken(fresh)

	rec := httptest.NewRecorder()
	app.handleShareAPI(rec, httptest.NewRequest(http.MethodGet, "/api/share/"+webhook.Slug+"/dns?id="+token, nil), []string{webhook.Slug, "dns"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Queries []struct {
			PublicID string `json:"publicId"`
			QName    string `json:"qName"`
		} `json:"queries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(body.Queries) != 1 || body.Queries[0].QName != "tok1."+webhook.Slug+".oob.test" {
		t.Fatalf("unexpected payload: %s", rec.Body.String())
	}
}

// A webhook's request count is one number for both protocols; a DNS-only
// webhook must not read "0 requests".
func TestWebhookCountIncludesDNSQueries(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "dns-count")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	if _, err := store.CreateDNSQuery(ctx, DNSQueryInput{
		WebhookID: webhook.ID,
		SourceID:  "count-1",
		QName:     "tok1." + webhook.Slug + ".oob.test",
		QType:     "A",
		Channel:   webhook.Slug,
		RemoteIP:  "198.51.100.9",
		Answer:    "A 203.0.113.9",
		TTL:       60,
	}); err != nil {
		t.Fatalf("query: %v", err)
	}

	got, err := store.GetWebhookForOwner(ctx, owner.ID, webhook.Slug)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.RequestCount != 1 || got.LastRequestAt == nil {
		t.Fatalf("count=%d last=%v, want 1 and a timestamp", got.RequestCount, got.LastRequestAt)
	}

	list, err := store.ListWebhooks(ctx, owner.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var found bool
	for _, item := range list {
		if item.ID == webhook.ID {
			found = item.RequestCount == 1 && item.LastRequestAt != nil
		}
	}
	if !found {
		t.Fatalf("list=%+v, want %s with count 1", list, webhook.Slug)
	}
}
