// Package update finds Mailnook's releases on GitHub and replaces the running
// binary with one, after checking it against the release's checksums.txt. It
// keeps the replaced binary to roll back to, and remembers the update channel.
package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/WendellAdriel/mailnook/internal/release"
)

// The channels: stable takes full releases only, preview also takes GitHub
// pre-releases.
const (
	Stable  = "stable"
	Preview = "preview"
)

const (
	checksumsFile = "checksums.txt"
	maxBinarySize = 128 << 20
)

// ErrNoBackup is a rollback with no backup to restore.
var ErrNoBackup = errors.New("there is no backup to roll back to: Mailnook keeps one each time mailnook update replaces it")

// ErrDevelopmentBuild is an update of a binary that isn't a release.
var ErrDevelopmentBuild = errors.New("this is a development build, so the terminal UI doesn't update it: run mailnook update")

// Updater finds, downloads and installs Mailnook's releases.
type Updater struct {
	Client *http.Client
	// API is the repository's GitHub API.
	API string
	// Dir keeps the channel file, the last check time and the backups.
	Dir string
	// Asset is this platform's binary in a release.
	Asset string
	// Target is the binary an update replaces.
	Target string
}

// New returns an Updater for the running binary on this platform.
func New() (*Updater, error) {
	asset, err := release.AssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	target, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return nil, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}

	return &Updater{
		Client: &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return errors.New("an update redirect must use HTTPS")
			}
			if len(via) >= 10 {
				return errors.New("too many update redirects")
			}
			return nil
		}},
		API:    "https://api.github.com/repos/" + release.Repository,
		Dir:    filepath.Join(config, "mailnook"),
		Asset:  asset,
		Target: target,
	}, nil
}

// Release is a published release with its files by name.
type Release struct {
	Tag        string
	Prerelease bool
	Files      map[string]string
}

// Releases lists the published releases, newest first. Drafts are left out.
func (u *Updater) Releases(ctx context.Context) ([]Release, error) {
	body, err := u.get(ctx, u.API+"/releases?per_page=100", 4<<20)
	if err != nil {
		return nil, fmt.Errorf("listing Mailnook's releases: %w", err)
	}
	var listed []struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		return nil, fmt.Errorf("reading Mailnook's releases: %w", err)
	}
	var releases []Release
	for _, r := range listed {
		if r.Draft || !release.ValidVersion(r.Tag) {
			continue
		}
		files := map[string]string{}
		for _, a := range r.Assets {
			files[a.Name] = a.URL
		}
		releases = append(releases, Release{Tag: r.Tag, Prerelease: r.Prerelease || release.Prerelease(r.Tag), Files: files})
	}
	slices.SortFunc(releases, func(a, b Release) int { return release.Compare(b.Tag, a.Tag) })

	return releases, nil
}

// Latest is the newest release on a channel.
func Latest(releases []Release, channel string) (Release, bool) {
	for _, r := range releases {
		if channel == Preview || !r.Prerelease {
			return r, true
		}
	}

	return Release{}, false
}

// Find is the release with a tag.
func Find(releases []Release, tag string) (Release, bool) {
	i := slices.IndexFunc(releases, func(r Release) bool { return r.Tag == tag })
	if i < 0 {
		return Release{}, false
	}

	return releases[i], true
}

// Check returns the newest release on the stored channel when it's newer than
// current, or "" when current is up to date.
func (u *Updater) Check(ctx context.Context, current string) (string, error) {
	if !release.ValidVersion(current) {
		return "", ErrDevelopmentBuild
	}
	releases, err := u.Releases(ctx)
	if err != nil {
		return "", err
	}
	latest, ok := Latest(releases, u.Channel())
	if !ok || release.Compare(latest.Tag, current) <= 0 {
		return "", nil
	}

	return latest.Tag, nil
}

// Install replaces the target with r's binary once it matches checksums.txt,
// copying the target to a backup of current first. Only that backup is kept,
// so --rollback undoes the last update. It reports whether the backup was
// written: an update goes on without one.
func (u *Updater) Install(ctx context.Context, r Release, current string) (backedUp bool, err error) {
	if err := u.CheckWritable(); err != nil {
		return false, err
	}
	staged, err := u.download(ctx, r)
	if err != nil {
		return false, err
	}
	defer func() { _ = os.Remove(staged) }()

	if release.ValidVersion(current) {
		backedUp = copyFile(u.Target, u.Backup(current)) == nil
	}
	if err := u.replace(staged); err != nil {
		return backedUp, err
	}
	for _, version := range u.Backups() {
		if !backedUp || version != current {
			_ = os.Remove(u.Backup(version))
		}
	}

	return backedUp, nil
}

