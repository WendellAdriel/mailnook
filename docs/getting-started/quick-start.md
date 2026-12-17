# Quick start

- [Start Mailnook](#start-mailnook)
- [Laravel](#laravel)
- [Symfony](#symfony)
- [Rails](#rails)
- [Django](#django)
- [FastAPI](#fastapi)
- [Node.js](#node-js)
- [Go and Laravel Go](#go-and-laravel-go)
- [Rust and Laravel Rust](#rust-and-laravel-rust)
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

The rest of this page shows how to point common frameworks at port 2525. Any SMTP client works the same way: host `127.0.0.1`, port `2525`, no encryption. Apps that can't speak SMTP can [deliver over HTTP](/reference/api#deliver-a-message) instead.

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

## Django

Set the SMTP backend in your development settings:

```python
EMAIL_BACKEND = "django.core.mail.backends.smtp.EmailBackend"
EMAIL_HOST = "127.0.0.1"
EMAIL_PORT = 2525
```

## FastAPI

With [FastAPI-Mail](https://sabuhish.github.io/fastapi-mail/):

```python
from fastapi_mail import ConnectionConfig, FastMail, MessageSchema, MessageType

conf = ConnectionConfig(
    MAIL_SERVER="127.0.0.1",
    MAIL_PORT=2525,
    MAIL_USERNAME="",
    MAIL_PASSWORD="",
    MAIL_FROM="app@example.com",
    MAIL_STARTTLS=False,
    MAIL_SSL_TLS=False,
    USE_CREDENTIALS=False,
)

message = MessageSchema(subject="Welcome", recipients=["ana@example.com"], body="Hi Ana", subtype=MessageType.plain)
await FastMail(conf).send_message(message)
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

## Go and Laravel Go

The standard library's `net/smtp` works as is:

```go
msg := []byte("Subject: Welcome\r\nFrom: app@example.com\r\nTo: ana@example.com\r\n\r\nHi Ana\r\n")
err := smtp.SendMail("127.0.0.1:2525", nil, "app@example.com", []string{"ana@example.com"}, msg)
```

Laravel Go has no SMTP mailer, but a transport can make the same call. It sends the raw message to every To, Cc and Bcc recipient:

```go
import (
	"context"
	"net/smtp"

	"go.laravel.com/mail"
)

// mailnookTransport sends each email to a Mailnook inbox over SMTP.
type mailnookTransport struct{ addr string }

func (t mailnookTransport) Send(ctx context.Context, email *mail.Email) error {
	raw, err := email.MIME(ctx)
	if err != nil {
		return err
	}
	var to []string
	for _, list := range [][]mail.Address{email.To, email.CC, email.BCC} {
		for _, a := range list {
			to = append(to, a.Email)
		}
	}

	return smtp.SendMail(t.addr, nil, email.From.Email, to, raw)
}
```

Register it in your mail options and select it with `MAIL_MAILER=mailnook`:

```go
mailer, err := mail.New(mail.Options{
	Config:     cfg,
	Transports: map[string]mail.Transport{"mailnook": mailnookTransport{addr: "127.0.0.1:2525"}},
})
```

## Rust and Laravel Rust

With [lettre](https://lettre.rs) and Tokio, add the async SMTP transport without TLS to `Cargo.toml`:

```toml
lettre = { version = "0.11", default-features = false, features = ["smtp-transport", "tokio1", "builder"] }
tokio = { version = "1", features = ["macros", "rt-multi-thread"] }
```

Then send to the inbox without TLS:

```rust
use lettre::{AsyncSmtpTransport, AsyncTransport, Message, Tokio1Executor};

let email = Message::builder()
    .from("app@example.com".parse()?)
    .to("ana@example.com".parse()?)
    .subject("Welcome")
    .body(String::from("Hi Ana"))?;

AsyncSmtpTransport::<Tokio1Executor>::builder_dangerous("127.0.0.1")
    .port(2525)
    .build()
    .send(email)
    .await?;
```

Laravel Rust has no SMTP mailer, but a transport can make the same call with the rendered message:

```rust
use laravel::mail::{Email, SentMessage, Transport};
use lettre::address::Envelope;
use lettre::{AsyncSmtpTransport, AsyncTransport, Tokio1Executor};

/// Sends each email to a Mailnook inbox over SMTP.
pub struct MailnookTransport {
    pub port: u16,
}

impl Transport for MailnookTransport {
    async fn send(&self, email: &Email) -> laravel::Result<SentMessage> {
        let recipients = email.to().iter().chain(email.cc()).chain(email.bcc());
        let envelope = Envelope::new(
            Some(email.from().email().parse()?),
            recipients.map(|a| a.email().parse()).collect::<Result<_, _>>()?,
        )?;
        let raw = email.to_mime().await?;

        AsyncSmtpTransport::<Tokio1Executor>::builder_dangerous("127.0.0.1")
            .port(self.port)
            .build()
            .send_raw(&envelope, &raw)
            .await?;

        Ok(SentMessage::default())
    }
}
```

Register it as a mailer named `mailnook`, as Laravel Rust's guide to [writing a transport](https://github.com/laravel/rust-framework/blob/0.x/docs/mail.md#writing-a-transport) shows, and set `MAIL_MAILER=mailnook`.

## Check mail in a test

The [wait endpoint](/reference/api#wait-for-a-message) answers as soon as a matching message arrives, so a test doesn't need to sleep:

```shell
curl "http://127.0.0.1:9025/api/inboxes/inbox-1/wait?to=ana@example.com&subject=Welcome&timeout=5s"
```

It returns the message as JSON, or `404 Not Found` when none arrived in time.
