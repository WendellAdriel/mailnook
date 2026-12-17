# Changelog

All notable changes to Mailnook are listed here.

## 0.1.0

The first release.

- One inbox per SMTP port, with AUTH PLAIN and LOGIN, message, line, recipient and session limits, and retention per inbox.
- Mail kept in memory by default, or in a SQLite file with `--storage`.
- `mailnook.yaml` with validation that names the file, line and key, and `mailnook init` to write one.
- A web inbox with a dashboard, live updates, search, a sandboxed HTML view, raw source, headers and attachments.
- A terminal UI with a dashboard tab, a tab per inbox, themes and plain or JSON output for CI.
- A JSON API to list, read, delete and clear mail, wait for a message, and deliver over HTTP.
- `mailnook update` with checksum checks, stable and preview channels, and `--rollback`.
- Installers for Linux, macOS and Windows, and releases that a workflow rebuilds and attests.
