package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

// DNS ingest turns dnsoob's pushed queries into console rows.
//
// dnsoob runs on the same host and signs every event with a shared secret, so
// this endpoint is not part of the public API surface. It fails closed: no
// zone or no secret means no endpoint at all.

const dnsIngestPath = "/internal/dns-events"

type dnsEvent struct {
	QName    string `json:"qname"`
	QType    string `json:"qtype"`
	RemoteIP string `json:"remote_ip"`
	Channel  string `json:"channel"`
	PublicID string `json:"public_id"`
	Answer   string `json:"answer"`
	TTL      int    `json:"ttl"`
	At       string `json:"at"`
}

func parseDNSEvent(body []byte) (dnsEvent, error) {
	var ev dnsEvent
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ev); err != nil {
		return dnsEvent{}, fmt.Errorf("decode: %w", err)
	}
	ev.QName = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ev.QName), "."))
	ev.QType = strings.ToUpper(strings.TrimSpace(ev.QType))
	ev.Channel = strings.ToLower(strings.TrimSpace(ev.Channel))
	ev.PublicID = strings.TrimSpace(ev.PublicID)

	if !validateSlug(ev.Channel) {
		return dnsEvent{}, errors.New("invalid channel")
	}
	if ev.QName == "" || len(ev.QName) > 255 {
		return dnsEvent{}, errors.New("invalid qname")
	}
	if ev.QType == "" || len(ev.QType) > 10 {
		return dnsEvent{}, errors.New("invalid qtype")
	}
	for _, r := range ev.QType {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return dnsEvent{}, errors.New("invalid qtype")
		}
	}
	if net.ParseIP(ev.RemoteIP) == nil {
		return dnsEvent{}, errors.New("invalid remote_ip")
	}
	if ev.PublicID == "" || len(ev.PublicID) > 64 {
		return dnsEvent{}, errors.New("invalid public_id")
	}
	for _, r := range ev.PublicID {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-'
		if !ok {
			return dnsEvent{}, errors.New("invalid public_id")
		}
	}
	return ev, nil
}

// hostSlug maps <slug>.<zone> to a slug, accepting a port and a trailing dot.
func hostSlug(host, zone string) (string, bool) {
	zone = hostOnly(zone)
	host = hostOnly(host)
	if zone == "" || host == "" {
		return "", false
	}
	suffix := "." + zone
	if !strings.HasSuffix(host, suffix) {
		return "", false
	}
	label := strings.TrimSuffix(host, suffix)
	if label == "" || strings.Contains(label, ".") || !validateSlug(label) {
		return "", false
	}
	return label, true
}

// hostOnly is a host as names are compared: no port, no case, no root dot.
func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
}

// underDNSZone says whether the host belongs to the capture zone, whatever its
// label count — the wildcard certificate covers one label, so a deeper name is
// still a capture host even though it names no webhook.
func underDNSZone(host, zone string) bool {
	zone = hostOnly(zone)
	host = hostOnly(host)
	if zone == "" || host == "" {
		return false
	}
	return host == zone || strings.HasSuffix(host, "."+zone)
}

func signBody(secret, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *App) dnsEnabled() bool {
	return a.cfg.DNSZone != "" && len(a.cfg.DNSSecret) > 0
}

func (a *App) dnsSignatureValid(r *http.Request, body []byte) bool {
	if len(a.cfg.DNSSecret) == 0 {
		return false
	}
	got := strings.ToLower(strings.TrimSpace(r.Header.Get("X-DNSOOB-Signature")))
	if got == "" {
		return false
	}
	return constantEqual(got, signBody(a.cfg.DNSSecret, body))
}

func (a *App) handleDNSIngest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.dnsEnabled() {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	limit := a.cfg.MaxBodyBytes
	if limit <= 0 || limit > 64<<10 {
		limit = 64 << 10
	}
	body, truncated, err := readLimitedBody(r.Body, limit)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if truncated {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	if !a.dnsSignatureValid(r, body) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	ev, err := parseDNSEvent(body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// The channel owns its whole subtree, including the bare host itself: a
	// query for <slug>.<zone> is as much an interaction as <label>.<slug>.<zone>.
	own := ev.Channel + "." + a.cfg.DNSZone
	if ev.QName != own && !strings.HasSuffix(ev.QName, "."+own) {
		w.WriteHeader(http.StatusAccepted) // out of the channel's own subtree
		return
	}

	webhook, err := a.store.GetWebhookBySlug(r.Context(), ev.Channel)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(http.StatusAccepted) // unknown channel: accept, do not store
			return
		}
		log.Printf("dns ingest: webhook %s: %v", ev.Channel, err)
		w.WriteHeader(http.StatusAccepted)
		return
	}

	publicID, err := randomBase62(32)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	at := time.Now().UTC()
	if ev.At != "" {
		if parsed, perr := time.Parse(time.RFC3339Nano, ev.At); perr == nil {
			at = parsed.UTC()
		}
	}
	row, err := a.store.CreateDNSQuery(r.Context(), DNSQueryInput{
		WebhookID: webhook.ID,
		PublicID:  publicID,
		SourceID:  ev.PublicID,
		QName:     ev.QName,
		QType:     ev.QType,
		Channel:   ev.Channel,
		RemoteIP:  ev.RemoteIP,
		Answer:    ev.Answer,
		TTL:       ev.TTL,
		At:        at,
	})
	if err != nil {
		log.Printf("dns ingest: store %s: %v", ev.Channel, err)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if row.Inserted {
		a.publishCapture(webhook, "dns", dnsInteraction(row.Query))
	}
	go a.recordDNSQueryNetwork(r.Context(), row.Query.ID, row.Query.RemoteIP)

	if webhook.TelegramEnabled && row.Inserted {
		a.notifyTelegramDNSAsync(webhook, row.Query, a.requestHostURL(r), a.dnsDetailURL(r, webhook, row.Query))
	}
	w.WriteHeader(http.StatusNoContent)
}

// captureSlugFor resolves the webhook slug either from the request Host
// (<slug>.<zone>) or, for older payloads, from the /at/<slug> path.
func (a *App) captureSlugFor(r *http.Request) (string, bool) {
	if slug, ok := hostSlug(r.Host, a.cfg.DNSZone); ok {
		return slug, true
	}
	return captureSlug(r.URL.Path)
}

// dnsDetailURL and requestHostURL keep links on the console host even when the
// interaction arrived on a capture host.
func (a *App) dnsDetailURL(r *http.Request, webhook Webhook, q DNSQuery) string {
	return fmt.Sprintf("%s/at/%s/%s", a.consoleBaseURL(r), webhook.Slug, q.PublicID)
}

func (a *App) consoleBaseURL(r *http.Request) string {
	if a.cfg.PublicBaseURL != "" {
		return a.cfg.PublicBaseURL
	}
	return a.baseURL(r)
}

func (a *App) requestHostURL(r *http.Request) string {
	return a.consoleBaseURL(r)
}
