package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/message"
	"github.com/WendellAdriel/mailnook/internal/stats"
	"github.com/WendellAdriel/mailnook/internal/store"
)

func newTestModel(t *testing.T) (model, *store.Store) {
	t.Helper()
	hub := &events.Hub{}
	messages, err := store.New(t.Context(), "", hub)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = messages.Close() })
	for _, subject := range []string{"Order 41", "Welcome Ana", "Order 42"} {
		raw := "From: Shop <shop@example.com>\r\nTo: ana@example.com\r\nSubject: " + subject + "\r\n\r\nHi\r\n"
		if _, err := messages.Save(t.Context(), "Shop", 10, []byte(raw), message.Envelope{}); err != nil {
			t.Fatal(err)
		}
	}
	inboxes := []config.Inbox{{Name: "Shop", Port: 2525}, {Name: "Admin", Port: 2526}}
	m := newModel(t.Context(), Options{
		Inboxes: inboxes, Store: messages, Hub: hub, Stats: stats.New([]string{"Shop", "Admin"}, nil),
		WebURL: "http://127.0.0.1:9025", Open: func(context.Context, string) error { return nil },
	}, nil)
	m.width, m.height = 100, 30

	return update(t, m, m.load(0)()), messages
}

func update(t *testing.T, m model, msg tea.Msg) model {
	t.Helper()
	next, _ := m.Update(msg)

	return next.(model)
}

// press sends keys and runs the command the last one returns, which is how
// the program would deliver its result.
func press(t *testing.T, m model, keys ...string) model {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		key := tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		switch k {
		case "enter":
			key = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			key = tea.KeyPressMsg{Code: tea.KeyEscape}
		}
		var next tea.Model
		next, cmd = m.Update(key)
		m = next.(model)
	}
	if cmd != nil {
		if msg := cmd(); msg != nil {
			m = update(t, m, msg)
		}
	}

	return m
}

func TestClearingAnInboxAsksFirst(t *testing.T) {
	m, messages := newTestModel(t)

	m = press(t, m, "1", "c", "n")
	if left, _ := messages.List(t.Context(), "Shop", store.Filter{}); len(left) != 3 {
		t.Fatalf("after declining, %d messages are left, want 3", len(left))
	}
	if !strings.Contains(m.notice, "Kept") {
		t.Errorf("notice = %q, want it to say the inbox was kept", m.notice)
	}

	press(t, m, "c", "y")
	if left, _ := messages.List(t.Context(), "Shop", store.Filter{}); len(left) != 0 {
		t.Errorf("after confirming, %d messages are left, want 0", len(left))
	}
}

func TestTheFilterNarrowsTheListAndEscClearsIt(t *testing.T) {
	m, _ := newTestModel(t)

	m = press(t, m, "1", "/", "o", "r", "d", "e", "r", "enter")
	if got := len(m.inboxes[0].messages); got != 2 {
		t.Fatalf("filtered list has %d messages, want the 2 orders", got)
	}
	if view := m.View().Content; !strings.Contains(view, "Order 42") || strings.Contains(view, "Welcome Ana") {
		t.Errorf("the filtered view shows the wrong messages:\n%s", view)
	}

	m = press(t, m, "esc")
	if got := len(m.inboxes[0].messages); got != 3 {
		t.Errorf("after esc, the list has %d messages, want all 3", got)
	}
}

func TestReadingAMessageMarksItReadAndDeleteRemovesIt(t *testing.T) {
	m, messages := newTestModel(t)

	m = press(t, m, "1", "enter")
	if m.reading == nil || m.reading.Subject != "Order 42" {
		t.Fatalf("reading = %+v, want the newest message, Order 42", m.reading)
	}
	if got, _ := messages.Get(t.Context(), "Shop", m.reading.ID); !got.Read {
		t.Error("the message wasn't marked read")
	}

	id := m.reading.ID
	m = press(t, m, "d")
	if _, err := messages.Get(t.Context(), "Shop", id); !store.IsNotFound(err) {
		t.Errorf("after d, Get = %v, want not found", err)
	}
	if m.reading != nil {
		t.Error("the deleted message is still open")
	}
}

