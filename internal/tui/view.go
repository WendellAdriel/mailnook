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
	"github.com/WendellAdriel/mailnook/internal/store"
)

// bars draws a chart cell filled by eighths, from empty to full.
var bars = []rune(" ▁▂▃▄▅▆▇█")

// sideBySideWidth is the narrowest terminal that shows the message list and
// the open message next to each other, as the web inbox does.
const sideBySideWidth = 96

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
	default:
		body = m.inboxView(p, height)
	}
	body = lipgloss.NewStyle().Width(m.width).Height(height).MaxHeight(height).Render(body)
	if m.picker != nil {
		box := m.pickerView(p, height)
		x, y := max((m.width-lipgloss.Width(box))/2, 0), max((height-lipgloss.Height(box))/2, 0)
		body = lipgloss.NewCompositor(lipgloss.NewLayer(body), lipgloss.NewLayer(box).X(x).Y(y).Z(1)).Render()
	}

	page := lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	frame := lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.ink)).Background(lipgloss.Color(p.shell)).
		Width(m.width).Height(m.height).MaxWidth(m.width).MaxHeight(m.height)

	v := tea.NewView(frame.Render(page))
	// Styles end with a reset to the terminal's colors, so those become the
	// theme's too, once the terminal said what its own background is.
	if m.settled {
		v.BackgroundColor, v.ForegroundColor = lipgloss.Color(p.shell), lipgloss.Color(p.ink)
	}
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

// header draws the brand and the web inbox's address, then a tab per inbox
// underlined like the web inbox's, with the open one in coral.
func (m model) header(p palette) string {
	width := max(m.width-2, 1)
	brand := fg(coral).Bold(true).Render("mailnook") + " " + fg(p.muted).Render(m.options.Version)
	switch {
	case m.updating:
		brand += "  " + fg(p.accent).Render(m.icons.update+" updating to "+m.latest+"…")
	case m.latest != "":
		brand += "  " + fg(p.accent).Render(m.icons.update+" "+m.latest+" is out, press u to update")
	}
	web := fg(p.muted).Render(m.options.WebURL)
	top := ansi.Truncate(brand, width, "…")
	if gap := width - ansi.StringWidth(brand) - ansi.StringWidth(web); gap >= 1 {
		top = brand + strings.Repeat(" ", gap) + web
	}

	var tabs, lines []string
	for tab := range len(m.inboxes) + 1 {
		label := m.tabLabel(p, tab)
		w := lipgloss.Width(label)
		line := fg(p.hairline).Render(strings.Repeat("─", w))
		if tab == m.tab {
			line = fg(coral).Render(strings.Repeat("━", w))
		}
		tabs, lines = append(tabs, label), append(lines, line)
	}
	tabLine := ansi.Truncate(strings.Join(tabs, "  "), width, "…")
	underline := strings.Join(lines, fg(p.hairline).Render("──"))
	underline = ansi.Truncate(underline, width, "") + fg(p.hairline).Render(strings.Repeat("─", max(width-ansi.StringWidth(underline), 0)))

	return lipgloss.NewStyle().Padding(0, 1).Render(top + "\n" + tabLine + "\n" + underline)
}

func (m model) tabLabel(p palette, tab int) string {
	ink, bold := p.muted, false
	if tab == m.tab {
		ink, bold = p.ink, true
	}
	if tab == 0 {
		return " " + fg(ink).Bold(bold).Render(m.icons.dashboard+" Dashboard") + " "
	}
	in := m.inboxes[tab-1]
	label := " " + fg(p.muted).Render(strconv.Itoa(tab)+" ") + fg(ink).Bold(bold).Render(in.Name) + fg(p.muted).Render(" :"+strconv.Itoa(in.Port))
	if unread := m.counts[in.Name].Unread; unread > 0 {
		label += " " + badge(p, unread)
	}

	return label + " "
}

// badge is the accent unread count the web inbox shows next to names.
func badge(p palette, n int) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(p.shell)).Background(lipgloss.Color(p.accent)).Bold(true).Render(" " + strconv.Itoa(n) + " ")
}

