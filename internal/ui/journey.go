package ui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/pirsch-analytics/tui/internal/stats"
)

const (
	journeyColumnWidth = 40
	journeyLimit       = 100
	maxJourneySteps    = 20
)

type journeyMsg struct {
	gen     int
	index   int
	journey *stats.Journey
	err     error
}

type journeyColumn struct {
	journey  *stats.Journey
	err      error
	selected int
	offset   int
}

// journeyView shows the visitor journey: the pages and events following the entry pages (or preceding the exit pages).
type journeyView struct {
	m       *mainModel
	key     string
	gen     int
	reverse bool
	steps   []stats.JourneyStep
	columns []*journeyColumn
	active  int
}

func newJourneyView(m *mainModel) *journeyView {
	return &journeyView{m: m}
}

func (v *journeyView) reset() {
	v.key = ""
}

func (v *journeyView) ensure() tea.Cmd {
	key := v.m.filter.Key()

	if v.key == key && len(v.columns) > 0 {
		return nil
	}

	v.key = key
	v.gen++
	v.steps = nil
	v.active = 0
	v.columns = []*journeyColumn{{}}
	return v.loadColumn(0)
}

func (v *journeyView) loadColumn(index int) tea.Cmd {
	gen := v.gen
	f := v.m.filter.Copy()
	steps := append([]stats.JourneyStep(nil), v.steps[:index]...)
	reverse := v.reverse
	svc, ctx := v.m.svc, v.m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		journey, err := svc.Journey(ctx, f, steps, reverse, "", journeyLimit)
		return journeyMsg{gen: gen, index: index, journey: journey, err: err}
	}
}

func (v *journeyView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case journeyMsg:
		if msg.gen == v.gen && msg.index < len(v.columns) {
			v.columns[msg.index].journey = msg.journey
			v.columns[msg.index].err = msg.err
		}

		return v.m.handleError(msg.err)
	case tea.KeyPressMsg:
		if len(v.columns) == 0 {
			return nil
		}

		col := v.columns[v.active]
		n := 0

		if col.journey != nil {
			n = len(col.journey.Actions)
		}

		switch msg.String() {
		case "up", "k":
			col.selected = max(0, col.selected-1)
		case "down", "j":
			col.selected = min(max(0, n-1), col.selected+1)
		case "pgup", "ctrl+u":
			col.selected = max(0, col.selected-10)
		case "pgdown", "ctrl+d":
			col.selected = min(max(0, n-1), col.selected+10)
		case "home", "g":
			col.selected = 0
		case "end", "G":
			col.selected = max(0, n-1)
		case "left", "h", "esc", "backspace":
			if v.active > 0 {
				v.active--
			}
		case "right", "l", "enter", "space":
			if col.journey == nil || col.selected >= n {
				return nil
			}

			// move to the next column if the selected action is already loaded
			action := col.journey.Actions[col.selected]
			step := stats.JourneyStep{Path: action.Path, Event: action.Event}

			if v.active < len(v.steps) && v.steps[v.active] == step && v.active+1 < len(v.columns) {
				v.active++
				return nil
			}

			if v.active+1 > maxJourneySteps {
				return v.m.setStatus("The journey is limited to 20 steps.")
			}

			v.gen++
			v.steps = append(v.steps[:v.active], step)
			v.columns = append(v.columns[:v.active+1], &journeyColumn{})

			v.active++
			return v.loadColumn(v.active)
		case "R":
			v.reverse = !v.reverse
			v.key = ""
			return tea.Batch(v.ensure(), v.m.setStatus(map[bool]string{true: "Journey: backwards from exit pages", false: "Journey: forward from entry pages"}[v.reverse]))
		}
	}

	return nil
}

func (v *journeyView) help() string {
	t := v.m.s.theme
	return keyHelp(t, "↑/↓", "select", "→/enter", "next step", "←", "previous step", "R", "reverse", "p", "period", "f", "filter", "?", "help", "q", "quit")
}

