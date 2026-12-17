// Package tui draws Mailnook's terminal UI: a dashboard with every SMTP
// session, and a tab per inbox to read, delete and clear mail. Without a
// terminal, Plain prints the same events one line each.
package tui

import (
	"context"
	"errors"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/WendellAdriel/mailnook/internal/browser"
	"github.com/WendellAdriel/mailnook/internal/config"
	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/stats"
	"github.com/WendellAdriel/mailnook/internal/store"
)

// Options is what the terminal UI shows and acts on.
type Options struct {
	Version string
	// Host is the address the inboxes listen on.
	Host string
	// WebURL is the web inbox's address, which w and o open.
	WebURL  string
	Inboxes []config.Inbox
	Store   *store.Store
	Hub     *events.Hub
	Stats   *stats.Stats
	// Theme and Icons name a theme from Themes and a set from IconSets.
	Theme string
	Icons string
	// ThemeFile is where the theme picker saves its choice, or "" to keep
	// it for this run only.
	ThemeFile string
	// Open opens a link in the browser. Nil uses browser.Open.
	Open    func(ctx context.Context, link string) error
	Updates Updates
}

// Updates checks for and installs new releases. Nil functions turn the
// update banner off.
type Updates struct {
	// Check returns a release newer than the running one, or "".
	Check func(ctx context.Context) (string, error)
	// Install installs the newest release and returns its version.
	Install func(ctx context.Context) (string, error)
	// Restart reports that Run's caller can start the new binary in place.
	Restart bool
	// ForgetsMail reports that restarting loses the mail, because it's kept
	// in memory, so u asks first.
	ForgetsMail bool
	// Notes returns what changed in the running release the first time it
	// runs after an update, and "" otherwise.
	Notes func() string
}

// Run draws the terminal UI until the user quits or ctx is done. It reports
// whether an update was installed and the caller should restart Mailnook.
func Run(ctx context.Context, options Options) (restart bool, err error) {
	received, stop := options.Hub.Subscribe(1024)
	defer stop()

	final, err := tea.NewProgram(newModel(ctx, options, received), tea.WithContext(ctx)).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil || errors.Is(err, tea.ErrInterrupted) {
		return false, nil
	}
	m, ok := final.(model)

	return err == nil && ok && m.restart, err
}

// logSize is how many session lines the dashboard keeps.
const logSize = 200

// listLimit is how many messages an inbox tab lists.
const listLimit = 500

type model struct {
	ctx      context.Context
	options  Options
	received <-chan events.Event

	theme theme
	dark  bool
	// settled is set once the terminal reported its own background, or
	// the first tick found it won't. Later reports show Mailnook's colors.
	settled bool
	icons   icons

	width, height int
	// tab is 0 for the dashboard, or 1 + the inbox's index.
	tab     int
	inboxes []inbox
	// log holds the newest session lines last.
	log    []events.Event
	snap   stats.Snapshot
	counts map[string]store.Count
	now    time.Time

	help         bool
	filtering    bool
	filterText   string
	confirmClear bool
	// confirmUpdate asks before an update restart loses the mail in memory.
	confirmUpdate bool
	// reading is the open message, or nil.
	reading *store.Message
	scroll  int
	// readerFocus sends the keys to the open message instead of the list.
	readerFocus bool
	// view is the open message's tab: its text, headers, source or
	// attachments.
	view messageView
	// picker is the open theme picker, or nil.
	picker *themePicker
	// notice is the last error or confirmation, shown in the footer.
	notice string

	// notes are the release notes, shown at start until a key closes them.
	notes string
	// latest is a newer release to install with u, or "".
	latest   string
	updating bool
	restart  bool
}

// messageView is a tab of the open message.
type messageView int

const (
	textView messageView = iota
	headersView
	sourceView
	attachmentsView
)

// inbox is one inbox tab's list.
type inbox struct {
	config.Inbox
	messages []store.Summary
	cursor   int
	filter   string
}

