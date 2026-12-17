package tui

// icons are the glyphs the TUI draws: Nerd Font ones, or plain ones that
// work with any font.
type icons struct {
	dashboard, inbox, received, refused, unread, attachment, update string
}

var (
	nerdIcons  = icons{dashboard: "\uf0e4", inbox: "\uf01c", received: "\uf00c", refused: "\uf00d", unread: "\uf111", attachment: "\uf0c6", update: "\uf062"}
	plainIcons = icons{dashboard: "▦", inbox: "✉", received: "✓", refused: "✗", unread: "●", attachment: "⎘", update: "↑"}
)

// IconSets lists the names --icons accepts.
func IconSets() []string { return []string{"nerd", "plain"} }

func iconsNamed(name string) icons {
	if name == "plain" {
		return plainIcons
	}

	return nerdIcons
}
