package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"go.laravel.com/number"

	"github.com/WendellAdriel/mailnook/internal/events"
	"github.com/WendellAdriel/mailnook/internal/message"
	"github.com/WendellAdriel/mailnook/internal/stats"
)

// sparks draws a minute's share of the busiest minute.
var sparks = []rune(" ▁▂▃▄▅▆▇█")

func (m model) View() tea.View {
	p := m.theme.palette(m.dark)
	header, footer := m.header(p), m.footer(p)
	height := m.bodyHeight(header, footer)

	var body string
	switch {
	case m.help:
		body = m.helpView(p)
	case m.notes != "":
		body = m.notesView(p)
	case m.tab == 0:
		body = m.dashboardView(p, height)
	case m.reading != nil:
		body = m.readerView(p, height)
	default:
		body = m.listView(p, height)
	}
	body = lipgloss.NewStyle().Height(height).MaxHeight(height).Render(body)

	page := lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	frame := lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.ink)).Background(lipgloss.Color(p.shell)).
		Width(m.width).Height(m.height).MaxWidth(m.width).MaxHeight(m.height)

	v := tea.NewView(frame.Render(page))
	// Styles end with a reset to the terminal's colors, so those become the
	// theme's too.
	v.BackgroundColor, v.ForegroundColor = lipgloss.Color(p.shell), lipgloss.Color(p.ink)
	v.AltScreen = true
	v.WindowTitle = m.title()

	return v
}

func (m model) title() string {
	unread := 0
	for _, c := range m.counts {
		unread += c.Unread
	}
	if unread > 0 {
		return "(" + strconv.Itoa(unread) + ") Mailnook"
	}

	return "Mailnook"
}

func (m model) header(p palette) string {
	brand := fg(coral).Bold(true).Render("mailnook") + " " + fg(p.muted).Render(m.options.Version)
	switch {
	case m.updating:
		brand += "  " + fg(lime).Render(m.icons.update+" updating to "+m.latest+"…")
	case m.latest != "":
		brand += "  " + fg(lime).Render(m.icons.update+" "+m.latest+" is out, press u to update")
	}
	web := fg(p.muted).Render(m.options.WebURL)
	gap := m.width - ansi.StringWidth(brand) - ansi.StringWidth(web) - 2
	top := ansi.Truncate(brand, m.width-2, "…")
	if gap >= 1 {
		top = brand + strings.Repeat(" ", gap) + web
	}

	tabs := []string{m.tabLabel(p, 0, m.icons.dashboard+" Dashboard", 0)}
	for i, in := range m.inboxes {
		label := fmt.Sprintf("%d %s :%d", i+1, in.Name, in.Port)
		tabs = append(tabs, m.tabLabel(p, i+1, label, m.counts[in.Name].Unread))
	}
	line := ansi.Truncate(strings.Join(tabs, fg(p.hairline).Render("│")), m.width-2, "…")

	return lipgloss.NewStyle().Padding(0, 1).Render(top + "\n" + line + "\n" + fg(p.hairline).Render(strings.Repeat("─", max(m.width-2, 1))))
}

func (m model) tabLabel(p palette, tab int, label string, unread int) string {
	style := fg(p.muted).Padding(0, 1)
	if tab == m.tab {
		style = fg(p.ink).Background(lipgloss.Color(p.wash)).Bold(true).Padding(0, 1)
	}
	if unread > 0 {
		label += " " + fg(lime).Render(m.icons.unread+strconv.Itoa(unread))
	}

	return style.Render(label)
}

func (m model) footer(p palette) string {
	var text string
	switch {
	case m.filtering:
		text = fg(p.accent).Render("/") + m.filterText + fg(p.accent).Render("▏") + fg(p.muted).Render("  enter search · esc cancel")
	case m.confirmClear:
		text = fg(p.danger).Render(fmt.Sprintf("Delete every message in %s? y to confirm, any other key to keep them.", m.inboxes[m.tab-1].Name))
	case m.confirmUpdate:
		text = fg(p.danger).Render("Mail is kept in memory, so restarting to update clears it. y to update, any other key to wait.")
	case m.notice != "":
		text = fg(p.warning).Render(m.notice)
	case m.tab == 0:
		text = fg(p.muted).Render("tab/1-9 switch · w web inbox · ? help · q quit")
	case m.reading != nil:
		text = fg(p.muted).Render("j/k scroll · o open in browser · d delete · esc back · ? help")
	default:
		text = fg(p.muted).Render("j/k move · enter read · / filter · o open · d delete · c clear · ? help · q quit")
	}

	return lipgloss.NewStyle().Padding(0, 1).Render(fg(p.hairline).Render(strings.Repeat("─", max(m.width-2, 1))) + "\n" + ansi.Truncate(text, m.width-2, "…"))
}