// show replaces the list. New mail and deletions move the rows, so the cursor
// stays on the message being read, or on the one it was on once the user moved it.
// A cursor at the top stays there to show the newest mail.
func (in *inbox) show(messages []store.Summary, open int64) {
	selected := open
	if selected == 0 && in.cursor > 0 && in.cursor < len(in.messages) {
		selected = in.messages[in.cursor].ID
	}
	in.messages = messages
	for i, msg := range messages {
		if msg.ID == selected {
			in.cursor = i
			return
		}
	}
	in.cursor = min(in.cursor, max(len(messages)-1, 0))
}

type (
	eventMsg events.Event
	tickMsg  time.Time
	listMsg  struct {
		index int
		// filter is the filter the list was loaded with, so a list for an
		// older one is dropped.
		filter   string
		messages []store.Summary
		err      error
	}
	countsMsg struct {
		counts map[string]store.Count
		err    error
	}
	openedMsg struct {
		message store.Message
		err     error
	}
	// doneMsg reports an action that changes nothing on screen by itself.
	doneMsg    struct{ err error }
	checkedMsg struct {
		latest string
		err    error
	}
	updatedMsg struct {
		version string
		err     error
	}
)

func newModel(ctx context.Context, options Options, received <-chan events.Event) model {
	if options.Open == nil {
		options.Open = browser.Open
	}
	m := model{
		ctx: ctx, options: options, received: received,
		theme: themeNamed(options.Theme), dark: true, icons: iconsNamed(options.Icons),
		width: 80, height: 24, now: time.Now(),
	}
	if options.Updates.Notes != nil {
		m.notes = options.Updates.Notes()
	}
	for _, each := range options.Inboxes {
		m.inboxes = append(m.inboxes, inbox{Inbox: each})
	}
	if options.Stats != nil {
		m.snap = options.Stats.Snapshot()
	}

	return m
}

func (m model) Init() tea.Cmd {
	// The background matters even for a fixed theme, since the picker can
	// switch to Auto.
	cmds := []tea.Cmd{m.wait(), tick(), m.loadCounts(), m.checkForUpdate(), tea.RequestBackgroundColor}
	for i := range m.inboxes {
		cmds = append(cmds, m.load(i))
	}

	return tea.Batch(cmds...)
}

func (m model) wait() tea.Cmd {
	return func() tea.Msg {
		e, ok := <-m.received
		if !ok {
			return nil
		}

		return eventMsg(e)
	}
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m model) load(index int) tea.Cmd {
	in := m.inboxes[index]

	return func() tea.Msg {
		messages, err := m.options.Store.List(m.ctx, in.Name, store.Filter{Search: in.filter, Limit: listLimit})
		return listMsg{index: index, filter: in.filter, messages: messages, err: err}
	}
}

func (m model) loadCounts() tea.Cmd {
	return func() tea.Msg {
		counts, err := m.options.Store.Counts(m.ctx)
		return countsMsg{counts: counts, err: err}
	}
}

// checkForUpdate asks for a newer release once, at start. A failed check
// stays quiet: it's no reason to interrupt reading mail.
func (m model) checkForUpdate() tea.Cmd {
	check := m.options.Updates.Check
	if check == nil {
		return nil
	}

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 15*time.Second)
		defer cancel()
		latest, err := check(ctx)
		return checkedMsg{latest: latest, err: err}
	}
}

func (m model) installUpdate() (tea.Model, tea.Cmd) {
	install := m.options.Updates.Install
	if m.latest == "" || m.updating || install == nil {
		return m, nil
	}
	m.updating, m.notice = true, "Updating to "+m.latest+"…"

	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 5*time.Minute)
		defer cancel()
		version, err := install(ctx)
		return updatedMsg{version: version, err: err}
	}
}

