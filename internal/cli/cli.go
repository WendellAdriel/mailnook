// Package cli parses Mailnook's command line, merges it with mailnook.yaml,
// and runs the command it names.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/tui"
	"github.com/WendellAdriel/mailnook/internal/update"
	"github.com/WendellAdriel/mailnook/internal/version"
)

// Settings is what Mailnook starts with once the flags and file are merged.
type Settings struct {
	Config config.Config
	// Plain prints one line per event instead of the terminal UI.
	Plain bool
	// JSON prints one JSON object per event. It implies Plain.
	JSON bool
	// Open opens the web UI in the browser at start.
	Open  bool
	Theme string
	// ThemeFile is where the theme picker saves its choice, or "" when
	// there's no config directory to save it in.
	ThemeFile string
	Icons     string
}

// Start runs Mailnook with the merged settings until ctx is done.
type Start func(ctx context.Context, settings Settings) error

// usageError is a mistake on the command line, which exits with 2.
type usageError struct{ err error }

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

func usagef(format string, args ...any) error {
	return &usageError{fmt.Errorf(format, args...)}
}

const usage = `Mailnook, a local mail inbox for development and tests.

Usage:
  mailnook [flags]      Start the inboxes, the web UI and the terminal UI
  mailnook init         Write a commented mailnook.yaml in this folder
  mailnook update       Install the newest release (see mailnook update --help)
  mailnook help         Show this help

Flags:
  --inboxes N           Start N inboxes on consecutive SMTP ports (default 1)
  --smtp-port PORT      The first inbox's SMTP port (default 2525)
  --web-port PORT       The web UI and JSON API port (default 9025)
  --host ADDRESS        The address to listen on (default 127.0.0.1)
  --config FILE         The config file (default ./mailnook.yaml, then
                        ~/.config/mailnook/mailnook.yaml)
  --storage FOLDER      Keep mail in FOLDER across restarts (default: memory)
  --max-messages N      Messages each inbox keeps (default 500)
  --no-tui              Print one line per event instead of the terminal UI
  --json                Print one JSON line per event
  --open                Open the web UI in the browser
  --theme NAME          The terminal UI theme (default auto)
  --icons SET           nerd or plain (default nerd)
  --version             Print the version

Docs: https://mailnook.wendelladriel.com
`

// Run runs the command line args and returns the process exit code: 0 on
// success, 1 when Mailnook fails, and 2 for a usage mistake.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, start Start) int {
	err := run(ctx, args, stdout, start)
	_, usage := errors.AsType[*usageError](err)
	switch {
	case err == nil:
		return 0
	case usage:
		// A failed write to stderr has nowhere else to go.
		_, _ = fmt.Fprintf(stderr, "mailnook: %v\nRun mailnook --help for usage.\n", err)
		return 2
	default:
		_, _ = fmt.Fprintf(stderr, "mailnook: %v\n", err)
		return 1
	}
}

func run(ctx context.Context, args []string, stdout io.Writer, start Start) error {
	if len(args) > 0 {
		switch args[0] {
		case "init":
			return initFile(stdout, args[1:])
		case "update":
			return runUpdate(ctx, stdout, args[1:])
		case "help":
			_, err := io.WriteString(stdout, usage)
			return err
		}
	}

	f, err := parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		_, err := io.WriteString(stdout, usage)
		return err
	case err != nil:
		return err
	case f.version:
		_, err := fmt.Fprintln(stdout, "Mailnook", version.Current())
		return err
	}

	settings, err := f.settings()
	if err != nil {
		return err
	}

	return start(ctx, settings)
}

