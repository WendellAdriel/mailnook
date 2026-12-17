# Quick start

- [Start Mailnook](#start-mailnook)
- [Laravel](#laravel)
- [Laravel Go](#laravel-go)
- [Symfony](#symfony)
- [Rails](#rails)
- [Node.js](#node-js)
- [Plain Go](#plain-go)
- [Check mail in a test](#check-mail-in-a-test)

## Start Mailnook

Run `mailnook` in your project's folder:

```shell
mailnook
```

Mailnook starts one inbox that takes SMTP on `127.0.0.1:2525`, serves the web inbox at `http://127.0.0.1:9025`, and draws the terminal UI. Any login, or none, is accepted. Mail is kept in memory until you quit.

To give each app or test suite its own inbox, start several. They listen on consecutive ports:

```shell
mailnook --inboxes=3
```

The rest of this page shows how to point common frameworks at port 2525. Any SMTP client works the same way: host `127.0.0.1`, port `2525`, no encryption.

## Laravel

A new Laravel app's `.env.example` already sends to port 2525. Set the mailer to `smtp`:

```ini
MAIL_MAILER=smtp
MAIL_HOST=127.0.0.1
MAIL_PORT=2525
MAIL_USERNAME=null
MAIL_PASSWORD=null
MAIL_SCHEME=null
```

Laravel Herd Pro's mail server also uses port 2525. If you run it, start Mailnook on another port with `mailnook --smtp-port=2625` and set `MAIL_PORT` to match.

## Laravel Go

Laravel Go has no SMTP mailer, so deliver over HTTP instead. Mailnook takes a raw message at `POST /api/inboxes/{inbox}/messages`. This transport sends each message there:

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"go.laravel.com/mail"
)

// mailnookTransport delivers messages to a Mailnook inbox over HTTP.
type mailnookTransport struct{ endpoint string }

func (t mailnookTransport) Send(ctx context.Context, email *mail.Email) error {
	raw, err := email.MIME(ctx)
	if err != nil {
		return err
	}
	query := url.Values{}
	for _, bcc := range email.BCC {
		query.Add("bcc", bcc.Email)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint+"?"+query.Encode(), bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "message/rfc822")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(res.Body)
		return fmt.Errorf("mailnook answered %s: %s", res.Status, body)
	}

	return nil
}
```

Register it in your mail options and select it with `MAIL_MAILER=mailnook`:

```go
mailer, err := mail.New(mail.Options{
	Config: cfg,
	Transports: map[string]mail.Transport{
		"mailnook": mailnookTransport{endpoint: "http://127.0.0.1:9025/api/inboxes/inbox-1/messages"},
	},
})
```

The raw message carries no Bcc header, so the transport passes each Bcc recipient as a `?bcc=` parameter. See [HTTP delivery](/reference/api#deliver-a-message) for the endpoint's details.

## Symfony

Set the DSN in `.env.local`:

```ini
MAILER_DSN=smtp://127.0.0.1:2525
```

## Rails

Set the SMTP settings in `config/environments/development.rb`:

```ruby
config.action_mailer.delivery_method = :smtp
config.action_mailer.smtp_settings = { address: "127.0.0.1", port: 2525 }
```

## Node.js

With [Nodemailer](https://nodemailer.com):

```js
import nodemailer from 'nodemailer'

const transport = nodemailer.createTransport({ host: '127.0.0.1', port: 2525, secure: false })

await transport.sendMail({
  from: 'app@example.com',
  to: 'ana@example.com',
  subject: 'Welcome',
  text: 'Hi Ana',
})
```

## Plain Go

The standard library's `net/smtp` works as is:

```go
msg := []byte("Subject: Welcome\r\nFrom: app@example.com\r\nTo: ana@example.com\r\n\r\nHi Ana\r\n")
err := smtp.SendMail("127.0.0.1:2525", nil, "app@example.com", []string{"ana@example.com"}, msg)
```

## Check mail in a test

The [wait endpoint](/reference/api#wait-for-a-message) answers as soon as a matching message arrives, so a test doesn't need to sleep:

```shell
curl "http://127.0.0.1:9025/api/inboxes/inbox-1/wait?to=ana@example.com&subject=Welcome&timeout=5s"
```

It returns the message as JSON, or `404 Not Found` when none arrived in time.
