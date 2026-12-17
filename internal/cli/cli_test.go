package cli_test

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/WendellAdriel/mailnook/internal/cli"
	"github.com/WendellAdriel/mailnook/internal/config"
)

// run runs the command with no user config and returns the settings it
// would start with.
func run(t *testing.T, args ...string) (cli.Settings, string, int) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var got cli.Settings
	var out bytes.Buffer
	code := cli.Run(t.Context(), args, &out, &out, func(_ context.Context, s cli.Settings) error {
		got = s
		return nil
	})

	return got, out.String(), code
}

func TestInboxesFlagStartsNumberedInboxesOnConsecutivePorts(t *testing.T) {
	t.Chdir(t.TempDir())
	got, out, code := run(t, "--inboxes=3", "--smtp-port", "3025", "--max-messages", "20")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}

	want := []config.Inbox{
		{Name: "Inbox 1", Port: 3025, MaxMessages: 20},
		{Name: "Inbox 2", Port: 3026, MaxMessages: 20},
		{Name: "Inbox 3", Port: 3027, MaxMessages: 20},
	}
	if diff := cmp.Diff(want, got.Config.Inboxes); diff != "" {
		t.Errorf("inboxes mismatch (-want +got):\n%s", diff)
	}
	if got.Config.Host != "127.0.0.1" || got.Config.Web.Port != 9025 {
		t.Errorf("host and web port = %s, %d; want the loopback defaults", got.Config.Host, got.Config.Web.Port)
	}
}

func TestFlagsOverrideTheFileButInboxesFlagsAreRefusedWhenItListsInboxes(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	body := "host: 0.0.0.0\nweb:\n  port: 9100\ninboxes:\n  - name: Shop\n    port: 2600\n"
	if err := os.WriteFile(filepath.Join(dir, "mailnook.yaml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	got, out, code := run(t, "--web-port", "9200", "--storage", "mail")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got.Config.Host != "0.0.0.0" || got.Config.Web.Port != 9200 || got.Config.Inboxes[0].Name != "Shop" {
		t.Errorf("config = %+v, want the file with the flag's web port", got.Config)
	}
	if want := filepath.Join(dir, "mail"); got.Config.Storage.Path != want {
		t.Errorf("storage = %q, want %q", got.Config.Storage.Path, want)
	}

	for _, args := range [][]string{{"--inboxes=2"}, {"--smtp-port=3000"}} {
		_, out, code := run(t, args...)
		if code == 0 || !strings.Contains(out, "mailnook.yaml lists inboxes") {
			t.Errorf("%v: exit %d, output %q; want a refusal naming the file", args, code, out)
		}
	}
}

func TestAUserFileWithoutInboxesStillTakesTheInboxesFlag(t *testing.T) {
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "mailnook"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "mailnook", "mailnook.yaml"), []byte("host: 0.0.0.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var got cli.Settings
	var out bytes.Buffer
	code := cli.Run(t.Context(), []string{"--inboxes", "2", "--storage", "~/mail"}, &out, &out, func(_ context.Context, s cli.Settings) error {
		got = s
		return nil
	})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out.String())
	}
	if got.Config.Host != "0.0.0.0" || len(got.Config.Inboxes) != 2 {
		t.Errorf("config = %+v, want the file's host and two inboxes", got.Config)
	}
	if home, _ := os.UserHomeDir(); got.Config.Storage.Path != filepath.Join(home, "mail") {
		t.Errorf("storage = %q, want ~/mail expanded", got.Config.Storage.Path)
	}
}

func TestInitWritesTheTemplateOnce(t *testing.T) {
	t.Chdir(t.TempDir())
	_, out, code := run(t, "init")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	written, err := os.ReadFile("mailnook.yaml")
	if err != nil || !bytes.Equal(written, config.Template) {
		t.Fatalf("mailnook.yaml = %q, %v; want the template", written, err)
	}

	_, out, code = run(t, "init")
	if code == 0 || !strings.Contains(out, "already exists") {
		t.Errorf("second init: exit %d, output %q; want a refusal", code, out)
	}
}

func TestBadUsageExitsWithTwo(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"--inboxes=0"}, {"--nope"}, {"serve"}, {"--web-port=70000"}, {"--web-port=0"}, {"--theme=purple"}, {"--icons=emoji"},
		{"update", "--stable", "--preview"}, {"update", "--rollback", "v0.1.0"}, {"update", "v0.1.0", "v0.2.0"}, {"update", "--nope"}} {
		_, out, code := run(t, args...)
		if code != 2 || out == "" {
			t.Errorf("%v: exit %d, output %q; want exit 2 with a message", args, code, out)
		}
	}
}

func TestSMTPPortFlagProblemsNameTheFlag(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"--smtp-port=0"}, {"--inboxes=3", "--smtp-port=65534"}} {
		_, out, code := run(t, args...)
		if code != 2 || !strings.Contains(out, "--smtp-port") {
			t.Errorf("%v: exit %d, output %q; want exit 2 naming --smtp-port", args, code, out)
		}
	}
}

func TestVersionAndHelpPrintWithoutStarting(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"--help"}, {"help"}} {
		started := false
		var out bytes.Buffer
		code := cli.Run(t.Context(), args, &out, &out, func(context.Context, cli.Settings) error {
			started = true
			return nil
		})
		if code != 0 || started || out.Len() == 0 {
			t.Errorf("%v: exit %d, started %v, output %q", args, code, started, out.String())
		}
	}
}

func TestCheckPortsNamesTheBusyPortItsInboxAndAFix(t *testing.T) {
	var lc net.ListenConfig
	busy, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = busy.Close() })
	port := busy.Addr().(*net.TCPAddr).Port

	cfg := config.Default()
	cfg.Inboxes = []config.Inbox{{Name: "Shop", Port: port}}
	err = cli.CheckPorts(t.Context(), cfg)
	if err == nil {
		t.Fatal("CheckPorts succeeded on a busy port")
	}
	for _, want := range []string{strconv.Itoa(port), "inbox Shop", "--smtp-port"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q is missing %q", err, want)
		}
	}
}

func TestCheckPortsReportsOtherListenErrorsAsTheyAre(t *testing.T) {
	cfg := config.Default()
	cfg.Host = "999.1.1.1"
	cfg.Inboxes = config.Numbered(1, 2525)

	err := cli.CheckPorts(t.Context(), cfg)
	if err == nil || strings.Contains(err.Error(), "in use") || !strings.Contains(err.Error(), "999.1.1.1") {
		t.Errorf("CheckPorts on a bad host = %v, want an error naming the host and not claiming the port is in use", err)
	}
}

func TestThePickedThemeHoldsUntilTheThemeFlagNamesAnother(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "mailnook", "theme")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("nord\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{{nil, "nord"}, {[]string{"--theme=auto"}, "auto"}} {
		var got cli.Settings
		var out bytes.Buffer
		code := cli.Run(t.Context(), tc.args, &out, &out, func(_ context.Context, s cli.Settings) error {
			got = s
			return nil
		})
		if code != 0 || got.Theme != tc.want || got.ThemeFile != file {
			t.Errorf("args %v: exit %d, theme %q, file %q; want %q saved to %q", tc.args, code, got.Theme, got.ThemeFile, tc.want, file)
		}
	}
}
