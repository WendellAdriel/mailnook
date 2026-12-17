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
  - name: shop!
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
		path + ":6: inboxes[1].name: Shop and shop! share the web address /inboxes/shop: rename one",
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

func TestCheckRequiresAnInbox(t *testing.T) {
	cfg := config.Default()
	if err := cfg.Check(); err == nil || !strings.Contains(err.Error(), "inboxes: list at least one inbox") {
		t.Errorf("Check() = %v, want a missing inbox error", err)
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

func TestLoadAcceptsFilesWithoutInboxesOrContent(t *testing.T) {
	for _, body := range []string{"", "# every line commented out\n", "host: 0.0.0.0\n"} {
		cfg, err := config.Load(write(t, t.TempDir(), body))
		if err != nil {
			t.Errorf("Load(%q) = %v, want no error", body, err)
			continue
		}
		if cfg.Web.Port != 9025 || cfg.Storage.MaxMessages != 500 || len(cfg.Inboxes) != 0 {
			t.Errorf("Load(%q) = %+v, want defaults and no inboxes", body, cfg)
		}
	}
}

func TestLoadReportsSyntaxDuplicateAndZeroProblemsOnTheirOwnLines(t *testing.T) {
	tests := []struct {
		body string
		want []string
	}{
		{"host: [\n", []string{":2: did not find expected node content"}},
		{"host: a\nhost: b\n", []string{":2: host: "}},
		{"web:\n  port: 0\nstorage:\n  max_messages: 0\n", []string{
			":2: web.port: 0 isn't a port",
			":4: storage.max_messages: must be 1 or more",
		}},
		{"inboxs: x\ninboxes:\n  - name: A\n    port: 2525\n  - name: B\n    port: 2525\n", []string{
			":1: inboxs: unknown key",
			":6: inboxes[1].port: 2525 is already the SMTP port of inbox A",
		}},
		{"inboxes: foo\n", []string{`:1: inboxes: "foo" isn't a list`}},
		{"web: 5\n", []string{`:1: web: "5" isn't a group of settings`}},
		{"- a\n", []string{":1: must be a group of settings"}},
	}
	for _, test := range tests {
		path := write(t, t.TempDir(), test.body)
		_, err := config.Load(path)
		for _, want := range test.want {
			if err == nil || !strings.Contains(err.Error(), path+want) {
				t.Errorf("Load(%q) error = %v, want it to contain %q", test.body, err, path+want)
			}
		}
	}
}

func TestSlugKeepsLettersAndNumbersJoinedByDashes(t *testing.T) {
	for name, want := range map[string]string{
		"Inbox 1":           "inbox-1",
		"  Shop -- Orders!": "shop-orders",
		"Ünïcode_Tests":     "ünïcode-tests",
		"!!!":               "",
	} {
		if got := (config.Inbox{Name: name}).Slug(); got != want {
			t.Errorf("Slug of %q = %q, want %q", name, got, want)
		}
	}
}
