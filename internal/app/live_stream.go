package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// liveHeartbeat keeps a proxy or a phone from dropping an idle stream. It is a
// comment frame, so a client never reads it as an event.
const liveHeartbeat = 15 * time.Second

// streamPayload is one capture on the wire: which webhook, which protocol, and
// the row itself in the shape /interactions returns.
type streamPayload struct {
	Slug     string      `json:"slug"`
	Protocol string      `json:"protocol"`
	Item     Interaction `json:"item"`
}

// handleLiveStream holds one request open and writes each capture as it
// arrives. An empty slug is the owner's whole console: the rail needs the
// other webhooks' counts too, and one connection can carry them all.
func (a *App) handleLiveStream(w http.ResponseWriter, r *http.Request, ownerID int64, slug string) {
	flusher, ok := startStream(w, r)
	if !ok {
		return
	}

	events, stop := a.live.subscribe()
	defer stop()
	serveEvents(w, flusher, r.Context(), a.cfg.LiveHeartbeat, events, func(ev liveEvent) bool {
		return streamWants(ev, ownerID, slug)
	})
}

// writeHeartbeat is a comment frame: the client's parser skips it, so it costs
// a few bytes and keeps the connection warm.
func writeHeartbeat(w io.Writer, flusher http.Flusher) error {
	if _, err := io.WriteString(w, ": keep-alive\n\n"); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

// serveEvents writes until the client goes away or the stream closes: the one
// loop every stream route shares, so a new route cannot invent a second
// heartbeat or a different close rule.
func serveEvents(w io.Writer, flusher http.Flusher, ctx context.Context, beatEvery time.Duration, events <-chan liveEvent, wants func(liveEvent) bool) {
	beat := time.NewTicker(beatEvery)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-beat.C:
			if err := writeHeartbeat(w, flusher); err != nil {
				return
			}
		case ev, open := <-events:
			if !open {
				return
			}
			if !serveOne(w, flusher, ev, wants) {
				return
			}
		}
	}
}

// serveOne writes one wanted event and says whether the stream may go on. An
// event that is not this stream's is skipped, not failed.
func serveOne(w io.Writer, flusher http.Flusher, ev liveEvent, wants func(liveEvent) bool) bool {
	if !wants(ev) {
		return true
	}
	return sendEvent(w, flusher, ev) == nil
}

// sendEvent writes one frame and pushes it out: an unflushed event sits in the
// buffer until the next one arrives, which is a live stream that lags by a
// stadium wave.
func sendEvent(w io.Writer, flusher http.Flusher, ev liveEvent) error {
	if err := writeStreamEvent(w, ev); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

// startStream turns the response into an open event stream and says whether it
// is ready to write. Everything a proxy has to be told lives here, once, so a
// second stream route cannot forget half of it.
func startStream(w http.ResponseWriter, r *http.Request) (http.Flusher, bool) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return nil, false
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming is not supported")
		return nil, false
	}

	header := w.Header()
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Connection", "keep-alive")
	// nginx buffers a proxied response by default, which would hold every
	// event until the buffer fills: a live stream that arrives in bursts.
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "retry: 3000\n\n")
	flusher.Flush()
	return flusher, true
}

// streamWants decides one stream's share of the fan-out: its owner's captures,
// narrowed to one webhook when the stream belongs to a share link.
func streamWants(ev liveEvent, ownerID int64, slug string) bool {
	if ev.OwnerID != ownerID {
		return false
	}
	return slug == "" || ev.Slug == slug
}

func writeStreamEvent(w io.Writer, ev liveEvent) error {
	payload, err := json.Marshal(streamPayload{Slug: ev.Slug, Protocol: ev.Protocol, Item: ev.Item})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "id: %d\nevent: capture\ndata: %s\n\n", ev.Seq, payload)
	return err
}