func (m model) footer(p palette) string {
	width := max(m.width-2, 1)
	var line string
	switch {
	case m.filtering:
		line = prompt(p, fg(p.accent).Render("/")+m.filterText+fg(p.accent).Render("▏"), width,
			chip{label: "Search", key: "enter"}, chip{label: "Cancel", key: "esc"})
	case m.confirmClear:
		line = prompt(p, fg(p.danger).Render("Delete every message in "+m.inboxes[m.tab-1].Name+"?"), width,
			chip{label: "Delete them", key: "y", danger: true, pinned: true}, chip{label: "Keep them", key: "any key"})
	case m.confirmUpdate:
		line = prompt(p, fg(p.danger).Render("Mail is kept in memory, so restarting to update clears it."), width,
			chip{label: "Update", key: "y", danger: true, pinned: true}, chip{label: "Wait", key: "any key"})
	case m.notice != "":
		line = fg(p.warning).Render(m.notice)
	default:
		line = chipRow(m.chips(), width, p)
	}

	return lipgloss.NewStyle().Padding(0, 1).Render(fg(p.hairline).Render(strings.Repeat("─", width)) + "\n" + ansi.Truncate(line, width, "…"))
}

// prompt draws a question and the chips that answer it in what's left.
func prompt(p palette, question string, width int, chips ...chip) string {
	return question + "  " + chipRow(chips, width-lipgloss.Width(question)-2, p)
}

// chips are the actions the footer offers where the user is.
func (m model) chips() []chip {
	quit := chip{label: "Quit", key: "q", pinned: true}
	var chips []chip
	switch {
	case m.picker != nil:
		return []chip{{label: "Preview", key: "j/k"}, {label: "Keep", key: "enter", pinned: true}, {label: "Cancel", key: "esc", pinned: true}}
	case m.help, m.notes != "":
		return []chip{{label: "Close", key: "any key", pinned: true}}
	case m.tab == 0:
		chips = []chip{{label: "Inbox", key: "1-9"}, {label: "Next tab", key: "tab"}, {label: "Web inbox", key: "w"}, {label: "Theme", key: "t"}, {label: "Help", key: "?"}, quit}
	case m.reading != nil && m.readerFocus:
		chips = []chip{{label: "Scroll", key: "j/k"}, {label: "View", key: "v"}, {label: "Open in browser", key: "o"}, {label: "Delete", key: "d", danger: true}, {label: "Theme", key: "t"}, {label: "Back", key: "esc", pinned: true}}
	default:
		chips = []chip{{label: "Read", key: "enter"}, {label: "Move", key: "j/k"}, {label: "Filter", key: "/"}, {label: "Open", key: "o"}, {label: "Delete", key: "d", danger: true}, {label: "Clear inbox", key: "c", danger: true}, {label: "Web inbox", key: "w"}, {label: "Theme", key: "t"}, {label: "Help", key: "?"}, quit}
	}
	if m.latest != "" && !m.updating {
		chips = append([]chip{{label: "Update to " + m.latest, key: "u"}}, chips...)
	}

	return chips
}

// dashboardView draws the web dashboard's cards: one for all inboxes, then
// one per inbox, each with its counts and a chart of the last hour. The
// session log fills what's left.
func (m model) dashboardView(p palette, height int) string {
	width := max(m.width-2, 20)
	var total store.Count
	for _, c := range m.counts {
		total.Total += c.Total
		total.Unread += c.Unread
		total.Bytes += c.Bytes
	}
	blocks := []string{m.card(p, "All inboxes", 0, m.snap.Total, total, width, 4, true)}

	cols := min(max((width+2)/40, 1), 3, max(len(m.inboxes), 1))
	cardWidth := (width - (cols-1)*2) / cols
	var row []string
	for i, in := range m.inboxes {
		if len(row) > 0 {
			row = append(row, "  ")
		}
		row = append(row, m.card(p, in.Name, in.Port, m.inboxStats(in.Name), m.counts[in.Name], cardWidth, 2, false))
		if len(row) == cols*2-1 || i == len(m.inboxes)-1 {
			blocks = append(blocks, lipgloss.JoinHorizontal(lipgloss.Top, row...))
			row = nil
		}
	}
	cards := strings.Join(blocks, "\n")

	rows := []string{cards, "", fg(p.ink).Bold(true).Render("Sessions")}
	room := height - lipgloss.Height(cards) - 3
	if len(m.log) == 0 && room > 0 {
		rows = append(rows, fg(p.muted).Render("Nothing yet. Point an app at "+smtpAddress(m.options.Host, m.firstPort())+" over SMTP."))
	}
	for i := len(m.log) - 1; i >= 0 && room > 0; i, room = i-1, room-1 {
		rows = append(rows, ansi.Truncate(m.logLine(p, m.log[i]), width, "…"))
	}

	return lipgloss.NewStyle().Padding(1, 1, 0).Render(strings.Join(rows, "\n"))
}

