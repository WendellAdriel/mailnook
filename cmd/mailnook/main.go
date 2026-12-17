// Command mailnook runs a local mail inbox for development and tests.
package main

import (
	"context"
	"errors"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/WendellAdriel/mailnook/internal/cli"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/smtpd"
	"github.com/WendellAdriel/mailnook/internal/stats"
	"github.com/WendellAdriel/mailnook/internal/store"
	"github.com/WendellAdriel/mailnook/internal/webapp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, start)
	stop()
	os.Exit(code)
}

func start(ctx context.Context, settings cli.Settings) error {
	cfg := settings.Config
	if err := cli.CheckPorts(ctx, cfg); err != nil {
		return err
	}

	hub := &events.Hub{}
	messages, err := store.New(ctx, cfg.Storage.Path, hub)
	if err != nil {
		return err
	}

	names := make([]string, len(cfg.Inboxes))
	for i, inbox := range cfg.Inboxes {
		names[i] = inbox.Name
	}
	counts := stats.New(names, nil)
	defer counts.Watch(hub)()

	app, err := webapp.New(webapp.Options{Host: cfg.Host, Port: cfg.Web.Port, Inboxes: cfg.Inboxes, Store: messages, Hub: hub, Stats: counts})
	if err != nil {
		return errors.Join(err, messages.Close())
	}

	listeners, err := smtpd.Listen(ctx, smtpd.Options{Host: cfg.Host, Inboxes: cfg.Inboxes, Store: messages, Hub: hub})
	if err != nil {
		return errors.Join(err, app.Close())
	}

	served := webapp.Serve(ctx, app, net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Web.Port)))

	// Sessions in progress get a moment to finish before the store closes.
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return errors.Join(served, listeners.Shutdown(shutdown), app.Close())
}
