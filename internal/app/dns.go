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

	ev, status := a.readDNSIngestEvent(r)
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	// The channel owns its whole subtree, including the bare host itself: a
	// query for <slug>.<zone> is as much an interaction as <label>.<slug>.<zone>.
	if !underDNSZone(ev.QName, ev.Channel+"."+a.cfg.DNSZone) {
		w.WriteHeader(http.StatusAccepted) // out of the channel's own subtree
		return
	}

	webhook, status := a.dnsIngestChannel(r, ev)
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	w.WriteHeader(a.storeDNSIngest(r, webhook, ev))
}

// readDNSIngestEvent reads and checks the signed event. The status is 0 when
// the event may be stored, and the status to answer with otherwise.
func (a *App) readDNSIngestEvent(r *http.Request) (dnsEvent, int) {
	limit := a.cfg.MaxBodyBytes
	if limit <= 0 || limit > 64<<10 {
		limit = 64 << 10
	}
	body, truncated, err := readLimitedBody(r.Body, limit)
	if err != nil {
		return dnsEvent{}, http.StatusBadRequest
	}
	if truncated {
		return dnsEvent{}, http.StatusRequestEntityTooLarge
	}
	if !a.dnsSignatureValid(r, body) {
		return dnsEvent{}, http.StatusUnauthorized
	}
	ev, err := parseDNSEvent(body)
	if err != nil {
		return dnsEvent{}, http.StatusBadRequest
	}
	return ev, 0
}

// dnsIngestChannel resolves the channel to a stored webhook. An unknown channel
// is accepted without storing, as is a lookup that fails: the resolver must not
// be left waiting on the console's database.
func (a *App) dnsIngestChannel(r *http.Request, ev dnsEvent) (Webhook, int) {
	webhook, err := a.store.GetWebhookBySlug(r.Context(), ev.Channel)
	if err == nil {
		return webhook, 0
	}
	if !errors.Is(err, sql.ErrNoRows) {
		log.Printf("dns ingest: webhook %s: %v", ev.Channel, err)
	}
	return Webhook{}, http.StatusAccepted
}

// storeDNSIngest records the interaction and returns the status to answer with.
// A store failure is accepted rather than retried.
func (a *App) storeDNSIngest(r *http.Request, webhook Webhook, ev dnsEvent) int {
	publicID, err := randomBase62(32)
	if err != nil {
		return http.StatusInternalServerError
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
		At:        dnsIngestTime(ev),
	})
	if err != nil {
		log.Printf("dns ingest: store %s: %v", ev.Channel, err)
		return http.StatusAccepted
	}
	if webhook.TelegramEnabled && row.Inserted {
		a.notifyTelegramDNSAsync(webhook, row.Query, a.dnsDetailURL(r, webhook, row.Query))
	}
	return http.StatusNoContent
}

// dnsIngestTime prefers the clock the resolver put on the event, and falls back
// to now for an event that carries no readable time.
func dnsIngestTime(ev dnsEvent) time.Time {
	if ev.At == "" {
		return time.Now().UTC()
	}
	parsed, err := time.Parse(time.RFC3339Nano, ev.At)
	if err != nil {
		return time.Now().UTC()
	}
	return parsed.UTC()
}

// captureSlugFor resolves the webhook slug either from the request Host
// (<slug>.<zone>) or, for older payloads, from the /at/<slug> path.
func (a *App) captureSlugFor(r *http.Request) (string, bool) {
	if slug, ok := hostSlug(r.Host, a.cfg.DNSZone); ok {
		return slug, true
	}
	return captureSlug(r.URL.Path)
}

// dnsDetailURL keeps the notification link on the console host even when the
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