func TestTheCursorStaysOnItsMessageWhenMailArrives(t *testing.T) {
	m, messages := newTestModel(t)
	m = press(t, m, "1", "j")
	selected := m.inboxes[0].messages[m.inboxes[0].cursor]
	if selected.Subject != "Welcome Ana" {
		t.Fatalf("selected %q, want Welcome Ana", selected.Subject)
	}

	raw := "From: shop@example.com\r\nSubject: Newer\r\n\r\nHi\r\n"
	if _, err := messages.Save(t.Context(), "Shop", 10, []byte(raw), message.Envelope{}); err != nil {
		t.Fatal(err)
	}
	m = update(t, m, m.load(0)())

	m = press(t, m, "d")
	if _, err := messages.Get(t.Context(), "Shop", selected.ID); !store.IsNotFound(err) {
		t.Errorf("d didn't delete the selected message, Welcome Ana: Get = %v", err)
	}
	if left, _ := messages.List(t.Context(), "Shop", store.Filter{}); len(left) != 3 {
		t.Errorf("%d messages left, want 3", len(left))
	}
}

func TestAListForAnOlderFilterIsDropped(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, m, "1")
	stale := m.load(0)() // loaded without a filter

	m = press(t, m, "/", "4", "2", "enter")
	m = update(t, m, stale)
	if got := len(m.inboxes[0].messages); got != 1 {
		t.Errorf("after a stale list, the filtered tab shows %d messages, want 1", got)
	}
}

func TestAMessageThatOpensAfterItsTabWasLeftStaysClosed(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, m, "1")
	read := m.read(m.inboxes[0].messages[0].ID)

	m = press(t, m, "2")
	m = update(t, m, read())
	if m.reading != nil {
		t.Errorf("Admin's tab opened %q from Shop", m.reading.Subject)
	}
}

