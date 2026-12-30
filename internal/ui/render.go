package ui

import (
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/pirsch-analytics/tui/internal/stats"
)

// truncate shortens a string to the width (in cells) and adds an ellipsis if required.
func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}

	if ansi.StringWidth(s) <= width {
		return s
	}

	return ansi.Truncate(s, width, "…")
}

// padRight truncates and pads a string to the width.
func padRight(s string, width int) string {
	s = truncate(s, width)

	if w := ansi.StringWidth(s); w < width {
		s += strings.Repeat(" ", width-w)
	}

	return s
}

// padLeft truncates and pads a string to the width (right aligned).
func padLeft(s string, width int) string {
	s = truncate(s, width)

	if w := ansi.StringWidth(s); w < width {
		s = strings.Repeat(" ", width-w) + s
	}

	return s
}

// barLabel renders a label with a bar in the background showing the relative share (like the dashboard lists).
func barLabel(t *Theme, label, detail string, width int, bar float64, selected bool) string {
	plain := label

	if detail != "" {
		plain += "  " + detail
	}

	plain = padRight(" "+plain, width)
	n := int(math.Round(math.Max(0, math.Min(1, bar)) * float64(width)))

	if bar > 0 && n == 0 {
		n = 1
	}

	textStyle := t.Text
	barStyle := lipgloss.NewStyle().Foreground(t.Primary).Background(t.Bar)

	if selected {
		textStyle = t.Selected
		barStyle = barStyle.Bold(true).Background(t.BarSelected)
	}

	left := ansi.Cut(plain, 0, n)
	right := ansi.Cut(plain, n, width)

	// render the detail in a muted color if it's not covered by the bar
	if detail != "" && !selected {
		labelEnd := 1 + ansi.StringWidth(label)

		if n < labelEnd {
			return barStyle.Render(left) + textStyle.Render(ansi.Cut(plain, n, labelEnd)) + t.Muted.Render(ansi.Cut(plain, labelEnd, width))
		}
	}

	return barStyle.Render(left) + textStyle.Render(right)
}

// growth renders the growth between the current and previous value.
func growth(t *Theme, current, previous float64, reverse bool) string {
	if math.IsNaN(current) || math.IsNaN(previous) {
		return ""
	}

	g := stats.Growth(current, previous)

	if g == 0 {
		return t.Muted.Render("±0%")
	}

	positive := g > 0

	if reverse {
		positive = !positive
	}

	arrow := "↑"

	if g < 0 {
		arrow = "↓"
	}

	text := arrow + formatGrowth(math.Abs(g))

	if positive {
		return t.Positive.Render(text)
	}

	return t.Negative.Render(text)
}

// box renders content in a panel with a title, sized to the width and height (including the border).
func box(t *Theme, title string, content string, width, height int, focused bool) string {
	style := t.Panel

	if focused {
		style = t.PanelFocus
	}

	innerWidth := width - 4
	lines := strings.Split(content, "\n")
	innerHeight := height - 2

	if title != "" {
		lines = append([]string{title}, lines...)
	}

	if innerHeight > 0 {
		if len(lines) > innerHeight {
			lines = lines[:innerHeight]
		}

		for len(lines) < innerHeight {
			lines = append(lines, "")
		}
	}

	for i, line := range lines {
		lines[i] = padRight(line, innerWidth)
	}

	return style.Width(width).Render(strings.Join(lines, "\n"))
}

// tabs renders the tabs of a panel.
func tabs(t *Theme, names []string, active int, focused bool) string {
	parts := make([]string, 0, len(names))

	for i, name := range names {
		if i == active {
			style := t.TabActive

			if !focused {
				style = t.Bold.Underline(true)
			}

			parts = append(parts, style.Render(name))
		} else {
			parts = append(parts, t.TabInactive.Render(name))
		}
	}

	return strings.Join(parts, t.Muted.Render(" · "))
}

// centered places the content in the center of the area.
func centered(width, height int, content string) string {
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content)
}

// overlay renders the modal on top of the background in the center.
func placeOverlay(background, modal string, width, height int) string {
	bg := lipgloss.NewLayer(background)
	mw, mh := lipgloss.Width(modal), lipgloss.Height(modal)
	fg := lipgloss.NewLayer(modal).X(max(0, (width-mw)/2)).Y(max(0, (height-mh)/2)).Z(1)
	return lipgloss.NewCompositor(bg, fg).Render()
}

// keyHelp renders a list of key bindings for the footer.
func keyHelp(t *Theme, pairs ...string) string {
	var parts []string

	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, t.Key.Render(pairs[i])+" "+t.Muted.Render(pairs[i+1]))
	}

	return strings.Join(parts, t.Muted.Render("  •  "))
}

func ansiWidth(s string) int {
	return ansi.StringWidth(s)
}

func itoa(i int) string {
	return strconv.Itoa(i)
}

// formatGrowth formats a growth compactly (without decimals for large values).
func formatGrowth(g float64) string {
	if g >= 10 {
		return strconv.FormatFloat(math.Round(g*100), 'f', 0, 64) + "%"
	}

	return stats.FormatPercent(g)
}
