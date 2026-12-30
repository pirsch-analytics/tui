package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Theme names.
const (
	ThemeAuto            = "auto"
	ThemeDark            = "dark"
	ThemeLight           = "light"
	ThemeDarkColorblind  = "dark-colorblind"
	ThemeLightColorblind = "light-colorblind"
)

// Themes are the available themes (like the dashboard).
var Themes = []string{ThemeAuto, ThemeDark, ThemeLight, ThemeDarkColorblind, ThemeLightColorblind}

// Theme are the colors and styles of the dashboard.
type Theme struct {
	Name string
	Dark bool

	Primary             color.Color
	Secondary           color.Color
	Background          color.Color
	BackgroundSecondary color.Color
	Button              color.Color
	Accent              color.Color
	Green               color.Color
	Yellow              color.Color
	Orange              color.Color
	Red                 color.Color
	Border              color.Color
	BorderStrong        color.Color
	Bar                 color.Color
	BarSelected         color.Color
	Elevation           color.Color

	Text        lipgloss.Style
	Muted       lipgloss.Style
	Bold        lipgloss.Style
	Title       lipgloss.Style
	AccentText  lipgloss.Style
	Error       lipgloss.Style
	Positive    lipgloss.Style
	Negative    lipgloss.Style
	Panel       lipgloss.Style
	PanelFocus  lipgloss.Style
	Modal       lipgloss.Style
	TabActive   lipgloss.Style
	TabInactive lipgloss.Style
	Selected    lipgloss.Style
	ButtonStyle lipgloss.Style
	Key         lipgloss.Style
	Chip        lipgloss.Style
	Logo        lipgloss.Style
}

var (
	black  = lipgloss.Color("#000000")
	white  = lipgloss.Color("#ffffff")
	beige  = lipgloss.Color("#f8f5ed")
	green  = lipgloss.Color("#6ece9d")
	yellow = lipgloss.Color("#ffda6e")
	orange = lipgloss.Color("#f7a66b")
	red    = lipgloss.Color("#e87b7b")

	cbBlue    = lipgloss.Color("#0173B2")
	cbOrange  = lipgloss.Color("#DE8F05")
	cbCyan    = lipgloss.Color("#029E73")
	cbMagenta = lipgloss.Color("#CC78BC")
)

// NewTheme returns the theme for the name. The auto theme uses dark or light depending on the terminal background.
func NewTheme(name string, darkBackground bool) *Theme {
	if name == ThemeAuto || name == "" {
		name = ThemeLight

		if darkBackground {
			name = ThemeDark
		}
	}

	t := &Theme{Name: name}

	switch name {
	case ThemeLight, ThemeLightColorblind:
		t.Primary = black
		t.Secondary = lipgloss.Color("#707070")
		t.Background = beige
		t.BackgroundSecondary = white
		t.Button = black
		t.Accent = green
		t.Green = green
		t.Yellow = yellow
		t.Orange = orange
		t.Red = red

		if name == ThemeLightColorblind {
			t.Background = lipgloss.Color("#f5f5f5")
			t.Button = white
			t.Accent = cbBlue
			t.Green = cbCyan
			t.Yellow = cbOrange
			t.Orange = cbMagenta
			t.Red = cbMagenta
		}
	default:
		t.Dark = true
		t.Primary = white
		t.Secondary = lipgloss.Color("#adadad")
		t.Background = lipgloss.Color("#0a0a0a")
		t.BackgroundSecondary = lipgloss.Color("#141414")
		t.Button = black
		t.Accent = green
		t.Green = green
		t.Yellow = yellow
		t.Orange = orange
		t.Red = red

		if name == ThemeDarkColorblind {
			t.Button = white
			t.Accent = cbBlue
			t.Green = cbCyan
			t.Yellow = cbOrange
			t.Orange = cbMagenta
			t.Red = cbMagenta
		}
	}

	t.Border = blend(t.Background, t.Primary, 0.14)
	t.BorderStrong = blend(t.Background, t.Primary, 0.3)
	t.Bar = blend(t.Background, t.Accent, 0.22)
	t.BarSelected = blend(t.Background, t.Accent, 0.4)
	t.Elevation = blend(t.Background, t.Primary, 0.06)

	t.Text = lipgloss.NewStyle().Foreground(t.Primary)
	t.Muted = lipgloss.NewStyle().Foreground(t.Secondary)
	t.Bold = lipgloss.NewStyle().Foreground(t.Primary).Bold(true)
	t.Title = lipgloss.NewStyle().Foreground(t.Primary).Bold(true)
	t.AccentText = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	t.Error = lipgloss.NewStyle().Foreground(t.Red)
	t.Positive = lipgloss.NewStyle().Foreground(t.Green)
	t.Negative = lipgloss.NewStyle().Foreground(t.Red)
	t.Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Padding(0, 1)
	t.PanelFocus = t.Panel.BorderForeground(t.Accent)
	t.Modal = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Accent).
		Padding(1, 2)
	t.TabActive = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Underline(true)
	t.TabInactive = lipgloss.NewStyle().Foreground(t.Secondary)
	t.Selected = lipgloss.NewStyle().Foreground(t.Primary).Bold(true)
	t.ButtonStyle = lipgloss.NewStyle().Foreground(t.Button).Background(t.Accent).Bold(true).Padding(0, 2)
	t.Key = lipgloss.NewStyle().Foreground(t.Accent)
	t.Chip = lipgloss.NewStyle().Foreground(t.Primary).Background(t.Elevation).Padding(0, 1)
	t.Logo = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	return t
}

// blend mixes the colors a and b, t is the share of b (0-1).
func blend(a, b color.Color, t float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	mix := func(x, y uint32) uint8 {
		return uint8((float64(x>>8)*(1-t) + float64(y>>8)*t) + 0.5)
	}
	return color.RGBA{R: mix(ar, br), G: mix(ag, bg), B: mix(ab, bb), A: 0xff}
}

// heat returns the color for the heatmap (0-1).
func (t *Theme) heat(v float64) color.Color {
	if v <= 0 {
		return t.Elevation
	}

	return blend(t.Background, t.Accent, 0.15+v*0.85)
}
