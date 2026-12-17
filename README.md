<div align="center">
    <img src="https://github.com/WendellAdriel/mailnook/raw/main/art/mailnook-logo-512.png" alt="Mailnook" height="160"/>
    <p>
        <h1>Mailnook</h1>
        A local mail inbox for development and tests, built with Laravel Go
    </p>
</div>

<p align="center">
    <a href="https://github.com/WendellAdriel/mailnook/releases"><img src="https://img.shields.io/github/v/release/WendellAdriel/mailnook?label=version&style=flat-square" alt="Version"></a>
    <a href="https://github.com/WendellAdriel/mailnook/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/WendellAdriel/mailnook?style=flat-square" alt="Go version"></a>
    <a href="https://github.com/WendellAdriel/mailnook/actions"><img alt="GitHub Workflow Status (main)" src="https://img.shields.io/github/actions/workflow/status/WendellAdriel/mailnook/checks.yml?branch=main&label=Checks&style=flat-square"></a>
    <a href="https://mailnook.wendelladriel.com"><img src="https://img.shields.io/badge/docs-website-blue?logo=readthedocs&style=flat-square" alt="Documentation"></a>
    <a href="LICENSE.md"><img src="https://img.shields.io/github/license/WendellAdriel/mailnook?style=flat-square" alt="License"></a>
</p>

<p align="center">
    <img src="art/mailnook-hero.png" alt="Mailnook" width="720"/>
</p>

Point your app's SMTP settings at Mailnook and read every email in a live terminal view and a web inbox. Mailnook runs one inbox per port, so each app or parallel test suite gets its own, and ships as one binary that updates itself.

## Installation

On Linux and macOS:

```bash
curl -fsSL https://mailnook.wendelladriel.com/install | sh
```

On Windows, in PowerShell:

```powershell
irm https://mailnook.wendelladriel.com/install.ps1 | iex
```

Or download a binary from the [releases page](https://github.com/WendellAdriel/mailnook/releases). Update it later with `mailnook update`.

## Usage

Start three inboxes, on ports 2525, 2526 and 2527:

```bash
mailnook --inboxes=3
```

Point your app at one of them. For a Laravel app, set these in `.env`:

```ini
MAIL_MAILER=smtp
MAIL_HOST=127.0.0.1
MAIL_PORT=2525
```

Read the mail in the terminal, or in the web inbox at `http://127.0.0.1:9025`. Tests can wait for a message through the JSON API:

```bash
curl "http://127.0.0.1:9025/api/inboxes/inbox-1/wait?to=ana@example.com&subject=Welcome"
```

Name the inboxes and their logins in a `mailnook.yaml` you commit, so the whole team runs the same setup. `mailnook init` writes one.

Access the full documentation [here](https://mailnook.wendelladriel.com).

## Performance

Mailnook shows a new message in about half the time Mailpit takes, and with mail in memory it takes more messages per second from 1 and 10 senders. Mailpit uses less memory and takes more messages from 50 senders. See the [performance page](https://mailnook.wendelladriel.com/reference/performance) for the details and how to run the benchmarks.

<img src="art/throughput.svg" alt="Messages per second" width="720"/>

<img src="art/delay.svg" alt="Delay before a message shows up" width="720"/>

## Changelog

Please see the [changelog](https://mailnook.wendelladriel.com/getting-started/changelog) for more information on what has changed recently.

## Contributing

Thank you for considering contributing to Mailnook! You can read the contribution guide [here](.github/CONTRIBUTING.md).

## Security Vulnerabilities

Please review [our security policy](.github/SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Wendell Adriel](https://github.com/WendellAdriel)
- [Laravel Go](https://github.com/laravel/go-framework), which Mailnook is built with
- [All Contributors](../../contributors)

## License

Mailnook is open-sourced software licensed under the [MIT license](LICENSE.md).
