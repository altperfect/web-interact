package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A request that reaches a capture host is stored against the channel and the
// caller gets the answer the channel configured, not a console error.
func TestCaptureStoresTheRequestAndAnswersFromTheChannelSettings(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "capture-end-to-end")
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

	body := "hello capture"
	req := httptest.NewRequest(http.MethodPost, "/hook?x=1", strings.NewReader(body))
	req.Host = webhook.Slug + ".oob.altperfect.com"
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d want 200 (body %q)", rec.Code, rec.Body.String())
	}
	if got, want := rec.Body.String(), stored.ResponseBody; got != want {
		t.Fatalf("body = %q want the configured %q", got, want)
	}

	rows, err := store.ListRequests(ctx, webhook.ID, 10)
	if err != nil {
		t.Fatalf("list requests: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("stored requests = %d want 1", len(rows))
	}
	if string(rows[0].Body) != body {
		t.Fatalf("stored body = %q want %q", rows[0].Body, body)
	}
	if rows[0].Path != "/hook" {
		t.Fatalf("stored path = %q want %q", rows[0].Path, "/hook")
	}
}

// A host inside the zone that matches no channel is a capture host too, and a
// capture host never serves the console: it gets the plain refusal.
func TestCaptureIsNotFoundForAnUnknownChannel(t *testing.T) {
	store, _ := openDNSTestStore(t)
	a := New(Config{DNSZone: "oob.altperfect.com", MaxBodyBytes: 4096, StaticDir: t.TempDir()}, store)

	req := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader("x"))
	req.Host = "ghost.oob.altperfect.com"
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d want 404 for a channel that does not exist", rec.Code)
	}
	if rec.Body.String() != "error\n" {
		t.Fatalf("body = %q want the plain refusal %q", rec.Body.String(), "error\n")
	}
}

// A body over the limit is stored truncated rather than refused: the responder
// still gets the channel's answer.
func TestCaptureStoresALongBodyTruncated(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "capture-truncated")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	a := New(Config{DNSZone: "oob.altperfect.com", MaxBodyBytes: 4096, StaticDir: t.TempDir()}, store)

	req := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader(strings.Repeat("a", 5000)))
	req.Host = webhook.Slug + ".oob.altperfect.com"
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d want 200", rec.Code)
	}
	rows, err := store.ListRequests(ctx, webhook.ID, 10)
	if err != nil {
		t.Fatalf("list requests: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("stored requests = %d want 1", len(rows))
	}
	if !rows[0].BodyTruncated {
		t.Fatal("the stored body should be marked truncated")
	}
	if len(rows[0].Body) != 4096 {
		t.Fatalf("stored body length = %d want the 4096-byte limit", len(rows[0].Body))
	}
}

