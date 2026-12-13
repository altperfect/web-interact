package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// openSearchTestStore is a disposable PostgreSQL database with migrations
// applied, skipped when TEST_DATABASE_URL is unset. The webhook cascade takes
// the requests and the queries with it.
func openSearchTestStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	// The suite truncates webhooks, so it refuses a database that is not named
	// as a test one. Pointing TEST_DATABASE_URL at the database the console
	// serves from takes the operator's captures with it.
	if !strings.Contains(url, "_test") {
		t.Fatal("TEST_DATABASE_URL does not name a test database; the suite truncates webhooks")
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
	if _, err := store.db.ExecContext(ctx, `TRUNCATE webhooks CASCADE`); err != nil {
		t.Fatal(err)
	}
	return store, ctx
}

// Search is one box for one feed. A name that was only ever resolved has to be
// findable too, or the operator types it, sees nothing, and concludes capture
// is broken.
func TestSearchInteractionsFindsDNSQueriesByName(t *testing.T) {
	store, ctx := openSearchTestStore(t)
	owner, err := store.EnsureOwner(ctx, "search-dns")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	if _, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: webhook.ID,
		PublicID:  "search-http-1",
		Method:    "GET",
		Path:      "/at/" + webhook.Slug + "/http-needle",
		RemoteIP:  "198.51.100.7",
	}); err != nil {
		t.Fatalf("request: %v", err)
	}
	if _, err := store.CreateDNSQuery(ctx, DNSQueryInput{
		WebhookID: webhook.ID,
		SourceID:  "search-dns-1",
		QName:     "dns-needle." + webhook.Slug + ".oob.test",
		QType:     "A",
		Channel:   webhook.Slug,
		RemoteIP:  "198.51.100.9",
	}); err != nil {
		t.Fatalf("query: %v", err)
	}

	hits, err := store.SearchInteractions(ctx, owner.ID, "dns-needle", "", 10)
	if err != nil {
		t.Fatalf("search dns: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("want 1 dns hit, got %d: %+v", len(hits), hits)
	}
	hit := hits[0]
	if hit.Protocol != "dns" {
		t.Errorf("protocol = %q, want dns", hit.Protocol)
	}
	if !strings.Contains(hit.DNS.QName, "dns-needle") {
		t.Errorf("qname = %q, want the needle", hit.DNS.QName)
	}
	if hit.Request.ID != 0 {
		t.Errorf("a dns hit must carry no http request, got id %d", hit.Request.ID)
	}
	if hit.Webhook.Slug != webhook.Slug {
		t.Errorf("webhook slug = %q, want %q", hit.Webhook.Slug, webhook.Slug)
	}

	httpHits, err := store.SearchInteractions(ctx, owner.ID, "http-needle", "", 10)
	if err != nil {
		t.Fatalf("search http: %v", err)
	}
	if len(httpHits) != 1 || httpHits[0].Protocol != "http" {
		t.Fatalf("want 1 http hit, got %+v", httpHits)
	}
	if httpHits[0].DNS.QName != "" {
		t.Errorf("an http hit must carry no dns query, got %q", httpHits[0].DNS.QName)
	}
}

// One box, one list. A hit from each transport that matches the same needle
// comes back in one time-ordered list, not two blocks glued together.
func TestSearchInteractionsMergesBothTransportsNewestFirst(t *testing.T) {
	store, ctx := openSearchTestStore(t)
	owner, err := store.EnsureOwner(ctx, "search-merge")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	request, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: webhook.ID,
		PublicID:  "search-merge-http",
		Method:    "GET",
		Path:      "/at/" + webhook.Slug + "/merge-needle",
		RemoteIP:  "198.51.100.7",
	})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	// Age the request so the two hits differ in time without touching the API.
	if _, err := store.db.ExecContext(ctx, `UPDATE captured_requests SET created_at = now() - interval '1 hour' WHERE id = $1`, request.ID); err != nil {
		t.Fatalf("age: %v", err)
	}
	if _, err := store.CreateDNSQuery(ctx, DNSQueryInput{
		WebhookID: webhook.ID,
		SourceID:  "search-merge-dns",
		QName:     "merge-needle." + webhook.Slug + ".oob.test",
		QType:     "A",
		Channel:   webhook.Slug,
		RemoteIP:  "198.51.100.9",
		At:        time.Now().UTC(),
	}); err != nil {
		t.Fatalf("query: %v", err)
	}

	hits, err := store.SearchInteractions(ctx, owner.ID, "merge-needle", "", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("want both transports, got %d: %+v", len(hits), hits)
	}
	if hits[0].Protocol != protocolDNS || hits[1].Protocol != protocolHTTP {
		t.Fatalf("want the newer dns hit first, got %q then %q", hits[0].Protocol, hits[1].Protocol)
	}

	// The cap is the caller's, applied after the merge, not per transport.
	capped, err := store.SearchInteractions(ctx, owner.ID, "merge-needle", "", 1)
	if err != nil {
		t.Fatalf("capped search: %v", err)
	}
	if len(capped) != 1 || capped[0].Protocol != protocolDNS {
		t.Fatalf("want 1 newest hit, got %+v", capped)
	}
}

