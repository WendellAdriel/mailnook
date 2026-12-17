// Command mailnook runs a local mail inbox for development and tests.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/WendellAdriel/mailnook/internal/browser"
	"github.com/WendellAdriel/mailnook/internal/cli"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/smtpd"
	"github.com/WendellAdriel/mailnook/internal/stats"
	"github.com/WendellAdriel/mailnook/internal/store"
	"github.com/WendellAdriel/mailnook/internal/tui"
	"github.com/WendellAdriel/mailnook/internal/version"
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

	// Quitting the terminal UI stops the web server, and a web server that
	// can't start stops the UI.
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	served := make(chan error, 1)
	go func() {
		served <- webapp.Serve(ctx, app, net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Web.Port)))
		quit()
	}()

	shown := show(ctx, settings, tui.Options{
		Version: version.Current(), Host: cfg.Host, WebURL: webapp.URL(cfg.Host, cfg.Web.Port), Inboxes: cfg.Inboxes,
		Store: messages, Hub: hub, Stats: counts, Theme: settings.Theme, Icons: settings.Icons,
	})
	quit()
	servedErr := <-served

	// Sessions in progress get a moment to finish before the store closes.
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return errors.Join(servedErr, shown, listeners.Shutdown(shutdown), app.Close())
}

// show runs the terminal UI, or prints one line per event when there's no
// terminal, in CI, or with --no-tui or --json, until ctx is done.
func show(ctx context.Context, settings cli.Settings, options tui.Options) error {
	if settings.Open {
		if err := browser.Open(ctx, options.WebURL); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	if settings.Plain || inCI() || !term.IsTerminal(int(os.Stdout.Fd())) { //nolint:gosec // A file descriptor fits in an int.
		return tui.Plain(ctx, os.Stdout, options, settings.JSON)
	}

	return tui.Run(ctx, options)
}

// inCI reports whether CI is set, as CI services set it, to anything but false.
func inCI() bool {
	ci := os.Getenv("CI")
	return ci != "" && ci != "false" && ci != "0"
}
