package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const ipwhoMoscow = `{"success":true,"country":"Russia","country_code":"RU","city":"Moscow","connection":{"asn":24638,"org":"Rambler Internet Holding LLC"}}`
const ipinfoMoscow = `{"city":"Moscow","region":"Moscow","country":"RU","org":"AS24638 Rambler Internet Holding LLC"}`

func TestParseIpwhoLocation(t *testing.T) {
	loc, err := parseIpwhoLocation([]byte(ipwhoMoscow))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if loc.City != "Moscow" || loc.CountryCode != "RU" {
		t.Fatalf("place = %q/%q, want Moscow/RU", loc.City, loc.CountryCode)
	}
	if loc.Country != "Russia" {
		t.Fatalf("country = %q, want Russia", loc.Country)
	}
	if loc.ASN != "AS24638" {
		t.Fatalf("asn = %q, want AS24638", loc.ASN)
	}
	if loc.Company != "Rambler Internet Holding LLC" {
		t.Fatalf("company = %q", loc.Company)
	}
}

func TestParseIpwhoLocationKeepsOnlyRealASNumbers(t *testing.T) {
	cases := []struct {
		asn  string
		want string
	}{
		{"0", ""},
		{"1", "AS1"},
	}
	for _, tc := range cases {
		body := `{"success":true,"city":"Moscow","connection":{"asn":` + tc.asn + `,"org":"Local"}}`
		loc, err := parseIpwhoLocation([]byte(body))
		if err != nil {
			t.Fatalf("parse asn %s: %v", tc.asn, err)
		}
		if loc.ASN != tc.want {
			t.Fatalf("asn %s rendered as %q, want %q", tc.asn, loc.ASN, tc.want)
		}
	}
}

func TestParseIpwhoLocationRejectsFailure(t *testing.T) {
	_, err := parseIpwhoLocation([]byte(`{"success":false,"message":"Rate limit exceeded"}`))
	if err == nil {
		t.Fatal("want error for success:false payload")
	}
}

func TestParseIpinfoLocation(t *testing.T) {
	loc, err := parseIpinfoLocation([]byte(ipinfoMoscow))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if loc.City != "Moscow" || loc.CountryCode != "RU" {
		t.Fatalf("place = %q/%q, want Moscow/RU", loc.City, loc.CountryCode)
	}
	if loc.ASN != "AS24638" || loc.Company != "Rambler Internet Holding LLC" {
		t.Fatalf("asn/company = %q/%q", loc.ASN, loc.Company)
	}
}

