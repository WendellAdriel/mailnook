package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"

	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/message"
)

// Store keeps every inbox's messages and publishes what changes to a hub. It
// is safe to share across goroutines.
type Store struct {
	conn *db.DB
	hub  *events.Hub
	now  func() time.Time
}

// New opens the database in folder (in memory when empty) and returns a
// store that publishes to hub.
func New(ctx context.Context, folder string, hub *events.Hub) (*Store, error) {
	conn, err := Open(ctx, folder)
	if err != nil {
		return nil, err
	}

	return &Store{conn: conn, hub: hub, now: time.Now}, nil
}

// DB returns the store's connection, for the web application.
func (s *Store) DB() *db.DB { return s.conn }

// Close closes the database.
func (s *Store) Close() error { return s.conn.Close() }

// Summary is what an inbox list shows for one message.
type Summary struct {
	ID         int64             `json:"id"`
	Inbox      string            `json:"inbox"`
	From       message.Address   `json:"from"`
	To         []message.Address `json:"to"`
	Cc         []message.Address `json:"cc"`
	Bcc        []message.Address `json:"bcc"`
	Subject    string            `json:"subject"`
	SentAt     *time.Time        `json:"sent_at"`
	ReceivedAt time.Time         `json:"received_at"`
	Size       int               `json:"size"`
	Read       bool              `json:"read"`
}

// Message is a stored message with its bodies, headers and attachments.
type Message struct {
	Summary
	Text        string           `json:"text"`
	HTML        string           `json:"html"`
	Headers     []message.Header `json:"headers"`
	Attachments []AttachmentInfo `json:"attachments"`
	Raw         []byte           `json:"-"`
}

// AttachmentInfo describes an attachment without its content.
type AttachmentInfo struct {
	ID          int64  `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	// ContentID is set for an inline part that the HTML body shows.
	ContentID string `json:"content_id,omitempty" db:"content_id"`
	Size      int    `json:"size"`
}

// Attachment is an attachment with its content.
type Attachment struct {
	AttachmentInfo
	Content []byte `json:"-"`
}

// Filter narrows a message list.
type Filter struct {
	// Search matches the sender, the recipients or the subject, ignoring case.
	Search string
	// Limit caps the list. Zero lists every message.
	Limit int
}

// Count is an inbox's number of messages and the bytes they take.
type Count struct {
	Total  int `json:"total"`
	Unread int `json:"unread"`
	Bytes  int `json:"bytes"`
}

// ErrNotFound reports a message or attachment that isn't in the inbox.
var ErrNotFound = errors.New("store: no such message in this inbox")

// IsNotFound reports whether err is a missing message or attachment.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound) || db.IsNotFound(err)
}

type recipients struct {
	To  []message.Address `json:"to"`
	Cc  []message.Address `json:"cc"`
	Bcc []message.Address `json:"bcc"`
}

type row struct {
	ID         int64
	Inbox      string
	Sender     string
	Recipients string
	Subject    string
	SentAt     *time.Time
	ReceivedAt time.Time
	Size       int
	Read       bool
}

func (r row) summary() Summary {
	var from message.Address
	var to recipients
	// Save wrote both columns from these types, so they always decode.
	_ = json.Unmarshal([]byte(r.Sender), &from)
	_ = json.Unmarshal([]byte(r.Recipients), &to)

	return Summary{
		ID: r.ID, Inbox: r.Inbox, From: from, To: to.To, Cc: to.Cc, Bcc: to.Bcc,
		Subject: r.Subject, SentAt: r.SentAt, ReceivedAt: r.ReceivedAt, Size: r.Size, Read: r.Read,
	}
}

const summaryColumns = "id, inbox, sender, recipients, subject, sent_at, received_at, size, read"

// Save parses raw, stores it in inbox, drops the inbox's oldest messages
// beyond limit, and publishes the changes. It returns the new message's ID.
func (s *Store) Save(ctx context.Context, inbox string, limit int, raw []byte, envelope message.Envelope) (int64, error) {
	msg := message.Parse(raw, envelope)
	// Marshaling plain structs of strings can't fail.
	sender, _ := json.Marshal(msg.From)
	to, _ := json.Marshal(recipients{To: msg.To, Cc: msg.Cc, Bcc: msg.Bcc})
	headers, _ := json.Marshal(msg.Headers)
	var sentAt *time.Time
	if !msg.Date.IsZero() {
		sentAt = &msg.Date
	}
	received := s.now()
	var search []string
	for _, a := range slices.Concat([]message.Address{msg.From}, msg.To, msg.Cc, msg.Bcc) {
		search = append(search, a.Name, a.Address)
	}

	var dropped []int64
	ctx = s.conn.Context(ctx)
	id, err := db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		id, err := db.SelectOne[int64](ctx,
			"insert into messages (inbox, sender, recipients, subject, search, sent_at, received_at, size, text, html, headers, raw, read) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, false) returning id",
			inbox, string(sender), string(to), msg.Subject, strings.ToLower(strings.Join(search, " ")), sentAt, received, msg.Size, msg.Text, msg.HTML, string(headers), raw)
		if err != nil {
			return 0, err
		}
		for _, a := range msg.Attachments {
			if _, err := db.Exec(ctx, "insert into attachments (message_id, filename, content_type, content_id, content) values (?, ?, ?, ?, ?)",
				id, a.Filename, a.ContentType, a.ContentID, a.Content); err != nil {
				return 0, err
			}
		}
		if limit > 0 {
			if dropped, err = db.Select[int64](ctx, "select id from messages where inbox = ? order by id desc limit -1 offset ?", inbox, limit); err != nil {
				return 0, err
			}
			for _, old := range dropped {
				if _, err := db.Exec(ctx, "delete from messages where id = ?", old); err != nil {
					return 0, err
				}
			}
		}

		return id, nil
	})
	if err != nil {
		return 0, fmt.Errorf("store: saving a message to %s: %w", inbox, err)
	}

	addresses := make([]string, 0, len(msg.To)+len(msg.Cc)+len(msg.Bcc))
	for _, a := range slices.Concat(msg.To, msg.Cc, msg.Bcc) {
		addresses = append(addresses, a.Address)
	}
	s.hub.Publish(events.Event{
		Kind: events.MessageReceived, Inbox: inbox, At: received, MessageID: id,
		From: msg.From.Address, To: addresses, Subject: msg.Subject, Size: msg.Size,
	})
	for _, old := range dropped {
		s.hub.Publish(events.Event{Kind: events.MessageDeleted, Inbox: inbox, At: received, MessageID: old})
	}

	return id, nil
}

// List returns inbox's messages, newest first.
func (s *Store) List(ctx context.Context, inbox string, filter Filter) ([]Summary, error) {
	query := "select " + summaryColumns + " from messages where inbox = ?"
	args := []any{inbox}
	if search := strings.TrimSpace(filter.Search); search != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(search)) + "%"
		query += ` and (search like ? escape '\' or lower(subject) like ? escape '\')`
		args = append(args, like, like)
	}
	query += " order by id desc"
	if filter.Limit > 0 {
		query += " limit ?"
		args = append(args, filter.Limit)
	}

	rows, err := db.Select[row](s.conn.Context(ctx), query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: listing %s: %w", inbox, err)
	}
	out := make([]Summary, len(rows))
	for i, r := range rows {
		out[i] = r.summary()
	}

	return out, nil
}

