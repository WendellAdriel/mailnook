package tui

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// chip is an action and the key that runs it, drawn as /dev/null TUI draws
// them: the label on the hairline, then the key in the accent color.
type chip struct {
	label, key string
	// danger draws the label in the danger color, for actions that delete.
	danger bool
	// pinned chips stay when a narrow terminal drops the others.
	pinned bool
}

func (c chip) view(p palette) string {
	ink := p.ink
	if c.danger {
		ink = p.danger
	}
	label := lipgloss.NewStyle().Foreground(lipgloss.Color(ink)).Background(lipgloss.Color(p.hairline))
	key := lipgloss.NewStyle().Foreground(lipgloss.Color(p.accent)).Background(lipgloss.Color(p.wash)).Bold(true)

	return label.Render(" "+c.label+" ") + key.Render(" "+c.key+" ")
}

// chipRow draws the chips two cells apart, dropping unpinned ones from the
// end until the rest fit in width.
func chipRow(chips []chip, width int, p palette) string {
	shown := append([]chip(nil), chips...)
	for rowWidth(shown, p) > width {
		last := -1
		for i, c := range shown {
			if !c.pinned {
				last = i
			}
		}
		if last < 0 {
			break
		}
		shown = append(shown[:last], shown[last+1:]...)
	}
	parts := make([]string, len(shown))
	for i, c := range shown {
		parts[i] = c.view(p)
	}

	return ansi.Truncate(strings.Join(parts, "  "), max(width, 0), "…")
}

func rowWidth(chips []chip, p palette) int {
	width := 0
	for i, c := range chips {
		if i > 0 {
			width += 2
		}
		width += lipgloss.Width(c.view(p))
	}

	return width
}

// segment is a piece of text in a row that paint draws.
type segment struct {
	text, color string
	bold        bool
}

// paint draws segments on one background and pads the row to width. Every
// styled piece ends with a reset, so each carries the background itself.
func paint(background string, width int, segments ...segment) string {
	base := lipgloss.NewStyle()
	if background != "" {
		base = base.Background(lipgloss.Color(background))
	}
	var b strings.Builder
	used := 0
	for _, s := range segments {
		text := ansi.Truncate(s.text, max(width-used, 0), "…")
		used += ansi.StringWidth(text)
		b.WriteString(base.Foreground(lipgloss.Color(s.color)).Bold(s.bold).Render(text))
	}
	if used < width {
		b.WriteString(base.Render(strings.Repeat(" ", width-used)))
	}

	return b.String()
}

// oneLine cleans text for a field drawn on one line: a decoded subject or
// name can hold line breaks.
func oneLine(text string) string {
	return strings.Join(strings.Fields(clean(text)), " ")
}

// clean makes text from a message safe to draw: a subject or body could
// carry escape sequences that move the cursor or change the terminal.
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n':
			return r
		case '\t':
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, ansi.Strip(text))
}