func (m model) inboxStats(name string) stats.Inbox {
	for _, in := range m.snap.Inboxes {
		if in.Name == name {
			return in
		}
	}

	return stats.Inbox{PerMinute: make([]int, stats.Minutes)}
}

// card draws one dashboard card width cells wide, border included.
func (m model) card(p palette, name string, port int, in stats.Inbox, count store.Count, width, chartHeight int, total bool) string {
	inner := max(width-4, 10)
	title := fg(p.ink).Bold(true).Render(name)
	if port > 0 {
		title += fg(p.muted).Render(" :" + strconv.Itoa(port))
	}
	if count.Unread > 0 {
		title += " " + badge(p, count.Unread)
	}
	last := "none yet"
	if in.Last != nil {
		last = ago(m.now, *in.Last)
	}
	refused := fg(p.ink).Bold(true).Render(strconv.Itoa(in.Failed))
	if in.Failed > 0 {
		refused = fg(p.danger).Bold(true).Render(strconv.Itoa(in.Failed))
	}
	value := func(n int) string { return fg(p.ink).Bold(true).Render(strconv.Itoa(n)) }
	figures := flow(p, inner,
		[2]string{"RECEIVED", value(in.Received)},
		[2]string{"LAST HOUR", value(in.LastHour)},
		[2]string{"STORED", value(count.Total) + fg(p.muted).Render(" · "+number.FileSize(count.Bytes))},
		[2]string{"REFUSED", refused},
		[2]string{"LAST MESSAGE", fg(p.ink).Bold(true).Render(last)},
	)

	lines := []string{title, ""}
	lines = append(lines, figures...)
	lines = append(lines, "")
	lines = append(lines, chart(p, in.PerMinute, inner, chartHeight)...)
	lines = append(lines, axis(p, in.PerMinute, inner))
	for i, line := range lines {
		lines[i] = fit(line, inner)
	}

	border := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(p.hairline)).Padding(0, 1)
	if total {
		border = border.BorderLeftForeground(lipgloss.Color(p.accent))
	}

	return border.Render(strings.Join(lines, "\n"))
}

// flow lays out labeled figures in rows that fit in width, three cells apart,
// as the web cards do: a muted label over each value.
func flow(p palette, width int, figures ...[2]string) []string {
	var rows []string
	var labels, values strings.Builder
	used := 0
	flush := func() {
		if used > 0 {
			rows = append(rows, labels.String(), values.String())
		}
		labels.Reset()
		values.Reset()
		used = 0
	}
	for _, f := range figures {
		w := max(ansi.StringWidth(f[0]), lipgloss.Width(f[1]))
		if used > 0 && used+3+w > width {
			flush()
		}
		if used > 0 {
			labels.WriteString("   ")
			values.WriteString("   ")
			used += 3
		}
		labels.WriteString(fg(p.muted).Render(f[0]) + strings.Repeat(" ", w-ansi.StringWidth(f[0])))
		values.WriteString(f[1] + strings.Repeat(" ", w-lipgloss.Width(f[1])))
		used += w
	}
	flush()

	return rows
}

