package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"

	"go.laravel.com/number"

	"github.com/WendellAdriel/mailnook/internal/events"
)

// Plain prints one line per event to w until ctx is done: text after a list
// of the inboxes, or one JSON object per line when asJSON is set. It's what
// Mailnook shows without a terminal, in CI, or with --no-tui.
func Plain(ctx context.Context, w io.Writer, options Options, asJSON bool) error {
	received, stop := options.Hub.Subscribe(1024)
	defer stop()

	if !asJSON {
		var banner strings.Builder
		fmt.Fprintf(&banner, "Mailnook %s, web inbox at %s\n", options.Version, options.WebURL)
		for _, inbox := range options.Inboxes {
			fmt.Fprintf(&banner, "  %-12s SMTP on %s\n", inbox.Name, smtpAddress(options.Host, inbox.Port))
		}
		if _, err := io.WriteString(w, banner.String()); err != nil {
			return fmt.Errorf("tui: writing the inboxes: %w", err)
		}
	}

	return printEvents(ctx, w, received, asJSON)
}

// smtpAddress is where an app sends to an inbox: the host, or 127.0.0.1 when
// Mailnook listens on every address.
func smtpAddress(host string, port int) string {
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}

	return net.JoinHostPort(host, strconv.Itoa(port))
}

func printEvents(ctx context.Context, w io.Writer, received <-chan events.Event, asJSON bool) error {
	encoder := json.NewEncoder(w)
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-received:
			if !ok {
				return nil
			}
			var err error
			if asJSON {
				err = encoder.Encode(e)
			} else {
				_, err = fmt.Fprintf(w, "%s  %-12s %s\n", e.At.Local().Format("15:04:05"), e.Inbox, describe(e))
			}
			if err != nil {
				return fmt.Errorf("tui: writing an event: %w", err)
			}
		}
	}
}

// describe says what happened in one line, after the time and the inbox.
func describe(e events.Event) string {
	switch e.Kind {
	case events.MessageReceived:
		subject := e.Subject
		if subject == "" {
			subject = "(no subject)"
		}

		return fmt.Sprintf("received  %s → %s  %q  %s", orUnknown(e.From), orUnknown(strings.Join(e.To, ", ")), subject, number.FileSize(e.Size))
	case events.SessionFailed:
		return fmt.Sprintf("refused   %s from %s", e.Reason, orUnknown(e.Remote))
	case events.MessageDeleted:
		return fmt.Sprintf("deleted   message %d", e.MessageID)
	case events.InboxCleared:
		return "cleared"
	default:
		return string(e.Kind)
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "(unknown)"
	}

	return s
}