func (m model) dashboardView(p palette, height int) string {
	width := m.width - 2
	var rows []string
	rows = append(rows, m.counterRow(p, "All inboxes", m.snap.Total, width, true))
	for _, in := range m.snap.Inboxes {
		rows = append(rows, m.counterRow(p, in.Name, in, width, false))
	}
	rows = append(rows, "", fg(p.muted).Bold(true).Render("Sessions"))

	room := max(height-len(rows)-1, 0)
	if len(m.log) == 0 {
		rows = append(rows, fg(p.muted).Render("Nothing yet. Point an app at "+smtpAddress(m.options.Host, m.firstPort())+" over SMTP."))
	}
	for i := len(m.log) - 1; i >= 0 && room > 0; i, room = i-1, room-1 {
		rows = append(rows, ansi.Truncate(m.logLine(p, m.log[i]), width, "…"))
	}

	return lipgloss.NewStyle().Padding(1, 1, 0).Render(strings.Join(rows, "\n"))
}

func (m model) firstPort() int {
	if len(m.inboxes) == 0 {
		return 0
	}

	return m.inboxes[0].Port
}

func (m model) counterRow(p palette, name string, in stats.Inbox, width int, total bool) string {
	label := fg(p.ink).Render(fmt.Sprintf("%-14s", ansi.Truncate(name, 14, "…")))
	if total {
		label = fg(lime).Bold(true).Render(fmt.Sprintf("%-14s", name))
	}
	last := "none yet"
	if in.Last != nil {
		last = ago(m.now, *in.Last)
	}
	refused := fg(p.muted).Render(fmt.Sprintf("%3d refused", in.Failed))
	if in.Failed > 0 {
		refused = fg(p.danger).Render(fmt.Sprintf("%3d refused", in.Failed))
	}
	counters := fmt.Sprintf(" %5d received %4d last hour ", in.Received, in.LastHour) + refused + fg(p.muted).Render("  last "+last)
	line := label + counters
	room := width - ansi.StringWidth(line) - 2
	if room >= 10 {
		line += "  " + fg(lime).Render(spark(in.PerMinute, room))
	}

	return ansi.Truncate(line, width, "…")
}

// spark draws the newest width minutes of history, one cell each.
func spark(perMinute []int, width int) string {
	if len(perMinute) > width {
		perMinute = perMinute[len(perMinute)-width:]
	}
	peak := 0
	for _, n := range perMinute {
		peak = max(peak, n)
	}
	var b strings.Builder
	for _, n := range perMinute {
		level := 0
		if peak > 0 && n > 0 {
			level = max(1, n*(len(sparks)-1)/peak)
		}
		b.WriteRune(sparks[level])
	}

	return b.String()
}

func (m model) logLine(p palette, e events.Event) string {
	at := fg(p.muted).Render(e.At.Local().Format("15:04:05"))
	inbox := fg(p.accent).Render(fmt.Sprintf("%-12s", ansi.Truncate(e.Inbox, 12, "…")))
	mark := fg(p.success).Render(m.icons.received)
	if e.Kind == events.SessionFailed {
		mark = fg(p.danger).Render(m.icons.refused)
	}

	return at + "  " + mark + " " + inbox + " " + describe(e)
}

func ago(now, at time.Time) string {
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return strconv.Itoa(max(int(d.Seconds()), 0)) + "s ago"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " min ago"
	case now.YearDay() == at.YearDay() && now.Year() == at.Year():
		return at.Local().Format("15:04")
	default:
		return at.Local().Format("Jan 2 15:04")
	}
}

func (m model) listView(p palette, height int) string {
	in := m.inboxes[m.tab-1]
	width := m.width - 2
	var rows []string
	if in.filter != "" {
		rows = append(rows, fg(p.accent).Render("Filter: "+in.filter)+fg(p.muted).Render("  esc clears"))
	}
	if len(in.messages) == 0 {
		hint := "No mail yet. Send to " + smtpAddress(m.options.Host, in.Port) + " over SMTP and it shows up here."
		if in.filter != "" {
			hint = "No messages match the filter."
		}
		rows = append(rows, "", fg(p.muted).Render(hint))

		return lipgloss.NewStyle().Padding(1, 1, 0).Render(strings.Join(rows, "\n"))
	}

	room := max(height-len(rows)-1, 1)
	first := max(min(in.cursor-room/2, len(in.messages)-room), 0)
	for i := first; i < len(in.messages) && i < first+room; i++ {
		msg := in.messages[i]
		style := lipgloss.NewStyle()
		if i == in.cursor {
			style = style.Background(lipgloss.Color(p.wash)).Foreground(lipgloss.Color(p.ink))
		}
		mark := "  "
		if !msg.Read {
			mark = m.icons.unread + " "
		}
		from := msg.From.Name
		if from == "" {
			from = msg.From.Address
		}
		subject := msg.Subject
		if subject == "" {
			subject = "(no subject)"
		}
		when := ago(m.now, msg.ReceivedAt)
		left := fmt.Sprintf("%-22s %s", ansi.Truncate(from, 22, "…"), subject)
		right := fmt.Sprintf("  %s  %9s", number.FileSize(msg.Size), when)
		left = ansi.Truncate(left, max(width-ansi.StringWidth(right)-2, 10), "…")
		left += strings.Repeat(" ", max(width-2-ansi.StringWidth(left)-ansi.StringWidth(right), 0))
		// Each part ends with a reset, so each carries the row's background
		// itself; otherwise the selection would stop at the first one.
		rows = append(rows, style.Bold(true).Foreground(lipgloss.Color(lime)).Render(mark)+
			style.Bold(!msg.Read).Render(left)+
			style.Foreground(lipgloss.Color(p.muted)).Render(right))
	}

	return lipgloss.NewStyle().Padding(1, 1, 0).Render(strings.Join(rows, "\n"))
}

