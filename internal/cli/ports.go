package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"

	"github.com/WendellAdriel/mailnook/internal/config"
)

// CheckPorts reports every port in cfg that another program already uses,
// naming what it was for and how to pick another, instead of letting
// Mailnook quietly choose a different port.
func CheckPorts(ctx context.Context, cfg config.Config) error {
	var busy []error
	var lc net.ListenConfig
	check := func(port int, use, fix string) {
		listener, err := lc.Listen(ctx, "tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(port)))
		if err != nil {
			busy = append(busy, fmt.Errorf("port %d for %s is already in use: stop the program using it, or %s", port, use, fix))
			return
		}
		_ = listener.Close()
	}

	where := "with --smtp-port"
	if cfg.File != "" {
		where = "in " + cfg.File
	}
	for _, inbox := range cfg.Inboxes {
		check(inbox.Port, "inbox "+inbox.Name, "pick another port "+where)
	}
	check(cfg.Web.Port, "the web UI", "pick another with --web-port")

	return errors.Join(busy...)
}
