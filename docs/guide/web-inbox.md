# Web inbox

- [Introduction](#introduction)
- [Dashboard](#dashboard)
- [Reading mail](#reading-mail)
- [Live updates](#live-updates)

## Introduction

The web inbox runs at `http://127.0.0.1:9025` while Mailnook runs. Open it with `w` in the terminal UI, or start Mailnook with `--open`.

## Dashboard

The dashboard at `/` shows a card per inbox and one for all of them, with:

- the messages received, and the messages in the last hour
- a chart of messages per minute over the last hour
- when the last message arrived
- the sessions an inbox refused, such as a wrong login or a message over the size limit

Each card links to its inbox. The same counts, except the messages stored and their size, are in [`GET /api/stats`](/reference/api#stats).

## Reading mail

Each inbox has a tab at `/inboxes/{inbox}` with its messages, newest first. Search filters by sender, recipients and subject. **Delete** removes one message and **Clear inbox** removes all of them after you confirm.

A message shows its sender, recipients, Bcc recipients, when it arrived and its size, then its body in these tabs:

| Tab | Shows |
| --- | --- |
| HTML | The HTML body in a sandboxed frame, at desktop or mobile width |
| Text | The plain text body |
| Headers | Every top-level header, in order |
| Source | The raw message, which **Download .eml** saves |
| Attachments | Each attachment with a download link, when the message has any |

Inline images that the HTML shows through `cid:` links load from the message itself.

The HTML body never runs scripts, and it loads no images, styles or fonts from the internet until you choose **Load them**. That keeps a message from tracking you or reaching out from your machine. See [Security](/reference/security) for the details.

## Live updates

New mail appears without a reload, and the browser tab's title shows the unread count. The page listens to `/live` with server-sent events. When the connection drops, the browser reconnects on its own.
