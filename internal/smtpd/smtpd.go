// Package smtpd runs one SMTP listener per inbox and stores every message
// the inboxes accept.
package smtpd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/store"
)

// Limits bound what one SMTP session may send. The SMTP parser faces
// whatever a client writes, so every limit has a default.
type Limits struct {
	// MaxMessageBytes is the largest message accepted. Zero means 25 MB.
	MaxMessageBytes int64
	// MaxRecipients is the most RCPT TO commands per message. Zero means 100.
	MaxRecipients int
	// MaxLineLength is the longest line accepted. Zero means 2000 bytes.
	MaxLineLength int
	// IdleTimeout ends a session that sends nothing for this long. Zero
	// means one minute.
	IdleTimeout time.Duration
	// MaxSession ends any session that lasts longer. Zero means ten minutes.
	MaxSession time.Duration
}

func (l Limits) withDefaults() Limits {
	if l.MaxMessageBytes <= 0 {
		l.MaxMessageBytes = 25 << 20
	}
	if l.MaxRecipients <= 0 {
		l.MaxRecipients = 100
	}
	if l.MaxLineLength <= 0 {
		l.MaxLineLength = 2000
	}
	if l.IdleTimeout <= 0 {
		l.IdleTimeout = time.Minute
	}
	if l.MaxSession <= 0 {
		l.MaxSession = 10 * time.Minute
	}

	return l
}

// Options configures the listeners.
type Options struct {
	Host    string
	Inboxes []config.Inbox
	Store   *store.Store
	Hub     *events.Hub
	Limits  Limits
	// Logger receives protocol errors. Nil discards them.
	Logger *slog.Logger
}

// Server is every inbox's SMTP listener.
type Server struct {
	servers []*smtp.Server
	addrs   map[string]string
	wg      sync.WaitGroup
}

// Listen binds every inbox's port, failing with the inbox's name when one
// can't be bound, and serves them until Close or Shutdown.
func Listen(ctx context.Context, options Options) (*Server, error) {
	limits := options.Limits.withDefaults()
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	s := &Server{addrs: map[string]string{}}
	var lc net.ListenConfig
	for _, inbox := range options.Inboxes {
		addr := net.JoinHostPort(options.Host, strconv.Itoa(inbox.Port))
		listener, err := lc.Listen(ctx, "tcp", addr)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("smtpd: listening on %s for inbox %s: %w", addr, inbox.Name, err), s.Close())
		}

		server := smtp.NewServer(&backend{inbox: inbox, store: options.Store, hub: options.Hub, maxSession: limits.MaxSession})
		server.Domain = "mailnook"
		server.MaxMessageBytes = limits.MaxMessageBytes
		server.MaxRecipients = limits.MaxRecipients
		server.MaxLineLength = limits.MaxLineLength
		server.ReadTimeout = limits.IdleTimeout
		server.WriteTimeout = limits.IdleTimeout
		// Mailnook speaks plain SMTP on loopback, so logins go without TLS.
		server.AllowInsecureAuth = true
		server.EnableSMTPUTF8 = true
		server.ErrorLog = slog.NewLogLogger(logger.Handler(), slog.LevelWarn)

		s.servers = append(s.servers, server)
		s.addrs[inbox.Name] = listener.Addr().String()
		s.wg.Go(func() {
			if err := server.Serve(listener); err != nil && !errors.Is(err, smtp.ErrServerClosed) {
				logger.Warn("SMTP listener stopped", "inbox", inbox.Name, "error", err)
			}
		})
	}

	return s, nil
}

// Addrs returns each inbox's listening address, by inbox name.
func (s *Server) Addrs() map[string]string {
	out := make(map[string]string, len(s.addrs))
	for name, addr := range s.addrs {
		out[name] = addr
	}

	return out
}

// Shutdown stops accepting sessions and waits for the open ones to finish
// until ctx is done, then closes them.
func (s *Server) Shutdown(ctx context.Context) error {
	var errs []error
	for _, server := range s.servers {
		if err := server.Shutdown(ctx); err != nil && !errors.Is(err, smtp.ErrServerClosed) {
			errs = append(errs, err, server.Close())
		}
	}
	s.wg.Wait()

	return errors.Join(errs...)
}

// Close stops every listener and session at once.
func (s *Server) Close() error {
	var errs []error
	for _, server := range s.servers {
		if err := server.Close(); err != nil && !errors.Is(err, smtp.ErrServerClosed) {
			errs = append(errs, err)
		}
	}
	s.wg.Wait()

	return errors.Join(errs...)
}