func TestParseIpinfoLocationToleratesMissingOrg(t *testing.T) {
	loc, err := parseIpinfoLocation([]byte(`{"city":"Belgrade","country":"RS"}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if loc.City != "Belgrade" || loc.ASN != "" || loc.Company != "" {
		t.Fatalf("unexpected values: %+v", loc)
	}
}

func TestPrivateAddressIsLocalWithoutLookup(t *testing.T) {
	fetches := 0
	resolver := newGeoResolver(func(context.Context, string) ([]byte, error) {
		fetches++
		return []byte(ipwhoMoscow), nil
	})
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.9", "192.168.1.4", "::1", "fe80::1", "fd00::1"} {
		loc, ok := resolver.Lookup(context.Background(), ip)
		if !ok || !loc.Local {
			t.Fatalf("%s: want local location, got %+v ok=%v", ip, loc, ok)
		}
	}
	if fetches != 0 {
		t.Fatalf("private addresses triggered %d provider fetches, want 0", fetches)
	}
}

func TestLookupFallsBackToSecondProvider(t *testing.T) {
	var urls []string
	resolver := newGeoResolver(func(_ context.Context, rawURL string) ([]byte, error) {
		urls = append(urls, rawURL)
		if strings.Contains(rawURL, "ipwho.is") {
			return nil, errors.New("rate limited")
		}
		return []byte(ipinfoMoscow), nil
	})

	loc, ok := resolver.Lookup(context.Background(), "81.19.83.232")
	if !ok {
		t.Fatal("want a known location after fallback")
	}
	if loc.ASN != "AS24638" {
		t.Fatalf("asn = %q, want AS24638", loc.ASN)
	}
	if len(urls) != 2 || !strings.Contains(urls[0], "ipwho.is") || !strings.Contains(urls[1], "ipinfo.io") {
		t.Fatalf("provider order = %v, want ipwho.is then ipinfo.io", urls)
	}
}

func TestLookupReportsUnknownWhenEveryProviderFails(t *testing.T) {
	resolver := newGeoResolver(func(context.Context, string) ([]byte, error) {
		return nil, errors.New("offline")
	})
	if loc, ok := resolver.Lookup(context.Background(), "81.19.83.232"); ok || loc.Local {
		t.Fatalf("want unknown location, got %+v ok=%v", loc, ok)
	}
}

func TestLookupCachesResultPerAddress(t *testing.T) {
	fetches := 0
	resolver := newGeoResolver(func(context.Context, string) ([]byte, error) {
		fetches++
		return []byte(ipwhoMoscow), nil
	})
	for i := 0; i < 3; i++ {
		if _, ok := resolver.Lookup(context.Background(), "81.19.83.232"); !ok {
			t.Fatal("want cached location")
		}
	}
	if fetches != 1 {
		t.Fatalf("fetches = %d, want 1", fetches)
	}
}

func TestLookupRetriesAfterFailureCacheExpiry(t *testing.T) {
	fetches := 0
	failing := true
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	resolver := newGeoResolver(func(context.Context, string) ([]byte, error) {
		fetches++
		if failing {
			return nil, errors.New("offline")
		}
		return []byte(ipwhoMoscow), nil
	})
	resolver.now = func() time.Time { return now }

	if _, ok := resolver.Lookup(context.Background(), "81.19.83.232"); ok {
		t.Fatal("first lookup should be unknown")
	}
	failing = false
	now = now.Add(time.Minute)
	if _, ok := resolver.Lookup(context.Background(), "81.19.83.232"); !ok {
		t.Fatal("a failed lookup must not be cached")
	}
	// Both providers are tried on each failed lookup, so the retry (1 fetch,
	// served by the first provider) on top of the earlier two is 3.
	if fetches != 3 {
		t.Fatalf("fetches = %d, want 3", fetches)
	}
}

func TestClientLocationRendersFlagCityAndCountry(t *testing.T) {
	cases := []struct {
		name string
		loc  ClientLocation
		want string
	}{
		{"city and country", ClientLocation{City: "Moscow", Country: "Russia", CountryCode: "RU"}, "🇷🇺 Moscow, Russia"},
		{"country without a city", ClientLocation{Country: "Russia", CountryCode: "RU"}, "🇷🇺 Russia"},
		{"city without a country", ClientLocation{City: "Belgrade", Country: "Serbia", CountryCode: "RS"}, "🇷🇸 Belgrade, Serbia"},
		{"city and code but no country name", ClientLocation{City: "Belgrade", CountryCode: "RS"}, "🇷🇸 Belgrade"},
		{"no flag without a country code", ClientLocation{City: "Moscow", Country: "Russia"}, "Moscow, Russia"},
		{"a code alone names no place", ClientLocation{CountryCode: "RU"}, ""},
		{"lowercase code still reads as a country", ClientLocation{Country: "Serbia", CountryCode: "rs"}, "🇷🇸 Serbia"},
		{"provider text is escaped", ClientLocation{City: "Saint_Petersburg", Country: "Russia", CountryCode: "RU"}, `🇷🇺 Saint\_Petersburg, Russia`},
		{"nothing known", ClientLocation{}, ""},
	}
	for _, tc := range cases {
		if got := tc.loc.locationLine(); got != tc.want {
			t.Fatalf("%s: locationLine = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCountryFlagNeedsTwoLetters(t *testing.T) {
	cases := []struct{ code, want string }{
		{"RU", "🇷🇺"},
		{"ru", "🇷🇺"},
		{"RS", "🇷🇸"},
		{"AZ", "🇦🇿"},
		{"ZZ", "🇿🇿"},
		{"A1", ""},
		{"", ""},
		{"R", ""},
		{"RUS", ""},
		{"R1", ""},
	}
	for _, tc := range cases {
		if got := countryFlag(tc.code); got != tc.want {
			t.Fatalf("countryFlag(%q) = %q, want %q", tc.code, got, tc.want)
		}
	}
}

func TestParseIpinfoLocationKeepsTheCountryName(t *testing.T) {
	loc, err := parseIpinfoLocation([]byte(`{"city":"Moscow","country":"RU","country_name":"Russia"}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if loc.Country != "Russia" {
		t.Fatalf("country = %q, want Russia", loc.Country)
	}
}

func TestTelegramMetaIncludesGeolocation(t *testing.T) {
	loc := &ClientLocation{City: "Moscow", Country: "Russia", CountryCode: "RU", ASN: "AS24638", Company: "Rambler Internet Holding LLC"}
	meta := telegramMetaLines(
		protocolHTTP,
		Webhook{Slug: "magnetic-meteor-ig"},
		"81.19.83.232",
		time.Date(2026, 6, 19, 12, 34, 56, 0, time.UTC),
		loc,
		"",
		"",
	)
	want := []string{
		"📡 *IP*: 81.19.83.232",
		"📍 *Location*: 🇷🇺 Moscow, Russia",
		"🏢 *Org*: Rambler Internet Holding LLC (AS24638)",
	}
	for _, line := range want {
		if !strings.Contains(meta, line) {
			t.Fatalf("meta is missing %q:\n%s", line, meta)
		}
	}
	if strings.Contains(meta, "*ASN*") {
		t.Fatalf("the network line is called Org, not ASN:\n%s", meta)
	}
	ip := strings.Index(meta, "*IP*")
	loca := strings.Index(meta, "*Location*")
	org := strings.Index(meta, "*Org*")
	if ip < 0 || loca < ip || org < loca {
		t.Fatalf("line order must be IP, Location, Org:\n%s", meta)
	}
}

func TestTelegramMetaBareNotificationKeepsThreeLines(t *testing.T) {
	meta := telegramMetaLines(
		protocolHTTP,
		Webhook{Slug: "magnetic-meteor-ig"},
		"81.19.83.232",
		time.Date(2026, 6, 19, 12, 34, 56, 0, time.UTC),
		nil,
		"",
		"",
	)
	want := "🌐 HTTP // magnetic-meteor-ig\n📡 *IP*: 81.19.83.232\n📆 *Time*: 19 Jun 2026 12:34:56"
	if meta != want {
		t.Fatalf("meta = %q, want %q", meta, want)
	}
}

func TestTelegramMessagesCarryLocationIntoFirstChunk(t *testing.T) {
	headers, err := json.Marshal(map[string][]string{"User-Agent": {"curl/8.0"}})
	if err != nil {
		t.Fatal(err)
	}
	loc := &ClientLocation{City: "Moscow", Country: "Russia", CountryCode: "RU", ASN: "AS24638", Company: "Rambler Internet Holding LLC"}
	messages := buildTelegramRequestMessages(
		Webhook{Slug: "magnetic-meteor-ig"},
		CapturedRequest{Method: "GET", Path: "/at/magnetic-meteor-ig/collect", RemoteIP: "81.19.83.232", Headers: headers, CreatedAt: time.Now()},
		"webhooks.altperfect.com",
		"https://webhooks.altperfect.com/at/magnetic-meteor-ig/x",
		loc,
	)
	if len(messages) != 1 {
		t.Fatalf("message count = %d, want 1", len(messages))
	}
	for _, line := range []string{"📡 *IP*: 81.19.83.232", "📍 *Location*: 🇷🇺 Moscow, Russia", "🏢 *Org*: Rambler Internet Holding LLC (AS24638)"} {
		if !strings.Contains(messages[0], line) {
			t.Fatalf("message is missing %q:\n%s", line, messages[0])
		}
	}
	if !strings.Contains(messages[0], "📍 *Location*: 🇷🇺 Moscow, Russia") {
		t.Fatalf("the location line must ride along with the request:\n%s", messages[0])
	}
	if strings.Contains(messages[0], "Part ") {
		t.Fatalf("a single-message notification must not be labelled a part:\n%s", messages[0])
	}
}

func TestTelegramMetaEscapesMarkdownFromProviderText(t *testing.T) {
	loc := &ClientLocation{
		City:        "Moscow",
		CountryCode: "RU",
		ASN:         "AS24638",
		Company:     "Rambler_Internet *Holding* [LLC]",
	}
	meta := telegramMetaLines(
		protocolHTTP,
		Webhook{Slug: "magnetic-meteor-ig"},
		"81.19.83.232",
		time.Date(2026, 6, 19, 12, 34, 56, 0, time.UTC),
		loc,
		"",
		"",
	)
	if !strings.Contains(meta, `Rambler\_Internet \*Holding\* \[LLC\]`) {
		t.Fatalf("provider text must be markdown-escaped so Telegram accepts the message:\n%s", meta)
	}
}

func TestFetchGeoBodyReadsProviderJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(ipwhoMoscow))
	}))
	defer server.Close()

	body, err := fetchGeoBody(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if string(body) != ipwhoMoscow {
		t.Fatalf("body = %q", body)
	}
}

