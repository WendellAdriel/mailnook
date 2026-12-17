// Package message turns a raw email into the fields Mailnook shows: the
// sender and recipients, the subject and date, the text and HTML bodies, the
// headers, and the attachments.
package message

import (
	"bytes"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/jhillyerd/enmime/v2"
	"github.com/jhillyerd/enmime/v2/mediatype"
)

// parser decodes text in the charset the message declares, as the app sent
// it, instead of guessing another, which took most of the time a save
// spent. Parts that declare none are still guessed. It reads us-ascii as UTF-8: a message with no Content-Type is
// us-ascii by default, and enmime decodes that as Windows-1252, which turns
// the UTF-8 an app writes without a header into mojibake. ASCII reads the
// same either way.
var parser = enmime.NewParser(enmime.DisableCharacterDetection(true), enmime.SetCustomParseMediaType(
	func(ctype string) (string, map[string]string, []string, error) {
		mtype, params, invalid, err := mediatype.Parse(ctype)
		if strings.EqualFold(params["charset"], "us-ascii") {
			params["charset"] = "utf-8"
		}

		return mtype, params, invalid, err
	},
))

// Envelope is what the SMTP session said about a message, apart from its
// content: the MAIL FROM sender and the RCPT TO recipients.
type Envelope struct {
	From string
	To   []string
}

// Message is a parsed email.
type Message struct {
	From Address
	To   []Address
	Cc   []Address
	// Bcc lists the envelope recipients that no To or Cc header names.
	Bcc         []Address
	Subject     string
	Date        time.Time
	Text        string
	HTML        string
	Headers     []Header
	Attachments []Attachment
	// Size is the raw message's length in bytes.
	Size int
}

// Address is one sender or recipient.
type Address struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}

// Header is one top-level header, in the order the message lists them.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Attachment is a file attached to the message.
type Attachment struct {
	Filename    string
	ContentType string
	// ContentID names an inline part that the HTML body shows with a cid: URL.
	ContentID string
	Content   []byte
}

// Parse reads raw. It never fails: a part it can't read is left out, and a
// header it can't parse is kept as written, so even a broken message shows
// up in the inbox.
func Parse(raw []byte, envelope Envelope) Message {
	msg := Message{Size: len(raw), Headers: headers(raw)}
	parsed, err := parser.ReadEnvelope(bytes.NewReader(raw))
	if err != nil {
		msg.From = Address{Address: envelope.From}
		msg.Text = string(raw)
		msg.Bcc = addresses(envelope.To)
		return msg
	}

	msg.Subject = parsed.GetHeader("Subject")
	msg.Text, msg.HTML = parsed.Text, parsed.HTML
	msg.From = first(list(parsed, "From"), envelope.From)
	msg.To, msg.Cc = list(parsed, "To"), list(parsed, "Cc")
	msg.Bcc = hidden(envelope.To, slices.Concat(msg.To, msg.Cc))
	if date, err := mail.ParseDate(parsed.GetHeader("Date")); err == nil {
		msg.Date = date
	}
	// OtherParts holds the inline images that name no disposition, as
	// Outlook sends them.
	for _, part := range slices.Concat(parsed.Attachments, parsed.Inlines, parsed.OtherParts) {
		msg.Attachments = append(msg.Attachments, Attachment{
			Filename:    part.FileName,
			ContentType: part.ContentType,
			ContentID:   part.ContentID,
			Content:     part.Content,
		})
	}

	return msg
}

// list reads an address header, keeping it as a name when it doesn't parse.
func list(parsed *enmime.Envelope, name string) []Address {
	value := parsed.GetHeader(name)
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parsedList, err := parsed.AddressList(name)
	if err != nil {
		return []Address{{Name: value}}
	}
	out := make([]Address, len(parsedList))
	for i, a := range parsedList {
		out[i] = Address{Name: a.Name, Address: a.Address}
	}

	return out
}

func first(from []Address, fallback string) Address {
	if len(from) > 0 {
		return from[0]
	}

	return Address{Address: fallback}
}

func addresses(raw []string) []Address {
	var out []Address
	for _, address := range raw {
		out = append(out, Address{Address: address})
	}

	return out
}

// hidden returns the envelope recipients the headers don't name.
func hidden(envelope []string, named []Address) []Address {
	var out []Address
	for _, address := range envelope {
		if !slices.ContainsFunc(named, func(a Address) bool { return strings.EqualFold(a.Address, address) }) {
			out = append(out, Address{Address: address})
		}
	}

	return out
}

// headers returns the top-level headers as written, unfolded, in order.
func headers(raw []byte) []Header {
	var out []Header
	// Only the header lines become strings, not the whole message.
	for line := range bytes.Lines(raw) {
		line = bytes.TrimRight(line, "\r\n")
		switch {
		case len(line) == 0:
			return out
		case (line[0] == ' ' || line[0] == '\t') && len(out) > 0:
			out[len(out)-1].Value += " " + string(bytes.TrimSpace(line))
		default:
			name, value, ok := bytes.Cut(line, []byte(":"))
			if !ok {
				return out
			}
			out = append(out, Header{Name: string(bytes.TrimSpace(name)), Value: string(bytes.TrimSpace(value))})
		}
	}

	return out
}
