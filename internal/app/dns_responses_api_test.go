package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func openRulesApp(t *testing.T) (*App, int64, string) {
	t.Helper()
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "dns-rules-api-"+t.Name())
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	app := &App{
		cfg:   Config{DNSZone: "oob.altperfect.com", DNSSecret: []byte("rules-secret"), MaxBodyBytes: 4096},
		store: store,
	}
	return app, owner.ID, webhook.Slug
}

// The card's save is one PUT of the whole set, and reading it back is what the
// card shows next time it opens.
func TestOwnerDNSResponsesPutThenGet(t *testing.T) {
	app, ownerID, slug := openRulesApp(t)

	body := `{"responses":[{"name":"demo","type":"A","ttl":30,"values":["10.0.0.1","10.0.0.2"],"strategy":"round-robin"}]}`
	put := httptest.NewRequest(http.MethodPut, "/api/webhooks/"+slug+"/dns-responses", strings.NewReader(body))
	putRec := httptest.NewRecorder()
	app.handleOwnerDNSResponses(putRec, put, ownerID, slug)
	if putRec.Code != http.StatusOK {
		t.Fatalf("put status = %d body=%s", putRec.Code, putRec.Body.String())
	}

	get := httptest.NewRequest(http.MethodGet, "/api/webhooks/"+slug+"/dns-responses", nil)
	getRec := httptest.NewRecorder()
	app.handleOwnerDNSResponses(getRec, get, ownerID, slug)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d", getRec.Code)
	}
	var got dnsResponsesBody
	if err := json.Unmarshal(getRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Responses) != 1 || got.Responses[0].Name != "demo" || len(got.Responses[0].Values) != 2 {
		t.Fatalf("unexpected set: %+v", got.Responses)
	}

	// Clearing is a write too, and the empty set must read back as empty.
	clear := httptest.NewRequest(http.MethodPut, "/api/webhooks/"+slug+"/dns-responses", strings.NewReader(`{"responses":[]}`))
	clearRec := httptest.NewRecorder()
	app.handleOwnerDNSResponses(clearRec, clear, ownerID, slug)
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear status = %d body=%s", clearRec.Code, clearRec.Body.String())
	}
	getRec = httptest.NewRecorder()
	app.handleOwnerDNSResponses(getRec, httptest.NewRequest(http.MethodGet, "/api/webhooks/"+slug+"/dns-responses", nil), ownerID, slug)
	cleared := dnsResponsesBody{}
	if err := json.Unmarshal(getRec.Body.Bytes(), &cleared); err != nil || len(cleared.Responses) != 0 {
		t.Fatalf("clear left %+v", cleared.Responses)
	}
}

func TestOwnerDNSResponsesRejectsBadBody(t *testing.T) {
	app, ownerID, slug := openRulesApp(t)

	bad := httptest.NewRequest(http.MethodPut, "/api/webhooks/"+slug+"/dns-responses", strings.NewReader(`{"responses":[{"name":"*","type":"MX","values":["x"]}]}`))
	rec := httptest.NewRecorder()
	app.handleOwnerDNSResponses(rec, bad, ownerID, slug)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for an unanswerable type", rec.Code)
	}

	// A row the card shows but has not filled in must not become a stored rule
	// with no answer: the set is replaced wholesale, so a silent empty row would
	// be published to the resolver.
	empty := httptest.NewRequest(http.MethodPut, "/api/webhooks/"+slug+"/dns-responses", strings.NewReader(`{"responses":[{"name":"blank","type":"A","values":[]}]}`))
	rec = httptest.NewRecorder()
	app.handleOwnerDNSResponses(rec, empty, ownerID, slug)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for a rule with no values", rec.Code)
	}

	garbage := httptest.NewRequest(http.MethodPut, "/api/webhooks/"+slug+"/dns-responses", strings.NewReader(`{`))
	rec = httptest.NewRecorder()
	app.handleOwnerDNSResponses(rec, garbage, ownerID, slug)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for broken JSON", rec.Code)
	}

	del := httptest.NewRequest(http.MethodDelete, "/api/webhooks/"+slug+"/dns-responses", nil)
	rec = httptest.NewRecorder()
	app.handleOwnerDNSResponses(rec, del, ownerID, slug)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

// dnsoob polls this: it must refuse an unsigned caller, and a signed one must
// get the whole picture, keyed by channel, with a version to poll against.
func TestDNSRulesRequiresSignatureAndPublishes(t *testing.T) {
	app, ownerID, slug := openRulesApp(t)

	put := httptest.NewRequest(http.MethodPut, "/api/webhooks/"+slug+"/dns-responses",
		strings.NewReader(`{"responses":[{"name":"*","type":"A","values":["10.5.5.5"]}]}`))
	app.handleOwnerDNSResponses(httptest.NewRecorder(), put, ownerID, slug)

	unsigned := httptest.NewRequest(http.MethodGet, "/api/dns/rules", nil)
	rec := httptest.NewRecorder()
	app.handleDNSRules(rec, unsigned)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned status = %d, want 401", rec.Code)
	}

	signed := httptest.NewRequest(http.MethodGet, "/api/dns/rules", nil)
	signed.Header.Set("X-DNSOOB-Signature", signBody(app.cfg.DNSSecret, nil))
	rec = httptest.NewRecorder()
	app.handleDNSRules(rec, signed)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var published struct {
		Version  int64                    `json:"version"`
		Channels map[string][]DNSResponse `json:"channels"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &published); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if published.Version <= 0 {
		t.Fatalf("version = %d, want a moved counter", published.Version)
	}
	rules, ok := published.Channels[slug]
	if !ok || len(rules) != 1 || rules[0].QType != "A" {
		t.Fatalf("channel %s missing from %+v", slug, published.Channels)
	}

	post := httptest.NewRequest(http.MethodPost, "/api/dns/rules", nil)
	rec = httptest.NewRecorder()
	app.handleDNSRules(rec, post)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("post status = %d, want 405", rec.Code)
	}

	off := &App{cfg: Config{DNSZone: "oob.altperfect.com"}, store: app.store}
	rec = httptest.NewRecorder()
	off.handleDNSRules(rec, signed)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled status = %d, want 404", rec.Code)
	}
}
