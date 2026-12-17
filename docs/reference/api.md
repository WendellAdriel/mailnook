# JSON API

- [Introduction](#introduction)
- [Inboxes](#inboxes)
- [Stats](#stats)
- [List messages](#list-messages)
- [Read a message](#read-a-message)
- [Wait for a message](#wait-for-a-message)
- [Deliver a message](#deliver-a-message)
- [Delete mail](#delete-mail)
- [Errors](#errors)

## Introduction

The JSON API runs on the web inbox's port, under `/api`. Tests use it to check the mail an app sent, and apps that can't speak SMTP use it to deliver mail.

Each inbox route takes the inbox's web name, such as `inbox-1` for Inbox 1 or `shop` for Shop. See [Inboxes](/guide/inboxes#one-inbox-per-port) for how Mailnook makes it from the name.

The examples use the default address, `http://127.0.0.1:9025`.

## Inboxes

`GET /api/inboxes` lists every inbox with its port and message counts:

```shell
curl http://127.0.0.1:9025/api/inboxes
```

```json
[
  { "name": "Inbox 1", "slug": "inbox-1", "port": 2525, "total": 1, "unread": 1 }
]
```

## Stats

`GET /api/stats` returns the counts the dashboard shows, per inbox and in `total`:

```json
{
  "inboxes": [
    {
      "name": "Inbox 1",
      "received": 1,
      "failed": 0,
      "last_hour": 1,
      "last": "2026-12-17T02:59:45.814728732Z",
      "per_minute": [0, 0, 1]
    }
  ],
  "total": { "received": 1, "failed": 0, "last_hour": 1, "last": "...", "per_minute": [0, 0, 1] }
}
```

`failed` counts the sessions the inbox refused. `last` is `null` until the first message arrives. `per_minute` has 60 counts, oldest first, and ends with the current minute. The example shortens it.

The counts start at zero each time Mailnook starts, even when it keeps mail on disk.

## List messages

`GET /api/inboxes/{inbox}/messages` lists an inbox's messages, newest first:

```shell
curl "http://127.0.0.1:9025/api/inboxes/inbox-1/messages?search=order&limit=10"
```

```json
[
  {
    "id": 1,
    "inbox": "Inbox 1",
    "from": { "name": "Shop", "address": "shop@example.com" },
    "to": [{ "name": "Ana", "address": "ana@example.com" }],
    "cc": [],
    "bcc": [],
    "subject": "Your order",
    "sent_at": null,
    "received_at": "2026-12-17T02:59:45.814377Z",
    "size": 90,
    "read": false
  }
]
```

| Parameter | Description |
| --- | --- |
| `search` | Keeps messages whose sender, recipients or subject contain it, ignoring case |
| `limit` | Returns at most this many messages |

`sent_at` comes from the message's `Date` header, and is `null` without one. `size` is the raw message's size in bytes.

## Read a message

`GET /api/inboxes/{inbox}/messages/{id}` returns a message's summary with its bodies, headers and attachments:

```json
{
  "id": 1,
  "subject": "Your order",
  "text": "Thanks!\r\n",
  "html": "",
  "headers": [
    { "name": "From", "value": "Shop <shop@example.com>" },
    { "name": "To", "value": "Ana <ana@example.com>" },
    { "name": "Subject", "value": "Your order" }
  ],
  "attachments": [
    { "id": 1, "filename": "invoice.pdf", "content_type": "application/pdf", "size": 48213 }
  ]
}
```

The example leaves out the summary fields that [List messages](#list-messages) shows. An inline part also has a `content_id`. Reading a message through the API doesn't mark it as read. Opening it in the web inbox or the terminal UI does.

## Wait for a message

`GET /api/inboxes/{inbox}/wait` returns the newest message that matches, and waits for one to arrive when none does yet. A test calls it right after the action that sends mail, so it never needs to sleep:

```shell
curl "http://127.0.0.1:9025/api/inboxes/inbox-1/wait?to=ana@example.com&subject=Welcome&timeout=5s"
```

| Parameter | Description |
| --- | --- |
| `to` | Part of a To, Cc or Bcc recipient's address or name |
| `subject` | Part of the subject |
| `timeout` | How long to wait, in seconds such as `5` or as a duration such as `500ms`. The default is 10 seconds and the maximum is one minute |

Both matches ignore case. The answer is the message as [Read a message](#read-a-message) shows it. When nothing matches in time, the answer is a 404:

```json
{ "message": "No matching message arrived in 5s." }
```

The wait matches mail that was already in the inbox too, so clear the inbox before a test that checks for a message an earlier test may have sent.

## Deliver a message

`POST /api/inboxes/{inbox}/messages` stores a raw message, for apps that can't speak SMTP, such as [Laravel Go](/getting-started/quick-start#laravel-go). Send the whole message, headers and body, with the `message/rfc822` content type:

```shell
curl -X POST \
  -H "Content-Type: message/rfc822" \
  --data-binary @welcome.eml \
  "http://127.0.0.1:9025/api/inboxes/inbox-1/messages?bcc=audit@example.com"
```

Mailnook reads the sender and the To, Cc and Bcc recipients from the headers, the way an SMTP client builds its envelope. A raw message usually has no `Bcc` header, so pass each hidden recipient as a `bcc` parameter.

The answer is a 201 with the message's summary. Messages can be up to 25 MB, the same as over SMTP. Mail delivered this way shows up in the dashboard and the session log like mail sent over SMTP.

## Delete mail

`DELETE /api/inboxes/{inbox}/messages/{id}` deletes one message, and `DELETE /api/inboxes/{inbox}/messages` clears the inbox. Both answer 204 with no body:

```shell
curl -X DELETE http://127.0.0.1:9025/api/inboxes/inbox-1/messages
```

## Errors

An error answers with a status code and a JSON message:

| Status | When |
| --- | --- |
| 404 | The inbox or message doesn't exist, or a wait timed out |
| 413 | A delivered message is over 25 MB |
| 415 | A delivery isn't sent as `message/rfc822` |
| 421 | The request used a host name other than `localhost`, a name ending in `.localhost`, or an IP address. See [Security](/reference/security#other-websites) |
| 422 | A parameter is invalid, such as `limit=0` or `timeout=2m` |

```json
{ "message": "Send the raw message with Content-Type: message/rfc822." }
```

The 421 comes before the API's routes, so it is JSON only when the request sends `Accept: application/json`, and an HTML page otherwise.
