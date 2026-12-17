package webapp

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"

	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/message"
	"github.com/WendellAdriel/mailnook/internal/store"
)

// defaultWait is how long a wait lasts without a timeout.
const defaultWait = 10 * time.Second

// inboxJSON is an inbox in the API.
type inboxJSON struct {
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Port   int    `json:"port"`
	Total  int    `json:"total"`
	Unread int    `json:"unread"`
}

func (s *server) listInboxes(r *web.Request) *web.Response {
	counts, err := s.store.Counts(r)
	if err != nil {
		return web.Fail(err)
	}
	inboxes := make([]inboxJSON, len(s.inboxes))
	for i, inbox := range s.inboxes {
		count := counts[inbox.Name]
		inboxes[i] = inboxJSON{Name: inbox.Name, Slug: inbox.Slug(), Port: inbox.Port, Total: count.Total, Unread: count.Unread}
	}

	return web.JSON(inboxes)
}

func (s *server) listMessages(r *web.Request) *web.Response {
	inbox, res := s.inbox(r)
	if res != nil {
		return res
	}
	query := r.URL.Query()
	limit := 0
	if value := query.Get("limit"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			return web.Abortf(http.StatusUnprocessableEntity, "limit must be a whole number of 1 or more.")
		}
		limit = n
	}
	messages, err := s.store.List(r, inbox.Name, store.Filter{Search: query.Get("search"), Limit: limit})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(messages)
}

func (s *server) readMessage(r *web.Request) *web.Response {
	inbox, id, res := s.target(r)
	if res != nil {
		return res
	}
	msg, err := s.store.Get(r, inbox.Name, id)
	if err != nil {
		return failure(err)
	}

	return web.JSON(msg)
}

func (s *server) removeMessage(r *web.Request) *web.Response {
	inbox, id, res := s.target(r)
	if res != nil {
		return res
	}
	if err := s.store.Delete(r, inbox.Name, id); err != nil {
		return failure(err)
	}

	return web.NoContent()
}

func (s *server) clearMessages(r *web.Request) *web.Response {
	inbox, res := s.inbox(r)
	if res != nil {
		return res
	}
	if err := s.store.Clear(r, inbox.Name); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// waitForMessage answers with the newest message that matches ?to= and
// ?subject=, waiting up to ?timeout= for one to arrive.
func (s *server) waitForMessage(r *web.Request) *web.Response {
	inbox, res := s.inbox(r)
	if res != nil {
		return res
	}
	query := r.URL.Query()
	wait, ok := timeout(query.Get("timeout"), defaultWait)
	if !ok {
		return web.Abortf(http.StatusUnprocessableEntity, "timeout must be seconds or a duration such as 500ms, up to 1m.")
	}
	want := match{to: strings.ToLower(query.Get("to")), subject: strings.ToLower(query.Get("subject"))}

	// Subscribing first means a message that arrives while the inbox is
	// being read is still seen.
	received, stop := s.hub.Subscribe(64)
	defer stop()

	messages, err := s.store.List(r, inbox.Name, store.Filter{})
	if err != nil {
		return web.Fail(err)
	}
	if i := slices.IndexFunc(messages, want.matches); i >= 0 {
		msg, err := s.store.Get(r, inbox.Name, messages[i].ID)
		if err != nil {
			return failure(err)
		}

		return web.JSON(msg)
	}

	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	for {
		select {
		case <-r.Done():
			return web.NoContent()
		case <-deadline.C:
			return web.Abortf(http.StatusNotFound, "No matching message arrived in %s.", wait)
		case e := <-received:
			if e.Kind != events.MessageReceived || e.Inbox != inbox.Name {
				continue
			}
			msg, err := s.store.Get(r, inbox.Name, e.MessageID)
			switch {
			case store.IsNotFound(err):
				// Deleted before it could be read.
			case err != nil:
				return web.Fail(err)
			case want.matches(msg.Summary):
				return web.JSON(msg)
			}
		}
	}
}

// match is what a wait looks for: lowercase parts of a recipient and of the
// subject. An empty part matches anything.
type match struct {
	to      string
	subject string
}

func (m match) matches(msg store.Summary) bool {
	if !strings.Contains(strings.ToLower(msg.Subject), m.subject) {
		return false
	}

	return m.to == "" || slices.ContainsFunc(slices.Concat(msg.To, msg.Cc, msg.Bcc), func(a message.Address) bool {
		return strings.Contains(strings.ToLower(a.Address), m.to) || strings.Contains(strings.ToLower(a.Name), m.to)
	})
}

// deliverMessage stores a raw message sent over HTTP, for apps that can't
// speak SMTP, with each ?bcc= as a hidden recipient. Requiring message/rfc822
// keeps a web page from posting mail here, since a browser must ask first
// before sending that type to another site.
func (s *server) deliverMessage(r *web.Request) *web.Response {
	inbox, res := s.inbox(r)
	if res != nil {
		return res
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "message/rfc822" {
		return web.Abortf(http.StatusUnsupportedMediaType, "Send the raw message with Content-Type: message/rfc822.")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxMessageSize+1))
	if err != nil {
		return web.Fail(err)
	}
	if len(raw) > maxMessageSize {
		return web.Abortf(http.StatusRequestEntityTooLarge, "Messages can be up to %d MB.", maxMessageSize>>20)
	}
	envelope, err := envelopeOf(raw)
	if err != nil {
		return web.Abortf(http.StatusUnprocessableEntity, "The body isn't an email message: %v.", err)
	}
	// Senders leave Bcc out of the headers, so ?bcc= names those recipients.
	for _, bcc := range r.URL.Query()["bcc"] {
		address, err := mail.ParseAddress(bcc)
		if err != nil {
			return web.Abortf(http.StatusUnprocessableEntity, "bcc %q isn't an email address.", bcc)
		}
		envelope.To = append(envelope.To, address.Address)
	}

	id, err := s.store.Save(r, inbox.Name, inbox.MaxMessages, raw, envelope)
	if err != nil {
		return web.Fail(err)
	}
	msg, err := s.store.Get(r, inbox.Name, id)
	if err != nil {
		return failure(err)
	}

	return web.Created(msg.Summary)
}

// envelopeOf builds the envelope an SMTP client would have sent for raw:
// its sender and every To, Cc and Bcc recipient.
func envelopeOf(raw []byte) (message.Envelope, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return message.Envelope{}, err
	}
	var envelope message.Envelope
	if from, err := msg.Header.AddressList("From"); err == nil && len(from) > 0 {
		envelope.From = from[0].Address
	}
	for _, name := range []string{"To", "Cc", "Bcc"} {
		// A header that doesn't parse adds no recipient, as with SMTP.
		list, _ := msg.Header.AddressList(name)
		for _, a := range list {
			envelope.To = append(envelope.To, a.Address)
		}
	}

	return envelope, nil
}
