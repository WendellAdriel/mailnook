// Package browser opens a web address in the user's default browser.
package browser

import (
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
)

// Open opens link, which must be an http or https address, in the default
// browser. It returns once the system's opener has started.
func Open(ctx context.Context, link string) error {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("browser: %q isn't a web address", link)
	}

	opener, args := "xdg-open", []string{u.String()}
	switch runtime.GOOS {
	case "darwin":
		opener = "open"
	case "windows":
		opener, args = "rundll32.exe", []string{"url.dll,FileProtocolHandler", u.String()}
	}
	// The opener may still be starting the browser when Mailnook quits.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), opener, args...) // #nosec G204 -- the system's own opener, with a checked web address.
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("browser: opening %s: %w", u, err)
	}
	// Reap the opener without making the caller wait for it.
	go func() { _ = cmd.Wait() }()

	return nil
}
