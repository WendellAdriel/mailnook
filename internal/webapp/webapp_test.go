package webapp_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/WendellAdriel/mailnook/internal/webapp"
)

func TestAnEnvFileInTheCurrentFolderIsIgnored(t *testing.T) {
	dir := t.TempDir()
	env := "APP_NAME=Shop\nAPP_URL=http://shop.test\nSERVER_PORT=8000\nDATABASE_URL=postgres://root@127.0.0.1/shop\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	app, err := webapp.New(webapp.Options{Host: "127.0.0.1", Port: 9025})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	cfg := app.Config()
	if cfg.App.Name != "Mailnook" || cfg.App.URL != "http://127.0.0.1:9025" || cfg.Database.URL != "" {
		t.Errorf("config read .env: name %q, url %q, database %q", cfg.App.Name, cfg.App.URL, cfg.Database.URL)
	}
	if _, set := os.LookupEnv("SERVER_PORT"); set {
		t.Error("SERVER_PORT was exported into the process environment")
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:9025/", nil)
	res := httptest.NewRecorder()
	app.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Errorf("GET / = %d, want 200: %s", res.Code, res.Body)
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

	app, err := webapp.New(webapp.Options{Host: "127.0.0.1", Port: 9025})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	for _, path := range []string{"/index.php", "/storage/x.txt", "/storage/private/local/y.txt"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:9025"+path, nil)
		res := httptest.NewRecorder()
		app.ServeHTTP(res, req)
		if res.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, res.Code)
		}
	}
}
