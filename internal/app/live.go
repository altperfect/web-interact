package app

import "sync"

// liveHub carries captures from the two write paths to the consoles that are
// watching, so the console shows a callback when it arrives instead of asking
// every three seconds whether anything happened.
//
// One process, one hub: both writes happen in this binary (the HTTP capture
// handler and the signed DNS ingest), so a fan-out in memory is the whole
// story. If the app ever runs as more than one process this must become
// Postgres LISTEN/NOTIFY with the same event shape.

// liveEvent is one capture as the console reads it: which webhook, which
// protocol, and the row the interaction list would have returned.
type liveEvent struct {
	Seq      int64
	OwnerID  int64
	Slug     string
	Protocol string
	Item     Interaction
}

// liveBuffer is how many events one console may fall behind before it drops
// them. Dropping is deliberate: a stalled reader loses rows and refetches,
// while a capture is never delayed by a slow browser.
const liveBuffer = 32

type liveHub struct {
	mu   sync.Mutex
	seq  int64
	subs map[chan liveEvent]struct{}
}

func newLiveHub() *liveHub {
	return &liveHub{subs: make(map[chan liveEvent]struct{})}
}

// publish numbers the event and hands it to every console that can take it.
// A nil hub is an App assembled without New in a test: no consoles to tell.
func (h *liveHub) publish(ev liveEvent) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	ev.Seq = h.seq
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// subscribe opens one console's queue. The stop function is idempotent so the
// handler can defer it and also call it when the client goes away.
func (h *liveHub) subscribe() (<-chan liveEvent, func()) {
	ch := make(chan liveEvent, liveBuffer)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	stop := func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs, ch)
			close(ch)
			h.mu.Unlock()
		})
	}
	return ch, stop
}

// publishCapture announces one stored capture. A hand-built App in a test has
// no hub, and a hub with no consoles is the same thing as no hub: nothing to
// announce to. It is not a guard over a bug, it is the empty case of the
// fan-out.
func (a *App) publishCapture(webhook Webhook, protocol string, item Interaction) {
	a.live.publish(liveEvent{
		OwnerID:  webhook.OwnerID,
		Slug:     webhook.Slug,
		Protocol: protocol,
		Item:     item,
	})
}

// httpInteraction projects a stored request into the shape the interaction
// list returns, so a pushed row and a fetched row are the same row.
func httpInteraction(req CapturedRequest) Interaction {
	return Interaction{
		Protocol:    "http",
		PublicID:    req.PublicID,
		Method:      req.Method,
		Path:        req.Path,
		QueryString: req.QueryString,
		RemoteIP:    req.RemoteIP,
		Note:        req.Note,
		CreatedAt:   req.CreatedAt,
	}
}

func dnsInteraction(query DNSQuery) Interaction {
	return Interaction{
		Protocol:  "dns",
		PublicID:  query.PublicID,
		QType:     query.QType,
		QName:     query.QName,
		RemoteIP:  query.RemoteIP,
		Note:      query.Note,
		CreatedAt: query.CreatedAt,
	}
}

func (h *liveHub) subscriberCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