func (m model) index(name string) int {
	for i, in := range m.inboxes {
		if in.Name == name {
			return i
		}
	}

	return -1
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		if !m.settled {
			m.dark, m.settled = msg.IsDark(), true
		}
	case tickMsg:
		m.now, m.settled = time.Time(msg), true
		if m.options.Stats != nil {
			m.snap = m.options.Stats.Snapshot()
		}

		return m, tick()
	case eventMsg:
		return m.record(events.Event(msg))
	case listMsg:
		if msg.err != nil {
			m.notice = msg.err.Error()
			break
		}
		in := &m.inboxes[msg.index]
		if msg.filter == in.filter {
			var open int64
			if m.reading != nil && m.readerFocus && m.tab == msg.index+1 {
				open = m.reading.ID
			}
			in.show(msg.messages, open)
		}
	case countsMsg:
		if msg.err != nil {
			m.notice = msg.err.Error()
			break
		}
		m.counts = msg.counts
	case openedMsg:
		if msg.err != nil {
			m.notice = msg.err.Error()
			break
		}
		// Reading changes the unread marks and counts, which no event reports.
		i := m.index(msg.message.Inbox)
		if i < 0 {
			break
		}
		reload := tea.Batch(m.load(i), m.loadCounts())
		// A message that opens after its tab was left stays closed.
		if m.tab == i+1 {
			m.reading, m.scroll, m.view, m.readerFocus = &msg.message, 0, textView, true
		}

		return m, reload
	case doneMsg:
		if msg.err != nil {
			m.notice = msg.err.Error()
		}
	case checkedMsg:
		if msg.err == nil {
			m.latest = msg.latest
		}
	case updatedMsg:
		m.updating = false
		switch {
		case msg.err != nil:
			m.notice = "Couldn't update: " + msg.err.Error()
		case msg.version == "":
			m.latest, m.notice = "", "Mailnook is up to date."
		case m.options.Updates.Restart:
			m.restart = true
			return m, tea.Quit
		default:
			m.latest, m.notice = "", "Updated to "+msg.version+". Start mailnook again to use it."
		}
	case tea.KeyPressMsg:
		return m.press(msg)
	}

	return m, nil
}

// record adds an event to the session log and refreshes what it changed.
func (m model) record(e events.Event) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.wait(), m.loadCounts()}
	if e.Kind == events.MessageReceived || e.Kind == events.SessionFailed {
		m.log = append(m.log, e)
		if len(m.log) > logSize {
			m.log = m.log[len(m.log)-logSize:]
		}
	}
	if m.options.Stats != nil {
		m.snap = m.options.Stats.Snapshot()
	}
	if i := m.index(e.Inbox); i >= 0 && e.Kind != events.SessionFailed {
		cmds = append(cmds, m.load(i))
		gone := e.Kind == events.InboxCleared || e.Kind == events.MessageDeleted && m.reading != nil && m.reading.ID == e.MessageID
		if gone && m.tab == i+1 {
			m.reading, m.readerFocus = nil, false
		}
	}

	return m, tea.Batch(cmds...)
}

func (m model) press(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	name := key.String()
	if name == "ctrl+c" {
		return m, tea.Quit
	}
	switch {
	case m.picker != nil:
		return m.pressInPicker(name)
	case m.help, m.notes != "":
		m.help, m.notes = false, ""
		return m, nil
	case m.filtering:
		return m.typeFilter(key)
	case m.confirmClear:
		m.confirmClear = false
		if name == "y" {
			return m, m.clear()
		}
		m.notice = "Kept the inbox."
		return m, nil
	case m.confirmUpdate:
		m.confirmUpdate = false
		if name == "y" {
			return m.installUpdate()
		}
		m.notice = "Kept this version and its mail."
		return m, nil
	}

	m.notice = ""
	switch name {
	case "q":
		if m.updating {
			// Quitting mid-install would leave no word on whether it landed.
			m.notice = "Wait for the update to finish, or press ctrl+c to stop it."
			return m, nil
		}
		return m, tea.Quit
	case "?":
		m.help = true
	case "t":
		m.picker = newThemePicker(m.theme)
	case "w":
		return m, m.open(m.options.WebURL)
	case "u":
		if m.latest != "" && !m.updating && m.options.Updates.ForgetsMail {
			m.confirmUpdate = true
			return m, nil
		}
		return m.installUpdate()
	case "tab", "right", "l":
		m.switchTo((m.tab + 1) % (len(m.inboxes) + 1))
	case "shift+tab", "left", "h":
		m.switchTo((m.tab + len(m.inboxes)) % (len(m.inboxes) + 1))
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		if n, _ := strconv.Atoi(name); n <= len(m.inboxes) {
			m.switchTo(n)
		}
	case "0":
		m.switchTo(0)
	default:
		if m.tab > 0 {
			return m.pressInInbox(name)
		}
	}

	return m, nil
}