// chart draws messages per minute as bars height rows tall, oldest minute on
// the left. Each minute takes the same share of width.
func chart(p palette, perMinute []int, width, height int) []string {
	if len(perMinute) > width {
		perMinute = perMinute[len(perMinute)-width:]
	}
	cell := max(width/max(len(perMinute), 1), 1)
	peak := 0
	for _, n := range perMinute {
		peak = max(peak, n)
	}
	lines := make([]string, height)
	for row := range height {
		var b strings.Builder
		b.WriteString(strings.Repeat(" ", max(width-cell*len(perMinute), 0)))
		for _, n := range perMinute {
			filled := 0
			if peak > 0 && n > 0 {
				filled = max(n*height*8/peak, 1)
			}
			eighths := min(max(filled-(height-1-row)*8, 0), 8)
			bar := strings.Repeat(string(bars[eighths]), max(cell-1, 1))
			gap := strings.Repeat(" ", cell-ansi.StringWidth(bar))
			switch {
			case eighths > 0:
				b.WriteString(fg(p.accent).Render(bar) + gap)
			case row == height-1:
				// An empty minute still shows on the baseline, as on the web.
				b.WriteString(fg(p.hairline).Render(strings.Repeat("▁", ansi.StringWidth(bar))) + gap)
			default:
				b.WriteString(bar + gap)
			}
		}
		lines[row] = b.String()
	}

	return lines
}

// axis labels the chart: how far back it starts, its peak and now.
func axis(p palette, perMinute []int, width int) string {
	shown := min(len(perMinute), width)
	peak := 0
	for _, n := range perMinute[len(perMinute)-shown:] {
		peak = max(peak, n)
	}
	left, middle, right := strconv.Itoa(max(shown-1, 0))+" min ago", "peak "+strconv.Itoa(peak)+"/min", "now"
	room := width - len(left) - len(middle) - len(right)
	if room < 2 {
		return fg(p.muted).Render(left + strings.Repeat(" ", max(width-len(left)-len(right), 1)) + right)
	}

	return fg(p.muted).Render(left + strings.Repeat(" ", room/2) + middle + strings.Repeat(" ", room-room/2) + right)
}

// fit truncates or pads line to exactly width cells.
func fit(line string, width int) string {
	line = ansi.Truncate(line, width, "…")
	return line + strings.Repeat(" ", max(width-lipgloss.Width(line), 0))
}

func (m model) firstPort() int {
	if len(m.inboxes) == 0 {
		return 0
	}

	return m.inboxes[0].Port
}

