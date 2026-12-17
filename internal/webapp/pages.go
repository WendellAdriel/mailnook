package webapp

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/web"

	settings "github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/store"
)

// listLimit is how many messages an inbox page lists.
const listLimit = 200

// nav is the tab bar every page shows: the dashboard, then each inbox.
type nav struct {
	Tabs []tab
	// Dashboard reports whether the dashboard is the open tab.
	Dashboard bool
	// Unread counts unread mail across every inbox, for the page title.
	Unread int
}

// page is what the inbox view shows.
type page struct {
	nav
	Inbox    tab
	Search   string
	Messages []store.Summary
	// Message is the open message, or nil.
	Message *store.Message
	// RemoteContent reports whether the open message's HTML loads images
	// or styles from the internet, which the view blocks until asked.
	RemoteContent bool
}

// tab is one inbox in the tab bar.
type tab struct {
	Name   string
	Slug   string
	Port   int
	Total  int
	Unread int
	Active bool
}

// nav builds the tab bar with the inbox named active open, or the dashboard
// when active is empty.
func (s *server) nav(counts map[string]store.Count, active string) nav {
	n := nav{Dashboard: active == ""}
	for _, inbox := range s.inboxes {
		count := counts[inbox.Name]
		n.Tabs = append(n.Tabs, tab{Name: inbox.Name, Slug: inbox.Slug(), Port: inbox.Port, Total: count.Total, Unread: count.Unread, Active: inbox.Name == active})
		n.Unread += count.Unread
	}

	return n
}

func (s *server) showInbox(r *web.Request) *web.Response {
	inbox, res := s.inbox(r)
	if res != nil {
		return res
	}

	return s.render(r, inbox, nil)
}

func (s *server) showMessage(r *web.Request) *web.Response {
	inbox, id, res := s.target(r)
	if res != nil {
		return res
	}
	if err := s.store.MarkRead(r, inbox.Name, id); err != nil {
		return failure(err)
	}
	msg, err := s.store.Get(r, inbox.Name, id)
	if err != nil {
		return failure(err)
	}

	return s.render(r, inbox, &msg)
}

func (s *server) render(r *web.Request, inbox settings.Inbox, msg *store.Message) *web.Response {
	search := r.URL.Query().Get("search")
	messages, err := s.store.List(r, inbox.Name, store.Filter{Search: search, Limit: listLimit})
	if err != nil {
		return web.Fail(err)
	}
	counts, err := s.store.Counts(r)
	if err != nil {
		return web.Fail(err)
	}

	p := page{nav: s.nav(counts, inbox.Name), Search: search, Messages: messages, Message: msg}
	for _, t := range p.Tabs {
		if t.Active {
			p.Inbox = t
		}
	}
	if msg != nil {
		p.RemoteContent = remoteContent.MatchString(msg.HTML)
	}

	return web.View("inbox", p)
}

func (s *server) deleteMessage(r *web.Request) *web.Response {
	inbox, id, res := s.target(r)
	if res != nil {
		return res
	}
	if err := s.store.Delete(r, inbox.Name, id); err != nil && !store.IsNotFound(err) {
		return web.Fail(err)
	}

	return web.Redirect("/inboxes/" + inbox.Slug())
}

func (s *server) clearInbox(r *web.Request) *web.Response {
	inbox, res := s.inbox(r)
	if res != nil {
		return res
	}
	if err := s.store.Clear(r, inbox.Name); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/inboxes/" + inbox.Slug())
}

// remoteContent finds an image, background, font or stylesheet that loads
// from the internet.
var remoteContent = regexp.MustCompile(`(?i)(?:\b(?:src|background|srcset)\s*=\s*["']?\s*|url\(\s*["']?\s*|@import\s+["']?\s*|<link\b[^>]*\bhref\s*=\s*["']?\s*)(?:https?:)?//`)

// cid finds the cid: links in attributes and CSS that point at a message's
// inline parts, leaving the same words in the text alone.
var cid = regexp.MustCompile(`(?i)(["'(=]\s*)cid:([^"'\s)>]+)`)