// Rollback puts the backup the last update made in place of the target, once
// its release's checksums.txt confirms it, and returns its version. The
// backup is used up.
func (u *Updater) Rollback(ctx context.Context) (string, error) {
	backups := u.Backups()
	if len(backups) == 0 {
		return "", ErrNoBackup
	}
	if err := u.CheckWritable(); err != nil {
		return "", err
	}
	version := backups[len(backups)-1]
	releases, err := u.Releases(ctx)
	if err != nil {
		return version, err
	}
	r, ok := Find(releases, version)
	if !ok {
		return version, fmt.Errorf("%s is no longer on GitHub, so its backup can't be checked", version)
	}
	backup := u.Backup(version)
	data, err := os.ReadFile(backup) //nolint:gosec // Mailnook's own backup.
	if err != nil {
		return version, err
	}
	if err := u.verify(ctx, r, sha256.Sum256(data)); err != nil {
		return version, err
	}
	staged, err := u.stage(bytes.NewReader(data))
	if err != nil {
		return version, err
	}
	defer func() { _ = os.Remove(staged) }() //nolint:gosec // A temporary file Mailnook created next to itself.
	if err := u.replace(staged); err != nil {
		return version, err
	}
	// The rollback is done; a backup left behind is only wasted space.
	_ = os.Remove(backup)

	return version, nil
}

// Backup is where the binary of version goes before an update replaces it.
func (u *Updater) Backup(version string) string {
	return filepath.Join(u.Dir, "backups", version)
}

// Backups lists the versions with a backup, oldest first.
func (u *Updater) Backups() []string {
	entries, _ := os.ReadDir(filepath.Join(u.Dir, "backups"))
	var versions []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && release.ValidVersion(entry.Name()) {
			versions = append(versions, entry.Name())
		}
	}
	slices.SortFunc(versions, release.Compare)

	return versions
}

// Channel is the channel the last --stable or --preview stored, or stable.
func (u *Updater) Channel() string {
	data, _ := os.ReadFile(filepath.Join(u.Dir, "update-channel")) //nolint:gosec // Mailnook's own settings.
	if strings.TrimSpace(string(data)) == Preview {
		return Preview
	}

	return Stable
}

// SetChannel stores the channel for later updates.
func (u *Updater) SetChannel(channel string) error {
	if err := os.MkdirAll(u.Dir, 0o750); err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(u.Dir, "update-channel"), []byte(channel+"\n"), 0o600)
}

// HomebrewError is a binary Homebrew installed, which brew upgrades.
type HomebrewError struct{ Path string }

func (e *HomebrewError) Error() string {
	return "Homebrew installed " + e.Path + ", so update it with: brew upgrade mailnook"
}

// CheckWritable fails before any download when Homebrew owns the target, or
// its folder can't take the new binary.
func (u *Updater) CheckWritable() error {
	if strings.Contains(filepath.ToSlash(u.Target), "/Cellar/") {
		return &HomebrewError{Path: u.Target}
	}
	probe, err := os.CreateTemp(filepath.Dir(u.Target), ".mailnook-write-*")
	if err != nil {
		return fmt.Errorf("can't write to %s, so the update can't replace Mailnook there: %w", filepath.Dir(u.Target), err)
	}
	_ = probe.Close()

	return os.Remove(probe.Name())
}

// download stages r's binary next to the target and checks it against the
// release's checksums.txt.
func (u *Updater) download(ctx context.Context, r Release) (string, error) {
	url, ok := r.Files[u.Asset]
	if !ok {
		return "", fmt.Errorf("release %s has no %s", r.Tag, u.Asset)
	}
	resp, err := u.request(ctx, url)
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", u.Asset, err)
	}
	defer func() { _ = resp.Body.Close() }()

	hash := sha256.New()
	staged, err := u.stage(io.TeeReader(io.LimitReader(resp.Body, maxBinarySize+1), hash))
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", u.Asset, err)
	}
	if info, err := os.Stat(staged); err != nil || info.Size() == 0 || info.Size() > maxBinarySize {
		_ = os.Remove(staged)
		return "", fmt.Errorf("%s is empty or larger than 128 MiB", u.Asset)
	}
	if err := u.verify(ctx, r, [sha256.Size]byte(hash.Sum(nil))); err != nil {
		_ = os.Remove(staged)
		return "", err
	}

	return staged, nil
}

