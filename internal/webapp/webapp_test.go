package webapp_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"

	"github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/message"
	"github.com/WendellAdriel/mailnook/internal/stats"
	"github.com/WendellAdriel/mailnook/internal/store"
	"github.com/WendellAdriel/mailnook/internal/webapp"
)

func TestAnEnvFileInTheCurrentFolderIsIgnored(t *testing.T) {
	dir := t.TempDir()
	env := "APP_NAME=Shop\nAPP_URL=http://shop.test\nSERVER_PORT=8000\nDATABASE_URL=postgres://root@127.0.0.1/shop\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	app, _ := newApp(t)

	cfg := app.Config()
	if cfg.App.Name != "Mailnook" || cfg.App.URL != "http://127.0.0.1:9025" || cfg.Database.URL != "" {
		t.Errorf("config read .env: name %q, url %q, database %q", cfg.App.Name, cfg.App.URL, cfg.Database.URL)
	}
	if _, set := os.LookupEnv("SERVER_PORT"); set {
		t.Error("SERVER_PORT was exported into the process environment")
	}

	if res := get(t, app, "/inboxes/shop"); res.Code != http.StatusOK {
		t.Errorf("GET /inboxes/shop = %d, want 200: %s", res.Code, res.Body)
	}
}

func TestFilesInTheCurrentFolderAreNeverServed(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"public/index.php":          "<?php echo 'secret';",
		"storage/app/public/x.txt":  "upload",
		"storage/app/private/y.txt": "private",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)

	app, _ := newApp(t)

	for _, path := range []string{"/index.php", "/storage/x.txt", "/storage/private/local/y.txt"} {
		if res := get(t, app, path); res.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, res.Code)
		}
	}
}

// newApp builds the web inbox over an in-memory store with the inboxes
// Shop on 2525 and Admin on 2526.
func newApp(t *testing.T) (*laravel.App, *store.Store) {
	t.Helper()
	hub := &events.Hub{}
	messages, err := store.New(t.Context(), "", hub)
	if err != nil {
		t.Fatal(err)
	}
	inboxes := []config.Inbox{{Name: "Shop", Port: 2525, MaxMessages: 10}, {Name: "Admin", Port: 2526, MaxMessages: 10}}
	counts := stats.New([]string{"Shop", "Admin"}, nil)
	t.Cleanup(counts.Watch(hub))
	app, err := webapp.New(webapp.Options{Host: "127.0.0.1", Port: 9025, Inboxes: inboxes, Store: messages, Hub: hub, Stats: counts})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	return app, messages
}

func get(t *testing.T, app http.Handler, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()

	return do(t, app, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:9025"+path, nil), headers...)
}

func do(t *testing.T, app http.Handler, req *http.Request, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res := httptest.NewRecorder()
	app.ServeHTTP(res, req)

	return res
}

func save(t *testing.T, messages *store.Store, inbox, raw string, to ...string) int64 {
	t.Helper()
	id, err := messages.Save(t.Context(), inbox, 10, []byte(raw), message.Envelope{From: "shop@example.com", To: to})
	if err != nil {
		t.Fatal(err)
	}

	return id
}
