# mailnook.yaml

- [Introduction](#introduction)
- [Create the file](#create-the-file)
- [Settings](#settings)
- [Validation](#validation)

## Introduction

`mailnook.yaml` names your project's inboxes, their ports and logins, and where mail is kept. Commit it with the project, and everyone who runs `mailnook` in that folder gets the same inboxes.

## Create the file

Run `mailnook init` in the project's folder. It writes a commented `mailnook.yaml` and refuses to overwrite one that exists. A complete file looks like this:

```yaml
host: 127.0.0.1
web:
  port: 9025
storage:
  path: ~/.local/share/mailnook/shop
  max_messages: 500
inboxes:
  - name: Shop
    port: 2525
  - name: Admin
    port: 2526
    auth:
      username: admin
      password: secret
  - name: Tests
    port: 2527
    max_messages: 50
```

## Settings

| Key | Default | What it does |
| --- | --- | --- |
| `host` | `127.0.0.1` | The address every listener binds to. Use `0.0.0.0` when your app runs in Docker |
| `web.port` | `9025` | The web inbox and JSON API port |
| `storage.path` | none | A folder for the SQLite file that keeps mail across restarts. Without it, mail lives in memory |
| `storage.max_messages` | `500` | The most messages each inbox keeps. The oldest go first |
| `inboxes[].name` | | The inbox's name, shown in the tabs and used in its web address |
| `inboxes[].port` | | The inbox's SMTP port |
| `inboxes[].auth.username` | none | With `auth`, the inbox accepts only this login |
| `inboxes[].auth.password` | none | The password for that login |
| `inboxes[].max_messages` | `storage.max_messages` | This inbox's own limit |

A relative `storage.path` starts from the folder that holds `mailnook.yaml`, and a leading `~/` starts from your home folder.

An inbox without `auth` accepts any login, or none, as most apps expect from a local mail server. An inbox with `auth` refuses other logins, and the refusal shows up in the session log and the dashboard.

## Validation

Mailnook checks the whole file at start and reports every problem with its file, line and key:

```text
mailnook: mailnook.yaml:2: web.port: "nope" isn't a number
mailnook: mailnook.yaml:4: inboxes[1].name: A and a share the web address /inboxes/a: rename one
```

Inbox names and ports must be unique. Two names that differ only in case or punctuation are refused too, since they would share one web address. Unknown keys are refused, so a misspelled key fails instead of being ignored.
