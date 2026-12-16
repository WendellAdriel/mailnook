package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/WendellAdriel/mailnook/internal/config"
)

func write(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "mailnook.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestLoadReadsTheFileAndFillsDefaults(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, `
host: 0.0.0.0
storage:
  path: mail
inboxes:
  - name: Shop
    port: 2525
  - name: Admin
    port: 2526
    auth:
      username: admin
      password: secret
  - name: Tests
    port: 2527
    max_messages: 50
`)

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}

	want := config.Config{
		File:    path,
		Host:    "0.0.0.0",
		Web:     config.Web{Port: 9025},
		Storage: config.Storage{Path: filepath.Join(dir, "mail"), MaxMessages: 500},
		Inboxes: []config.Inbox{
			{Name: "Shop", Port: 2525, MaxMessages: 500},
			{Name: "Admin", Port: 2526, MaxMessages: 500, Auth: &config.Auth{Username: "admin", Password: "secret"}},
			{Name: "Tests", Port: 2527, MaxMessages: 50},
		},
	}
	if diff := cmp.Diff(want, cfg); diff != "" {
		t.Errorf("Load mismatch (-want +got):\n%s", diff)
	}
}

func TestLoadNamesTheFileLineAndKeyOfEveryProblem(t *testing.T) {
	path := write(t, t.TempDir(), `web:
  port: 2526
inboxes:
  - name: Shop
    port: 2525
  - name: shop
    port: 2525
  - name: Admin
    port: 2526
    auth:
      username: admin
`)

	_, err := config.Load(path)
	if err == nil {
		t.Fatal("Load succeeded, want errors")
	}
	for _, want := range []string{
		path + ":6: inboxes[1].name: Shop is already the name of another inbox",
		path + ":7: inboxes[1].port: 2525 is already the SMTP port of inbox Shop",
		path + ":9: inboxes[2].port: 2526 is already the web port",
		path + ":10: inboxes[2].auth: set both username and password",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error is missing %q:\n%v", want, err)
		}
	}
}

func TestLoadReportsUnknownKeysAndWrongTypesWithTheirLine(t *testing.T) {
	path := write(t, t.TempDir(), "hots: 127.0.0.1\ninboxes:\n  - name: Shop\n    port: nope\n")

	_, err := config.Load(path)
	for _, want := range []string{
		path + `:1: hots: unknown key`,
		path + `:4: inboxes[0].port: "nope" isn't a number`,
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Load error = %v, want it to contain %q", err, want)
		}
	}
}

func TestFindPrefersTheExplicitPathThenTheCurrentFolderThenTheUserFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	user := filepath.Join(home, "mailnook", "mailnook.yaml")
	if err := os.MkdirAll(filepath.Dir(user), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Dir(user), "host: 127.0.0.1\n")
	work := t.TempDir()
	t.Chdir(work)

	if got, err := config.Find(""); err != nil || got != user {
		t.Errorf("Find without a project file = %q, %v; want %q", got, err, user)
	}

	local := write(t, work, "host: 127.0.0.1\n")
	if got, err := config.Find(""); err != nil || got != "mailnook.yaml" {
		t.Errorf("Find with a project file = %q, %v; want mailnook.yaml (from %s)", got, err, local)
	}

	if _, err := config.Find(filepath.Join(work, "missing.yaml")); err == nil {
		t.Error("Find of a missing explicit path succeeded, want an error")
	}
}

func TestTheInitTemplateLoads(t *testing.T) {
	path := write(t, t.TempDir(), string(config.Template))

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Inboxes) == 0 || cfg.Host != "127.0.0.1" {
		t.Errorf("template config = %+v, want loopback with inboxes", cfg)
	}
}
