package app

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// One stream carries both protocols: a callback and a lookup for the same
// webhook arrive on the same connection, each naming the webhook it belongs to.
func TestOwnerStreamPushesBothProtocols(t *testing.T) {
	srv, app := newLiveApp(t)
	defer srv.Close()
	console := newConsoleSession(t, srv)

	stream := openStream(t, console.client, srv.URL+"/api/stream")
	defer stream.Close()

	postCapture(t, console, srv.URL+"/at/"+console.slug+"/beacon")

	first := readSSE(t, stream)
	payload := decodeStreamPayload(t, first.data)
	if payload.Slug != console.slug || payload.Protocol != "http" {
		t.Fatalf("payload = %s/%s want %s/http", payload.Slug, payload.Protocol, console.slug)
	}
	if payload.Item.Path != "/at/"+console.slug+"/beacon" || payload.Item.Method != http.MethodPost {
		t.Fatalf("item = %+v want the stored request", payload.Item)
	}

	postDNSEvent(t, app, srv.URL, `{"qname":"x.`+console.slug+`.oob.altperfect.com","qtype":"A","remote_ip":"203.0.113.9","channel":"`+console.slug+`","public_id":"evt-1","at":"2026-12-12T17:21:53Z","ttl":60}`)

	second := readSSE(t, stream)
	payload = decodeStreamPayload(t, second.data)
	if payload.Protocol != "dns" || payload.Item.QType != "A" {
		t.Fatalf("payload = %s/%+v want dns/A", payload.Protocol, payload.Item)
	}
	if payload.Item.QName != "x."+console.slug+".oob.altperfect.com" {
		t.Fatalf("qname = %q want the stored query", payload.Item.QName)
	}

	// The id is what Last-Event-ID sends back after a reconnect: two events
	// must be numbered, and the number must rise.
	before, err := strconv.ParseInt(first.id, 10, 64)
	if err != nil {
		t.Fatalf("first frame id = %q want a number", first.id)
	}
	after, err := strconv.ParseInt(second.id, 10, 64)
	if err != nil {
		t.Fatalf("second frame id = %q want a number", second.id)
	}
	if after <= before {
		t.Fatalf("ids %d then %d did not rise", before, after)
	}
}

// An idle stream says something so a proxy keeps it open, and what it says is a
// comment: a client parses no event out of it, so a quiet console stays quiet
// instead of redrawing on a timer.
func TestIdleStreamHeartbeatsWithoutInventingAnEvent(t *testing.T) {
	srv, _ := newLiveAppWithHeartbeat(t, 30*time.Millisecond)
	defer srv.Close()
	console := newConsoleSession(t, srv)

	resp, err := console.client.Get(srv.URL + "/api/stream")
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d want 200", resp.StatusCode)
	}

	lines := make(chan string, 16)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()

	heartbeat := false
	for waited := false; !waited; {
		select {
		case line, open := <-lines:
			if !open {
				waited = true
				break
			}
			if strings.HasPrefix(line, "event:") {
				t.Fatalf("an idle stream announced an event: %q", line)
			}
			if strings.HasPrefix(line, ": keep-alive") {
				heartbeat = true
				waited = true
			}
		case <-time.After(3 * time.Second):
			waited = true
		}
	}
	if !heartbeat {
		t.Fatal("no keep-alive within 3s: a proxy would close the idle stream")
	}
}

