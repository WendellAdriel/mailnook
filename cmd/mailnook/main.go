// Command mailnook runs a local mail inbox for development and tests.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/WendellAdriel/mailnook/internal/store"
	"github.com/WendellAdriel/mailnook/internal/webapp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "mailnook:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) (err error) {
	conn, err := store.Open(ctx, "")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	app, err := webapp.New(webapp.Options{Host: "127.0.0.1", Port: 9025, DB: conn})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, app.Close()) }()

	return app.Serve(ctx, "127.0.0.1:9025")
}
