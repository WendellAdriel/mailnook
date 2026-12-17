# Terminal UI

- [Introduction](#introduction)
- [Keys](#keys)
- [Themes and icons](#themes-and-icons)
- [Updates](#updates)

## Introduction

When `mailnook` runs in a terminal, it draws a live view of every inbox. The header shows the version, the web inbox's address and a tab per inbox with its port and unread count.

The **Dashboard** tab has the same counts as the web dashboard and a log of every SMTP session across inboxes: time, inbox, sender, recipients, subject, size and result. Each inbox tab lists its messages, and **Enter** opens one to read its sender, recipients, date and text body.

Without a terminal, in CI, or with `--no-tui`, Mailnook prints the same events as plain lines instead. See [Output without a terminal](/guide/cli#output-without-a-terminal).

## Keys

| Key | Action |
| --- | --- |
| `Tab`, `Shift+Tab` | Next or previous tab |
| `1` to `9`, `0` | An inbox, or the dashboard |
| `j`, `k`, `↓`, `↑` | Move in the list, or scroll a message |
| `Enter` | Read the message |
| `Esc` | Back to the list, or clear the filter |
| `/` | Filter by sender, recipients and subject |
| `o` | Open the message in the browser |
| `w` | Open the web inbox |
| `d` | Delete the message |
| `c` | Clear the inbox, after you confirm with `y` |
| `u` | Install the update the header offers |
| `?` | Show the keys |
| `q`, `Ctrl+C` | Quit and stop every inbox |

## Themes and icons

`--theme` picks the colors. The default, `auto`, follows your terminal's background. The other themes are:

`dark`, `light`, `ayu-light`, `catppuccin-latte`, `catppuccin-mocha`, `dracula`, `github-light`, `kanagawa`, `nord`, `ocean-drive`, `rose-pine`, `rose-pine-dawn`, `solarized-light`, `synthwave84`, `tokyonight-day` and `tokyonight-night`.

The icons need a [Nerd Font](https://www.nerdfonts.com). If your terminal shows boxes instead, use `--icons plain`.

## Updates

At start, Mailnook checks GitHub for a newer release, at most once a day. When one is out, the header says so and `u` installs it. On Linux and macOS, Mailnook then restarts in place with the same flags. On Windows, start it again yourself.

Restarting clears mail kept in memory, so when there is no storage folder, `u` asks before it updates. The first time a new release starts, it shows what changed. See [Updating](/guide/updating) for the command line.
