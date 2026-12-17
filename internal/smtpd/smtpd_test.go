package smtpd_test

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/smtpd"
	"github.com/WendellAdriel/mailnook/internal/store"
)

type fixture struct {
	store  *store.Store
	events <-chan events.Event
	addrs  map[string]string
}

func start(t testing.TB, limits smtpd.Limits, inboxes ...config.Inbox) fixture {
	t.Helper()
	hub := &events.Hub{}
	received, stop := hub.Subscribe(64)
	t.Cleanup(stop)
	s, err := store.New(t.Context(), "", hub)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	for i := range inboxes {
		inboxes[i].Port = 0
		if inboxes[i].MaxMessages == 0 {
			inboxes[i].MaxMessages = 10
		}
	}
	server, err := smtpd.Listen(t.Context(), smtpd.Options{Host: "127.0.0.1", Inboxes: inboxes, Store: s, Hub: hub, Limits: limits})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })

	return fixture{store: s, events: received, addrs: server.Addrs()}
}

func (f fixture) next(t *testing.T, kind events.Kind) events.Event {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		select {
		case e := <-f.events:
			if e.Kind == kind {
				return e
			}
		case <-timeout:
			t.Fatalf("no %s event", kind)
		}
	}
}

const body = "From: app@example.com\r\nTo: ana@example.com\r\nSubject: Hi\r\n\r\nHello\r\n"

func TestEachInboxKeepsTheMailSentToItsPort(t *testing.T) {
	f := start(t, smtpd.Limits{}, config.Inbox{Name: "Shop"}, config.Inbox{Name: "Admin"})

	if err := smtp.SendMail(f.addrs["Shop"], nil, "app@example.com", []string{"ana@example.com", "bcc@example.com"}, []byte(body)); err != nil {
		t.Fatal(err)
	}
	e := f.next(t, events.MessageReceived)
	if e.Inbox != "Shop" || e.Subject != "Hi" {
		t.Errorf("event = %+v, want Hi in Shop", e)
	}

	msg, err := f.store.Get(t.Context(), "Shop", e.MessageID)
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.Bcc) != 1 || msg.Bcc[0].Address != "bcc@example.com" {
		t.Errorf("bcc = %v, want the envelope-only recipient", msg.Bcc)
	}
	if admin, _ := f.store.List(t.Context(), "Admin", store.Filter{}); len(admin) != 0 {
		t.Errorf("Admin has %d messages, want 0", len(admin))
	}
}

func TestAnInboxWithoutAuthAcceptsAnyLogin(t *testing.T) {
	f := start(t, smtpd.Limits{}, config.Inbox{Name: "Shop"})

	auth := smtp.PlainAuth("", "whoever", "whatever", "127.0.0.1")
	if err := smtp.SendMail(f.addrs["Shop"], auth, "app@example.com", []string{"ana@example.com"}, []byte(body)); err != nil {
		t.Fatal(err)
	}
	f.next(t, events.MessageReceived)
}

func TestAnInboxWithAuthNeedsItsLogin(t *testing.T) {
	f := start(t, smtpd.Limits{}, config.Inbox{Name: "Admin", Auth: &config.Auth{Username: "admin", Password: "secret"}})
	addr := f.addrs["Admin"]

	if err := smtp.SendMail(addr, smtp.PlainAuth("", "admin", "wrong", "127.0.0.1"), "a@example.com", []string{"b@example.com"}, []byte(body)); err == nil {
		t.Error("a wrong password was accepted")
	}
	if e := f.next(t, events.SessionFailed); e.Inbox != "Admin" || !strings.Contains(e.Reason, "login") {
		t.Errorf("failed event = %+v, want a login failure in Admin", e)
	}

	if err := smtp.SendMail(addr, nil, "a@example.com", []string{"b@example.com"}, []byte(body)); err == nil {
		t.Error("mail without a login was accepted")
	}

	if err := smtp.SendMail(addr, smtp.PlainAuth("", "admin", "secret", "127.0.0.1"), "a@example.com", []string{"b@example.com"}, []byte(body)); err != nil {
		t.Errorf("PLAIN with the right login: %v", err)
	}
	f.next(t, events.MessageReceived)

	conn := dial(t, addr)
	conn.expect(t, 220, "")
	conn.send(t, "EHLO test")
	conn.expect(t, 250, "")
	conn.send(t, "AUTH LOGIN")
	conn.expect(t, 334, base64.StdEncoding.EncodeToString([]byte("Username:")))
	conn.send(t, base64.StdEncoding.EncodeToString([]byte("admin")))
	conn.expect(t, 334, base64.StdEncoding.EncodeToString([]byte("Password:")))
	conn.send(t, base64.StdEncoding.EncodeToString([]byte("secret")))
	conn.expect(t, 235, "")
}

