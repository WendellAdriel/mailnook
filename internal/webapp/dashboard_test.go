package webapp_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/WendellAdriel/mailnook/internal/stats"
)

func TestTheDashboardCountsEachInboxAndTheTotal(t *testing.T) {
	app, messages := newApp(t)
	save(t, messages, "Shop", "From: a@example.com\r\nSubject: One\r\n\r\nHi\r\n")
	save(t, messages, "Shop", "From: a@example.com\r\nSubject: Two\r\n\r\nHi\r\n")
	save(t, messages, "Admin", "From: a@example.com\r\nSubject: Three\r\n\r\nHi\r\n")

	// The counts follow the event hub, a moment behind the store.
	var snap stats.Snapshot
	for deadline := time.Now().Add(2 * time.Second); snap.Total.Received < 3 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		res := get(t, app, "/api/stats")
		if err := json.Unmarshal(res.Body.Bytes(), &snap); err != nil {
			t.Fatalf("GET /api/stats = %d %s: %v", res.Code, res.Body, err)
		}
	}
	if len(snap.Inboxes) != 2 || snap.Inboxes[0].Name != "Shop" || snap.Inboxes[0].Received != 2 || snap.Inboxes[1].Received != 1 || snap.Total.LastHour != 3 {
		t.Fatalf("stats = %+v, want Shop 2 and Admin 1, all in the last hour", snap)
	}

	res := get(t, app, "/")
	if res.Code != http.StatusOK {
		t.Fatalf("GET / = %d: %s", res.Code, res.Body)
	}
	body := res.Body.String()
	for _, want := range []string{"<title>(3) Dashboard · Mailnook</title>", `href="/inboxes/shop"`, `href="/inboxes/admin"`, "<dt>Stored</dt><dd>3 "} {
		if !strings.Contains(body, want) {
			t.Errorf("the dashboard is missing %q", want)
		}
	}
}