// Get returns the message id in inbox.
func (s *Store) Get(ctx context.Context, inbox string, id int64) (Message, error) {
	ctx = s.conn.Context(ctx)
	type full struct {
		row
		Text    string
		HTML    string `db:"html"`
		Headers string
		Raw     []byte
	}
	r, err := db.SelectOne[full](ctx, "select "+summaryColumns+", text, html, headers, raw from messages where inbox = ? and id = ?", inbox, id)
	if err != nil {
		return Message{}, notFound(err, "reading message %d in %s", id, inbox)
	}
	msg := Message{Summary: r.summary(), Text: r.Text, HTML: r.HTML, Raw: r.Raw}
	_ = json.Unmarshal([]byte(r.Headers), &msg.Headers) // Save wrote it from []message.Header.

	msg.Attachments, err = db.Select[AttachmentInfo](ctx,
		"select id, filename, content_type, content_id, length(content) as size from attachments where message_id = ? order by id", id)
	if err != nil {
		return Message{}, fmt.Errorf("store: reading attachments of %d: %w", id, err)
	}

	return msg, nil
}

// Attachment returns one attachment of the message id in inbox.
func (s *Store) Attachment(ctx context.Context, inbox string, id, attachment int64) (Attachment, error) {
	a, err := db.SelectOne[Attachment](s.conn.Context(ctx),
		`select a.id, a.filename, a.content_type, a.content_id, length(a.content) as size, a.content
		from attachments a join messages m on m.id = a.message_id
		where m.inbox = ? and m.id = ? and a.id = ?`, inbox, id, attachment)

	return a, notFound(err, "reading attachment %d of message %d in %s", attachment, id, inbox)
}

// MarkRead marks the message id in inbox as read.
func (s *Store) MarkRead(ctx context.Context, inbox string, id int64) error {
	return s.change(ctx, "update messages set read = true where inbox = ? and id = ?", inbox, id)
}

// Delete removes the message id from inbox.
func (s *Store) Delete(ctx context.Context, inbox string, id int64) error {
	if err := s.change(ctx, "delete from messages where inbox = ? and id = ?", inbox, id); err != nil {
		return err
	}
	s.hub.Publish(events.Event{Kind: events.MessageDeleted, Inbox: inbox, At: s.now(), MessageID: id})

	return nil
}

// Clear removes every message in inbox.
func (s *Store) Clear(ctx context.Context, inbox string) error {
	if _, err := db.Exec(s.conn.Context(ctx), "delete from messages where inbox = ?", inbox); err != nil {
		return fmt.Errorf("store: clearing %s: %w", inbox, err)
	}
	s.hub.Publish(events.Event{Kind: events.InboxCleared, Inbox: inbox, At: s.now()})

	return nil
}

// Counts returns every inbox's message counts, by inbox name.
func (s *Store) Counts(ctx context.Context) (map[string]Count, error) {
	type count struct {
		Inbox string
		Count
	}
	rows, err := db.Select[count](s.conn.Context(ctx),
		`select inbox, count(*) as total, coalesce(sum(case when read then 0 else 1 end), 0) as unread,
		coalesce(sum(size), 0) as bytes from messages group by inbox`)
	if err != nil {
		return nil, fmt.Errorf("store: counting messages: %w", err)
	}
	out := make(map[string]Count, len(rows))
	for _, r := range rows {
		out[r.Inbox] = r.Count
	}

	return out, nil
}

// change runs a statement that must touch one message.
func (s *Store) change(ctx context.Context, query string, inbox string, id int64) error {
	result, err := db.Exec(s.conn.Context(ctx), query, inbox, id)
	if err != nil {
		return fmt.Errorf("store: changing message %d in %s: %w", id, inbox, err)
	}
	if n, err := result.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}

	return nil
}

// notFound turns a missing row into ErrNotFound and wraps any other error
// with what was being done.
func notFound(err error, format string, args ...any) error {
	switch {
	case err == nil:
		return nil
	case db.IsNotFound(err):
		return ErrNotFound
	}

	return fmt.Errorf("store: "+format+": %w", append(args, err)...)
}
