package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	geoLookupTimeout    = 2500 * time.Millisecond
	geoCacheTTL         = 24 * time.Hour
	geoMaxResponseBytes = 16 << 10
	geoMaxFieldRunes    = 80
)

// ClientLocation is what the notification template knows about a caller's place
// and network. A caller is either Local (private address, never looked up) or
// carries whatever the providers returned; every field is optional.
type ClientLocation struct {
	City        string
	Country     string
	CountryCode string
	ASN         string
	Company     string
	Local       bool
}

// orgLine renders the network line as one value: "Example Company Inc.
// (AS9402)", or whichever half of it is known. The text is escaped here because
// the notification appends it verbatim.
func (l ClientLocation) orgLine() string {
	switch {
	case l.Company != "" && l.ASN != "":
		return telegramEscapeMarkdown(l.Company) + " (" + telegramEscapeMarkdown(l.ASN) + ")"
	case l.ASN != "":
		return telegramEscapeMarkdown(l.ASN)
	default:
		return telegramEscapeMarkdown(l.Company)
	}
}

// locationLine renders the caller's place as one value: country flag, city and
// country name, dropping whichever part the provider did not supply. The country
// code only feeds the flag, so a code without a name or a city says nothing and
// the line disappears entirely.
func (l ClientLocation) locationLine() string {
	parts := make([]string, 0, 2)
	if l.City != "" {
		parts = append(parts, telegramEscapeMarkdown(l.City))
	}
	if l.Country != "" {
		parts = append(parts, telegramEscapeMarkdown(l.Country))
	}
	if len(parts) == 0 {
		return ""
	}
	value := strings.Join(parts, ", ")
	if flag := countryFlag(l.CountryCode); flag != "" {
		value = flag + " " + value
	}
	return value
}

// countryFlag turns a two-letter ISO country code into the matching regional
// indicators. Anything else yields no flag, so a malformed code never renders
// as an unrelated country.
func countryFlag(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 2 {
		return ""
	}
	flag := make([]rune, 0, 2)
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return ""
		}
		flag = append(flag, 0x1F1E6+(r-'A'))
	}
	return string(flag)
}

type geoFetcher func(ctx context.Context, rawURL string) ([]byte, error)

type geoEntry struct {
	loc     ClientLocation
	expires time.Time
}

// geoResolver turns an address into a location, trying each provider in turn and
// remembering successes. Failures are deliberately not cached: a rate limit
// should not cost the next request its geolocation.
type geoResolver struct {
	mu      sync.Mutex
	entries map[string]geoEntry
	fetch   geoFetcher
	now     func() time.Time
}

func newGeoResolver(fetch geoFetcher) *geoResolver {
	return &geoResolver{
		entries: make(map[string]geoEntry),
		fetch:   fetch,
		now:     time.Now,
	}
}

type geoProvider struct {
	url   func(ip string) string
	parse func([]byte) (ClientLocation, error)
}

var geoProviders = []geoProvider{
	{
		url:   func(ip string) string { return "https://ipwho.is/" + ip },
		parse: parseIpwhoLocation,
	},
	{
		url:   func(ip string) string { return "https://ipinfo.io/" + ip + "/json" },
		parse: parseIpinfoLocation,
	},
}

// Lookup resolves an address to a location. The second result reports whether a
// location is known at all; local addresses count as known.
func (r *geoResolver) Lookup(ctx context.Context, rawIP string) (ClientLocation, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil {
		return ClientLocation{}, false
	}
	addr = addr.Unmap()
	if isPrivateAddr(addr) {
		return ClientLocation{Local: true}, true
	}

	key := addr.String()
	if loc, ok := r.cached(key); ok {
		return loc, true
	}

	for _, provider := range geoProviders {
		body, err := r.fetch(ctx, provider.url(key))
		if err != nil {
			continue
		}
		loc, err := provider.parse(body)
		if err != nil {
			continue
		}
		r.store(key, loc)
		return loc, true
	}
	return ClientLocation{}, false
}

func (r *geoResolver) cached(key string) (ClientLocation, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[key]
	if !ok || r.now().After(entry.expires) {
		return ClientLocation{}, false
	}
	return entry.loc, true
}

func (r *geoResolver) store(key string, loc ClientLocation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries[key] = geoEntry{loc: loc, expires: r.now().Add(geoCacheTTL)}
}

// clientLocation resolves the caller for a notification. It never fails the
// notification: an unresolvable address simply yields no location lines.
func (a *App) clientLocation(ctx context.Context, rawIP string) *ClientLocation {
	if a.geo == nil {
		return nil
	}
	loc, ok := a.geo.Lookup(ctx, rawIP)
	if !ok {
		return nil
	}
	return &loc
}

func isPrivateAddr(addr netip.Addr) bool {
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalMulticast()
}

func parseIpwhoLocation(body []byte) (ClientLocation, error) {
	var payload struct {
		Success     bool   `json:"success"`
		Country     string `json:"country"`
		CountryCode string `json:"country_code"`
		City        string `json:"city"`
		Connection  struct {
			ASN int    `json:"asn"`
			Org string `json:"org"`
		} `json:"connection"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ClientLocation{}, err
	}
	if !payload.Success {
		return ClientLocation{}, errors.New("ipwho.is reported failure")
	}
	loc := ClientLocation{
		City:        cleanGeoField(payload.City),
		Country:     cleanGeoField(payload.Country),
		CountryCode: cleanGeoField(payload.CountryCode),
		Company:     cleanGeoField(payload.Connection.Org),
	}
	if payload.Connection.ASN > 0 {
		loc.ASN = fmt.Sprintf("AS%d", payload.Connection.ASN)
	}
	return loc, nil
}

func parseIpinfoLocation(body []byte) (ClientLocation, error) {
	var payload struct {
		City        string `json:"city"`
		Country     string `json:"country"`
		CountryName string `json:"country_name"`
		Org         string `json:"org"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ClientLocation{}, err
	}
	loc := ClientLocation{
		City:        cleanGeoField(payload.City),
		Country:     cleanGeoField(payload.CountryName),
		CountryCode: cleanGeoField(payload.Country),
	}
	if asn, company := splitIpinfoOrg(payload.Org); asn != "" || company != "" {
		loc.ASN, loc.Company = asn, cleanGeoField(company)
	}
	return loc, nil
}

// splitIpinfoOrg splits "AS24638 Rambler Internet Holding LLC" into the ASN and
// the company name, tolerating an org without an ASN prefix.
func splitIpinfoOrg(org string) (string, string) {
	org = strings.TrimSpace(org)
	if !strings.HasPrefix(strings.ToUpper(org), "AS") {
		return "", org
	}
	fields := strings.SplitN(org, " ", 2)
	asn := strings.ToUpper(fields[0])
	digits := strings.TrimPrefix(asn, "AS")
	if digits == "" {
		return "", org
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return "", org
		}
	}
	if len(fields) == 1 {
		return asn, ""
	}
	return asn, strings.TrimSpace(fields[1])
}

func cleanGeoField(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	return string(runes[:min(len(runes), geoMaxFieldRunes)])
}

func fetchGeoBody(ctx context.Context, rawURL string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, geoLookupTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("geo provider returned %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, geoMaxResponseBytes))
}