// imageType matches the content types an inline part may be embedded as.
var imageType = regexp.MustCompile(`^image/[a-z0-9.+-]+$`)

// messageHTML serves a message's HTML body for the sandboxed frame on the
// message page. Its policy runs no script, submits no form and loads nothing
// from the internet unless ?images=1 allows remote images; inline parts are
// embedded as data: URLs.
func (s *server) messageHTML(r *web.Request) *web.Response {
	inbox, id, res := s.target(r)
	if res != nil {
		return res
	}
	msg, err := s.store.Get(r, inbox.Name, id)
	if err != nil {
		return failure(err)
	}

	images := "data:"
	if r.URL.Query().Get("images") == "1" {
		images = "data: http: https:"
	}
	html := s.inline(r, inbox, msg)

	return web.HTML(`<!DOCTYPE html><base target="_blank">`+html).
		WithHeader("Content-Security-Policy", fmt.Sprintf(
			"default-src 'none'; style-src 'unsafe-inline' %[1]s; img-src %[1]s; font-src %[1]s; form-action 'none'; base-uri 'none'; sandbox allow-popups allow-popups-to-escape-sandbox",
			images)).
		WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("Cache-Control", "no-store")
}

// inline swaps each cid: link in msg's HTML for its part's content.
func (s *server) inline(r *web.Request, inbox settings.Inbox, msg store.Message) string {
	parts := map[string]int64{}
	for _, a := range msg.Attachments {
		if a.ContentID != "" {
			parts[strings.ToLower(a.ContentID)] = a.ID
		}
	}
	if len(parts) == 0 {
		return msg.HTML
	}

	// An image the HTML shows twice is read and encoded once.
	embedded := map[int64]string{}
	return cid.ReplaceAllStringFunc(msg.HTML, func(link string) string {
		match := cid.FindStringSubmatch(link)
		id, ok := parts[strings.ToLower(match[2])]
		if !ok {
			return link
		}
		data, seen := embedded[id]
		if !seen {
			a, err := s.store.Attachment(r, inbox.Name, msg.ID, id)
			if err == nil && imageType.MatchString(a.ContentType) {
				data = "data:" + a.ContentType + ";base64," + base64.StdEncoding.EncodeToString(a.Content)
			}
			embedded[id] = data
		}
		if data == "" {
			return link
		}

		return match[1] + data
	})
}

// messageSource returns the raw message as text, under a policy that keeps
// it from running if opened on its own.
func (s *server) messageSource(r *web.Request) *web.Response {
	inbox, id, res := s.target(r)
	if res != nil {
		return res
	}
	msg, err := s.store.Get(r, inbox.Name, id)
	if err != nil {
		return failure(err)
	}

	return web.Text(string(msg.Raw)).
		WithHeader("Content-Security-Policy", "default-src 'none'; sandbox").
		WithHeader("Cache-Control", "no-store")
}

func (s *server) downloadMessage(r *web.Request) *web.Response {
	inbox, id, res := s.target(r)
	if res != nil {
		return res
	}
	msg, err := s.store.Get(r, inbox.Name, id)
	if err != nil {
		return failure(err)
	}

	return web.Attachment(inbox.Slug()+"-"+strconv.FormatInt(id, 10)+".eml", bytes.NewReader(msg.Raw))
}

// downloadAttachment always downloads, so an HTML or SVG attachment never
// runs as a page of the inbox.
func (s *server) downloadAttachment(r *web.Request) *web.Response {
	inbox, id, res := s.target(r)
	if res != nil {
		return res
	}
	attachment, err := r.PathInt("attachment")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	a, err := s.store.Attachment(r, inbox.Name, id, attachment)
	if err != nil {
		return failure(err)
	}
	name := a.Filename
	if name == "" {
		name = "attachment-" + strconv.FormatInt(a.ID, 10)
	}

	return web.Attachment(name, bytes.NewReader(a.Content)).
		WithHeader("Content-Type", "application/octet-stream")
}