func TestTheHeaderOffersAnUpdateAndUInstallsIt(t *testing.T) {
	m, _ := newTestModel(t)
	installed := 0
	m.options.Updates = Updates{
		Install: func(context.Context) (string, error) { installed++; return "v0.2.0", nil },
		Restart: true,
	}
	m = press(t, m, "u")
	if installed != 0 {
		t.Fatal("u installed an update before one was offered")
	}

	m = update(t, m, checkedMsg{latest: "v0.2.0"})
	if header := m.header(m.theme.palette(m.dark)); !strings.Contains(header, "v0.2.0 is out, press u to update") {
		t.Errorf("the header doesn't offer v0.2.0:\n%s", header)
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	m = next.(model)
	next, quit := m.Update(cmd())
	m = next.(model)
	if installed != 1 || !m.restart {
		t.Fatalf("after u: %d installs, restart %v; want 1 install and a restart", installed, m.restart)
	}
	if _, ok := quit().(tea.QuitMsg); !ok {
		t.Error("an installed update didn't quit to restart")
	}
}

func TestAFailedUpdateKeepsTheOfferAndSaysWhy(t *testing.T) {
	m, _ := newTestModel(t)
	m.options.Updates.Install = func(context.Context) (string, error) { return "", errors.New("GitHub answered HTTP 503") }
	m = update(t, m, checkedMsg{latest: "v0.2.0"})

	m = press(t, m, "u")
	if m.restart || m.latest != "v0.2.0" || !strings.Contains(m.notice, "GitHub answered HTTP 503") {
		t.Errorf("after a failed update: restart %v, latest %q, notice %q", m.restart, m.latest, m.notice)
	}
}

func TestUpdatingAsksFirstWhenItWouldClearMailInMemory(t *testing.T) {
	m, _ := newTestModel(t)
	installed := 0
	m.options.Updates = Updates{
		Install:     func(context.Context) (string, error) { installed++; return "v0.2.0", nil },
		Restart:     true,
		ForgetsMail: true,
	}
	m = update(t, m, checkedMsg{latest: "v0.2.0"})

	m = press(t, m, "u", "n")
	if installed != 0 || m.restart {
		t.Fatal("u installed without asking, or after the answer was no")
	}
	m = press(t, m, "u", "y")
	if installed != 1 || !m.restart {
		t.Errorf("after u then y: %d installs, restart %v; want 1 and a restart", installed, m.restart)
	}
}

func TestQWaitsForAnUpdateInProgress(t *testing.T) {
	m, _ := newTestModel(t)
	m.options.Updates.Install = func(context.Context) (string, error) { return "v0.2.0", nil }
	m = update(t, m, checkedMsg{latest: "v0.2.0"})
	next, _ := m.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	m = next.(model)

	next, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd != nil {
		t.Error("q quit while the update was installing")
	}
	if header := next.(model).header(m.theme.palette(m.dark)); !strings.Contains(header, "updating to v0.2.0") {
		t.Errorf("the header doesn't show the update in progress:\n%s", header)
	}
}

func TestReleaseNotesShowAtStartUntilAKeyClosesThem(t *testing.T) {
	m, _ := newTestModel(t)
	m = newModel(t.Context(), Options{Version: "v0.2.0", Store: m.options.Store, Updates: Updates{Notes: func() string { return "Faster inboxes." }}}, nil)
	if !strings.Contains(m.View().Content, "What's new in v0.2.0") {
		t.Fatal("the notes don't show at start")
	}
	m = press(t, m, "x")
	if strings.Contains(m.View().Content, "What's new") {
		t.Error("the notes still show after a key")
	}
}

func TestPlainPrintsOneLinePerEvent(t *testing.T) {
	at := time.Date(2026, 12, 17, 10, 0, 0, 0, time.Local)
	sent := []events.Event{
		{Kind: events.MessageReceived, Inbox: "Shop", At: at, From: "shop@example.com", To: []string{"ana@example.com"}, Subject: "Hi", Size: 2048},
		{Kind: events.SessionFailed, Inbox: "Admin", At: at, Reason: "login refused for admin", Remote: "127.0.0.1:5000"},
	}
	for _, asJSON := range []bool{false, true} {
		received := make(chan events.Event, len(sent))
		for _, e := range sent {
			received <- e
		}
		close(received)
		var out bytes.Buffer
		if err := printEvents(t.Context(), &out, received, asJSON); err != nil {
			t.Fatal(err)
		}

		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 2 {
			t.Fatalf("json=%v printed %d lines, want 2:\n%s", asJSON, len(lines), out.String())
		}
		if asJSON {
			var got events.Event
			if err := json.Unmarshal([]byte(lines[1]), &got); err != nil || got.Reason != "login refused for admin" {
				t.Errorf("JSON line = %s (%v), want the refusal", lines[1], err)
			}
			continue
		}
		if want := `10:00:00  Shop         received  shop@example.com → ana@example.com  "Hi"  2 KB`; lines[0] != want {
			t.Errorf("line = %q, want %q", lines[0], want)
		}
		if !strings.Contains(lines[1], "refused   login refused for admin from 127.0.0.1:5000") {
			t.Errorf("line = %q, want the refusal and where it came from", lines[1])
		}
	}
}

func TestThePickerPreviewsThemesEscRestoresAndEnterSaves(t *testing.T) {
	m, _ := newTestModel(t)
	m.options.ThemeFile = filepath.Join(t.TempDir(), "mailnook", "theme")
	start := m.theme.name

	m = press(t, m, "t", "j")
	if m.theme.name == start {
		t.Fatalf("moving in the picker kept %q, want a preview of the next theme", start)
	}
	m = press(t, m, "esc")
	if m.picker != nil || m.theme.name != start {
		t.Fatalf("after esc, picker open = %v and theme = %q, want it closed on %q", m.picker != nil, m.theme.name, start)
	}

	m = press(t, m, "t", "j", "enter")
	if m.picker != nil || SavedTheme(m.options.ThemeFile) != m.theme.name || m.theme.name == start {
		t.Errorf("after enter, saved %q and theme is %q, want the new theme saved", SavedTheme(m.options.ThemeFile), m.theme.name)
	}
}

func TestNarrowFootersDropChipsButKeepPinnedOnes(t *testing.T) {
	m, _ := newTestModel(t)
	p := m.theme.palette(m.dark)
	chips := []chip{{label: "Read", key: "enter"}, {label: "Filter", key: "/"}, {label: "Quit", key: "q", pinned: true}}

	wide := ansi.Strip(chipRow(chips, 80, p))
	narrow := ansi.Strip(chipRow(chips, 20, p))
	if !strings.Contains(wide, "Filter") || !strings.Contains(wide, "Quit") {
		t.Errorf("wide row = %q, want every chip", wide)
	}
	if strings.Contains(narrow, "Filter") || !strings.Contains(narrow, "Quit") {
		t.Errorf("narrow row = %q, want Filter dropped and Quit kept", narrow)
	}
}

func TestNewMailTakesTheTopUnlessTheCursorMovedOrAMessageIsOpen(t *testing.T) {
	m, messages := newTestModel(t)
	m = press(t, m, "1")
	arrive := func(subject string) {
		t.Helper()
		raw := "From: shop@example.com\r\nSubject: " + subject + "\r\n\r\nHi\r\n"
		if _, err := messages.Save(t.Context(), "Shop", 10, []byte(raw), message.Envelope{}); err != nil {
			t.Fatal(err)
		}
		m = update(t, m, m.load(0)())
	}
	selected := func() string { return m.inboxes[0].messages[m.inboxes[0].cursor].Subject }

	arrive("Newer")
	if selected() != "Newer" {
		t.Errorf("with the cursor at the top, selected %q, want the new mail", selected())
	}

	m = press(t, m, "enter")
	arrive("Newest")
	if selected() != "Newer" || m.reading.Subject != "Newer" {
		t.Errorf("with Newer open, selected %q, want it to stay on Newer", selected())
	}

	m = press(t, m, "esc", "j")
	arrive("Latest")
	if selected() != "Order 42" {
		t.Errorf("after moving to Order 42, selected %q, want it to stay there", selected())
	}
}

func TestOnlyTheFirstBackgroundReportPicksLightOrDark(t *testing.T) {
	m, _ := newTestModel(t)
	if m.View().BackgroundColor != nil {
		t.Error("the view repaints the terminal before it reported its background")
	}

	m = update(t, m, tea.BackgroundColorMsg{Color: color.White})
	// A later report is Mailnook's own color, such as a dark theme's.
	m = update(t, m, tea.BackgroundColorMsg{Color: color.Black})
	if m.dark || m.View().BackgroundColor == nil {
		t.Errorf("dark = %v, want the terminal's first report, light, to hold", m.dark)
	}
}

func TestDeletingFromTheListBesideAnOpenMessageDeletesTheSelectedOne(t *testing.T) {
	m, messages := newTestModel(t)
	m = press(t, press(t, m, "1", "enter"), "esc", "j", "d")
	if m.reading == nil || m.reading.Subject != "Order 42" {
		t.Fatalf("reading = %+v, want Order 42 still open beside the list", m.reading)
	}

	m = update(t, m, m.load(0)())
	press(t, m, "d")
	left, _ := messages.List(t.Context(), "Shop", store.Filter{})
	if len(left) != 1 || left[0].Subject != "Order 42" {
		t.Errorf("left %+v, want only the open message, Order 42", left)
	}
}

func TestANarrowTerminalShowsTheListWhenItHasTheKeys(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, press(t, m, "1", "enter"), "esc")
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})
	if view := m.View().Content; !strings.Contains(view, "Welcome Ana") {
		t.Errorf("the narrow view hides the list that takes the keys:\n%s", view)
	}
}

func TestLineBreaksInASubjectKeepItsRowOnThreeLines(t *testing.T) {
	m, messages := newTestModel(t)
	raw := "From: =?utf-8?q?Evil=0AName?= <e@example.com>\r\nSubject: =?utf-8?q?line1=0Aline2?=\r\n\r\nHi\r\n"
	if _, err := messages.Save(t.Context(), "Shop", 10, []byte(raw), message.Envelope{}); err != nil {
		t.Fatal(err)
	}
	m = update(t, press(t, m, "1"), m.load(0)())

	row := strings.Join(m.listRow(m.theme.palette(m.dark), m.inboxes[0].messages[0], false, 40), "\n")
	if got := ansi.Strip(row); strings.Count(got, "\n") != 2 || !strings.Contains(got, "line1 line2") {
		t.Errorf("row = %q, want three lines with the subject on one", got)
	}
}