func (m model) logLine(p palette, e events.Event) string {
	at := fg(p.muted).Render(e.At.Local().Format("15:04:05"))
	inbox := fg(p.accent).Render(fmt.Sprintf("%-12s", ansi.Truncate(e.Inbox, 12, "…")))
	mark := fg(p.success).Render(m.icons.received)
	if e.Kind == events.SessionFailed {
		mark = fg(p.danger).Render(m.icons.refused)
	}

	return at + "  " + mark + " " + inbox + " " + oneLine(describe(e))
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

// sideBySide reports whether the terminal is wide enough for the message
// list and the open message at once.
func (m model) sideBySide() bool { return m.width >= sideBySideWidth }

// listWidth is the sidebar's width, which takes a third of the screen.
func (m model) listWidth() int {
	if !m.sideBySide() {
		return max(m.width-2, 10)
	}

	return min(max((m.width-2)/3, 34), 48)
}

// readerWidth is the open message's width, next to the sidebar or alone.
func (m model) readerWidth() int {
	if !m.sideBySide() {
		return max(m.width-2, 10)
	}

	return m.width - 2 - m.listWidth() - 3
}

// inboxView draws an inbox as the web inbox does: the list on the left and
// the open message on the right, or one of them on a narrow terminal.
func (m model) inboxView(p palette, height int) string {
	room := max(height-1, 1)
	pad := lipgloss.NewStyle().Padding(1, 1, 0)
	if !m.sideBySide() {
		if m.reading != nil && m.readerFocus {
			return pad.Render(m.readerView(p, m.readerWidth(), room))
		}
		return pad.Render(m.listView(p, m.listWidth(), room))
	}

	rule := p.hairline
	if m.reading != nil && m.readerFocus {
		rule = p.accent
	}
	separator := fg(rule).Render(strings.TrimSuffix(strings.Repeat("│\n", room), "\n"))
	right := fg(p.muted).Render("Select a message and press enter to read it.")
	if m.reading != nil {
		right = m.readerView(p, m.readerWidth(), room)
	}

	return pad.Render(lipgloss.JoinHorizontal(lipgloss.Top, m.listView(p, m.listWidth(), room), " ", separator, " ", right))
}

// listView draws the sidebar: three lines per message, as on the web, with
// the selected one on the wash and a coral bar.
func (m model) listView(p palette, width, height int) string {
	in := m.inboxes[m.tab-1]
	var rows []string
	if in.filter != "" {
		rows = append(rows, fit(fg(p.accent).Render("Filter: "+in.filter)+fg(p.muted).Render("  esc clears"), width), "")
	}
	if len(in.messages) == 0 {
		hint := "No mail yet. Send to " + smtpAddress(m.options.Host, in.Port) + " over SMTP and it shows up here."
		if in.filter != "" {
			hint = "No messages match the filter."
		}
		rows = append(rows, fg(p.muted).Render(ansi.Wrap(hint, width, " ")))

		return strings.Join(rows, "\n")
	}

	const perMessage = 4
	room := max((height-len(rows))/perMessage, 1)
	first := max(min(in.cursor-room/2, len(in.messages)-room), 0)
	for i := first; i < len(in.messages) && i < first+room; i++ {
		rows = append(rows, m.listRow(p, in.messages[i], i == in.cursor, width)...)
		rows = append(rows, fg(p.hairline).Render(strings.Repeat("─", width)))
	}

	return strings.Join(rows, "\n")
}

func (m model) listRow(p palette, msg store.Summary, selected bool, width int) []string {
	background, bar := "", " "
	if selected {
		background, bar = p.wash, "▌"
	}
	mark := " "
	if !msg.Read {
		mark = m.icons.unread
	}
	from := msg.From.Name
	if from == "" {
		from = msg.From.Address
	}
	subject := msg.Subject
	if subject == "" {
		subject = "(no subject)"
	}
	to := "to (nobody)"
	if len(msg.To) > 0 {
		to = "to " + name(msg.To[0])
		if len(msg.To) > 1 {
			to += fmt.Sprintf(" and %d more", len(msg.To)-1)
		}
	}
	when := ago(m.now, msg.ReceivedAt)
	room := max(width-3-ansi.StringWidth(when)-1, 4)

	return []string{
		paint(background, width,
			segment{text: bar, color: coral},
			segment{text: mark + " ", color: p.accent, bold: true},
			segment{text: fit(oneLine(from), room), color: p.ink, bold: !msg.Read},
			segment{text: " " + when, color: p.muted}),
		paint(background, width, segment{text: bar, color: coral}, segment{text: "  " + oneLine(subject), color: p.ink, bold: !msg.Read}),
		paint(background, width, segment{text: bar, color: coral}, segment{text: "  " + oneLine(to), color: p.muted}),
	}
}

func name(a message.Address) string {
	if a.Name != "" {
		return a.Name
	}

	return a.Address
}

func (m model) bodyHeight(header, footer string) int {
	return max(m.height-lipgloss.Height(header)-lipgloss.Height(footer), 1)
}

// maxScroll is how far the open message scrolls before its last line shows
// at the bottom.
func (m model) maxScroll() int {
	p := m.theme.palette(m.dark)
	head, lines := m.reader(p, m.readerWidth())
	room := max(m.bodyHeight(m.header(p), m.footer(p))-1-len(head), 1)

	return max(len(lines)-room, 0)
}

func (m model) readerView(p palette, width, height int) string {
	head, lines := m.reader(p, width)
	room := max(height-len(head), 1)
	start := min(m.scroll, max(len(lines)-room, 0))
	shown := lines[start:min(start+room, len(lines))]

	return strings.Join(head, "\n") + "\n" + strings.Join(shown, "\n")
}

// reader returns the open message's header lines, ending with its view tabs,
// and the lines of the view that's open.
func (m model) reader(p palette, width int) (head, lines []string) {
	msg := m.reading
	width = max(width, 10)
	subject := msg.Subject
	if subject == "" {
		subject = "(no subject)"
	}
	head = []string{fg(p.ink).Bold(true).Render(ansi.Truncate(oneLine(subject), width, "…"))}
	field := func(label, value string) {
		if value != "" {
			head = append(head, fg(p.muted).Render(fmt.Sprintf("%-9s", label))+ansi.Truncate(oneLine(value), width-9, "…"))
		}
	}
	field("From", address(msg.From))
	field("To", joinAddresses(msg.To))
	field("Cc", joinAddresses(msg.Cc))
	field("Bcc", joinAddresses(msg.Bcc))
	field("Received", msg.ReceivedAt.Local().Format("Mon, Jan 2 2006 15:04:05")+" · "+number.FileSize(msg.Size))
	head = append(head, "", m.viewTabs(p, width), fg(p.hairline).Render(strings.Repeat("─", width)))

	var text string
	switch m.view {
	case headersView:
		for _, h := range msg.Headers {
			wrapped := ansi.Wrap(clean(h.Name+": "+h.Value), width, " ")
			label := len(clean(h.Name)) + 1
			lines = append(lines, strings.Split(fg(p.muted).Render(wrapped[:label])+wrapped[label:], "\n")...)
		}

		return head, lines
	case sourceView:
		text = string(msg.Raw)
	case attachmentsView:
		var b strings.Builder
		for _, a := range msg.Attachments {
			filename := a.Filename
			if filename == "" {
				filename = "(unnamed)"
			}
			fmt.Fprintf(&b, "%s %s  %s · %s\n", m.icons.attachment, filename, a.ContentType, number.FileSize(a.Size))
		}
		text = b.String()
	default:
		text = msg.Text
		if strings.TrimSpace(text) == "" {
			text = "This message has no text body. Press o to read its HTML in the browser."
		}
	}
	text = clean(strings.ReplaceAll(text, "\r\n", "\n"))
	lines = strings.Split(strings.TrimRight(ansi.Wrap(text, width, " "), "\n"), "\n")

	return head, lines
}

// viewTabs draws the open message's tabs, as the web's Text, Headers and
// Source tabs.
func (m model) viewTabs(p palette, width int) string {
	labels := []string{"Text", "Headers", "Source"}
	if n := len(m.reading.Attachments); n > 0 {
		labels = append(labels, "Attachments "+strconv.Itoa(n))
	}
	parts := make([]string, len(labels))
	for i, label := range labels {
		if messageView(i) == m.view {
			parts[i] = lipgloss.NewStyle().Foreground(lipgloss.Color(p.ink)).Background(lipgloss.Color(p.wash)).Bold(true).Render(" " + label + " ")
		} else {
			parts[i] = fg(p.muted).Render(" " + label + " ")
		}
	}

	return ansi.Truncate(strings.Join(parts, " ")+"  "+fg(p.muted).Render("v switches"), width, "…")
}

func (m model) helpView(p palette) string {
	keys := [][2]string{
		{"tab", "next or previous tab, with shift"},
		{"1-9, 0", "an inbox, or the dashboard"},
		{"j/k", "move, or scroll the message"},
		{"enter", "read the message"},
		{"v", "switch the message's view"},
		{"esc", "back, or clear the filter"},
		{"/", "filter by from, to and subject"},
		{"o", "open the message in the browser"},
		{"w", "open the web inbox"},
		{"d", "delete the message"},
		{"c", "clear the inbox"},
		{"t", "pick a theme"},
		{"u", "install the update the header offers"},
		{"q", "quit and stop every inbox"},
	}
	key := lipgloss.NewStyle().Foreground(lipgloss.Color(p.accent)).Background(lipgloss.Color(p.wash)).Bold(true)
	rows := []string{fg(coral).Bold(true).Render("Keys"), ""}
	for _, k := range keys {
		rows = append(rows, key.Render(fmt.Sprintf(" %-7s", k[0]))+"  "+k[1])
	}

	return lipgloss.NewStyle().Padding(1, 2).Render(strings.Join(rows, "\n"))
}

func (m model) notesView(p palette) string {
	width := max(m.width-4, 10)
	rows := []string{
		fg(p.ink).Bold(true).Render("What's new in " + m.options.Version), "",
		ansi.Wrap(strings.TrimSpace(m.notes), width, " "),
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
