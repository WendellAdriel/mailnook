// Package events carries what happens in Mailnook, such as a message
// arriving or an SMTP session failing, to the terminal UI, the dashboard and
// the browser's live updates.
package events

import (
	"sync"
	"time"
)

// Kind names what happened.
type Kind string

const (
	// MessageReceived is a message an inbox accepted and stored.
	MessageReceived Kind = "message.received"
	// MessageDeleted is a message removed by hand or by retention.
	MessageDeleted Kind = "message.deleted"
	// InboxCleared is every message of an inbox removed at once.
	InboxCleared Kind = "inbox.cleared"
	// SessionFailed is an SMTP session the inbox refused, such as a bad login
	// or a message over the size limit.
	SessionFailed Kind = "session.failed"
)

// Event is one thing that happened in an inbox.
type Event struct {
	Kind  Kind      `json:"kind"`
	Inbox string    `json:"inbox"`
	At    time.Time `json:"at"`
	// MessageID is the stored message, for message events.
	MessageID int64    `json:"message_id,omitempty"`
	From      string   `json:"from,omitempty"`
	To        []string `json:"to,omitempty"`
	Subject   string   `json:"subject,omitempty"`
	Size      int      `json:"size,omitempty"`
	// Reason says why a session failed.
	Reason string `json:"reason,omitempty"`
	// Remote is the client's address, for session events.
	Remote string `json:"remote,omitempty"`
}

// Hub fans events out to every subscriber. The zero Hub is ready to use and
// safe to share across goroutines.
type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

// Publish sends e to every subscriber without waiting: a subscriber whose
// buffer is full misses it, so a stuck browser tab never slows SMTP down.
func (h *Hub) Publish(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for ch := range h.subs {
		select {
		case ch <- e:
		default:
		}
	}
}

// Subscribe returns a channel that receives events published from now on,
// buffering up to size of them, and a function that unsubscribes and closes
// the channel.
func (h *Hub) Subscribe(size int) (<-chan Event, func()) {
	ch := make(chan Event, size)
	h.mu.Lock()
	if h.subs == nil {
		h.subs = map[chan Event]struct{}{}
	}
	h.subs[ch] = struct{}{}
	h.mu.Unlock()

	return ch, sync.OnceFunc(func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
		close(ch)
	})
}
