# Command line

- [Commands](#commands)
- [Flags](#flags)
- [Flags and mailnook.yaml](#flags-and-mailnook-yaml)
- [Output without a terminal](#output-without-a-terminal)
- [Exit codes](#exit-codes)

## Commands

| Command | What it does |
| --- | --- |
| `mailnook` | Starts the inboxes, the web inbox and the terminal UI |
| `mailnook init` | Writes a commented `mailnook.yaml` in the current folder |
| `mailnook update` | Installs the newest release. See [Updating](/guide/updating) |
| `mailnook help` | Prints the usage |

Quit Mailnook with `q` in the terminal UI, or `Ctrl+C`. Both stop every listener and let sessions in progress finish for up to five seconds.

## Flags

| Flag | Default | What it does |
| --- | --- | --- |
| `--inboxes N` | `1` | Starts N inboxes on consecutive SMTP ports, named Inbox 1 to Inbox N |
| `--smtp-port PORT` | `2525` | The first inbox's SMTP port |
| `--web-port PORT` | `9025` | The web inbox and JSON API port |
| `--host ADDRESS` | `127.0.0.1` | The address every listener binds to |
| `--config FILE` | see below | The config file to read |
| `--storage FOLDER` | none | Keeps mail in a SQLite file in FOLDER across restarts |
| `--max-messages N` | `500` | The most messages each inbox keeps. The oldest go first |
| `--no-tui` | off | Prints one line per event instead of the terminal UI |
| `--json` | off | Prints one JSON object per event |
| `--open` | off | Opens the web inbox in the browser at start |
| `--theme NAME` | `auto` | The terminal UI theme, over the one picked with `t` |
| `--icons SET` | `nerd` | `nerd` for Nerd Font icons, or `plain` |
| `--version` | | Prints the version |

Without `--config`, Mailnook reads `./mailnook.yaml`, then `~/.config/mailnook/mailnook.yaml`. With neither, it uses the defaults above.

When a port is already in use, Mailnook fails at start and names the port, the inbox that wanted it, and a fix to try. It never picks another port on its own, since your app would keep sending to the old one:

```text
mailnook: port 2525 for inbox Inbox 1 is already in use: stop the program using it, or pick another port with --smtp-port
```

## Flags and mailnook.yaml

Flags override the file. `--host`, `--web-port`, `--storage` and `--max-messages` replace the matching setting, and `--max-messages` applies to every inbox.

`--inboxes` and `--smtp-port` are refused when the file lists inboxes, because the file already names each inbox and its port. Change the inboxes in the file instead.

## Output without a terminal

Mailnook prints one line per event instead of drawing the terminal UI when any of these hold:

- Standard output is not a terminal, such as when it is piped or redirected.
- The `CI` environment variable is set to anything but `false` or `0`.
- You pass `--no-tui` or `--json`.

Each line names the time, the inbox, the result, the sender and recipients, the subject and the size:

```text
02:43:39  Inbox 1      received  hello@example.com → ana@example.com  "Order #3"  657 B
```

With `--json`, each event is a JSON object on its own line, which suits log collectors in CI.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Mailnook stopped normally |
| `1` | Mailnook failed, such as on a busy port or an invalid `mailnook.yaml` |
| `2` | A usage mistake, such as an unknown flag or `--inboxes` with a file that lists inboxes |
