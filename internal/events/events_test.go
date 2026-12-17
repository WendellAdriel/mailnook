package events_test

import (
	"testing"

	"github.com/WendellAdriel/mailnook/internal/events"
)

func TestASlowSubscriberMissesEventsInsteadOfBlocking(t *testing.T) {
	var hub events.Hub
	slow, stopSlow := hub.Subscribe(1)
	defer stopSlow()
	fast, stopFast := hub.Subscribe(3)
	defer stopFast()

	for _, inbox := range []string{"a", "b", "c"} {
		hub.Publish(events.Event{Kind: events.MessageReceived, Inbox: inbox})
	}

	if got := len(slow); got != 1 {
		t.Errorf("slow subscriber holds %d events, want 1", got)
	}
	if got := len(fast); got != 3 {
		t.Errorf("fast subscriber holds %d events, want 3", got)
	}
}

func TestUnsubscribingClosesTheChannelAndStopsDelivery(t *testing.T) {
	var hub events.Hub
	ch, stop := hub.Subscribe(1)
	stop()
	stop()

	hub.Publish(events.Event{Kind: events.InboxCleared})
	if _, open := <-ch; open {
		t.Error("channel is still open after unsubscribing")
	}
}
