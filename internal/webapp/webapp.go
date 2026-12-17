// Package webapp builds the Laravel Go application behind Mailnook's web
// inbox and JSON API. It is the only package that imports the framework's web
// layer, so a framework upgrade stays inside it.
package webapp

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/middleware"
	"go.laravel.com/number"
	"go.laravel.com/web"

	settings "github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/stats"
	"github.com/WendellAdriel/mailnook/internal/store"
)

// resources holds the views and the assets they load, so the binary needs no
// files beside it.
//
//go:embed views assets
var resources embed.FS

// Options configures the web application.
type Options struct {
	// Host and Port are the address the web UI listens on. They also build
	// the URL the application trusts as its own.
	Host string
	Port int
	// Inboxes are the inboxes the UI shows, in order. There must be at
	// least one.
	Inboxes []settings.Inbox
	// Store holds the messages and is required. Closing the application
	// closes it.
	Store *store.Store
	// Hub streams new mail and deletions to open browsers.
	Hub *events.Hub
	// Stats feeds the dashboard and must count Inboxes, in the same order.
	Stats *stats.Stats
	// Logger receives the framework's logs. Nil discards them, so nothing
	// writes over the terminal UI.
	Logger *slog.Logger
}

// New builds the application. It passes Laravel an explicit environment, so
// a .env file in the current folder, such as a Laravel project's, is never
// read or exported, and the framework's own commands are never exposed.
func New(options Options) (*laravel.App, error) {
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	env := config.NewEnv(map[string]string{
		"APP_NAME": "Mailnook",
		"APP_ENV":  string(config.Local),
		"APP_URL":  URL(options.Host, options.Port),
		// Nothing outlives the process, so a fresh key per run is enough to
		// encrypt the framework's cookies.
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		// Quitting shouldn't wait long for open live-update streams.
		"SERVER_SHUTDOWN_TIMEOUT": "2",
	})

	cfg := config.FromEnv(env)
	// Laravel serves BasePath/public and mounts local disks under /storage.
	// An empty folder, removed once the app is built, and unmounted disks keep
	// the current folder's files, such as a Laravel project's, private.
	base, err := os.MkdirTemp("", "mailnook-")
	if err != nil {
		return nil, fmt.Errorf("webapp: creating the application folder: %w", err)
	}
	defer func() { _ = os.Remove(base) }()
	cfg.App.BasePath = base
	cfg.Filesystems = config.Filesystems{
		Default: "local",
		Disks:   map[string]config.Disk{"local": config.LocalDisk{Root: "storage"}},
	}

	views, _ := fs.Sub(resources, "views")
	s := &server{store: options.Store, hub: options.Hub, stats: options.Stats, inboxes: options.Inboxes}
	app, err := laravel.New(laravel.Options{
		Config: cfg,
		Env:    env,
		DB:     options.Store.DB(),
		Logger: logger,
		Views:  views,
		ViewFuncs: func(context.Context) template.FuncMap {
			return template.FuncMap{"fileSize": number.FileSize[int]}
		},
		Routes: laravel.Routes{Web: s.webRoutes, API: s.apiRoutes},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			// Laravel opens /api to every origin and lets a plain form post
			// stand in for DELETE, either of which would let any website you
			// visit read or erase your mail.
			m.Remove(middleware.HandleCORS{}, middleware.SpoofMethods{})
			if loopback(options.Host) {
				m.Global.Prepend(web.MiddlewareFunc(localHostsOnly))
			}
		},
	})
	if err != nil {
		return nil, fmt.Errorf("webapp: building the application: %w", err)
	}

	return app, nil
}

// URL returns the web UI's address for a browser.
func URL(host string, port int) string {
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}

	return "http://" + net.JoinHostPort(host, strconv.Itoa(port))
}