func (m *model) switchTo(tab int) {
	m.tab, m.reading, m.scroll, m.readerFocus = tab, nil, 0, false
}

func (m model) pressInInbox(name string) (tea.Model, tea.Cmd) {
	in := &m.inboxes[m.tab-1]
	if m.reading != nil && m.readerFocus {
		switch name {
		case "esc", "backspace":
			// Side by side, the message stays in view while the list takes
			// the keys again.
			m.readerFocus = false
			if !m.sideBySide() {
				m.reading = nil
			}
		case "v":
			m.view, m.scroll = (m.view+1)%m.views(), 0
		case "j", "down":
			m.scroll = min(m.scroll+1, m.maxScroll())
		case "k", "up":
			m.scroll = max(m.scroll-1, 0)
		case "o":
			return m, m.open(m.messageURL(m.reading.ID))
		case "d":
			id := m.reading.ID
			m.reading, m.readerFocus = nil, false
			return m, m.delete(id)
		}

		return m, nil
	}

	switch name {
	case "j", "down":
		in.cursor = min(in.cursor+1, max(len(in.messages)-1, 0))
	case "k", "up":
		in.cursor = max(in.cursor-1, 0)
	case "g", "home":
		in.cursor = 0
	case "G", "end":
		in.cursor = max(len(in.messages)-1, 0)
	case "/":
		m.filtering, m.filterText = true, in.filter
	case "esc":
		if in.filter != "" {
			in.filter = ""
			return m, m.load(m.tab - 1)
		}
		m.reading = nil
	case "c":
		if len(in.messages) > 0 || in.filter != "" {
			m.confirmClear = true
		}
	}
	if len(in.messages) == 0 {
		return m, nil
	}

	selected := in.messages[in.cursor]
	switch name {
	case "enter":
		return m, m.read(selected.ID)
	case "o":
		return m, m.open(m.messageURL(selected.ID))
	case "d":
		if m.reading != nil && m.reading.ID == selected.ID {
			m.reading = nil
		}
		return m, m.delete(selected.ID)
	}

	return m, nil
}

// views is how many tabs the open message has: Attachments only shows when
// it has some.
func (m model) views() messageView {
	if len(m.reading.Attachments) > 0 {
		return attachmentsView + 1
	}

	return attachmentsView
}

func (m model) typeFilter(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "esc":
		m.filtering = false
	case "enter":
		m.filtering = false
		in := &m.inboxes[m.tab-1]
		in.filter, in.cursor = m.filterText, 0
		return m, m.load(m.tab - 1)
	case "backspace":
		runes := []rune(m.filterText)
		m.filterText = string(runes[:max(len(runes)-1, 0)])
	default:
		m.filterText += key.Text
	}

	return m, nil
}

func (m model) messageURL(id int64) string {
	return m.options.WebURL + "/inboxes/" + m.inboxes[m.tab-1].Slug() + "/messages/" + strconv.FormatInt(id, 10)
}

func (m model) open(link string) tea.Cmd {
	return func() tea.Msg { return doneMsg{err: m.options.Open(m.ctx, link)} }
}

func (m model) read(id int64) tea.Cmd {
	name := m.inboxes[m.tab-1].Name

	return func() tea.Msg {
		if err := m.options.Store.MarkRead(m.ctx, name, id); err != nil {
			return openedMsg{err: err}
		}
		msg, err := m.options.Store.Get(m.ctx, name, id)

		return openedMsg{message: msg, err: err}
	}
}

// delete and clear publish events, which reload the lists.
func (m model) delete(id int64) tea.Cmd {
	name := m.inboxes[m.tab-1].Name

	return func() tea.Msg { return doneMsg{err: ignoreMissing(m.options.Store.Delete(m.ctx, name, id))} }
}

func (m model) clear() tea.Cmd {
	name := m.inboxes[m.tab-1].Name

	return func() tea.Msg { return doneMsg{err: m.options.Store.Clear(m.ctx, name)} }
}

func ignoreMissing(err error) error {
	if store.IsNotFound(err) {
		return nil
	}

	return err
}
