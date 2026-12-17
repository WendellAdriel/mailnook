package stats_test

import (
	"testing"
	"time"

	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/stats"
)

var start = time.Date(2026, 12, 17, 10, 0, 30, 0, time.UTC)

func received(inbox string, at time.Time) events.Event {
	return events.Event{Kind: events.MessageReceived, Inbox: inbox, At: at}
}

func TestSnapshotCountsTheLastHourMinuteByMinute(t *testing.T) {
	now := start
	s := stats.New([]string{"Shop", "Admin"}, func() time.Time { return now })

	s.Record(received("Shop", start))                      // 10:00, falls out of the hour
	s.Record(received("Shop", start.Add(59*time.Minute)))  // 10:59
	s.Record(received("Shop", start.Add(60*time.Minute)))  // 11:00, the same ring slot as 10:00
	s.Record(received("Shop", start.Add(60*time.Minute)))  // 11:00
	s.Record(received("Admin", start.Add(30*time.Minute))) // 10:30
	s.Record(received("Nope", start.Add(60*time.Minute)))  // not an inbox
	s.Record(events.Event{Kind: events.SessionFailed, Inbox: "Admin"})
	s.Record(events.Event{Kind: events.MessageDeleted, Inbox: "Shop", At: start})
	now = start.Add(60 * time.Minute)

	snap := s.Snapshot()
	shop, admin := snap.Inboxes[0], snap.Inboxes[1]
	if shop.Name != "Shop" || shop.Received != 4 || shop.LastHour != 3 || shop.Failed != 0 {
		t.Errorf("Shop = %+v, want 4 received, 3 in the last hour", shop)
	}
	if got := shop.PerMinute[stats.Minutes-1]; got != 2 {
		t.Errorf("Shop's current minute = %d, want 2", got)
	}
	if got := shop.PerMinute[stats.Minutes-2]; got != 1 {
		t.Errorf("Shop's previous minute = %d, want 1", got)
	}
	if admin.Received != 1 || admin.Failed != 1 || admin.PerMinute[29] != 1 {
		t.Errorf("Admin = %+v, want 1 received at 10:30 and 1 failure", admin)
	}
	if snap.Total.Received != 5 || snap.Total.LastHour != 4 || snap.Total.Failed != 1 || snap.Total.PerMinute[stats.Minutes-1] != 2 {
		t.Errorf("Total = %+v, want the sum of both inboxes", snap.Total)
	}
	if snap.Total.Last == nil || !snap.Total.Last.Equal(start.Add(60*time.Minute)) {
		t.Errorf("Total.Last = %v, want the newest message, at 11:00", snap.Total.Last)
	}
}

func TestAnHourLaterTheHistoryIsEmpty(t *testing.T) {
	now := start
	s := stats.New([]string{"Shop"}, func() time.Time { return now })
	s.Record(received("Shop", start))
	now = start.Add(time.Hour)

	shop := s.Snapshot().Inboxes[0]
	if shop.Received != 1 || shop.LastHour != 0 || shop.Last == nil {
		t.Errorf("Shop = %+v, want 1 received in total and none in the last hour", shop)
	}
	for i, n := range shop.PerMinute {
		if n != 0 {
			t.Errorf("minute %d = %d, want 0", i, n)
		}
	}
}

func TestWatchCountsWhatTheHubPublishes(t *testing.T) {
	hub := &events.Hub{}
	s := stats.New([]string{"Shop"}, func() time.Time { return start })
	stop := s.Watch(hub)

	hub.Publish(received("Shop", start))
	hub.Publish(events.Event{Kind: events.SessionFailed, Inbox: "Shop", At: start})
	stop()

	if shop := s.Snapshot().Inboxes[0]; shop.Received != 1 || shop.Failed != 1 {
		t.Errorf("Shop = %+v, want the received message and the failure", shop)
	}
}
