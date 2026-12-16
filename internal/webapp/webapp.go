// Package webapp builds the Laravel Go application behind Mailnook's web
// inbox and JSON API. It is the only package that imports the framework's web
// layer, so a framework upgrade stays inside it.
package webapp

import (
	"fmt"
	"log/slog"
	"net"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Options configures the web application.
type Options struct {
	// Host and Port are the address the web UI listens on. They also build
	// the URL the application trusts as its own.
	Host string
	Port int
	// DB is the open message store.
	DB *db.DB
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
	})

	app, err := laravel.New(laravel.Options{
		Config: config.FromEnv(env),
		Env:    env,
		DB:     options.DB,
		Logger: logger,
		Routes: laravel.Routes{Web: routes},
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

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/", func(*web.Request) *web.Response {
		return web.Text("Mailnook")
	})
}