func TestFetchGeoBodyRejectsNon200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	if _, err := fetchGeoBody(context.Background(), server.URL); err == nil {
		t.Fatal("want error for a 429 response")
	}
}

func TestFetchGeoBodyCapsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("a"), geoMaxResponseBytes*2))
	}))
	defer server.Close()

	body, err := fetchGeoBody(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(body) != geoMaxResponseBytes {
		t.Fatalf("body length = %d, want the %d byte cap", len(body), geoMaxResponseBytes)
	}
}

func TestClientLocationUsesResolver(t *testing.T) {
	app := &App{geo: newGeoResolver(func(context.Context, string) ([]byte, error) {
		return []byte(ipwhoMoscow), nil
	})}
	loc := app.clientLocation(context.Background(), "81.19.83.232")
	if loc == nil || loc.ASN != "AS24638" {
		t.Fatalf("loc = %+v, want the resolved ASN", loc)
	}
}

func TestClientLocationIsNilWhenUnknown(t *testing.T) {
	app := &App{geo: newGeoResolver(func(context.Context, string) ([]byte, error) {
		return nil, errors.New("offline")
	})}
	if loc := app.clientLocation(context.Background(), "81.19.83.232"); loc != nil {
		t.Fatalf("loc = %+v, want nil so the message keeps the old template", loc)
	}
}

