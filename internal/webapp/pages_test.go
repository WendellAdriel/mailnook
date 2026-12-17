package webapp_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const richMessage = "From: Shop <shop@example.com>\r\nTo: ana@example.com\r\nSubject: Shipped\r\nMIME-Version: 1.0\r\n" +
	"Content-Type: multipart/related; boundary=b\r\n\r\n" +
	"--b\r\nContent-Type: text/html\r\n\r\n" +
	`<img src="cid:logo@shop"><img src="https://tracker.example/p.gif"><iframe src="cid:page@shop"></iframe><script>alert(1)</script><p>Logo: cid:logo@shop</p>` + "\r\n" +
	"--b\r\nContent-Type: image/png\r\nContent-ID: <logo@shop>\r\nContent-Transfer-Encoding: base64\r\n\r\naGVsbG8=\r\n" +
	"--b\r\nContent-Type: text/html\r\nContent-ID: <page@shop>\r\n\r\n<script>alert(2)</script>\r\n" +
	"--b--\r\n"

func TestMessageHTMLRunsNoScriptAndLoadsRemoteImagesOnlyWhenAsked(t *testing.T) {
	app, messages := newApp(t)
	id := save(t, messages, "Shop", richMessage)
	path := fmt.Sprintf("/inboxes/shop/messages/%d/html", id)

	res := get(t, app, path)
	if res.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", path, res.Code, res.Body)
	}
	policy := res.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "img-src data:;", "sandbox allow-popups"} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy %q is missing %q", policy, want)
		}
	}
	if strings.Contains(policy, "allow-scripts") || strings.Contains(policy, "allow-same-origin") {
		t.Errorf("policy %q lets the message run script or reach the inbox", policy)
	}
	body := res.Body.String()
	if !strings.Contains(body, `<img src="data:image/png;base64,aGVsbG8=">`) {
		t.Errorf("the inline image wasn't embedded:\n%s", body)
	}
	if !strings.Contains(body, "<p>Logo: cid:logo@shop</p>") {
		t.Errorf("a cid: link in the text was rewritten:\n%s", body)
	}
	if !strings.Contains(body, `src="cid:page@shop"`) {
		t.Errorf("an inline part that isn't an image was embedded:\n%s", body)
	}

	allowed := get(t, app, path+"?images=1").Header().Get("Content-Security-Policy")
	if !strings.Contains(allowed, "img-src data: http: https:;") || strings.Contains(allowed, "script-src") {
		t.Errorf("with ?images=1 the policy is %q, want remote images and still no script", allowed)
	}
}

func TestTheMessagePageOffersToLoadRemoteImages(t *testing.T) {
	app, messages := newApp(t)
	id := save(t, messages, "Shop", richMessage)

	body := get(t, app, fmt.Sprintf("/inboxes/shop/messages/%d", id)).Body.String()
	if !strings.Contains(body, "Remote images and styles are blocked") || !strings.Contains(body, `sandbox="allow-popups allow-popups-to-escape-sandbox"`) {
		t.Errorf("the message page doesn't frame the HTML in a sandbox with the remote images notice:\n%s", body)
	}
}

func TestAttachmentsAlwaysDownload(t *testing.T) {
	app, messages := newApp(t)
	id := save(t, messages, "Shop", "From: a@example.com\r\nSubject: Report\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n"+
		"--b\r\nContent-Type: text/plain\r\n\r\nSee attached\r\n"+
		"--b\r\nContent-Type: text/html\r\nContent-Disposition: attachment; filename=report.html\r\n\r\n<script>alert(1)</script>\r\n--b--\r\n")
	msg, err := messages.Get(t.Context(), "Shop", id)
	if err != nil || len(msg.Attachments) != 1 {
		t.Fatalf("Get = %+v, %v; want one attachment", msg.Attachments, err)
	}

	res := get(t, app, fmt.Sprintf("/inboxes/shop/messages/%d/attachments/%d", id, msg.Attachments[0].ID))
	if res.Code != http.StatusOK || res.Body.String() != "<script>alert(1)</script>" {
		t.Fatalf("GET attachment = %d %q, want the file", res.Code, res.Body)
	}
	if got := res.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") || !strings.Contains(got, "report.html") {
		t.Errorf("Content-Disposition = %q, want a download named report.html", got)
	}
	if got := res.Header().Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("Content-Type = %q, want application/octet-stream so the browser never renders it", got)
	}
}

func TestOpeningAMessageMarksItRead(t *testing.T) {
	app, messages := newApp(t)
	opened := save(t, messages, "Shop", "From: a@example.com\r\nSubject: Opened\r\n\r\nHi\r\n")
	save(t, messages, "Shop", "From: a@example.com\r\nSubject: Waiting\r\n\r\nHi\r\n")
	save(t, messages, "Admin", "From: a@example.com\r\nSubject: Elsewhere\r\n\r\nHi\r\n")

	res := get(t, app, fmt.Sprintf("/inboxes/shop/messages/%d", opened))
	if res.Code != http.StatusOK {
		t.Fatalf("GET message = %d: %s", res.Code, res.Body)
	}
	if body := res.Body.String(); !strings.Contains(body, "<title>(2) Opened · Shop · Mailnook</title>") {
		t.Errorf("the title doesn't count the 2 unread messages left in every inbox:\n%s", body)
	}
	msg, err := messages.Get(t.Context(), "Shop", opened)
	if err != nil || !msg.Read {
		t.Errorf("after opening, Read = %v (%v), want true", msg.Read, err)
	}
}

func TestPagesOfAnUnknownInboxOrMessageAreNotFound(t *testing.T) {
	app, messages := newApp(t)
	id := save(t, messages, "Admin", "From: a@example.com\r\nSubject: Admin only\r\n\r\nHi\r\n")

	for _, path := range []string{"/inboxes/nope", fmt.Sprintf("/inboxes/shop/messages/%d", id), "/inboxes/shop/messages/x"} {
		if res := get(t, app, path); res.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, res.Code)
		}
	}
}