// A rule answers the capture it matches, and the default answers the rest: the
// caller gets the rule's reply, and the console records that reply as the one
// the caller got.
func TestACaptureIsAnsweredByTheRuleThatMatchesIt(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "capture-rules")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	if _, err := store.SetWebhookResponse(ctx, owner.ID, webhook.Slug, WebhookResponseInput{
		Body:        "ok\n",
		ContentType: "text/plain; charset=utf-8",
		StatusCode:  200,
		Rules: []ResponseRule{
			{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/admin", Status: 418, Type: "application/json", Body: `{"denied":true}`},
			{Field: ruleFieldHeader, Name: "User-Agent", Mode: ruleModeRegex, Value: `(?i)sqlmap|nikto`, Status: 403, Body: "scanner"},
			{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/nowhere", Status: 500, Body: "never"},
		},
	}); err != nil {
		t.Fatalf("set response: %v", err)
	}

	a := New(Config{DNSZone: "oob.altperfect.com", MaxBodyBytes: 4096, StaticDir: t.TempDir()}, store)

	matched := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader("probe"))
	matched.Host = webhook.Slug + ".oob.altperfect.com"
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, matched)
	if rec.Code != 418 {
		t.Fatalf("matched capture status = %d want 418 (body %q)", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != `{"denied":true}` {
		t.Fatalf("matched capture body = %q want the rule's reply", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Fatalf("matched capture content type = %q want the rule's", got)
	}

	scanner := httptest.NewRequest(http.MethodPost, "/public", strings.NewReader("probe"))
	scanner.Host = webhook.Slug + ".oob.altperfect.com"
	scanner.Header.Set("User-Agent", "sqlmap/1.7#stable (http://sqlmap.org)")
	scannerRec := httptest.NewRecorder()
	a.ServeHTTP(scannerRec, scanner)
	if scannerRec.Code != 403 || scannerRec.Body.String() != "scanner" {
		t.Fatalf("a rule on the User-Agent answered %d %q want the scanner reply", scannerRec.Code, scannerRec.Body.String())
	}

	unmatched := httptest.NewRequest(http.MethodPost, "/public", strings.NewReader("probe"))
	unmatched.Host = webhook.Slug + ".oob.altperfect.com"
	plain := httptest.NewRecorder()
	a.ServeHTTP(plain, unmatched)
	if plain.Code != http.StatusOK || plain.Body.String() != "ok\n" {
		t.Fatalf("unmatched capture = %d %q want the default 200 ok", plain.Code, plain.Body.String())
	}

	rows, err := store.ListRequests(ctx, webhook.ID, 10)
	if err != nil {
		t.Fatalf("list requests: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("stored requests = %d want 3", len(rows))
	}
	var recorded CapturedRequest
	for _, row := range rows {
		if row.Path == "/admin/login" {
			recorded = row
		}
	}
	if recorded.ResponseStatusCode != 418 || recorded.ResponseBody != `{"denied":true}` {
		t.Fatalf("the console recorded %d %q for the matched capture, want the reply the caller got", recorded.ResponseStatusCode, recorded.ResponseBody)
	}
}

// The channel's delay is observed before the reply, and a rule's reply waits it
// out too, because the wait belongs to the channel rather than the rule.
func TestAChannelHoldsItsRepliesForTheDelay(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "capture-channel-delay")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	if _, err := store.SetWebhookResponse(ctx, owner.ID, webhook.Slug, WebhookResponseInput{
		Body: "ok\n", ContentType: "text/plain; charset=utf-8", StatusCode: 200,
		DelayMS: 60,
		Rules:   []ResponseRule{{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/slow", Status: 202, Body: "late"}},
	}); err != nil {
		t.Fatalf("set response: %v", err)
	}

	a := New(Config{DNSZone: "oob.altperfect.com", MaxBodyBytes: 4096, StaticDir: t.TempDir()}, store)
	req := httptest.NewRequest(http.MethodPost, "/slow", strings.NewReader("probe"))
	req.Host = webhook.Slug + ".oob.altperfect.com"
	rec := httptest.NewRecorder()

	start := time.Now()
	a.ServeHTTP(rec, req)
	elapsed := time.Since(start)

	if rec.Code != 202 || rec.Body.String() != "late" {
		t.Fatalf("delayed capture = %d %q want the rule's 202 late", rec.Code, rec.Body.String())
	}
	if elapsed < 60*time.Millisecond {
		t.Fatalf("the reply came back after %v, before the rule's 60ms delay", elapsed)
	}
}

// The limit a reader passes is a count of rows, not a lower bound: asking for
// one returns one, and asking for none gets the default rather than SQL's
// "no rows".
func TestListRequestsClampsTheLimitRatherThanReturningNothing(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "list-requests-limit")
	if err != nil {
		t.Fatalf("ensure owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	a := New(Config{DNSZone: "oob.altperfect.com", MaxBodyBytes: 4096, StaticDir: t.TempDir()}, store)

	for _, body := range []string{"first", "second"} {
		req := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader(body))
		req.Host = webhook.Slug + ".oob.altperfect.com"
		a.ServeHTTP(httptest.NewRecorder(), req)
	}

	one, err := store.ListRequests(ctx, webhook.ID, 1)
	if err != nil {
		t.Fatalf("list requests with limit 1: %v", err)
	}
	if len(one) != 1 {
		t.Fatalf("ListRequests(limit 1) returned %d rows, want 1", len(one))
	}

	none, err := store.ListRequests(ctx, webhook.ID, 0)
	if err != nil {
		t.Fatalf("list requests with limit 0: %v", err)
	}
	if len(none) != 2 {
		t.Fatalf("ListRequests(limit 0) returned %d rows, want the default window over both", len(none))
	}
}
