# Updating

- [Update to the newest release](#update-to-the-newest-release)
- [Channels](#channels)
- [Install a specific version](#install-a-specific-version)
- [Roll back](#roll-back)
- [Homebrew](#homebrew)

## Update to the newest release

```shell
mailnook update
```

The command downloads the newest release for your platform from GitHub, checks it against the release's `checksums.txt`, and replaces the running binary only when the checksum matches. A failed download or a mismatch leaves your binary unchanged.

Before the swap, Mailnook copies the current binary to the `mailnook/backups` folder in your user config folder: `~/.config` on Linux, `~/Library/Application Support` on macOS and `%AppData%` on Windows. It keeps only that one backup, so [`--rollback`](#roll-back) always undoes the last update.

Without a version, `mailnook update` never installs a release older than the one you run.

## Channels

The stable channel takes full releases only. The preview channel also takes previews such as `v0.2.0-rc.1`, which GitHub lists as pre-releases. Switch channels with a flag, which Mailnook remembers for later updates:

```shell
mailnook update --preview
mailnook update --stable
```

The terminal UI's update check follows the same channel.

## Install a specific version

Pass a version to install it, newer or older:

```shell
mailnook update v0.1.0
```

## Roll back

Go back to the binary the last update replaced:

```shell
mailnook update --rollback
```

Mailnook checks the backup against its release's `checksums.txt` before it restores it, so a backup that changed since is refused.

## Homebrew

A Mailnook that Homebrew installed is managed by Homebrew. `mailnook update` refuses to replace it and tells you to run:

```shell
brew upgrade mailnook
```
