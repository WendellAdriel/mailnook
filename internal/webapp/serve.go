package webapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"go.laravel.com/web"
)

// shutdownTimeout is how long requests get to finish once Serve stops.
const shutdownTimeout = 2 * time.Second

// Serve answers app's requests at addr until ctx is done. Laravel's own
// App.Serve prints to standard output, which the terminal UI and --json
// output own, so Mailnook runs the HTTP server itself.
func Serve(ctx context.Context, app http.Handler, addr string) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("webapp: listening on %s: %w", addr, err)
	}

	// Live updates and waits end when their request's context does, so
	// stopping cancels every request with web.ErrShutdown.
	requests, cutOff := context.WithCancelCause(context.Background())
	defer cutOff(nil)
	server := &http.Server{
		Handler:           app,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return requests },
		ErrorLog:          slog.NewLogLogger(slog.DiscardHandler, slog.LevelWarn),
	}

	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	select {
	case err := <-served:
		return fmt.Errorf("webapp: serving %s: %w", addr, err)
	case <-ctx.Done():
	}

	cutOff(web.ErrShutdown)
	deadline, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(deadline); err != nil {
		return errors.Join(err, server.Close())
	}

	return nil
}
