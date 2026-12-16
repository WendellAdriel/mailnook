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

	"github.com/WendellAdriel/mailnook/internal/cli"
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

	conn, err := store.Open(ctx, cfg.Storage.Path)
	if err != nil {
		return err
	}

	app, err := webapp.New(webapp.Options{Host: cfg.Host, Port: cfg.Web.Port, DB: conn})
	if err != nil {
		return errors.Join(err, conn.Close())
	}

	return errors.Join(app.Serve(ctx, net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Web.Port))), app.Close())
}
