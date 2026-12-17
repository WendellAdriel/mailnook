package webapp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/WendellAdriel/mailnook/internal/store"
)

func TestTheAPIIsClosedToOtherWebsites(t *testing.T) {
	app, _ := newApp(t)

	res := get(t, app, "/api/inboxes", "Origin", "https://evil.example")
	if got := res.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want none", got)
	}

	preflight := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "http://127.0.0.1:9025/api/inboxes/shop/messages", nil)
	res = do(t, app, preflight, "Origin", "https://evil.example", "Access-Control-Request-Method", "POST")
	if got := res.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("preflight Access-Control-Allow-Origin = %q, want none", got)
	}
}

func TestOtherWebsitesCantEraseMail(t *testing.T) {
	app, messages := newApp(t)
	id := save(t, messages, "Shop", "From: a@example.com\r\nSubject: Keep me\r\n\r\nHi\r\n")

	// What a form on another site can send without asking first.
	for _, path := range []string{"/api/inboxes/shop/messages?_method=DELETE", "/inboxes/shop/clear", "/inboxes/shop/messages/1/delete"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1:9025"+path, strings.NewReader("x=1"))
		if res := do(t, app, req, "Content-Type", "application/x-www-form-urlencoded"); res.Code < 400 {
			t.Errorf("a cross-site POST %s = %d, want it refused", path, res.Code)
		}
	}
	if _, err := messages.Get(t.Context(), "Shop", id); err != nil {
		t.Errorf("the message is gone: %v", err)
	}
}

func TestOnlyLocalHostNamesReachTheInbox(t *testing.T) {
	app, _ := newApp(t)

	for host, want := range map[string]int{
		"127.0.0.1:9025":        http.StatusOK,
		"[::1]:9025":            http.StatusOK,
		"localhost:9025":        http.StatusOK,
		"mail.localhost:9025":   http.StatusOK,
		"evil.example:9025":     http.StatusMisdirectedRequest,
		"localhost.evil:9025":   http.StatusMisdirectedRequest,
		"127.0.0.1.nip.io:9025": http.StatusMisdirectedRequest,
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+host+"/api/inboxes", nil)
		if res := do(t, app, req); res.Code != want {
			t.Errorf("GET /api/inboxes for host %s = %d, want %d", host, res.Code, want)
		}
	}
}

func TestWaitAnswersAtOnceWhenAMessageAlreadyMatches(t *testing.T) {
	app, messages := newApp(t)
	save(t, messages, "Shop", "From: a@example.com\r\nTo: Ana <ana@example.com>\r\nSubject: Welcome Ana\r\n\r\nHi\r\n")
	want := save(t, messages, "Shop", "From: a@example.com\r\nTo: Bea <bea@example.com>\r\nSubject: Welcome Bea\r\n\r\nHi\r\n")

	res := get(t, app, "/api/inboxes/shop/wait?to=bea&subject=WELCOME&timeout=0")
	var got store.Message
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got.ID != want {
		t.Errorf("wait = %d %s, want message %d", res.Code, res.Body, want)
	}
}

func TestWaitAnswersWithTheMessageThatArrivesForIt(t *testing.T) {
	app, messages := newApp(t)
	save(t, messages, "Shop", "From: a@example.com\r\nTo: ana@example.com\r\nSubject: Welcome Ana\r\n\r\nHi\r\n")

	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- get(t, app, "/api/inboxes/shop/wait?to=AUDIT@&subject=welcome&timeout=5s") }()

	// Nothing matches yet, so the wait is still open.
	select {
	case res := <-done:
		t.Fatalf("wait answered %d %s before a message matched", res.Code, res.Body)
	case <-time.After(100 * time.Millisecond):
	}
	save(t, messages, "Admin", "From: a@example.com\r\nTo: ana@example.com\r\nSubject: Welcome Bea\r\n\r\nHi\r\n", "audit@example.com")
	save(t, messages, "Shop", "From: a@example.com\r\nTo: bea@example.com\r\nSubject: Receipt\r\n\r\nHi\r\n", "audit@example.com")
	want := save(t, messages, "Shop", "From: a@example.com\r\nTo: bea@example.com\r\nSubject: Welcome Bea\r\n\r\nHi\r\n", "audit@example.com")

	res := <-done
	var got store.Message
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("wait = %d %s (%v), want the message", res.Code, res.Body, err)
	}
	if got.ID != want || got.Inbox != "Shop" {
		t.Errorf("wait returned message %d in %s, want %d in Shop", got.ID, got.Inbox, want)
	}
}

func TestWaitGivesUpAfterItsTimeout(t *testing.T) {
	app, _ := newApp(t)

	start := time.Now()
	res := get(t, app, "/api/inboxes/shop/wait?subject=never&timeout=0.05")
	if res.Code != http.StatusNotFound || !strings.Contains(res.Body.String(), "No matching message arrived in 50ms") {
		t.Errorf("wait = %d %s, want a 404 that names the timeout", res.Code, res.Body)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("wait took %s, want about 50ms", elapsed)
	}

	if res := get(t, app, "/api/inboxes/shop/wait?timeout=2m"); res.Code != http.StatusUnprocessableEntity {
		t.Errorf("a timeout over a minute = %d, want 422", res.Code)
	}
}

func TestMessagesDeliveredOverHTTPKeepTheirBccRecipients(t *testing.T) {
	app, messages := newApp(t)
	raw := "From: Go <go@example.com>\r\nTo: bob@example.com\r\nSubject: Over HTTP\r\n\r\nHi Bob\r\n"
	deliver := func(contentType string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"http://127.0.0.1:9025/api/inboxes/admin/messages?bcc=audit@example.com", strings.NewReader(raw))
		return do(t, app, req, "Content-Type", contentType)
	}

	if res := deliver("text/plain"); res.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a text/plain body = %d, want 415 so web pages can't post mail", res.Code)
	}

	res := deliver("message/rfc822")
	var created store.Summary
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil || res.Code != http.StatusCreated {
		t.Fatalf("deliver = %d %s (%v), want 201", res.Code, res.Body, err)
	}
	got, err := messages.Get(t.Context(), "Admin", created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Over HTTP" || len(got.To) != 1 || got.To[0].Address != "bob@example.com" ||
		len(got.Bcc) != 1 || got.Bcc[0].Address != "audit@example.com" || string(got.Raw) != raw {
		t.Errorf("stored %+v, want the raw message to bob with audit in Bcc", got.Summary)
	}
}
