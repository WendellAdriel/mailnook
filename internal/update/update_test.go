package update_test

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WendellAdriel/mailnook/internal/release"
	"github.com/WendellAdriel/mailnook/internal/update"
)

const asset = "mailnook_linux_amd64"

// github serves a release list with one binary per tag, and checksums.txt
// lines from sums, which tests change to break a release.
type github struct {
	*httptest.Server
	binaries map[string]string
	sums     map[string]string
}

func newGitHub(t *testing.T, tags map[string]bool, binaries map[string]string) *github {
	t.Helper()
	g := &github{binaries: binaries, sums: map[string]string{}}
	for tag, binary := range binaries {
		g.sums[tag] = fmt.Sprintf("%x", sha256.Sum256([]byte(binary)))
	}
	mux := http.NewServeMux()
	g.Server = httptest.NewServer(mux)
	t.Cleanup(g.Close)

	mux.HandleFunc("GET /releases", func(w http.ResponseWriter, _ *http.Request) {
		type file struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}
		var list []map[string]any
		for tag, prerelease := range tags {
			list = append(list, map[string]any{"tag_name": tag, "prerelease": prerelease, "assets": []file{
				{asset, g.URL + "/download/" + tag + "/" + asset},
				{"checksums.txt", g.URL + "/download/" + tag + "/checksums.txt"},
			}})
		}
		_ = json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("GET /download/{tag}/{file}", func(w http.ResponseWriter, r *http.Request) {
		tag := r.PathValue("tag")
		if r.PathValue("file") == "checksums.txt" {
			_, _ = fmt.Fprintf(w, "%s  %s\n", g.sums[tag], asset)
			return
		}
		_, _ = w.Write([]byte(g.binaries[tag]))
	})

	return g
}

func newUpdater(t *testing.T, g *github, installed string) *update.Updater {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "bin", "mailnook")
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(installed), 0o700); err != nil { //nolint:gosec // A test binary.
		t.Fatal(err)
	}

	return &update.Updater{Client: g.Client(), API: g.URL, Dir: filepath.Join(dir, "config"), Asset: asset, Target: target}
}