// The response splits by transport so the console renders each hit its own way,
// and never both halves at once.
func TestSearchResultResponsesShapeEachTransport(t *testing.T) {
	store, ctx := openSearchTestStore(t)
	owner, err := store.EnsureOwner(ctx, "search-shape")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	request, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: webhook.ID,
		PublicID:  "shape-http",
		Method:    "GET",
		Path:      "/at/" + webhook.Slug + "/shape",
		RemoteIP:  "198.51.100.7",
	})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	query, err := store.CreateDNSQuery(ctx, DNSQueryInput{
		WebhookID: webhook.ID,
		SourceID:  "shape-dns",
		QName:     "shape." + webhook.Slug + ".oob.test",
		QType:     "A",
		Channel:   webhook.Slug,
		RemoteIP:  "198.51.100.9",
	})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	app := &App{cfg: Config{DNSZone: "oob.altperfect.com"}, store: store}
	out := app.searchResultResponses(httptest.NewRequest(http.MethodGet, "/", nil), []InteractionSearchResult{
		{Webhook: webhook, Protocol: protocolHTTP, Request: request},
		{Webhook: webhook, Protocol: protocolDNS, DNS: query.Query},
	})
	if len(out) != 2 {
		t.Fatalf("want 2 results, got %d", len(out))
	}
	if out[0].Protocol != protocolHTTP || out[0].Request == nil || out[0].DNSQuery != nil {
		t.Errorf("http hit = %+v", out[0])
	}
	if out[1].Protocol != protocolDNS || out[1].DNSQuery == nil || out[1].Request != nil {
		t.Errorf("dns hit = %+v", out[1])
	}
	if out[1].DNSQuery.QName != query.Query.QName {
		t.Errorf("dns qname = %q, want %q", out[1].DNSQuery.QName, query.Query.QName)
	}
}

// A prefix reads one part of an interaction, and the other transport answers
// nothing rather than everything: an operator who asks for a User-Agent is not
// asking to see every DNS name the channel ever resolved.
func TestASearchPrefixReadsOnlyTheFieldItNames(t *testing.T) {
	store, ctx := openSearchTestStore(t)
	owner, err := store.EnsureOwner(ctx, "search-fields")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	if _, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: webhook.ID,
		PublicID:  "search-field-ua",
		Method:    "GET",
		Path:      "/at/" + webhook.Slug + "/one",
		RemoteIP:  "198.51.100.7",
		Headers:   map[string][]string{"User-Agent": {"sqlmap/1.7#stable"}},
		Body:      []byte("nothing to see"),
	}); err != nil {
		t.Fatalf("ua request: %v", err)
	}
	if _, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: webhook.ID,
		PublicID:  "search-field-body",
		Method:    "POST",
		Path:      "/at/" + webhook.Slug + "/two",
		RemoteIP:  "198.51.100.8",
		Headers:   map[string][]string{"User-Agent": {"curl/8.0"}},
		Body:      []byte("amount=sqlmap"),
	}); err != nil {
		t.Fatalf("body request: %v", err)
	}
	if _, err := store.CreateDNSQuery(ctx, DNSQueryInput{
		WebhookID: webhook.ID,
		SourceID:  "search-field-dns",
		QName:     "lookup." + webhook.Slug + ".oob.test",
		QType:     "TXT",
		Channel:   webhook.Slug,
		RemoteIP:  "198.51.100.9",
	}); err != nil {
		t.Fatalf("dns query: %v", err)
	}

	cases := []struct {
		query string
		want  []string
	}{
		{"ua:sqlmap", []string{"search-field-ua"}},
		{"body:sqlmap", []string{"search-field-body"}},
		{"ip:198.51.100.7", []string{"search-field-ua"}},
		{"sqlmap", []string{"search-field-ua", "search-field-body"}},
	}
	for _, tc := range cases {
		hits, err := store.SearchInteractions(ctx, owner.ID, tc.query, "", 20)
		if err != nil {
			t.Fatalf("search %q: %v", tc.query, err)
		}
		got := make([]string, 0, len(hits))
		for _, hit := range hits {
			got = append(got, hit.Request.PublicID)
		}
		if !sameStrings(got, tc.want) {
			t.Errorf("search %q = %v, want %v", tc.query, got, tc.want)
		}
	}

	// The same record type filter is the DNS half's question to answer, and the
	// address is the one thing both halves carry.
	dnsHits, err := store.SearchInteractions(ctx, owner.ID, "type:TXT", "", 20)
	if err != nil {
		t.Fatalf("search dns type: %v", err)
	}
	if len(dnsHits) != 1 || dnsHits[0].DNS.QType != "TXT" {
		t.Fatalf("type:TXT = %+v, want the one TXT query", dnsHits)
	}
	dnsIP, err := store.SearchInteractions(ctx, owner.ID, "ip:198.51.100.9", "", 20)
	if err != nil {
		t.Fatalf("search dns ip: %v", err)
	}
	if len(dnsIP) != 1 || dnsIP[0].Protocol != protocolDNS {
		t.Fatalf("ip:198.51.100.9 = %+v, want the one dns query", dnsIP)
	}
}