// A capture nobody stored is not announced: the customer sees an alert for a
// row that exists, not for a request the console refused.
func TestOwnerStreamStaysSilentForARefusedIngest(t *testing.T) {
	srv, _ := newLiveApp(t)
	defer srv.Close()
	console := newConsoleSession(t, srv)

	stream := openStream(t, console.client, srv.URL+"/api/stream")
	defer stream.Close()

	body := strings.NewReader(`{"qname":"x.` + console.slug + `.oob.altperfect.com","qtype":"A"}`)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/internal/dns-events", body)
	if err != nil {
		t.Fatalf("build unsigned ingest: %v", err)
	}
	resp, err := console.client.Do(req)
	if err != nil {
		t.Fatalf("unsigned ingest: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		t.Fatal("an unsigned ingest was accepted")
	}
	if frame := readSSEAfter(t, stream, 300*time.Millisecond); frame != nil {
		t.Fatalf("a refused ingest was announced: %+v", frame)
	}
}

// A stream belongs to one owner: another console's capture never reaches it.
func TestOwnerStreamDoesNotCrossOwners(t *testing.T) {
	srv, _ := newLiveApp(t)
	defer srv.Close()
	mine := newConsoleSession(t, srv)
	theirs := newConsoleSession(t, srv)
	if mine.slug == theirs.slug {
		t.Fatal("two sessions shared a webhook")
	}

	stream := openStream(t, mine.client, srv.URL+"/api/stream")
	defer stream.Close()

	postCapture(t, theirs, srv.URL+"/at/"+theirs.slug+"/x")
	if frame := readSSEAfter(t, stream, 300*time.Millisecond); frame != nil {
		t.Fatalf("another owner's capture was delivered: %+v", frame)
	}

	postCapture(t, mine, srv.URL+"/at/"+mine.slug+"/x")
	if got := decodeStreamPayload(t, readSSE(t, stream).data).Slug; got != mine.slug {
		t.Fatalf("payload = %s want %s", got, mine.slug)
	}
}

// A share link gets a stream for its own webhook only, and only with its token.
func TestShareStreamIsScopedToItsWebhook(t *testing.T) {
	srv, _ := newLiveApp(t)
	defer srv.Close()
	console := newConsoleSession(t, srv)
	shareID := enableSharing(t, console, srv.URL)

	without := getStatusAndClose(t, console.client, srv.URL+"/api/share/"+console.slug+"/stream")
	if without != http.StatusForbidden {
		t.Fatalf("status without token = %d want 403", without)
	}

	guest := &http.Client{Jar: mustJar(t)}
	stream := openStream(t, guest, srv.URL+"/api/share/"+console.slug+"/stream?id="+shareID)
	defer stream.Close()

	postCapture(t, console, srv.URL+"/at/"+console.slug+"/shared")
	payload := decodeStreamPayload(t, readSSE(t, stream).data)
	if payload.Slug != console.slug || payload.Item.Path != "/at/"+console.slug+"/shared" {
		t.Fatalf("payload = %s %+v want %s /shared", payload.Slug, payload.Item, console.slug)
	}
}

type sseFrame struct {
	id    string
	event string
	data  string
}

type consoleSession struct {
	client *http.Client
	csrf   string
	slug   string
}

func newLiveApp(t *testing.T) (*httptest.Server, *App) {
	t.Helper()
	return newLiveAppWithHeartbeat(t, 0)
}

func newLiveAppWithHeartbeat(t *testing.T, beat time.Duration) (*httptest.Server, *App) {
	t.Helper()
	store, _ := openDNSTestStore(t)
	a := New(Config{
		DNSZone:       "oob.altperfect.com",
		DNSSecret:     []byte("test-secret"),
		CookieName:    "console_owner",
		AppSecret:     []byte("test-app-secret"),
		MaxBodyBytes:  4096,
		StaticDir:     t.TempDir(),
		LiveHeartbeat: beat,
	}, store)
	return httptest.NewServer(a), a
}

// newConsoleSession is one browser: a cookie that decides the owner, the CSRF
// token that browser would hold, and a webhook created through the real API.
func newConsoleSession(t *testing.T, srv *httptest.Server) consoleSession {
	t.Helper()
	client := &http.Client{Jar: mustJar(t)}

	resp, err := client.Get(srv.URL + "/api/session")
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	var session struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	resp.Body.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/webhooks", nil)
	if err != nil {
		t.Fatalf("build create: %v", err)
	}
	req.Header.Set("X-CSRF-Token", session.CSRFToken)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	var created struct {
		Webhook struct {
			Slug string `json:"slug"`
		} `json:"webhook"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode webhook: %v", err)
	}
	resp.Body.Close()
	if created.Webhook.Slug == "" {
		t.Fatal("created webhook has no slug")
	}
	return consoleSession{client: client, csrf: session.CSRFToken, slug: created.Webhook.Slug}
}

// enableSharing turns the share link on and returns the token the link carries.
func enableSharing(t *testing.T, console consoleSession, base string) string {
	t.Helper()
	body := strings.NewReader(`{"enabled":true}`)
	req, err := http.NewRequest(http.MethodPatch, base+"/api/webhooks/"+console.slug+"/share", body)
	if err != nil {
		t.Fatalf("build patch: %v", err)
	}
	req.Header.Set("X-CSRF-Token", console.csrf)
	req.Header.Set("Content-Type", "application/json")
	resp, err := console.client.Do(req)
	if err != nil {
		t.Fatalf("patch webhook: %v", err)
	}
	var updated struct {
		Webhook struct {
			ShareURL *string `json:"shareUrl"`
		} `json:"webhook"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&updated); err != nil {
		t.Fatalf("decode patched webhook: %v", err)
	}
	resp.Body.Close()
	if updated.Webhook.ShareURL == nil {
		t.Fatal("sharing was enabled but no share URL came back")
	}
	parsed, err := url.Parse(*updated.Webhook.ShareURL)
	if err != nil {
		t.Fatalf("parse share url: %v", err)
	}
	token := parsed.Query().Get("id")
	if token == "" {
		t.Fatalf("share url %q carries no token", *updated.Webhook.ShareURL)
	}
	return token
}

func postCapture(t *testing.T, console consoleSession, target string) {
	t.Helper()
	resp, err := console.client.Post(target, "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatalf("capture %s: %v", target, err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		t.Fatalf("capture %s = %d", target, resp.StatusCode)
	}
}

// postDNSEvent signs an ingest exactly as the resolver does, so the test
// exercises the real boundary rather than the handler behind it.
func postDNSEvent(t *testing.T, app *App, base, payload string) {
	t.Helper()
	body := []byte(payload)
	req, err := http.NewRequest(http.MethodPost, base+"/internal/dns-events", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("build dns event: %v", err)
	}
	req.Header.Set("X-DNSOOB-Signature", signBody(app.cfg.DNSSecret, body))
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatalf("post dns event: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("dns ingest = %d want 204", resp.StatusCode)
	}
}

func mustJar(t *testing.T) http.CookieJar {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return jar
}

func openStream(t *testing.T, client *http.Client, url string) *streamReader {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type = %q want text/event-stream", ct)
	}
	if got := resp.Header.Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering = %q want no (nginx buffers streams otherwise)", got)
	}
	s := &streamReader{resp: resp, reader: bufio.NewReader(resp.Body), frames: make(chan sseFrame, 8)}
	go s.pump()
	return s
}