func TestClientLocationIsNilWithoutResolver(t *testing.T) {
	app := &App{}
	if loc := app.clientLocation(context.Background(), "81.19.83.232"); loc != nil {
		t.Fatalf("loc = %+v, want nil", loc)
	}
}

func TestClientLocationTruncatesTheCompanyName(t *testing.T) {
	long := strings.Repeat("x", geoMaxFieldRunes+20)
	loc := ClientLocation{Company: cleanGeoField(long)}
	if runes := []rune(loc.Company); len(runes) != geoMaxFieldRunes {
		t.Fatalf("company runes = %d, want %d", len(runes), geoMaxFieldRunes)
	}
	if strings.Contains(loc.Company, "  ") {
		t.Fatalf("company keeps collapsed whitespace: %q", loc.Company)
	}
}

func TestSplitIpinfoOrgEdges(t *testing.T) {
	cases := []struct{ org, asn, company string }{
		{"AS24638 Rambler Internet Holding LLC", "AS24638", "Rambler Internet Holding LLC"},
		{"as24638 lower case", "AS24638", "lower case"},
		{"AS24638", "AS24638", ""},
		{"AS12X Bad", "", "AS12X Bad"},
		{"AS", "", "AS"},
		{"Rambler LLC", "", "Rambler LLC"},
	}
	for _, tc := range cases {
		asn, company := splitIpinfoOrg(tc.org)
		if asn != tc.asn || company != tc.company {
			t.Fatalf("%q -> (%q, %q), want (%q, %q)", tc.org, asn, company, tc.asn, tc.company)
		}
	}
}

