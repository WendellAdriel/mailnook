# Security

- [Introduction](#introduction)
- [Local by default](#local-by-default)
- [Other websites](#other-websites)
- [Message bodies](#message-bodies)
- [Updates](#updates)
- [Reporting a vulnerability](#reporting-a-vulnerability)

## Introduction

Mailnook is a tool for development and tests, and it holds mail your apps sent, which can include password reset links and personal data from test fixtures. It has no logins of its own, so it protects that mail by staying on your machine and by refusing what other websites and messages try to do.

## Local by default

The inboxes and the web inbox listen on `127.0.0.1`, so only programs on your machine reach them. `--host 0.0.0.0` opens them to your network, for apps in Docker or on another device. Use it only on a network you trust: anyone who reaches the web port can read and delete every message.

Mailnook keeps mail in memory unless you set a storage folder. A storage folder holds plain SQLite, readable by anyone who can read the folder.

## Other websites

A website you visit can't read your mail through Mailnook:

- The API sends no CORS headers, so a page on another site can't read its answers.
- Deleting needs a real `DELETE` request or the web inbox's own forms. Mailnook turns off Laravel's method spoofing, which would let a plain form posted from another site stand in for `DELETE`.
- Delivering a message needs the `message/rfc822` content type, which a browser only sends to another site after the site agrees.
- While Mailnook listens on loopback, it answers only to `localhost` and IP addresses. A request for any other host name gets a 421, which stops a site that points its own domain at `127.0.0.1` from reading the inbox.

## Message bodies

A message's HTML can come from anywhere, so the web inbox shows it in a sandboxed frame with a strict content security policy:

- No script runs, and no form submits.
- Nothing loads from the internet: images, styles and fonts come only from the message itself. **Load them** allows remote images, styles and fonts for that message, and leaves scripts blocked.
- Links open in a new tab and send no referrer.

The **Source** view serves the raw message with the policy `default-src 'none'; sandbox`, so the browser renders it as inert text.

## Updates

`mailnook update` and the install scripts download releases from GitHub over HTTPS and check each archive against the release's `checksums.txt` before they install it. A rollback checks the backup the same way. See [Updating](/guide/updating).

## Reporting a vulnerability

Please report security issues privately to Wendell Adriel at [wendelladriel.ti@gmail.com](mailto:wendelladriel.ti@gmail.com), not in a public issue. See the [security policy](https://github.com/WendellAdriel/mailnook/security/policy) for what to include.
