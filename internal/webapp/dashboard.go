package webapp

import (
	"go.laravel.com/web"

	"github.com/WendellAdriel/mailnook/internal/stats"
	"github.com/WendellAdriel/mailnook/internal/store"
)

// dashboard is what the dashboard view shows.
type dashboard struct {
	nav
	Total   card
	Inboxes []card
}

// card is one inbox's counts on the dashboard, or the total across them.
type card struct {
	stats.Inbox
	// Slug and Port are empty for the total.
	Slug string
	Port int
	// Stored, Unread and Bytes describe the mail kept now, which deletions
	// and retention lower.
	Stored int
	Unread int
	Bytes  int
	Bars   []bar
	// Peak is the busiest minute's count, which a full bar stands for.
	Peak int
}

// bar is one minute of a card's chart.
type bar struct {
	// Height is the minute's share of the busiest minute, from 0 to 100.
	Height int
	Count  int
	// Ago is how many minutes back the bar is.
	Ago int
}

func (s *server) showDashboard(r *web.Request) *web.Response {
	counts, err := s.store.Counts(r)
	if err != nil {
		return web.Fail(err)
	}
	snap := s.stats.Snapshot()

	byName := make(map[string]stats.Inbox, len(snap.Inboxes))
	for _, inbox := range snap.Inboxes {
		byName[inbox.Name] = inbox
	}

	d := dashboard{nav: s.nav(counts, ""), Total: newCard(snap.Total, store.Count{})}
	d.Total.Name = "All inboxes"
	for _, inbox := range s.inboxes {
		count := counts[inbox.Name]
		c := newCard(byName[inbox.Name], count)
		c.Name = inbox.Name
		c.Slug, c.Port = inbox.Slug(), inbox.Port
		d.Inboxes = append(d.Inboxes, c)
		d.Total.Stored += count.Total
		d.Total.Unread += count.Unread
		d.Total.Bytes += count.Bytes
	}

	return web.View("dashboard", d)
}

func newCard(inbox stats.Inbox, count store.Count) card {
	c := card{Inbox: inbox, Stored: count.Total, Unread: count.Unread, Bytes: count.Bytes, Bars: make([]bar, len(inbox.PerMinute))}
	for _, n := range inbox.PerMinute {
		c.Peak = max(c.Peak, n)
	}
	for i, n := range inbox.PerMinute {
		c.Bars[i] = bar{Count: n, Ago: len(inbox.PerMinute) - 1 - i}
		if c.Peak > 0 {
			c.Bars[i].Height = n * 100 / c.Peak
		}
	}

	return c
}

func (s *server) showStats(*web.Request) *web.Response {
	return web.JSON(s.stats.Snapshot())
}
