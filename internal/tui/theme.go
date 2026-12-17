package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// palette is a theme's colors, taken from /dev/null TUI's themes.
type palette struct {
	shell, ink, muted, hairline, accent, wash, danger, success, warning string
}

// coral is the brand color, the same in every theme.
const coral = "#FF6B4A"

var (
	// Mailnook's own look: the web inbox's charcoal, with lime for focus.
	defaultDark     = palette{shell: "#15171c", ink: "#e7e9ee", muted: "#8b92a1", hairline: "#2f3440", accent: "#c6f432", wash: "#242832", danger: "#ff6b4a", success: "#9ece6a", warning: "#e0af68"}
	defaultLight    = palette{shell: "#f6f7f8", ink: "#15171c", muted: "#5b616b", hairline: "#e1e4e8", accent: "#c2410c", wash: "#eef0f2", danger: "#c92a2a", success: "#2f8132", warning: "#9a6700"}
	dracula         = palette{shell: "#282a36", ink: "#f8f8f2", muted: "#8692b7", hairline: "#343746", accent: "#bd93f9", wash: "#44475a", danger: "#ff5555", success: "#50fa7b", warning: "#ffb86c"}
	catppuccinMocha = palette{shell: "#1e1e2e", ink: "#cdd6f4", muted: "#a6adc8", hairline: "#313244", accent: "#89b4fa", wash: "#45475a", danger: "#f38ba8", success: "#a6e3a1", warning: "#fab387"}
	catppuccinLatte = palette{shell: "#eff1f5", ink: "#4c4f69", muted: "#5c5f77", hairline: "#dce0e8", accent: "#1e66f5", wash: "#e6e9ef", danger: "#d20f39", success: "#327d22", warning: "#bc4a08"}
	tokyoNight      = palette{shell: "#1a1b26", ink: "#c0caf5", muted: "#a9b1d6", hairline: "#292e42", accent: "#7aa2f7", wash: "#283457", danger: "#f7768e", success: "#9ece6a", warning: "#ff9e64"}
	tokyoNightDay   = palette{shell: "#e1e2e7", ink: "#28458a", muted: "#5a6186", hairline: "#d0d5e3", accent: "#286dcb", wash: "#c4c8da", danger: "#b23c3c", success: "#526d35", warning: "#9c5100"}
	synthwave84     = palette{shell: "#262335", ink: "#ffffff", muted: "#848bbd", hairline: "#444251", accent: "#36f9f6", wash: "#37294d", danger: "#fe4652", success: "#72f1b8", warning: "#ff8b39"}
	oceanDrive      = palette{shell: "#141a33", ink: "#fff4ea", muted: "#a9a8cc", hairline: "#2e3560", accent: "#2de2e6", wash: "#2a2450", danger: "#ff4d6d", success: "#3ddc84", warning: "#ff9f43"}
	solarizedLight  = palette{shell: "#fdf6e3", ink: "#073642", muted: "#586e75", hairline: "#d7d6c8", accent: "#268bd2", wash: "#eee8d5", danger: "#d5302e", success: "#687700", warning: "#c34815"}
	rosePine        = palette{shell: "#191724", ink: "#e0def4", muted: "#908caa", hairline: "#403d52", accent: "#9ccfd8", wash: "#26233a", danger: "#eb6f92", success: "#9ccfd8", warning: "#f6c177"}
	rosePineDawn    = palette{shell: "#faf4ed", ink: "#534e73", muted: "#716c8c", hairline: "#dfdad9", accent: "#286983", wash: "#f2e9e1", danger: "#a2596e", success: "#45767f", warning: "#966421"}
	gitHubLight     = palette{shell: "#ffffff", ink: "#1f2328", muted: "#656d76", hairline: "#d0d7de", accent: "#0969da", wash: "#f6f8fa", danger: "#cf222e", success: "#1a7f37", warning: "#9a6700"}
	ayuLight        = palette{shell: "#fcfcfc", ink: "#53575c", muted: "#6f747b", hairline: "#e7e8e9", accent: "#338ecf", wash: "#f3f4f5", danger: "#b65656", success: "#5e7d00", warning: "#966c2d"}
	nord            = palette{shell: "#2e3440", ink: "#eceff4", muted: "#9aa3b5", hairline: "#4c566a", accent: "#88c0d0", wash: "#3b4252", danger: "#d08a91", success: "#a3be8c", warning: "#ebcb8b"}
	kanagawa        = palette{shell: "#1f1f28", ink: "#dcd7ba", muted: "#8a887c", hairline: "#363646", accent: "#7e9cd8", wash: "#2a2a37", danger: "#e46876", success: "#98bb6c", warning: "#ffa066"}
)

// theme is a named look with one palette, or a dark and a light one that
// follow the terminal's background.
type theme struct {
	name, label string
	dark, light *palette
}

var themes = []theme{
	{name: "auto", label: "Auto", dark: &defaultDark, light: &defaultLight},
	{name: "dark", label: "Mailnook Dark", dark: &defaultDark},
	{name: "light", label: "Mailnook Light", light: &defaultLight},
	{name: "ayu-light", label: "Ayu Light", light: &ayuLight},
	{name: "catppuccin-latte", label: "Catppuccin Latte", light: &catppuccinLatte},
	{name: "catppuccin-mocha", label: "Catppuccin Mocha", dark: &catppuccinMocha},
	{name: "dracula", label: "Dracula", dark: &dracula},
	{name: "github-light", label: "GitHub Light", light: &gitHubLight},
	{name: "kanagawa", label: "Kanagawa", dark: &kanagawa},
	{name: "nord", label: "Nord", dark: &nord},
	{name: "ocean-drive", label: "Ocean Drive", dark: &oceanDrive},
	{name: "rose-pine", label: "Rosé Pine", dark: &rosePine},
	{name: "rose-pine-dawn", label: "Rosé Pine Dawn", light: &rosePineDawn},
	{name: "solarized-light", label: "Solarized Light", light: &solarizedLight},
	{name: "synthwave84", label: "Synthwave '84", dark: &synthwave84},
	{name: "tokyonight-day", label: "Tokyo Night Day", light: &tokyoNightDay},
	{name: "tokyonight-night", label: "Tokyo Night", dark: &tokyoNight},
}

// Themes lists the names --theme accepts.
func Themes() []string {
	names := make([]string, len(themes))
	for i, t := range themes {
		names[i] = t.name
	}

	return names
}

// themeNamed returns the theme called name, or auto.
func themeNamed(name string) theme {
	if i := slices.IndexFunc(themes, func(t theme) bool { return t.name == name }); i >= 0 {
		return themes[i]
	}

	return themes[0]
}

// palette returns the dark or light palette, or the theme's only one.
func (t theme) palette(dark bool) palette {
	if (dark && t.dark != nil) || t.light == nil {
		return *t.dark
	}

	return *t.light
}

// follows reports whether the theme follows the terminal's background.
func (t theme) follows() bool { return t.dark != nil && t.light != nil }

// SavedTheme returns the theme the picker last saved to file, or "" when
// there's none or it names a theme that no longer exists.
func SavedTheme(file string) string {
	data, err := os.ReadFile(file) //nolint:gosec // Mailnook's own settings.
	if name := strings.TrimSpace(string(data)); err == nil && slices.Contains(Themes(), name) {
		return name
	}

	return ""
}

func saveTheme(file, name string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}

	return os.WriteFile(file, []byte(name+"\n"), 0o600)
}

func fg(color string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color))
}