// streamReader drains the connection in one goroutine. Two readers on one body
// would race for the same bytes and a frame would vanish into the loser.
type streamReader struct {
	resp   *http.Response
	reader *bufio.Reader
	frames chan sseFrame
}

func (s *streamReader) Close() { s.resp.Body.Close() }

func (s *streamReader) pump() {
	defer close(s.frames)
	for {
		frame, err := s.nextFrame()
		if err != nil {
			return
		}
		s.frames <- frame
	}
}

func readSSE(t *testing.T, s *streamReader) sseFrame {
	t.Helper()
	frame := readSSEAfter(t, s, 3*time.Second)
	if frame == nil {
		t.Fatal("no event within 3s")
	}
	return *frame
}

// readSSEAfter returns nil when nothing complete arrives in the window: a
// refused capture proves itself by silence.
func readSSEAfter(t *testing.T, s *streamReader, within time.Duration) *sseFrame {
	t.Helper()
	select {
	case frame, open := <-s.frames:
		if !open {
			return nil
		}
		return &frame
	case <-time.After(within):
		return nil
	}
}

// nextFrame reads one complete SSE frame, skipping the retry hint and the
// keep-alive comments that carry no data.
func (s *streamReader) nextFrame() (sseFrame, error) {
	var frame sseFrame
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			return sseFrame{}, err
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			if frame.event == "" && frame.data == "" {
				continue
			}
			return frame, nil
		case strings.HasPrefix(line, "id: "):
			frame.id = strings.TrimPrefix(line, "id: ")
		case strings.HasPrefix(line, "event: "):
			frame.event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			frame.data = strings.TrimPrefix(line, "data: ")
		}
	}
}

func decodeStreamPayload(t *testing.T, data string) streamPayload {
	t.Helper()
	var payload streamPayload
	if err := json.Unmarshal([]byte(data), &payload); err != nil {
		t.Fatalf("decode payload %q: %v", data, err)
	}
	return payload
}

func getStatusAndClose(t *testing.T, client *http.Client, url string) int {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("get %s: %v", url, err)
	}
	resp.Body.Close()
	return resp.StatusCode
}