func TestLimitsRefuseLargeMessagesAndTooManyRecipients(t *testing.T) {
	f := start(t, smtpd.Limits{MaxMessageBytes: 200, MaxRecipients: 2}, config.Inbox{Name: "Shop"})
	addr := f.addrs["Shop"]

	large := body + strings.Repeat("x", 300) + "\r\n"
	if err := smtp.SendMail(addr, nil, "a@example.com", []string{"b@example.com"}, []byte(large)); err == nil {
		t.Error("a message over the size limit was accepted")
	}
	if e := f.next(t, events.SessionFailed); !strings.Contains(e.Reason, "size") {
		t.Errorf("failed event reason = %q, want a size failure", e.Reason)
	}

	if err := smtp.SendMail(addr, nil, "a@example.com", []string{"b@example.com", "c@example.com", "d@example.com"}, []byte(body)); err == nil {
		t.Error("a message over the recipient limit was accepted")
	}
}

func TestListenNamesABusyPort(t *testing.T) {
	var lc net.ListenConfig
	busy, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = busy.Close() })

	s, _ := store.New(t.Context(), "", &events.Hub{})
	t.Cleanup(func() { _ = s.Close() })
	_, err = smtpd.Listen(t.Context(), smtpd.Options{
		Host:    "127.0.0.1",
		Inboxes: []config.Inbox{{Name: "Shop", Port: busy.Addr().(*net.TCPAddr).Port}},
		Store:   s,
		Hub:     &events.Hub{},
	})
	if err == nil || !strings.Contains(err.Error(), "inbox Shop") {
		t.Errorf("Listen on a busy port = %v, want an error naming the inbox", err)
	}
}

type client struct{ *textproto.Conn }

func dial(t *testing.T, addr string) client {
	t.Helper()
	conn, err := textproto.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return client{conn}
}

func (c client) send(t *testing.T, line string) {
	t.Helper()
	if err := c.PrintfLine("%s", line); err != nil {
		t.Fatal(err)
	}
}

func (c client) expect(t *testing.T, code int, message string) {
	t.Helper()
	_, got, err := c.ReadResponse(code)
	if err != nil {
		t.Fatalf("want %d: %v", code, err)
	}
	if message != "" && got != message {
		t.Errorf("response = %q, want %q", got, message)
	}
}

func FuzzSession(f *testing.F) {
	f.Add([]byte("EHLO x\r\nMAIL FROM:<a@b>\r\nRCPT TO:<c@d>\r\nDATA\r\n" + body + ".\r\nQUIT\r\n"))
	f.Add([]byte("EHLO x\r\nAUTH LOGIN\r\n*\r\nAUTH PLAIN AGFAYg==\r\nAUTH LOGIN ===\r\n"))
	f.Add([]byte("HELO\r\nMAIL FROM:<\r\nRCPT TO:\r\nDATA\r\n..\r\n.\r\nBDAT 5 LAST\r\n"))
	fx := start(f, smtpd.Limits{MaxMessageBytes: 4096, IdleTimeout: 200 * time.Millisecond}, config.Inbox{Name: "Fuzz"})
	addr := fx.addrs["Fuzz"]

	f.Fuzz(func(t *testing.T, input []byte) {
		dialer := net.Dialer{Timeout: time.Second}
		conn, err := dialer.DialContext(t.Context(), "tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		_, _ = conn.Write(input)
		_ = conn.(*net.TCPConn).CloseWrite()
		_, _ = io.Copy(io.Discard, conn)
		_ = conn.Close()

		// The listener must still greet the next client.
		alive, err := textproto.Dial("tcp", addr)
		if err != nil {
			t.Fatalf("listener died: %v", err)
		}
		defer func() { _ = alive.Close() }()
		if _, _, err := alive.ReadResponse(220); err != nil {
			t.Fatalf("no greeting after the input: %v", err)
		}
	})
}

func TestListenWithABusySecondPortFailsWithoutHanging(t *testing.T) {
	var lc net.ListenConfig
	busy, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = busy.Close() })
	s, _ := store.New(t.Context(), "", &events.Hub{})
	t.Cleanup(func() { _ = s.Close() })

	failed := make(chan error, 1)
	go func() {
		_, err := smtpd.Listen(t.Context(), smtpd.Options{
			Host:    "127.0.0.1",
			Inboxes: []config.Inbox{{Name: "Shop", Port: 0}, {Name: "Admin", Port: busy.Addr().(*net.TCPAddr).Port}},
			Store:   s,
			Hub:     &events.Hub{},
		})
		failed <- err
	}()
	select {
	case err := <-failed:
		if err == nil || !strings.Contains(err.Error(), "inbox Admin") {
			t.Errorf("Listen = %v, want an error naming inbox Admin", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Listen hung closing the inboxes it had started")
	}
}

func TestShutdownRightAfterListenReturns(t *testing.T) {
	s, _ := store.New(t.Context(), "", &events.Hub{})
	t.Cleanup(func() { _ = s.Close() })
	for range 100 {
		server, err := smtpd.Listen(t.Context(), smtpd.Options{Host: "127.0.0.1", Inboxes: []config.Inbox{{Name: "Shop"}}, Store: s, Hub: &events.Hub{}})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			_ = server.Shutdown(ctx)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("Shutdown hung")
		}
	}
}