func installed(t *testing.T, u *update.Updater) string {
	t.Helper()
	data, err := os.ReadFile(u.Target)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func TestCheckFindsTheNewestReleaseOnTheStoredChannel(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.1.0": false, "v0.2.0": false, "v0.3.0-rc.1": true}, nil)
	u := newUpdater(t, g, "")

	tests := []struct{ channel, current, want string }{
		{update.Stable, "v0.1.0", "v0.2.0"},
		{update.Stable, "v0.2.0", ""},
		{update.Preview, "v0.2.0", "v0.3.0-rc.1"},
		{update.Preview, "v0.3.0-rc.1", ""},
	}
	for _, test := range tests {
		if err := u.SetChannel(test.channel); err != nil {
			t.Fatal(err)
		}
		got, err := u.Check(t.Context(), test.current)
		if err != nil || got != test.want {
			t.Errorf("Check(%s) on %s = %q, %v; want %q", test.current, test.channel, got, err, test.want)
		}
	}
	if _, err := u.Check(t.Context(), "dev"); !errors.Is(err, update.ErrDevelopmentBuild) {
		t.Errorf("Check(dev) = %v, want ErrDevelopmentBuild", err)
	}
}

func TestInstallReplacesTheBinaryAndRollbackRestoresIt(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.1.0": false, "v0.2.0": false}, map[string]string{"v0.1.0": "old", "v0.2.0": "new"})
	u := newUpdater(t, g, "old")
	releases, err := u.Releases(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	next, _ := update.Find(releases, "v0.2.0")

	backedUp, err := u.Install(t.Context(), next, "v0.1.0")
	if err != nil || !backedUp {
		t.Fatalf("Install = %v, %v; want a backup and no error", backedUp, err)
	}
	if got := installed(t, u); got != "new" {
		t.Errorf("after Install the binary is %q, want new", got)
	}

	version, err := u.Rollback(t.Context())
	if err != nil || version != "v0.1.0" {
		t.Fatalf("Rollback = %q, %v; want v0.1.0", version, err)
	}
	if got := installed(t, u); got != "old" {
		t.Errorf("after Rollback the binary is %q, want old", got)
	}
	if _, err := u.Rollback(t.Context()); !errors.Is(err, update.ErrNoBackup) {
		t.Errorf("a second Rollback = %v, want ErrNoBackup", err)
	}
}

func TestADownloadThatDoesNotMatchItsChecksumLeavesTheBinaryAlone(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.2.0": false}, map[string]string{"v0.2.0": "new"})
	g.sums["v0.2.0"] = fmt.Sprintf("%x", sha256.Sum256([]byte("something else")))
	u := newUpdater(t, g, "old")
	releases, err := u.Releases(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, err = u.Install(t.Context(), releases[0], "v0.1.0")
	if _, ok := errors.AsType[*update.ChecksumError](err); !ok {
		t.Fatalf("Install = %v, want a ChecksumError", err)
	}
	if got := installed(t, u); got != "old" {
		t.Errorf("the binary is %q after a failed update, want old", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(u.Target))
	if len(entries) != 1 {
		t.Errorf("the install folder holds %d files after a failed update, want only the binary", len(entries))
	}
}

func TestARollbackRefusesABackupThatChanged(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.1.0": false, "v0.2.0": false}, map[string]string{"v0.1.0": "old", "v0.2.0": "new"})
	u := newUpdater(t, g, "old")
	releases, _ := u.Releases(t.Context())
	next, _ := update.Find(releases, "v0.2.0")
	if _, err := u.Install(t.Context(), next, "v0.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(u.Backup("v0.1.0"), []byte("tampered"), 0o700); err != nil { //nolint:gosec // A test binary.
		t.Fatal(err)
	}

	if _, err := u.Rollback(t.Context()); err == nil {
		t.Fatal("Rollback restored a backup that doesn't match its checksums.txt")
	}
	if got := installed(t, u); got != "new" {
		t.Errorf("the binary is %q after a refused rollback, want new", got)
	}
}

func TestHomebrewInstallsPointToBrew(t *testing.T) {
	u := &update.Updater{Target: "/opt/homebrew/Cellar/mailnook/0.1.0/bin/mailnook"}
	if _, ok := errors.AsType[*update.HomebrewError](u.CheckWritable()); !ok {
		t.Errorf("CheckWritable = %v, want a HomebrewError", u.CheckWritable())
	}
}

func TestRunInstallsTheRequestedReleaseAndStoresTheChannel(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.1.0": false, "v0.2.0": false, "v0.3.0-rc.1": true},
		map[string]string{"v0.1.0": "one", "v0.2.0": "two", "v0.3.0-rc.1": "three"})
	u := newUpdater(t, g, "two")
	var out strings.Builder

	if err := u.Run(t.Context(), &out, "v0.2.0", update.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := u.Run(t.Context(), &out, "v0.2.0", update.Options{Version: "0.1.0"}); err != nil {
		t.Fatal(err)
	}
	if got := installed(t, u); got != "one" {
		t.Errorf("after asking for 0.1.0 the binary is %q, want one", got)
	}
	if err := u.Run(t.Context(), &out, "v0.1.0", update.Options{Channel: update.Preview}); err != nil {
		t.Fatal(err)
	}
	if got := installed(t, u); got != "three" || u.Channel() != update.Preview {
		t.Errorf("after --preview the binary is %q on %s, want three on preview", got, u.Channel())
	}

	want := "Mailnook v0.2.0 is up to date on the stable channel.\n" +
		"Updated Mailnook v0.2.0 → v0.1.0.\nRoll back with: mailnook update --rollback\n" +
		"Updated Mailnook v0.1.0 → v0.3.0-rc.1.\nRoll back with: mailnook update --rollback\n"
	if out.String() != want {
		t.Errorf("Run printed:\n%s\nwant:\n%s", out.String(), want)
	}
	if err := u.Run(t.Context(), &out, "v0.3.0-rc.1", update.Options{Version: "v9.9.9"}); err == nil {
		t.Error("Run installed a release that doesn't exist")
	}
}

func TestCheckDailyAsksGitHubOnceADay(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.2.0": false}, nil)
	u := newUpdater(t, g, "")
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

	if got, err := u.CheckDaily(t.Context(), "v0.1.0", now); err != nil || got != "v0.2.0" {
		t.Fatalf("the first CheckDaily = %q, %v; want v0.2.0", got, err)
	}
	g.Close()
	if got, err := u.CheckDaily(t.Context(), "v0.1.0", now.Add(23*time.Hour)); err != nil || got != "v0.2.0" {
		t.Errorf("a check within a day = %q, %v; want the cached v0.2.0 without asking GitHub", got, err)
	}
	if got, _ := u.CheckDaily(t.Context(), "v0.2.0", now.Add(time.Hour)); got != "" {
		t.Errorf("after updating to v0.2.0 the cached check offers %q, want nothing", got)
	}
	if _, err := u.CheckDaily(t.Context(), "v0.1.0", now.Add(25*time.Hour)); err == nil {
		t.Error("a check a day later didn't ask GitHub again")
	}
}

func TestNewNotesShowOnceAfterAnUpdate(t *testing.T) {
	u := &update.Updater{Dir: t.TempDir()}
	if notes := u.NewNotes(release.Next); notes != "" {
		t.Errorf("a fresh install shows notes %q, want none", notes)
	}
	if err := os.WriteFile(filepath.Join(u.Dir, "seen-version"), []byte("v0.0.9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if notes := u.NewNotes(release.Next); notes == "" {
		t.Errorf("the first start of %s after an update shows no notes", release.Next)
	}
	if notes := u.NewNotes(release.Next); notes != "" {
		t.Error("the notes show again on the next start")
	}
	if notes := u.NewNotes("dev"); notes != "" {
		t.Error("a development build shows notes")
	}
}

func TestRollbackUndoesTheLastUpdateAndKeepsOneBackup(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.1.0": false, "v0.3.0": false}, map[string]string{"v0.1.0": "one", "v0.3.0": "three"})
	u := newUpdater(t, g, "three")
	var out strings.Builder

	if err := u.Run(t.Context(), &out, "v0.3.0", update.Options{Version: "v0.1.0"}); err != nil {
		t.Fatal(err)
	}
	if err := u.Run(t.Context(), &out, "v0.1.0", update.Options{}); err != nil {
		t.Fatal(err)
	}
	if backups := u.Backups(); len(backups) != 1 || backups[0] != "v0.1.0" {
		t.Fatalf("after two updates the backups are %v, want only v0.1.0", backups)
	}
	if version, err := u.Rollback(t.Context()); err != nil || version != "v0.1.0" || installed(t, u) != "one" {
		t.Errorf("Rollback = %q, %v with %q installed; want v0.1.0 with one", version, err, installed(t, u))
	}
}

func TestRunWithoutAVersionNeverDowngrades(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.1.0": false, "v0.2.0-rc.1": true}, map[string]string{"v0.1.0": "one", "v0.2.0-rc.1": "two"})
	u := newUpdater(t, g, "two")
	var out strings.Builder

	if err := u.Run(t.Context(), &out, "v0.2.0-rc.1", update.Options{}); err != nil {
		t.Fatal(err)
	}
	if got := installed(t, u); got != "two" || out.String() != "Mailnook v0.2.0-rc.1 is up to date on the stable channel.\n" {
		t.Errorf("Run on a newer preview installed %q and printed %q", got, out.String())
	}
}

func TestCheckDailyAsksAgainAfterAClockSkewOrChannelChange(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.2.0": false, "v0.3.0-rc.1": true}, nil)
	u := newUpdater(t, g, "")
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

	if got, _ := u.CheckDaily(t.Context(), "v0.2.0", now.Add(48*time.Hour)); got != "" {
		t.Fatalf("CheckDaily = %q, want nothing on stable", got)
	}
	if got, err := u.CheckDaily(t.Context(), "v0.2.0", now); err != nil || got != "" {
		t.Errorf("after the clock moved back CheckDaily = %q, %v", got, err)
	}
	if err := u.SetChannel(update.Preview); err != nil {
		t.Fatal(err)
	}
	if got, err := u.CheckDaily(t.Context(), "v0.2.0", now.Add(time.Minute)); err != nil || got != "v0.3.0-rc.1" {
		t.Errorf("after switching to preview CheckDaily = %q, %v; want v0.3.0-rc.1", got, err)
	}
}

func TestCheckDailyStillAnswersWhenItCannotCache(t *testing.T) {
	g := newGitHub(t, map[string]bool{"v0.2.0": false}, nil)
	u := newUpdater(t, g, "")
	if err := os.WriteFile(u.Dir, nil, 0o600); err != nil { // A file where the folder should be.
		t.Fatal(err)
	}
	if got, err := u.CheckDaily(t.Context(), "v0.1.0", time.Now()); err != nil || got != "v0.2.0" {
		t.Errorf("CheckDaily = %q, %v; want v0.2.0 and no error", got, err)
	}
}
