# Installation

- [Introduction](#introduction)
- [Linux and macOS](#linux-and-macos)
- [Windows](#windows)
- [Download a binary](#download-a-binary)
- [Verify a release](#verify-a-release)
- [Check the install](#check-the-install)

## Introduction

Mailnook is one binary with no runtime dependencies. Releases include builds for Linux, macOS and Windows, each on amd64 and arm64.

## Linux and macOS

Run the install script:

```shell
curl -fsSL https://mailnook.wendelladriel.com/install | sh
```

The script downloads the latest release for your platform from GitHub, checks its SHA-256 checksum against the release's `checksums.txt`, and only then replaces any existing `mailnook`. It installs to `~/.local/bin`.

Set `INSTALL_DIR` to choose another folder, and pass a version such as `v0.1.0` to install that release instead of the latest one:

```shell
curl -fsSL https://mailnook.wendelladriel.com/install | INSTALL_DIR=/usr/local/bin sh -s v0.1.0
```

If `~/.local/bin` is not on your `PATH`, add `export PATH="$HOME/.local/bin:$PATH"` to your shell's startup file and open a new terminal.

## Windows

Run the PowerShell installer:

```powershell
irm https://mailnook.wendelladriel.com/install.ps1 | iex
```

It checks the download against `checksums.txt` the same way and installs `mailnook.exe` to `%LOCALAPPDATA%\Programs\mailnook`. Add that folder to your user `Path` in Environment Variables, then open a new terminal.

The executable is not signed, so SmartScreen may warn you the first time you run it. Choose **More info**, then **Run anyway**.

## Download a binary

Each [GitHub release](https://github.com/WendellAdriel/mailnook/releases) has one binary per platform, such as `mailnook_linux_amd64` and `mailnook_windows_arm64.exe`, the same binaries as `.tar.gz` and `.zip` archives, and `checksums.txt`. Check the binary, make it executable, and move it to a folder on your `PATH`:

```shell
sha256sum --check --ignore-missing checksums.txt
chmod +x mailnook_linux_amd64
mv mailnook_linux_amd64 ~/.local/bin/mailnook
```

On macOS, use `shasum -a 256 --check --ignore-missing checksums.txt`. The binaries are not signed or notarized, so macOS may block one you downloaded with a browser. Run `xattr -d com.apple.quarantine mailnook` to allow it.

## Verify a release

When a release is published, a GitHub Actions workflow rebuilds every binary and archive from the release's tag and checks that each one matches the published file byte for byte. It then attests the build provenance of each file and the SBOM of each binary. You may check a download with the [GitHub CLI](https://cli.github.com):

```shell
gh attestation verify mailnook_linux_amd64 --repo WendellAdriel/mailnook \
  --signer-workflow WendellAdriel/mailnook/.github/workflows/release.yml
```

## Check the install

```shell
mailnook --version
```

Then follow the [quick start](/getting-started/quick-start) to send your first message.