// stage writes r to a file next to the target, where it can be renamed over it.
func (u *Updater) stage(r io.Reader) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(u.Target), ".mailnook-update-*")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(file, r)
	if syncErr := file.Sync(); err == nil {
		err = syncErr
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}

	return file.Name(), nil
}

// ChecksumError is a file whose SHA-256 differs from its release's checksums.txt.
type ChecksumError struct{ Tag, Want, Got string }

func (e *ChecksumError) Error() string {
	return fmt.Sprintf("the %s download doesn't match its checksums.txt (expected %s, got %s), so Mailnook was left unchanged", e.Tag, e.Want, e.Got)
}

func (u *Updater) verify(ctx context.Context, r Release, sum [sha256.Size]byte) error {
	url, ok := r.Files[checksumsFile]
	if !ok {
		return fmt.Errorf("release %s has no %s", r.Tag, checksumsFile)
	}
	body, err := u.get(ctx, url, 64<<10)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", checksumsFile, err)
	}
	want := ""
	scanner := bufio.NewScanner(bytes.NewReader(body))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || fields[1] != u.Asset {
			continue
		}
		if decoded, err := hex.DecodeString(fields[0]); err != nil || len(decoded) != sha256.Size || want != "" {
			return fmt.Errorf("%s of %s has an invalid or repeated line for %s", checksumsFile, r.Tag, u.Asset)
		}
		want = strings.ToLower(fields[0])
	}
	if want == "" {
		return fmt.Errorf("%s of %s has no line for %s", checksumsFile, r.Tag, u.Asset)
	}
	if got := hex.EncodeToString(sum[:]); got != want {
		return &ChecksumError{Tag: r.Tag, Want: want, Got: got}
	}

	return nil
}

// replace renames staged over the target with the target's mode. Windows
// can't replace a running executable, but it can rename one out of the way.
// staged is always a temporary file stage created next to the target.
func (u *Updater) replace(staged string) error {
	mode := os.FileMode(0o755)
	if info, err := os.Stat(u.Target); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.Chmod(staged, mode); err != nil { //nolint:gosec // See replace.
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Rename(staged, u.Target) //nolint:gosec // See replace.
	}
	old := u.Target + ".old"
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("another Mailnook may still be running from %s, so close it and try again: %w", old, err)
	}
	if err := os.Rename(u.Target, old); err != nil {
		return err
	}
	if err := os.Rename(staged, u.Target); err != nil { //nolint:gosec // See replace.
		return errors.Join(err, os.Rename(old, u.Target))
	}

	return nil
}

func (u *Updater) request(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mailnook-updater")
	resp, err := u.Client.Do(req) //nolint:gosec // GitHub's API and the URLs it lists.
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GitHub answered HTTP %d; check your connection or GitHub's rate limit", resp.StatusCode)
	}

	return resp, nil
}

func (u *Updater) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	resp, err := u.request(ctx, url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("GitHub's answer is larger than expected")
	}

	return body, nil
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from) //nolint:gosec // Mailnook's own binary.
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}

	return os.WriteFile(to, data, 0o700) //nolint:gosec // An executable copy of Mailnook.
}

// Options are what mailnook update was asked to do.
type Options struct {
	// Version installs this release instead of the newest one.
	Version string
	// Channel, when set, is stored for this and later updates.
	Channel  string
	Rollback bool
}

