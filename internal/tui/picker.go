package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// themePicker lists the themes in groups. Moving previews a theme, enter
// keeps it, and esc goes back to the one before.
type themePicker struct {
	rows     []pickerRow
	selected int
	before   theme
}

// pickerRow is a group heading, or a theme when heading is "".
type pickerRow struct {
	heading string
	theme   theme
}

func newThemePicker(current theme) *themePicker {
	tp := &themePicker{before: current}
	groups := []struct {
		heading string
		keep    func(theme) bool
	}{
		{"Follows your terminal", theme.follows},
		{"Dark", func(t theme) bool { return t.light == nil }},
		{"Light", func(t theme) bool { return t.dark == nil }},
	}
	for _, g := range groups {
		tp.rows = append(tp.rows, pickerRow{heading: g.heading})
		for _, t := range themes {
			if g.keep(t) {
				if t.name == current.name {
					tp.selected = len(tp.rows)
				}
				tp.rows = append(tp.rows, pickerRow{theme: t})
			}
		}
	}

	return tp
}

// move steps to the next theme up or down, past the headings.
func (tp *themePicker) move(step int) {
	for i := tp.selected + step; i >= 0 && i < len(tp.rows); i += step {
		if tp.rows[i].heading == "" {
			tp.selected = i
			return
		}
	}
}

func (m model) pressInPicker(name string) (tea.Model, tea.Cmd) {
	switch name {
	case "j", "down", "tab":
		m.picker.move(1)
	case "k", "up", "shift+tab":
		m.picker.move(-1)
	case "esc", "q", "t":
		m.theme, m.picker = m.picker.before, nil
		return m, nil
	case "enter":
		m.picker = nil
		if m.options.ThemeFile == "" {
			return m, nil
		}
		file, name := m.options.ThemeFile, m.theme.name
		return m, func() tea.Msg { return doneMsg{err: saveTheme(file, name)} }
	}
	m.theme = m.picker.rows[m.picker.selected].theme

	return m, nil
}

// pickerView draws the picker as a box of at most height rows.
func (m model) pickerView(p palette, height int) string {
	tp := m.picker
	width := 40
	rows := make([]string, 0, len(tp.rows))
	at := 0
	for i, row := range tp.rows {
		if row.heading != "" {
			if i > 0 {
				rows = append(rows, "")
			}
			rows = append(rows, paint("", width, segment{text: strings.ToUpper(row.heading), color: p.muted}))
			continue
		}
		background, mark, ink := "", "  ", p.ink
		if i == tp.selected {
			background, mark, ink, at = p.wash, "› ", p.accent, len(rows)
		}
		current := ""
		if row.theme.name == tp.before.name {
			current = " ✓"
		}
		label := paint(background, width-11, segment{text: mark, color: p.accent, bold: true}, segment{text: row.theme.label, color: ink, bold: i == tp.selected}, segment{text: current, color: p.muted})
		rows = append(rows, label+paint(background, 1)+m.swatch(row.theme))
	}

	// Keep the selection in view when the terminal is short.
	room := max(height-6, 3)
	first := max(min(at-room/2, len(rows)-room), 0)
	shown := rows[first:min(first+room, len(rows))]

	title := fg(coral).Bold(true).Render("Theme")
	if m.options.ThemeFile != "" {
		title += fg(p.muted).Render("  saved for next time")
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(p.accent)).
		BorderBackground(lipgloss.Color(p.shell)).Background(lipgloss.Color(p.shell)).
		Padding(0, 1)

	return box.Render(title + "\n\n" + strings.Join(shown, "\n"))
}

// swatch shows a theme's own colors: its background, then its accent,
// success, warning and danger.
func (m model) swatch(t theme) string {
	sp := t.palette(m.dark)
	var b strings.Builder
	for _, color := range []string{sp.shell, sp.accent, sp.success, sp.warning, sp.danger} {
		b.WriteString(lipgloss.NewStyle().Background(lipgloss.Color(color)).Render("  "))
	}

	return b.String()
}