func (v *journeyView) View(width, height int) string {
	t := v.m.s.theme
	innerWidth := width - 4
	direction := "Starting at the entry page"

	if v.reverse {
		direction = "Backwards from the exit page"
	}

	title := spaceBetween(t.Title.Render("Visitor Journey"), t.Muted.Render(direction+" (R to reverse)"), innerWidth)
	columnsHeight := height - 2 - 2
	visible := max(1, (innerWidth+1)/(journeyColumnWidth+1))
	colWidth := (innerWidth+1)/visible - 1
	first := max(0, v.active-visible+1)

	if first+visible > len(v.columns) {
		first = max(0, len(v.columns)-visible)
	}

	var rendered []string

	for i := first; i < len(v.columns) && i < first+visible; i++ {
		rendered = append(rendered, v.columnView(i, colWidth, columnsHeight))
		rendered = append(rendered, " ")
	}

	content := lipgloss.JoinHorizontal(lipgloss.Top, rendered...)
	breadcrumb := v.breadcrumb(innerWidth)
	return box(t, title, breadcrumb+"\n"+content, width, height, true)
}

func (v *journeyView) breadcrumb(width int) string {
	t := v.m.s.theme

	if len(v.steps) == 0 {
		return t.Muted.Render("Select a page to follow the visitors.")
	}

	var parts []string

	for _, step := range v.steps {
		if step.Event != "" {
			parts = append(parts, "◆ "+step.Event)
		} else {
			parts = append(parts, step.Path)
		}
	}

	sep := " → "

	if v.reverse {
		sep = " ← "
	}

	return truncate(t.Text.Render(strings.Join(parts, sep)), width)
}

func (v *journeyView) columnView(index, width, height int) string {
	t := v.m.s.theme
	col := v.columns[index]
	active := index == v.active
	inner := width - 4
	var title string

	switch {
	case index == 0 && v.reverse:
		title = "Exit Pages"
	case index == 0:
		title = "Entry Pages"
	default:
		title = "Step " + itoa(index+1)
	}

	titleStyle := t.Bold

	if active {
		titleStyle = t.AccentText
	}

	var lines []string

	switch {
	case col.err != nil:
		lines = append(lines, titleStyle.Render(title), "", t.Error.Width(inner).Render(errorMessage(col.err)))
	case col.journey == nil:
		lines = append(lines, titleStyle.Render(title), "", v.m.spinner.View()+t.Muted.Render(" Loading…"))
	default:
		j := col.journey
		base := j.Visitors

		if index == 0 {
			base = j.TotalVisitors
		}

		lines = append(lines, spaceBetween(titleStyle.Render(title), t.Muted.Render(stats.FormatShortNumber(base)+" visitors"), inner), "")
		rows := height - 2 - 2 - 2

		if index > 0 {
			rows -= 2
		}

		rows = max(1, rows)

		if col.selected < col.offset {
			col.offset = col.selected
		} else if col.selected >= col.offset+rows {
			col.offset = col.selected - rows + 1
		}

		if len(j.Actions) == 0 {
			lines = append(lines, t.Muted.Render("No further actions."))
		}

		valueWidth := 14

		for i := col.offset; i < len(j.Actions) && i < col.offset+rows; i++ {
			a := j.Actions[i]
			label := a.Path

			if a.Event != "" {
				label = "◆ " + a.Event
			}

			if label == "" {
				label = stats.Unknown
			}

			share := 0.0

			if base > 0 {
				share = a.Visitors / base
			}

			step := stats.JourneyStep{Path: a.Path, Event: a.Event}
			chosen := index < len(v.steps) && v.steps[index] == step
			sel := active && i == col.selected
			text := barLabel(t, label, "", inner-valueWidth-1, share, sel || chosen)
			value := padLeft(stats.FormatShortNumber(a.Visitors)+" "+t.Muted.Render(padLeft(stats.FormatPercent(share), 6)), valueWidth)

			if sel {
				text = t.Key.Render("›") + text
			} else if chosen {
				text = t.Key.Render("•") + text
			} else {
				text = " " + text
			}

			lines = append(lines, truncate(text+value, inner))
		}

		if index > 0 {
			lines = append(lines, "", t.Muted.Render(truncate("No further action: "+stats.FormatShortNumber(j.NoFurtherAction)+" ("+stats.FormatPercent(safeDiv(j.NoFurtherAction, j.Visitors))+")", inner)))
		}
	}

	style := t.Panel

	if active {
		style = style.BorderForeground(t.Accent)
	}

	for len(lines) < height-2 {
		lines = append(lines, "")
	}

	if len(lines) > height-2 {
		lines = lines[:height-2]
	}

	for i := range lines {
		lines[i] = padRight(lines[i], inner)
	}

	return style.Width(width).Render(strings.Join(lines, "\n"))
}

func safeDiv(a, b float64) float64 {
	if b == 0 {
		return 0
	}

	return a / b
}