// sameStrings compares two small string sets, which is all these assertions
// need; order comes from time and two rows can share a timestamp.
func sameStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	counts := map[string]int{}
	for _, value := range got {
		counts[value]++
	}
	for _, value := range want {
		counts[value]--
	}
	for _, left := range counts {
		if left != 0 {
			return false
		}
	}
	return true
}

// The caller's network is what an operator names when they want every request
// from one provider at once. The lookup answers after the capture, so the row
// exists before its network does: the column is written later, and both the
// word and the address find the row it was written to.
func TestSearchFindsARequestByItsCallersNetwork(t *testing.T) {
	store, ctx := openSearchTestStore(t)
	owner, err := store.EnsureOwner(ctx, "search-network")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	known, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: webhook.ID,
		PublicID:  "search-network-known",
		Method:    "GET",
		Path:      "/at/" + webhook.Slug + "/one",
		RemoteIP:  "203.0.113.7",
	})
	if err != nil {
		t.Fatalf("known request: %v", err)
	}
	if err := store.SetRequestClientNetwork(ctx, known.ID, "Cloudflare, Inc.", "AS13335"); err != nil {
		t.Fatalf("record network: %v", err)
	}
	if _, err := store.CreateRequest(ctx, RequestInput{
		WebhookID: webhook.ID,
		PublicID:  "search-network-quiet",
		Method:    "GET",
		Path:      "/at/" + webhook.Slug + "/two",
		RemoteIP:  "198.51.100.4",
	}); err != nil {
		t.Fatalf("quiet request: %v", err)
	}

	// The name and the number the provider is known by both find the one row
	// that carries them, and nothing else.
	for _, query := range []string{"cloudflare", "AS13335", "inc."} {
		hits, err := store.SearchInteractions(ctx, owner.ID, query, "", 20)
		if err != nil {
			t.Fatalf("%q: %v", query, err)
		}
		if len(hits) != 1 || hits[0].Request.PublicID != "search-network-known" {
			t.Fatalf("%q: got %d hits, want the one request from Cloudflare", query, len(hits))
		}
	}

	// ip: names an address. A provider's name is not an address, so it reads
	// nothing; the address itself still finds the row.
	if hits, err := store.SearchInteractions(ctx, owner.ID, "ip:cloudflare", "", 20); err != nil {
		t.Fatalf("ip:cloudflare: %v", err)
	} else if len(hits) != 0 {
		t.Fatalf("ip:cloudflare found %d hits; ip: reads addresses only", len(hits))
	}
	if hits, err := store.SearchInteractions(ctx, owner.ID, "ip:203.0.113.7", "", 20); err != nil {
		t.Fatalf("ip:203.0.113.7: %v", err)
	} else if len(hits) != 1 {
		t.Fatalf("ip:203.0.113.7 found %d hits, want 1", len(hits))
	}
}

// The resolved half records a network the same way, so a name asked from a
// provider is findable by the provider.
func TestSearchFindsADNSQueryByItsCallersNetwork(t *testing.T) {
	store, ctx := openSearchTestStore(t)
	owner, err := store.EnsureOwner(ctx, "search-network-dns")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	row, err := store.CreateDNSQuery(ctx, DNSQueryInput{
		WebhookID: webhook.ID,
		SourceID:  "search-network-dns",
		QName:     "lookup." + webhook.Slug + ".oob.test",
		QType:     "A",
		Channel:   webhook.Slug,
		RemoteIP:  "203.0.113.7",
	})
	if err != nil {
		t.Fatalf("dns query: %v", err)
	}
	if err := store.SetDNSQueryClientNetwork(ctx, row.Query.ID, "Cloudflare, Inc.", "AS13335"); err != nil {
		t.Fatalf("record network: %v", err)
	}
	hits, err := store.SearchInteractions(ctx, owner.ID, "cloudflare", "", 20)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 1 || hits[0].Protocol != protocolDNS {
		t.Fatalf("got %d hits, want the one DNS query from Cloudflare", len(hits))
	}
}
