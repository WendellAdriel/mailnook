package store_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/message"
	"github.com/WendellAdriel/mailnook/internal/store"
)

func open(t *testing.T) (*store.Store, *events.Hub) {
	t.Helper()
	hub := &events.Hub{}
	s, err := store.New(t.Context(), "", hub)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	return s, hub
}

func raw(subject string) []byte {
	return []byte("From: Shop <shop@example.com>\r\nTo: ana@example.com\r\nSubject: " + subject +
		"\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nHello\r\n" +
		"--b\r\nContent-Type: text/plain\r\nContent-Disposition: attachment; filename=a.txt\r\n\r\nfile\r\n--b--\r\n")
}

func TestSaveStoresTheParsedMessageAndPublishesIt(t *testing.T) {
	s, hub := open(t)
	received, stop := hub.Subscribe(4)
	defer stop()

	id, err := s.Save(t.Context(), "Shop", 10, raw("Welcome"), message.Envelope{From: "bounce@example.com", To: []string{"ana@example.com", "audit@example.com"}})
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(t.Context(), "Shop", id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Welcome" || got.From.Address != "shop@example.com" || got.Text != "Hello" || got.Read {
		t.Errorf("Get = %+v, want the parsed, unread message", got.Summary)
	}
	if len(got.Bcc) != 1 || got.Bcc[0].Address != "audit@example.com" {
		t.Errorf("Bcc = %v, want audit@example.com", got.Bcc)
	}
	if len(got.Attachments) != 1 || got.Attachments[0].Filename != "a.txt" || got.Attachments[0].Size != 4 {
		t.Errorf("attachments = %+v, want a.txt of 4 bytes", got.Attachments)
	}
	if string(got.Raw) != string(raw("Welcome")) {
		t.Error("raw source was not kept as received")
	}

	content, err := s.Attachment(t.Context(), "Shop", id, got.Attachments[0].ID)
	if err != nil || string(content.Content) != "file" {
		t.Errorf("Attachment = %q, %v; want the file's bytes", content.Content, err)
	}

	select {
	case e := <-received:
		if e.Kind != events.MessageReceived || e.MessageID != id || e.Inbox != "Shop" || e.Subject != "Welcome" {
			t.Errorf("event = %+v, want message.received for %d", e, id)
		}
	case <-time.After(time.Second):
		t.Fatal("no event published")
	}

	if _, err := s.Get(t.Context(), "Admin", id); !store.IsNotFound(err) {
		t.Errorf("Get from another inbox = %v, want not found", err)
	}
}

func TestSaveDropsTheOldestMessagesBeyondTheLimit(t *testing.T) {
	s, hub := open(t)
	received, stop := hub.Subscribe(16)
	defer stop()

	for i := range 5 {
		if _, err := s.Save(t.Context(), "Tests", 3, raw(fmt.Sprint("m", i)), message.Envelope{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Save(t.Context(), "Other", 3, raw("other"), message.Envelope{}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(t.Context(), "Tests", store.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var subjects []string
	for _, m := range list {
		subjects = append(subjects, m.Subject)
	}
	if fmt.Sprint(subjects) != "[m4 m3 m2]" {
		t.Errorf("subjects = %v, want the newest three, newest first", subjects)
	}

	deleted := 0
	for len(received) > 0 {
		if (<-received).Kind == events.MessageDeleted {
			deleted++
		}
	}
	if deleted != 2 {
		t.Errorf("deleted events = %d, want 2", deleted)
	}
}

func TestListFiltersAndDeleteClearAndMarkRead(t *testing.T) {
	s, _ := open(t)
	first, _ := s.Save(t.Context(), "Shop", 10, raw("Invoice 42"), message.Envelope{})
	second, _ := s.Save(t.Context(), "Shop", 10, raw("Welcome"), message.Envelope{})

	found, err := s.List(t.Context(), "Shop", store.Filter{Search: "invoice"})
	if err != nil || len(found) != 1 || found[0].ID != first {
		t.Errorf("search = %+v, %v; want message %d", found, err, first)
	}
	for _, search := range []string{"address", "bcc", "{", `"`} {
		if found, _ := s.List(t.Context(), "Shop", store.Filter{Search: search}); len(found) != 0 {
			t.Errorf("search %q matched %d messages through stored JSON, want 0", search, len(found))
		}
	}
	if found, _ := s.List(t.Context(), "Shop", store.Filter{Search: "SHOP"}); len(found) != 2 {
		t.Errorf("search by sender name matched %d, want 2", len(found))
	}

	if err := s.MarkRead(t.Context(), "Shop", second); err != nil {
		t.Fatal(err)
	}
	counts, err := s.Counts(t.Context())
	if err != nil || counts["Shop"] != (store.Count{Total: 2, Unread: 1, Bytes: len(raw("Invoice 42")) + len(raw("Welcome"))}) {
		t.Errorf("counts = %v, %v; want 2 total, 1 unread and both sizes", counts, err)
	}

	if err := s.Delete(t.Context(), "Shop", first); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(t.Context(), "Shop", first); !store.IsNotFound(err) {
		t.Errorf("second delete = %v, want not found", err)
	}
	if err := s.Clear(t.Context(), "Shop"); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.List(t.Context(), "Shop", store.Filter{}); len(left) != 0 {
		t.Errorf("after clear, %d messages left", len(left))
	}
}
