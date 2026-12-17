// Command mailnook runs a local mail inbox for development and tests.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"runtime"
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
	"github.com/WendellAdriel/mailnook/internal/update"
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

	updater, _ := update.New()
	restart, shown := show(ctx, settings, tui.Options{
		Version: version.Current(), Host: cfg.Host, WebURL: webapp.URL(cfg.Host, cfg.Web.Port), Inboxes: cfg.Inboxes,
		Store: messages, Hub: hub, Stats: counts, Theme: settings.Theme, ThemeFile: settings.ThemeFile, Icons: settings.Icons,
		Updates: updates(updater, cfg.Storage.Path == ""),
	})
	quit()
	servedErr := <-served

	// Sessions in progress get a moment to finish before the store closes.
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := errors.Join(servedErr, shown, listeners.Shutdown(shutdown), app.Close()); err != nil || !restart {
		return err
	}

	// The ports are free again, so the new binary can take them.
	//nolint:gosec // Mailnook's own binary, which the update just replaced.
	if err := syscall.Exec(updater.Target, os.Args, os.Environ()); err != nil {
		return fmt.Errorf("mailnook was updated but couldn't restart, so start it again: %w", err)
	}

	return nil
}

// updates lets the terminal UI offer and install new releases. Without an
// updater, as on a platform with no releases, it offers none.
func updates(updater *update.Updater, inMemory bool) tui.Updates {
	if updater == nil {
		return tui.Updates{}
	}
	current := version.Current()

	return tui.Updates{
		Check:   func(ctx context.Context) (string, error) { return updater.CheckDaily(ctx, current, time.Now()) },
		Install: func(ctx context.Context) (string, error) { return updater.Update(ctx, current) },
		// Windows can't replace a running process, so it starts again by hand.
		Restart:     runtime.GOOS != "windows",
		ForgetsMail: inMemory && runtime.GOOS != "windows",
		Notes:       func() string { return updater.NewNotes(current) },
	}
}

// show runs the terminal UI, or prints one line per event when there's no
// terminal, in CI, or with --no-tui or --json, until ctx is done.
func show(ctx context.Context, settings cli.Settings, options tui.Options) (restart bool, err error) {
	if settings.Open {
		if err := browser.Open(ctx, options.WebURL); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	if settings.Plain || inCI() || !term.IsTerminal(int(os.Stdout.Fd())) { //nolint:gosec // A file descriptor fits in an int.
		return false, tui.Plain(ctx, os.Stdout, options, settings.JSON)
	}

	return tui.Run(ctx, options)
}

// inCI reports whether CI is set, as CI services set it, to anything but false.
func inCI() bool {
	ci := os.Getenv("CI")
	return ci != "" && ci != "false" && ci != "0"
}
