# Inboxes

- [Introduction](#introduction)
- [One inbox per port](#one-inbox-per-port)
- [Logins](#logins)
- [Keeping mail](#keeping-mail)
- [Limits](#limits)
- [Docker](#docker)

## Introduction

Each inbox is an SMTP listener on its own port, with its own list of messages. All inboxes share one web inbox, one terminal UI and one JSON API, so you can watch several apps at once.

## One inbox per port

Give each app, or each parallel test suite, its own port. Nothing else in the app needs to change: no unique username, no extra header. Start numbered inboxes from the command line:

```shell
mailnook --inboxes=3
```

That starts Inbox 1 on port 2525, Inbox 2 on 2526 and Inbox 3 on 2527. To name them, list them in [`mailnook.yaml`](/guide/configuration):

```yaml
inboxes:
  - name: Shop
    port: 2525
  - name: Admin
    port: 2526
```

Each inbox has a web address made from its name in lowercase, with every run of other characters turned into a dash. Shop is `/inboxes/shop`, and Inbox 1 is `/inboxes/inbox-1`. The [JSON API](/reference/api) uses the same name.

## Logins

An inbox accepts AUTH PLAIN and AUTH LOGIN. Without `auth` in `mailnook.yaml`, it accepts any login or none. With `auth`, it accepts only that username and password and refuses the rest:

```yaml
inboxes:
  - name: Admin
    port: 2526
    auth:
      username: admin
      password: secret
```

A refused login gets an SMTP error and shows up as refused in the session log and the dashboard. Mail sent without logging in to an inbox with `auth` is refused the same way. Use `auth` to test that your app sends the credentials you expect.

## Keeping mail

By default, mail lives in memory and is gone when Mailnook stops, which suits tests. To keep it across restarts, set a storage folder:

```shell
mailnook --storage ~/.local/share/mailnook/shop
```

Mailnook keeps a SQLite file, `mailnook.sqlite`, in that folder.

Each inbox keeps at most 500 messages, and the oldest go first. Change the limit for every inbox with `--max-messages` or `storage.max_messages`, or for one inbox with its own `max_messages`.

## Limits

Each inbox refuses input that a local mail server has no reason to take, since the SMTP parser is what an untrusted client talks to:

| Limit | Value |
| --- | --- |
| Message size | 25 MB |
| Recipients per message | 100 |
| Line length | 2,000 bytes |
| Idle time in a session | 1 minute |
| Session length | 10 minutes |

Each limit answers with an SMTP error. A message over the size limit is refused and shows up as refused in the session log and the dashboard. Recipients past the 100th are refused one by one, and the message still arrives for the first 100. A line over the limit ends the message with an error, and nothing is stored.

## Docker

Mailnook listens on `127.0.0.1` by default, which a container can't reach. When your app runs in Docker and Mailnook runs on the host, bind to every address:

```shell
mailnook --host 0.0.0.0
```

Then point the app at `host.docker.internal` and the inbox's port. Binding to `0.0.0.0` lets other machines on your network reach the inboxes too, so use it only on a network you trust.