func (m model) bodyHeight(header, footer string) int {
	return max(m.height-lipgloss.Height(header)-lipgloss.Height(footer), 1)
}

// maxScroll is how far the open message scrolls before its last line shows
// at the bottom.
func (m model) maxScroll() int {
	p := m.theme.palette(m.dark)
	head, lines := m.reader(p)

	return max(len(lines)-m.readerRoom(head, m.bodyHeight(m.header(p), m.footer(p))), 0)
}

func (m model) readerRoom(head []string, height int) int {
	return max(height-len(head)-1, 1)
}

func (m model) readerView(p palette, height int) string {
	head, lines := m.reader(p)
	room := m.readerRoom(head, height)
	start := min(m.scroll, max(len(lines)-room, 0))
	shown := lines[start:min(start+room, len(lines))]

	return lipgloss.NewStyle().Padding(1, 1, 0).Render(strings.Join(head, "\n") + "\n" + strings.Join(shown, "\n"))
}

// reader returns the open message's header lines and its wrapped text.
func (m model) reader(p palette) (head, lines []string) {
	msg := m.reading
	width := max(m.width-2, 10)
	subject := msg.Subject
	if subject == "" {
		subject = "(no subject)"
	}
	head = []string{fg(p.ink).Bold(true).Render(ansi.Truncate(subject, width, "…"))}
	field := func(name, value string) {
		if value != "" {
			head = append(head, fg(p.muted).Render(fmt.Sprintf("%-8s", name))+ansi.Truncate(value, width-8, "…"))
		}
	}
	field("From", address(msg.From))
	field("To", joinAddresses(msg.To))
	field("Cc", joinAddresses(msg.Cc))
	field("Bcc", joinAddresses(msg.Bcc))
	field("Date", msg.ReceivedAt.Local().Format("Mon, Jan 2 2006 15:04:05")+" · "+number.FileSize(msg.Size))
	if len(msg.Attachments) > 0 {
		names := make([]string, len(msg.Attachments))
		for i, a := range msg.Attachments {
			names[i] = a.Filename
			if names[i] == "" {
				names[i] = a.ContentType
			}
		}
		field(m.icons.attachment, strings.Join(names, ", "))
	}
	head = append(head, fg(p.hairline).Render(strings.Repeat("─", width)))

	text := msg.Text
	if strings.TrimSpace(text) == "" {
		text = "This message has no text body. Press o to read its HTML in the browser."
	}
	lines = strings.Split(ansi.Wrap(strings.ReplaceAll(text, "\r\n", "\n"), width, " "), "\n")

	return head, lines
}

func (m model) helpView(p palette) string {
	keys := [][2]string{
		{"tab, shift+tab", "next or previous tab"},
		{"1-9, 0", "an inbox, or the dashboard"},
		{"j/k, ↓/↑", "move, or scroll a message"},
		{"enter", "read the message"},
		{"esc", "back, or clear the filter"},
		{"/", "filter by from, to and subject"},
		{"o", "open the message in the browser"},
		{"w", "open the web inbox"},
		{"d", "delete the message"},
		{"c", "clear the inbox"},
		{"u", "install the update the header offers"},
		{"q, ctrl+c", "quit and stop every inbox"},
	}
	rows := []string{fg(p.ink).Bold(true).Render("Keys"), ""}
	for _, k := range keys {
		rows = append(rows, fg(p.accent).Render(fmt.Sprintf("%-16s", k[0]))+k[1])
	}
	rows = append(rows, "", fg(p.muted).Render("Press any key to close."))

	return lipgloss.NewStyle().Padding(1, 2).Render(strings.Join(rows, "\n"))
}

func (m model) notesView(p palette) string {
	width := max(m.width-4, 10)
	rows := []string{
		fg(p.ink).Bold(true).Render("What's new in " + m.options.Version), "",
		ansi.Wrap(strings.TrimSpace(m.notes), width, " "), "",
		fg(p.muted).Render("Press any key to close."),
	}

	return lipgloss.NewStyle().Padding(1, 2).Render(strings.Join(rows, "\n"))
}

func address(a message.Address) string {
	if a.Name == "" {
		return a.Address
	}

	return a.Name + " <" + a.Address + ">"
}

func joinAddresses(list []message.Address) string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = address(a)
	}

	return strings.Join(out, ", ")
}