func TestShutdownClosesSessionsStillOpenAtTheDeadline(t *testing.T) {
	hub := &events.Hub{}
	s, _ := store.New(t.Context(), "", hub)
	t.Cleanup(func() { _ = s.Close() })
	server, err := smtpd.Listen(t.Context(), smtpd.Options{Host: "127.0.0.1", Inboxes: []config.Inbox{{Name: "Shop"}}, Store: s, Hub: hub})
	if err != nil {
		t.Fatal(err)
	}
	conn := dial(t, server.Addrs()["Shop"])
	conn.expect(t, 220, "")
	conn.send(t, "EHLO test")
	conn.expect(t, 250, "")

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_ = server.Shutdown(ctx)

	conn.send(t, "NOOP")
	if _, _, err := conn.ReadResponse(250); err == nil {
		t.Error("the session still answers after Shutdown's deadline")
	}
}

func TestSessionsAreCutOffAfterTheirMaximumEvenBeforeGreeting(t *testing.T) {
	f := start(t, smtpd.Limits{MaxSession: 300 * time.Millisecond}, config.Inbox{Name: "Shop"})
	conn := dial(t, f.addrs["Shop"])
	conn.expect(t, 220, "")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := conn.PrintfLine("NOOP"); err != nil {
			return
		}
		if _, _, err := conn.ReadResponse(250); err != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the session outlived its maximum")
}

func TestRefusedSessionsPublishWhy(t *testing.T) {
	f := start(t, smtpd.Limits{MaxMessageBytes: 100}, config.Inbox{Name: "Shop"}, config.Inbox{Name: "Admin", Auth: &config.Auth{Username: "a", Password: "b"}})

	conn := dial(t, f.addrs["Shop"])
	conn.expect(t, 220, "")
	conn.send(t, "EHLO test")
	conn.expect(t, 250, "")
	conn.send(t, "MAIL FROM:<a@example.com>")
	conn.expect(t, 250, "")
	conn.send(t, "RCPT TO:<b@example.com>")
	conn.expect(t, 250, "")
	conn.send(t, "BDAT 200 LAST")
	if _, err := conn.W.WriteString(strings.Repeat("x", 200)); err != nil {
		t.Fatal(err)
	}
	_ = conn.W.Flush()
	if _, _, err := conn.ReadResponse(250); err == nil {
		t.Error("a BDAT message over the size limit was accepted")
	}
	if e := f.next(t, events.SessionFailed); !strings.Contains(e.Reason, "size") {
		t.Errorf("BDAT failure reason = %q, want a size failure", e.Reason)
	}

	_ = smtp.SendMail(f.addrs["Admin"], nil, "a@example.com", []string{"b@example.com"}, []byte(body))
	if e := f.next(t, events.SessionFailed); e.Inbox != "Admin" || !strings.Contains(e.Reason, "logging in") {
		t.Errorf("no-login failure = %+v, want one in Admin", e)
	}
}
