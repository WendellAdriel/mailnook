// Package smtpd runs one SMTP listener per inbox and stores every message
// the inboxes accept.
package smtpd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"slices"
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
	// MaxSession ends any connection that lasts longer, counted from when
	// it's accepted. Zero means ten minutes.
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
	// Logger receives protocol and storage errors. Nil discards them.
	Logger *slog.Logger
}

// Server is every inbox's SMTP listener. Mailnook owns the listeners and
// connections, so it can close them whenever it stops, even before go-smtp
// has seen them.
type Server struct {
	servers   []*smtp.Server
	listeners []net.Listener
	addrs     map[string]string
	conns     *conns
	wg        sync.WaitGroup
}

// Listen binds every inbox's port, failing with the inbox's name when one
// can't be bound, and serves them until Close or Shutdown.
func Listen(ctx context.Context, options Options) (*Server, error) {
	limits := options.Limits.withDefaults()
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	s := &Server{addrs: map[string]string{}, conns: &conns{open: map[net.Conn]struct{}{}}}
	var lc net.ListenConfig
	for _, inbox := range options.Inboxes {
		addr := net.JoinHostPort(options.Host, strconv.Itoa(inbox.Port))
		listener, err := lc.Listen(ctx, "tcp", addr)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("smtpd: listening on %s for inbox %s: %w", addr, inbox.Name, err), s.Close())
		}
		listener = &capped{Listener: listener, conns: s.conns, max: limits.MaxSession}

		server := smtp.NewServer(&backend{
			inbox: inbox, store: options.Store, hub: options.Hub, logger: logger,
			maxBytes: limits.MaxMessageBytes,
		})
		server.Domain = "mailnook"
		// The size limit lives in session.Data instead of here, so refusals
		// over DATA and BDAT both reach the dashboard as failed sessions.
		server.MaxRecipients = limits.MaxRecipients
		server.MaxLineLength = limits.MaxLineLength
		server.ReadTimeout = limits.IdleTimeout
		server.WriteTimeout = limits.IdleTimeout
		// Mailnook speaks plain SMTP on loopback, so logins go without TLS.
		server.AllowInsecureAuth = true
		server.EnableSMTPUTF8 = true
		server.ErrorLog = slog.NewLogLogger(logger.Handler(), slog.LevelWarn)

		s.servers = append(s.servers, server)
		s.listeners = append(s.listeners, listener)
		s.addrs[inbox.Name] = listener.Addr().String()
		s.wg.Go(func() {
			if err := server.Serve(listener); err != nil && !errors.Is(err, net.ErrClosed) {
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

// Shutdown stops accepting sessions and lets the open ones finish until ctx
// is done, then closes the ones still open.
func (s *Server) Shutdown(ctx context.Context) error {
	err := s.closeListeners()

	// The sessions get no deadline of their own: closeAll ends them at ctx's.
	waiting := context.WithoutCancel(ctx)
	finished := make(chan struct{})
	go func() {
		for _, server := range s.servers {
			_ = server.Shutdown(waiting)
		}
		close(finished)
	}()
	select {
	case <-finished:
	case <-ctx.Done():
		s.conns.closeAll()
		<-finished
	}
	s.wg.Wait()

	return err
}

// Close stops every listener and session at once.
func (s *Server) Close() error {
	for _, server := range s.servers {
		_ = server.Close() // Mailnook closes the listeners and connections below.
	}
	err := s.closeListeners()
	s.conns.closeAll()
	s.wg.Wait()

	return err
}

func (s *Server) closeListeners() error {
	var errs []error
	for _, listener := range s.listeners {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// conns tracks the open connections so Shutdown and Close can end them.
type conns struct {
	mu   sync.Mutex
	open map[net.Conn]struct{}
}

func (c *conns) add(conn net.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open[conn] = struct{}{}
}

func (c *conns) remove(conn net.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.open, conn)
}

// closeAll closes every open connection. Each removes itself on close, so
// the set is copied first.
func (c *conns) closeAll() {
	c.mu.Lock()
	open := slices.Collect(maps.Keys(c.open))
	c.mu.Unlock()
	for _, conn := range open {
		_ = conn.Close() // The connection is being dropped either way.
	}
}

// capped tracks each accepted connection and closes it once it has been
// open for max, whatever the client sends.
type capped struct {
	net.Listener
	conns *conns
	max   time.Duration
}

func (l *capped) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	c := &cappedConn{Conn: conn, conns: l.conns}
	l.conns.add(c)
	c.mu.Lock()
	c.timer = time.AfterFunc(l.max, func() { _ = c.Close() })
	c.mu.Unlock()

	return c, nil
}

type cappedConn struct {
	net.Conn
	conns *conns
	once  sync.Once
	err   error

	mu    sync.Mutex
	timer *time.Timer
}

func (c *cappedConn) Close() error {
	c.once.Do(func() {
		c.mu.Lock()
		if c.timer != nil {
			c.timer.Stop()
		}
		c.mu.Unlock()
		c.conns.remove(c)
		c.err = c.Conn.Close()
	})

	return c.err
}
