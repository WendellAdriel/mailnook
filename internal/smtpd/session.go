package smtpd

import (
	"bytes"
	"context"
	"crypto/subtle"
	"io"
	"log/slog"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/message"
	"github.com/WendellAdriel/mailnook/internal/store"
)

type backend struct {
	inbox    config.Inbox
	store    *store.Store
	hub      *events.Hub
	logger   *slog.Logger
	maxBytes int64
}

func (b *backend) NewSession(c *smtp.Conn) (smtp.Session, error) {
	return &session{backend: b, remote: c.Conn().RemoteAddr().String()}, nil
}

type session struct {
	*backend
	remote string
	authed bool
	from   string
	to     []string
}

func (s *session) AuthMechanisms() []string {
	return []string{sasl.Plain, sasl.Login}
}

func (s *session) Auth(mechanism string) (sasl.Server, error) {
	check := func(username, password string) error {
		if !s.accepts(username, password) {
			s.fail("login refused for " + username)
			return smtp.ErrAuthFailed
		}
		s.authed = true

		return nil
	}
	switch mechanism {
	case sasl.Plain:
		return sasl.NewPlainServer(func(_, username, password string) error { return check(username, password) }), nil
	case sasl.Login:
		return &loginServer{check: check}, nil
	}

	return nil, smtp.ErrAuthUnknownMechanism
}

func (s *session) accepts(username, password string) bool {
	want := s.inbox.Auth
	if want == nil {
		return true
	}
	user := subtle.ConstantTimeCompare([]byte(username), []byte(want.Username))
	pass := subtle.ConstantTimeCompare([]byte(password), []byte(want.Password))

	return user&pass == 1
}

func (s *session) Mail(from string, _ *smtp.MailOptions) error {
	if s.inbox.Auth != nil && !s.authed {
		s.fail("mail sent without logging in")
		return smtp.ErrAuthRequired
	}
	s.from = from

	return nil
}

func (s *session) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.to = append(s.to, to)
	return nil
}

func (s *session) Data(r io.Reader) error {
	var raw bytes.Buffer
	// One byte past the limit tells a message at the limit from one over it.
	if _, err := raw.ReadFrom(io.LimitReader(r, s.maxBytes+1)); err != nil {
		return err
	}
	if int64(raw.Len()) > s.maxBytes {
		s.fail("message over the size limit")
		return smtp.ErrDataTooLarge
	}

	_, err := s.store.Save(context.Background(), s.inbox.Name, s.inbox.MaxMessages, raw.Bytes(), message.Envelope{From: s.from, To: s.to})
	if err != nil {
		s.logger.Warn("storing a message", "inbox", s.inbox.Name, "error", err)
		s.fail("couldn't store the message")
		return &smtp.SMTPError{Code: 451, EnhancedCode: smtp.EnhancedCode{4, 3, 0}, Message: "Mailnook couldn't store the message"}
	}

	return nil
}

func (s *session) Reset() {
	s.from, s.to = "", nil
}

func (s *session) Logout() error {
	return nil
}

func (s *session) fail(reason string) {
	s.hub.Publish(events.Event{Kind: events.SessionFailed, Inbox: s.inbox.Name, At: time.Now(), Reason: reason, Remote: s.remote, From: s.from})
}

// loginServer is the server side of AUTH LOGIN, which go-sasl no longer has:
// it asks for the username, then the password, each base64 encoded.
type loginServer struct {
	check    func(username, password string) error
	username string
	step     int
}

func (l *loginServer) Next(response []byte) (challenge []byte, done bool, err error) {
	switch l.step {
	case 0:
		l.step = 1
		if response == nil {
			return []byte("Username:"), false, nil
		}
		fallthrough
	case 1:
		l.username, l.step = string(response), 2
		return []byte("Password:"), false, nil
	case 2:
		l.step = 3
		return nil, true, l.check(l.username, string(response))
	}

	return nil, false, sasl.ErrUnexpectedClientResponse
}
