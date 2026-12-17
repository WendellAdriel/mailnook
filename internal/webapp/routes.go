package webapp

import (
	"io/fs"
	"net/http"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	settings "github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/store"
)

// server answers the web inbox and the JSON API.
type server struct {
	store   *store.Store
	hub     *events.Hub
	inboxes []settings.Inbox
}

func (s *server) webRoutes(route *routing.Router, _ *config.Config) {
	assets, _ := fs.Sub(resources, "assets")
	route.Assets("mailnook", assets)

	route.Get("/", func(*web.Request) *web.Response {
		return web.Redirect("/inboxes/" + s.inboxes[0].Slug())
	})
	route.Get("/live", s.live)
	route.Prefix("/inboxes/{inbox}").Group(func(route *routing.Router) {
		route.Get("/", s.showInbox)
		route.Delete("/messages", s.clearInbox)
		route.Get("/messages/{message}", s.showMessage)
		route.Delete("/messages/{message}", s.deleteMessage)
		route.Get("/messages/{message}/html", s.messageHTML)
		route.Get("/messages/{message}/source", s.messageSource)
		route.Get("/messages/{message}/download", s.downloadMessage)
		route.Get("/messages/{message}/attachments/{attachment}", s.downloadAttachment)
	})
}

// inbox returns the inbox the request's {inbox} names, or a 404 that lists
// the inboxes there are.
func (s *server) inbox(r *web.Request) (settings.Inbox, *web.Response) {
	slug := r.PathValue("inbox")
	slugs := make([]string, len(s.inboxes))
	for i, inbox := range s.inboxes {
		if inbox.Slug() == slug {
			return inbox, nil
		}
		slugs[i] = inbox.Slug()
	}

	return settings.Inbox{}, web.Abortf(http.StatusNotFound, "There's no inbox %q. Try %s.", slug, strings.Join(slugs, ", "))
}

// target returns the inbox and the message id the request names, or the
// response for a request that names neither.
func (s *server) target(r *web.Request) (settings.Inbox, int64, *web.Response) {
	inbox, res := s.inbox(r)
	if res != nil {
		return inbox, 0, res
	}
	id, err := r.PathInt("message")
	if err != nil {
		return inbox, 0, web.Abort(http.StatusNotFound)
	}

	return inbox, id, nil
}

// failure turns a store error into a 404 for a missing message, or a 500.
func failure(err error) *web.Response {
	if store.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}

	return web.Fail(err)
}
