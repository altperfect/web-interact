package app

import (
	"testing"
	"time"
)

// A capture reaches every open console once, with a sequence number that keeps
// rising so a reconnecting client can tell a gap from a repeat.
func TestLiveHubFansOutWithRisingSequence(t *testing.T) {
	hub := newLiveHub()
	first, stopFirst := hub.subscribe()
	defer stopFirst()
	second, stopSecond := hub.subscribe()
	defer stopSecond()

	hub.publish(liveEvent{OwnerID: 7, Slug: "one", Protocol: "dns", Item: Interaction{PublicID: "a"}})
	hub.publish(liveEvent{OwnerID: 7, Slug: "two", Protocol: "http", Item: Interaction{PublicID: "b"}})

	for _, ch := range []<-chan liveEvent{first, second} {
		got := []liveEvent{recv(t, ch), recv(t, ch)}
		if got[0].Slug != "one" || got[1].Slug != "two" {
			t.Fatalf("order = %q,%q want one,two", got[0].Slug, got[1].Slug)
		}
		if got[0].Seq >= got[1].Seq {
			t.Fatalf("sequence did not rise: %d then %d", got[0].Seq, got[1].Seq)
		}
	}
}

// A console that stops reading must never hold up a capture: the event is
// dropped for that console and it refetches on its own.
func TestLiveHubNeverBlocksOnASlowSubscriber(t *testing.T) {
	hub := newLiveHub()
	_, stop := hub.subscribe()
	defer stop()

	done := make(chan struct{})
	go func() {
		for i := 0; i < liveBuffer+10; i++ {
			hub.publish(liveEvent{Slug: "flood"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("publish blocked behind a subscriber that never reads")
	}
}

// A console that goes away is dropped from the fan-out, and stopping twice is
// not a panic: the connection can close on either side.
func TestLiveHubForgetsAStoppedSubscriber(t *testing.T) {
	hub := newLiveHub()
	ch, stop := hub.subscribe()
	stop()
	stop()

	hub.publish(liveEvent{Slug: "after"})
	if _, open := <-ch; open {
		t.Fatal("a stopped subscriber still receives events")
	}
	if n := hub.subscriberCount(); n != 0 {
		t.Fatalf("subscribers = %d want 0", n)
	}
}

func recv(t *testing.T, ch <-chan liveEvent) liveEvent {
	t.Helper()
	select {
	case ev, open := <-ch:
		if !open {
			t.Fatal("subscriber channel closed")
		}
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("no event within 2s")
	}
	return liveEvent{}
}