// Run is mailnook update: it rolls back, or installs the requested or newest
// release over current, and reports what it did to w.
func (u *Updater) Run(ctx context.Context, w io.Writer, current string, opts Options) error {
	if opts.Channel != "" {
		if err := u.SetChannel(opts.Channel); err != nil {
			return err
		}
	}
	if opts.Rollback {
		version, err := u.Rollback(ctx)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(w, "Rolled back to Mailnook %s.\n", version)
		return err
	}

	releases, err := u.Releases(ctx)
	if err != nil {
		return err
	}
	channel := u.Channel()
	next, ok := Latest(releases, channel)
	if opts.Version != "" {
		if !strings.HasPrefix(opts.Version, "v") {
			opts.Version = "v" + opts.Version
		}
		next, ok = Find(releases, opts.Version)
		if !ok {
			return fmt.Errorf("%s isn't a Mailnook release: see https://github.com/%s/releases", opts.Version, release.Repository)
		}
	}
	if !ok {
		return fmt.Errorf("there is no %s release yet", channel)
	}
	switch {
	case next.Tag == current && opts.Version != "":
		_, err := fmt.Fprintf(w, "Mailnook %s is already installed.\n", current)
		return err
	case opts.Version == "" && release.ValidVersion(current) && release.Compare(next.Tag, current) <= 0:
		// Only an explicit version goes back to an older release.
		_, err := fmt.Fprintf(w, "Mailnook %s is up to date on the %s channel.\n", current, channel)
		return err
	}

	backedUp, err := u.Install(ctx, next, current)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Updated Mailnook %s → %s.\n", current, next.Tag); err != nil {
		return err
	}
	if !backedUp {
		_, err = fmt.Fprintln(w, "This was a development build, so there is no backup to roll back to.")
		return err
	}
	_, err = fmt.Fprintln(w, "Roll back with: mailnook update --rollback")
	return err
}

// Update installs the newest release on the stored channel over current and
// returns its tag, or "" when current is the newest.
func (u *Updater) Update(ctx context.Context, current string) (string, error) {
	if !release.ValidVersion(current) {
		return "", ErrDevelopmentBuild
	}
	releases, err := u.Releases(ctx)
	if err != nil {
		return "", err
	}
	next, ok := Latest(releases, u.Channel())
	if !ok || release.Compare(next.Tag, current) <= 0 {
		return "", nil
	}
	if _, err := u.Install(ctx, next, current); err != nil {
		return "", err
	}

	return next.Tag, nil
}

// checkEvery is how often the terminal UI asks GitHub for a new release.
const checkEvery = 24 * time.Hour

type lastCheck struct {
	At      time.Time `json:"at"`
	Channel string    `json:"channel"`
	Latest  string    `json:"latest"`
}

// CheckDaily is Check, asking GitHub at most once a day: in between it
// answers with what the last check on the same channel found. A check stamped
// in the future, after the clock moved back, counts as stale.
func (u *Updater) CheckDaily(ctx context.Context, current string, now time.Time) (string, error) {
	path := filepath.Join(u.Dir, "last-check.json")
	channel := u.Channel()
	var last lastCheck
	data, err := os.ReadFile(path) //nolint:gosec // Mailnook's own settings.
	fresh := err == nil && json.Unmarshal(data, &last) == nil && last.Channel == channel &&
		!now.Before(last.At) && now.Sub(last.At) < checkEvery
	if fresh {
		if release.ValidVersion(current) && release.ValidVersion(last.Latest) && release.Compare(last.Latest, current) > 0 {
			return last.Latest, nil
		}
		return "", nil
	}

	latest, err := u.Check(ctx, current)
	if err != nil {
		return "", err
	}
	// A cache that can't be written only means asking again next time.
	if data, err := json.Marshal(lastCheck{At: now, Channel: channel, Latest: latest}); err == nil && os.MkdirAll(u.Dir, 0o750) == nil {
		_ = os.WriteFile(path, data, 0o600)
	}

	return latest, nil
}

// NewNotes returns current's release notes the first time a release runs
// after an update, and "" otherwise. A fresh install shows none.
func (u *Updater) NewNotes(current string) string {
	if !release.ValidVersion(current) {
		return ""
	}
	path := filepath.Join(u.Dir, "seen-version")
	data, _ := os.ReadFile(path) //nolint:gosec // Mailnook's own settings.
	seen := strings.TrimSpace(string(data))
	if seen == current {
		return ""
	}
	if os.MkdirAll(u.Dir, 0o750) != nil || os.WriteFile(path, []byte(current+"\n"), 0o600) != nil {
		// Notes that can't be marked seen would show on every start.
		return ""
	}
	if !release.ValidVersion(seen) || release.Compare(current, seen) < 0 {
		return ""
	}
	notes, _ := release.Notes(current)

	return notes
}
