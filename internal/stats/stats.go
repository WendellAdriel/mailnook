// Package stats counts what each inbox has received since Mailnook started:
// messages, refused sessions, the last hour and a per-minute history. The
// web dashboard and the terminal UI both read it.
package stats

import (
	"slices"
	"sync"
	"time"

	"github.com/WendellAdriel/mailnook/internal/events"
)

// Minutes is how many minutes of history each inbox keeps.
const Minutes = 60

// Stats counts events per inbox. Create it with New.
type Stats struct {
	now func() time.Time

	mu      sync.Mutex
	order   []string
	inboxes map[string]*counter
}

// counter is one inbox's running counts. minutes is a ring indexed by the
// minute since the Unix epoch, with stamps saying which minute each slot
// holds, so old slots are ignored without a sweep.
type counter struct {
	received int
	failed   int
	last     time.Time
	minutes  [Minutes]int
	stamps   [Minutes]int64
}

// Inbox is one inbox's counts, or the total across inboxes, which has no
// name.
type Inbox struct {
	Name     string `json:"name,omitempty"`
	Received int    `json:"received"`
	Failed   int    `json:"failed"`
	LastHour int    `json:"last_hour"`
	// Last is when the newest message arrived, or nil before the first.
	Last *time.Time `json:"last"`
	// PerMinute counts messages in each of the last Minutes minutes, oldest
	// first, ending with the current minute.
	PerMinute []int `json:"per_minute"`
}

// Snapshot is every inbox's counts at one moment.
type Snapshot struct {
	Inboxes []Inbox `json:"inboxes"`
	Total   Inbox   `json:"total"`
}

// New returns Stats for the named inboxes, in order. now tells the time; nil
// uses time.Now.
func New(inboxes []string, now func() time.Time) *Stats {
	if now == nil {
		now = time.Now
	}
	s := &Stats{now: now, order: slices.Clone(inboxes), inboxes: make(map[string]*counter, len(inboxes))}
	for _, name := range inboxes {
		s.inboxes[name] = &counter{}
	}

	return s
}

// Watch counts hub's events until the returned function is called. It
// subscribes before returning, so nothing published afterwards is missed
// unless the buffer of a few thousand events overflows.
func (s *Stats) Watch(hub *events.Hub) (stop func()) {
	received, unsubscribe := hub.Subscribe(4096)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range received {
			s.Record(e)
		}
	}()

	return func() {
		unsubscribe()
		<-done
	}
}

// Record counts one event at the time the clock tells, not the event's own,
// so every count and the history agree on when it happened. Deletions don't
// change what was received.
func (s *Stats) Record(e events.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, ok := s.inboxes[e.Inbox]
	if !ok {
		return
	}
	switch e.Kind {
	case events.MessageReceived:
		at := s.now()
		c.received++
		c.last = at
		minute := at.Unix() / 60
		slot := minute % Minutes
		if c.stamps[slot] != minute {
			c.stamps[slot], c.minutes[slot] = minute, 0
		}
		c.minutes[slot]++
	case events.SessionFailed:
		c.failed++
	}
}

// Snapshot returns the counts now.
func (s *Stats) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()

	current := s.now().Unix() / 60
	snap := Snapshot{Total: Inbox{PerMinute: make([]int, Minutes)}}
	for _, name := range s.order {
		inbox := s.inboxes[name].inbox(name, current)
		snap.Inboxes = append(snap.Inboxes, inbox)
		snap.Total.add(inbox)
	}

	return snap
}

func (c *counter) inbox(name string, current int64) Inbox {
	inbox := Inbox{Name: name, Received: c.received, Failed: c.failed, PerMinute: make([]int, Minutes)}
	if !c.last.IsZero() {
		last := c.last
		inbox.Last = &last
	}
	for i := range Minutes {
		minute := current - Minutes + 1 + int64(i)
		if slot := minute % Minutes; c.stamps[slot] == minute {
			inbox.PerMinute[i] = c.minutes[slot]
			inbox.LastHour += c.minutes[slot]
		}
	}

	return inbox
}

func (t *Inbox) add(inbox Inbox) {
	t.Received += inbox.Received
	t.Failed += inbox.Failed
	t.LastHour += inbox.LastHour
	if inbox.Last != nil && (t.Last == nil || inbox.Last.After(*t.Last)) {
		t.Last = inbox.Last
	}
	for i, n := range inbox.PerMinute {
		t.PerMinute[i] += n
	}
}
