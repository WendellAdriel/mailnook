package message_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/WendellAdriel/mailnook/internal/message"
)

const multipart = "From: \"Shop\" <shop@example.com>\r\n" +
	"To: Ana <ana@example.com>, bo@example.com\r\n" +
	"Cc: =?UTF-8?Q?Jo=C3=A3o?= <joao@example.com>\r\n" +
	"Subject: =?UTF-8?B?T3JkZXIgw6kgcmVhZHk=?=\r\n" +
	"Date: Wed, 16 Dec 2026 10:30:00 +0000\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=outer\r\n" +
	"\r\n" +
	"--outer\r\n" +
	"Content-Type: multipart/related; boundary=related\r\n" +
	"\r\n" +
	"--related\r\n" +
	"Content-Type: multipart/alternative; boundary=inner\r\n" +
	"\r\n" +
	"--inner\r\n" +
	"Content-Type: text/plain; charset=iso-8859-1\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n" +
	"\r\n" +
	"Ol=E1, your order is ready.\r\n" +
	"--inner\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"\r\n" +
	"<p>Your order is ready.</p>\r\n" +
	"--inner--\r\n" +
	// Outlook sends inline images with a Content-ID and no disposition.
	"--related\r\n" +
	"Content-Type: image/png\r\n" +
	"Content-ID: <logo@shop>\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"aGVsbG8=\r\n" +
	"--related--\r\n" +
	"--outer\r\n" +
	"Content-Type: application/pdf\r\n" +
	"Content-Disposition: attachment; filename=\"invoice.pdf\"\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"JVBERi0xLjQ=\r\n" +
	"--outer--\r\n"

func TestParseReadsHeadersBodiesAndAttachments(t *testing.T) {
	msg := message.Parse([]byte(multipart), message.Envelope{
		From: "bounce@example.com",
		To:   []string{"ana@example.com", "bo@example.com", "joao@example.com", "audit@example.com"},
	})

	got := msg
	got.Headers = nil
	want := message.Message{
		From:    message.Address{Name: "Shop", Address: "shop@example.com"},
		To:      []message.Address{{Name: "Ana", Address: "ana@example.com"}, {Address: "bo@example.com"}},
		Cc:      []message.Address{{Name: "João", Address: "joao@example.com"}},
		Bcc:     []message.Address{{Address: "audit@example.com"}},
		Subject: "Order é ready",
		Date:    time.Date(2026, 12, 16, 10, 30, 0, 0, time.UTC),
		// The CRLF before a boundary belongs to the boundary (RFC 2046).
		Text: "Olá, your order is ready.",
		HTML: "<p>Your order is ready.</p>",
		Attachments: []message.Attachment{
			{Filename: "invoice.pdf", ContentType: "application/pdf", Content: []byte("%PDF-1.4")},
			{ContentType: "image/png", ContentID: "logo@shop", Content: []byte("hello")},
		},
		Size: len(multipart),
	}
	if diff := cmp.Diff(want, got, cmp.Comparer(func(a, b time.Time) bool { return a.Equal(b) })); diff != "" {
		t.Errorf("Parse mismatch (-want +got):\n%s", diff)
	}
	if len(msg.Headers) != 7 || msg.Headers[0] != (message.Header{Name: "From", Value: `"Shop" <shop@example.com>`}) {
		t.Errorf("headers = %v, want the 7 top-level headers in order", msg.Headers)
	}
}

func TestParseKeepsBrokenMessagesReadable(t *testing.T) {
	tests := []struct {
		name, raw string
		want      message.Message
	}{
		{
			name: "no headers",
			raw:  "just a body\r\n",
			want: message.Message{From: message.Address{Address: "app@example.com"}, Text: "just a body\r\n"},
		},
		{
			name: "unknown charset",
			raw:  "Subject: Hi\r\nContent-Type: text/plain; charset=x-made-up\r\n\r\nbody\r\n",
			want: message.Message{From: message.Address{Address: "app@example.com"}, Subject: "Hi", Text: "body\r\n"},
		},
		{
			name: "UTF-8 with no Content-Type",
			raw:  "Subject: Hi\r\n\r\nolá\r\n",
			want: message.Message{From: message.Address{Address: "app@example.com"}, Subject: "Hi", Text: "olá\r\n"},
		},
		{
			name: "bad address header",
			raw:  "From: not an address\r\nSubject: Hi\r\n\r\nbody\r\n",
			want: message.Message{From: message.Address{Name: "not an address"}, Subject: "Hi", Text: "body\r\n"},
		},
	}
	for _, test := range tests {
		got := message.Parse([]byte(test.raw), message.Envelope{From: "app@example.com"})
		got.Headers, test.want.Size = nil, len(test.raw)
		if diff := cmp.Diff(test.want, got); diff != "" {
			t.Errorf("%s: Parse mismatch (-want +got):\n%s", test.name, diff)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(multipart))
	f.Add([]byte("Subject: =?x?q?=ZZ?=\r\nContent-Type: multipart/mixed; boundary=\"\"\r\n\r\n--\r\n"))
	f.Add([]byte(strings.Repeat("To: a@b\r\n", 50) + "\r\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		msg := message.Parse(raw, message.Envelope{From: "a@example.com", To: []string{"b@example.com"}})
		if msg.Size != len(raw) {
			t.Errorf("Size = %d, want %d", msg.Size, len(raw))
		}
	})
}