func TestBuildTelegramRequestMessagesLabelsParts(t *testing.T) {
	headers, err := json.Marshal(map[string][]string{"User-Agent": {"curl/8.0"}})
	if err != nil {
		t.Fatal(err)
	}
	loc := &ClientLocation{City: "Moscow", CountryCode: "RU", ASN: "AS24638"}
	messages := buildTelegramRequestMessages(
		Webhook{Slug: "magnetic-meteor-ig"},
		CapturedRequest{
			Method:    "POST",
			Path:      "/at/magnetic-meteor-ig/login",
			RemoteIP:  "81.19.83.232",
			Headers:   headers,
			Body:      bytes.Repeat([]byte("a"), telegramMessageLimit*2),
			CreatedAt: time.Now(),
		},
		"webhooks.altperfect.com",
		"",
		loc,
	)
	if len(messages) < 2 {
		t.Fatalf("message count = %d, want the body split across parts", len(messages))
	}
	if !strings.Contains(messages[0], fmt.Sprintf("Part 1/%d", len(messages))) || !strings.Contains(messages[0], "*Org*: AS24638") {
		t.Fatalf("first part lacks its label or the geolocation:\n%.200s", messages[0])
	}
	if !strings.HasPrefix(messages[1], fmt.Sprintf("🌐 HTTP // magnetic-meteor-ig\nPart 2/%d\n\n", len(messages))) {
		t.Fatalf("second part prefix = %q", messages[1][:min(len(messages[1]), 60)])
	}
}

func TestLookupRejectsUnparsableAddress(t *testing.T) {
	resolver := newGeoResolver(func(context.Context, string) ([]byte, error) {
		t.Fatal("an unparsable address must not reach a provider")
		return nil, nil
	})
	if _, ok := resolver.Lookup(context.Background(), "not-an-ip"); ok {
		t.Fatal("want unknown for an unparsable address")
	}
}

func TestParseIpinfoLocationKeepsSingleSidedOrg(t *testing.T) {
	companyOnly, err := parseIpinfoLocation([]byte(`{"city":"Belgrade","country":"RS","org":"Rambler LLC"}`))
	if err != nil {
		t.Fatal(err)
	}
	if companyOnly.ASN != "" || companyOnly.Company != "Rambler LLC" {
		t.Fatalf("company-only org = %+v", companyOnly)
	}
	asnOnly, err := parseIpinfoLocation([]byte(`{"city":"Belgrade","country":"RS","org":"AS24638"}`))
	if err != nil {
		t.Fatal(err)
	}
	if asnOnly.ASN != "AS24638" || asnOnly.Company != "" {
		t.Fatalf("asn-only org = %+v", asnOnly)
	}
}

func TestSplitIpinfoOrgAcceptsZeroes(t *testing.T) {
	asn, company := splitIpinfoOrg("AS2400 Zero Corp")
	if asn != "AS2400" || company != "Zero Corp" {
		t.Fatalf("(%q, %q), want AS2400 / Zero Corp", asn, company)
	}
}

func TestCleanGeoFieldKeepsExactLength(t *testing.T) {
	exact := strings.Repeat("y", geoMaxFieldRunes)
	if got := cleanGeoField(exact); got != exact {
		t.Fatalf("a %d-rune value must survive unchanged, got %d runes", geoMaxFieldRunes, len([]rune(got)))
	}
}