func initFile(stdout io.Writer, args []string) error {
	if len(args) > 0 {
		return usagef("init takes no arguments")
	}
	file, err := os.OpenFile(config.FileName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // The team commits this file, so others may read it.
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists here: edit it, or delete it to start over", config.FileName)
	}
	if err != nil {
		return fmt.Errorf("writing %s: %w", config.FileName, err)
	}
	if _, err := file.Write(config.Template); err != nil {
		_ = file.Close()
		return fmt.Errorf("writing %s: %w", config.FileName, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", config.FileName, err)
	}

	_, err = fmt.Fprintf(stdout, "Wrote %s. Edit its inboxes, then run mailnook.\n", config.FileName)
	return err
}

const updateUsage = `Install a Mailnook release over this binary.

Usage:
  mailnook update [flags] [VERSION]

Without VERSION it installs the newest release on the update channel. The
replaced binary is kept, so --rollback can bring it back.

Flags:
  --stable      Update from stable releases, now and later (the default)
  --preview     Update from previews too, now and later
  --rollback    Go back to the binary the last update replaced
`

func runUpdate(ctx context.Context, stdout io.Writer, args []string) error {
	var opts update.Options
	var stable, preview bool
	set := flag.NewFlagSet("update", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.BoolVar(&stable, "stable", false, "")
	set.BoolVar(&preview, "preview", false, "")
	set.BoolVar(&opts.Rollback, "rollback", false, "")
	err := set.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		_, err := io.WriteString(stdout, updateUsage)
		return err
	case err != nil:
		return usagef("%w", err)
	case set.NArg() > 1:
		return usagef("update takes one version at most")
	case stable && preview:
		return usagef("choose --stable or --preview, not both")
	case opts.Rollback && set.NArg() > 0:
		return usagef("--rollback restores the last binary, so it takes no version")
	}
	opts.Version = set.Arg(0)
	if stable {
		opts.Channel = update.Stable
	}
	if preview {
		opts.Channel = update.Preview
	}

	updater, err := update.New()
	if err != nil {
		return err
	}

	return updater.Run(ctx, stdout, version.Current(), opts)
}

type flags struct {
	inboxes, smtpPort, webPort, maxMessages int
	host, configFile, storage, theme, icons string
	noTUI, json, open, version              bool
	set                                     map[string]bool
}

func parse(args []string) (flags, error) {
	var f flags
	set := flag.NewFlagSet("mailnook", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.IntVar(&f.inboxes, "inboxes", 1, "")
	set.IntVar(&f.smtpPort, "smtp-port", config.DefaultSMTPPort, "")
	set.IntVar(&f.webPort, "web-port", config.DefaultWebPort, "")
	set.IntVar(&f.maxMessages, "max-messages", config.DefaultMaxMessages, "")
	set.StringVar(&f.host, "host", config.DefaultHost, "")
	set.StringVar(&f.configFile, "config", "", "")
	set.StringVar(&f.storage, "storage", "", "")
	set.StringVar(&f.theme, "theme", "auto", "")
	set.StringVar(&f.icons, "icons", "nerd", "")
	set.BoolVar(&f.noTUI, "no-tui", false, "")
	set.BoolVar(&f.json, "json", false, "")
	set.BoolVar(&f.open, "open", false, "")
	set.BoolVar(&f.version, "version", false, "")

	if err := set.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return f, err
		}
		return f, usagef("%w", err)
	}
	if set.NArg() > 0 {
		return f, usagef("unknown command %q", set.Arg(0))
	}
	if f.inboxes < 1 || f.inboxes > 100 {
		return f, usagef("--inboxes must be 1 to 100")
	}
	if last := f.smtpPort + f.inboxes - 1; f.smtpPort < 1 || last > 65535 {
		return f, usagef("--smtp-port %d leaves no room for %d inboxes: use 1 to %d", f.smtpPort, f.inboxes, 65536-f.inboxes)
	}
	if !slices.Contains(tui.Themes(), f.theme) {
		return f, usagef("--theme %q isn't a theme: use %s", f.theme, strings.Join(tui.Themes(), ", "))
	}
	if !slices.Contains(tui.IconSets(), f.icons) {
		return f, usagef("--icons %q isn't an icon set: use %s", f.icons, strings.Join(tui.IconSets(), " or "))
	}
	if f.maxMessages < 1 {
		return f, usagef("--max-messages must be 1 or more")
	}
	f.set = map[string]bool{}
	set.Visit(func(fl *flag.Flag) { f.set[fl.Name] = true })

	return f, nil
}

// settings merges the flags over mailnook.yaml, or over the defaults when
// there's no file.
func (f flags) settings() (Settings, error) {
	path, err := config.Find(f.configFile)
	if err != nil {
		return Settings{}, err
	}
	cfg := config.Default()
	if path != "" {
		if cfg, err = config.Load(path); err != nil {
			return Settings{}, err
		}
	}

	if len(cfg.Inboxes) > 0 {
		for _, name := range []string{"inboxes", "smtp-port"} {
			if f.set[name] {
				return Settings{}, usagef("%s lists inboxes, so --%s doesn't apply: change the inboxes in the file instead", path, name)
			}
		}
	} else {
		cfg.Inboxes = config.Numbered(f.inboxes, f.smtpPort)
	}
	if f.set["host"] {
		cfg.Host = f.host
	}
	if f.set["web-port"] {
		cfg.Web.Port = f.webPort
	}
	if f.set["storage"] {
		wd, err := os.Getwd()
		if err != nil {
			return Settings{}, fmt.Errorf("resolving --storage %s: %w", f.storage, err)
		}
		cfg.Storage.Path = config.ResolvePath(f.storage, wd)
	}
	if f.set["max-messages"] {
		cfg.Storage.MaxMessages = f.maxMessages
		for i := range cfg.Inboxes {
			cfg.Inboxes[i].MaxMessages = f.maxMessages
		}
	}
	if err := cfg.Check(); err != nil {
		return Settings{}, &usageError{err}
	}

	// The picker's choice holds until --theme names another.
	theme, themeFile := f.theme, ""
	if dir, err := os.UserConfigDir(); err == nil {
		themeFile = filepath.Join(dir, "mailnook", "theme")
		if saved := tui.SavedTheme(themeFile); saved != "" && !f.set["theme"] {
			theme = saved
		}
	}

	return Settings{
		Config:    cfg,
		Plain:     f.noTUI || f.json,
		JSON:      f.json,
		Open:      f.open,
		Theme:     theme,
		ThemeFile: themeFile,
		Icons:     f.icons,
	}, nil
}
