package ui

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/pirsch-analytics/tui/internal/api"
	"github.com/pirsch-analytics/tui/internal/stats"
)

const (
	funnelsKey        = "funnels"
	funnelsSplitWidth = 100
)

// funnelsView lists the funnels of the dashboard and shows the statistics of the selected funnel.
type funnelsView struct {
	m            *mainModel
	selected     int
	offset       int
	detailOffset int
	open         bool
	search       textinput.Model
	searching    bool
	query        string
	listHeight   int
	detailHeight int
}

func newFunnelsView(m *mainModel) *funnelsView {
	v := &funnelsView{m: m, search: newInput(m.s.theme, "Search…", 30)}
	v.search.Prompt = "/ "
	return v
}

func funnelKey(funnel api.FunnelDefinition, f *stats.Filter) string {
	return "funnel|" + funnel.ID + "|" + f.Key()
}

// funnels returns the funnels matching the search.
func (v *funnelsView) funnels() ([]api.FunnelDefinition, *entry) {
	e := v.m.get(funnelsKey)

	if e == nil || e.loading || e.err != nil {
		return nil, e
	}

	all, _ := e.data.([]api.FunnelDefinition)
	query := strings.ToLower(strings.TrimSpace(v.query))

	if query == "" {
		return all, e
	}

	var funnels []api.FunnelDefinition

	for _, funnel := range all {
		if strings.Contains(strings.ToLower(funnel.Name+" "+strings.Join(funnel.Tags, " ")), query) {
			funnels = append(funnels, funnel)
		}
	}

	return funnels, e
}

func (v *funnelsView) current() (api.FunnelDefinition, bool) {
	funnels, _ := v.funnels()

	if v.selected < 0 || v.selected >= len(funnels) {
		return api.FunnelDefinition{}, false
	}

	return funnels[v.selected], true
}

// ensure loads the funnels and the statistics of the selected funnel.
func (v *funnelsView) ensure() tea.Cmd {
	m := v.m
	svc := m.svc
	cmds := []tea.Cmd{m.load(funnelsKey, func(ctx context.Context) (any, error) { return svc.Funnels(ctx) })}

	if funnel, ok := v.current(); ok && len(funnel.Steps) > 1 {
		f := m.filter.Copy()
		cmds = append(cmds, m.load(funnelKey(funnel, f), func(ctx context.Context) (any, error) { return svc.Funnel(ctx, f, funnel) }))
	}

	return tea.Batch(cmds...)
}

func (v *funnelsView) split() bool {
	return v.m.s.width >= funnelsSplitWidth
}

func (v *funnelsView) selectFunnel(index int) tea.Cmd {
	funnels, _ := v.funnels()
	v.selected = max(0, min(len(funnels)-1, index))
	v.detailOffset = 0
	return v.ensure()
}

func (v *funnelsView) Update(msg tea.Msg) tea.Cmd {
	if v.searching {
		if key, ok := msg.(tea.KeyPressMsg); ok {
			switch key.String() {
			case "enter", "esc":
				v.searching = false
				v.search.Blur()

				if key.String() == "esc" {
					v.search.SetValue(v.query)
				}

				return nil
			}
		}

		var cmd tea.Cmd
		v.search, cmd = v.search.Update(msg)

		if v.query != v.search.Value() {
			v.query = v.search.Value()
			return tea.Batch(cmd, v.selectFunnel(0))
		}

		return cmd
	}

	key, ok := msg.(tea.KeyPressMsg)

	if !ok {
		return nil
	}

	if v.open && !v.split() {
		switch key.String() {
		case "esc", "backspace", "left", "h":
			v.open = false
		case "up", "k":
			v.detailOffset = max(0, v.detailOffset-1)
		case "down", "j":
			v.detailOffset++
		case "pgup", "ctrl+u":
			v.detailOffset = max(0, v.detailOffset-max(1, v.detailHeight-1))
		case "pgdown", "ctrl+d":
			v.detailOffset += max(1, v.detailHeight-1)
		case "home", "g":
			v.detailOffset = 0
		}

		return nil
	}

	switch key.String() {
	case "up", "k":
		return v.selectFunnel(v.selected - 1)
	case "down", "j":
		return v.selectFunnel(v.selected + 1)
	case "home", "g":
		return v.selectFunnel(0)
	case "end", "G":
		funnels, _ := v.funnels()
		return v.selectFunnel(len(funnels) - 1)
	case "pgup", "ctrl+u", "K":
		v.detailOffset = max(0, v.detailOffset-max(1, v.detailHeight-1))
	case "pgdown", "ctrl+d", "J":
		v.detailOffset += max(1, v.detailHeight-1)
	case "enter", "right", "l", "d", "space":
		if _, ok := v.current(); ok && !v.split() {
			v.open = true
			v.detailOffset = 0
		}
	case "/":
		v.searching = true
		return v.search.Focus()
	case "x", "esc":
		if v.query != "" {
			v.query = ""
			v.search.SetValue("")
			return v.selectFunnel(0)
		}
	}

	return nil
}

func (v *funnelsView) help() string {
	t := v.m.s.theme

	if v.searching {
		return keyHelp(t, "enter", "done", "esc", "cancel")
	}

	if v.open && !v.split() {
		return keyHelp(t, "↑/↓", "scroll", "esc", "back", "p", "period", "c", "compare", "f", "filter", "?", "help", "q", "quit")
	}

	if v.split() {
		return keyHelp(t, "↑/↓", "select", "J/K", "scroll", "/", "search", "p", "period", "c", "compare", "f", "filter", "?", "help", "q", "quit")
	}

	return keyHelp(t, "↑/↓", "select", "enter", "show funnel", "/", "search", "p", "period", "f", "filter", "?", "help", "q", "quit")
}

func (v *funnelsView) View(width, height int) string {
	if v.split() {
		listWidth := min(44, width/3)
		return lipgloss.JoinHorizontal(lipgloss.Top,
			v.listView(listWidth, height),
			v.detailView(width-listWidth, height),
		)
	}

	if v.open {
		return v.detailView(width, height)
	}

	return v.listView(width, height)
}

func (v *funnelsView) listView(width, height int) string {
	t := v.m.s.theme
	innerWidth := width - 4
	funnels, e := v.funnels()
	count := ""

	if funnels != nil {
		count = itoa(len(funnels))
	}

	title := spaceBetween(t.Title.Render("Funnels"), t.Muted.Render(count), innerWidth)
	lines := []string{""}

	if v.searching {
		lines = append(lines, v.search.View())
	} else if v.query != "" {
		lines = append(lines, t.Muted.Render("Search: ")+t.Text.Render(truncate(v.query, innerWidth-20))+t.Muted.Render("  (x to clear)"))
	} else {
		lines = append(lines, t.Muted.Render("Press / to search"))
	}

	lines = append(lines, "")

	switch {
	case e == nil || e.loading:
		lines = append(lines, v.m.spinner.View()+t.Muted.Render(" Loading…"))
	case e.err != nil:
		lines = append(lines, t.Error.Width(innerWidth).Render(errorMessage(e.err)))
	case len(funnels) == 0 && v.query != "":
		lines = append(lines, t.Muted.Render("No funnels found."))
	case len(funnels) == 0:
		lines = append(lines, t.Muted.Width(innerWidth).Render("There are no funnels yet. Funnels can be created on the dashboard and require Pirsch Plus."))
	default:
		rows := max(1, (height-2-1-len(lines))/2)
		v.listHeight = rows

		if v.selected < v.offset {
			v.offset = v.selected
		} else if v.selected >= v.offset+rows {
			v.offset = v.selected - rows + 1
		}

		for i := v.offset; i < len(funnels) && i < v.offset+rows; i++ {
			funnel := funnels[i]
			sel := i == v.selected
			prefix, style := "  ", t.Text

			if sel {
				prefix, style = t.Key.Render("› "), t.AccentText
			}

			steps := itoa(len(funnel.Steps)) + " Steps"
			lines = append(lines, prefix+spaceBetween(style.Render(truncate(funnel.Name, innerWidth-12)), t.Muted.Render(steps), innerWidth-2))
			info := strings.Join(funnel.Tags, ", ")
			lines = append(lines, "  "+t.Muted.Render(truncate(info, innerWidth-2)))
		}
	}

	return box(t, title, strings.Join(lines, "\n"), width, height, !v.open || v.split())
}

func (v *funnelsView) detailView(width, height int) string {
	t := v.m.s.theme
	innerWidth := width - 4
	funnel, ok := v.current()

	if !ok {
		return box(t, t.Title.Render("Funnel"), "\n"+t.Muted.Render("Select a funnel to show its statistics."), width, height, false)
	}

	var options []string

	if funnel.Consecutive {
		options = append(options, "consecutive")
	}

	if funnel.Reverse {
		options = append(options, "reverse")
	}

	options = append(options, itoa(len(funnel.Steps))+" Steps")
	title := spaceBetween(t.Title.Render(truncate(funnel.Name, innerWidth/2)), t.Muted.Render(strings.Join(options, " · ")), innerWidth)
	header := []string{""}

	if len(funnel.Tags) > 0 {
		var tags []string

		for _, tag := range funnel.Tags {
			tags = append(tags, t.Chip.Render(tag))
		}

		header = append(header, truncate(strings.Join(tags, " "), innerWidth), "")
	}

	e := v.m.get(funnelKey(funnel, v.m.filter))
	var body []string

	switch {
	case len(funnel.Steps) < 2:
		body = append(body, t.Muted.Render("The funnel needs at least two steps."))
	case e == nil || e.loading:
		body = append(body, v.m.spinner.View()+t.Muted.Render(" Loading…"))
	case e.err != nil:
		body = append(body, t.Error.Width(innerWidth).Render(errorMessage(e.err)))
	default:
		body = funnelSteps(t, funnel, e.data.(*stats.FunnelResult), innerWidth)
	}

	rows := max(1, height-2-1-len(header))
	v.detailHeight = rows
	v.detailOffset = max(0, min(v.detailOffset, len(body)-rows))
	body = body[v.detailOffset:min(len(body), v.detailOffset+rows)]
	return box(t, title, strings.Join(append(header, body...), "\n"), width, height, v.open && !v.split())
}

// funnelSteps renders the steps of a funnel as a chart with the conversion rate, visitors, and drop-off of each step.
func funnelSteps(t *Theme, funnel api.FunnelDefinition, result *stats.FunnelResult, width int) []string {
	compare := result.Previous != nil
	nameWidth := min(24, max(10, width/5))
	valuesWidth := 22

	if compare {
		valuesWidth = 48
	}

	barWidth := max(4, width-4-nameWidth-valuesWidth-2)
	barStyle := lipgloss.NewStyle().Foreground(t.Accent)
	previousStyle := lipgloss.NewStyle().Foreground(t.BarSelected)
	lines := []string{
		t.Muted.Render(padRight("", 4+nameWidth+barWidth+2) + padLeft("CR", 8) + padLeft("Visitors", 12)),
	}

	if compare {
		lines[0] += t.Muted.Render(padLeft("Previous", 18))
	}

	bar := func(style lipgloss.Style, share float64) string {
		n := int(share*float64(barWidth) + 0.5)

		if share > 0 && n == 0 {
			n = 1
		}

		n = min(n, barWidth)
		left := (barWidth - n) / 2
		return strings.Repeat(" ", left) + style.Render(strings.Repeat("█", n)) + strings.Repeat(" ", barWidth-n-left)
	}

	for i, step := range result.Steps {
		name := "Step " + itoa(step.Step)

		if i < len(funnel.Steps) && funnel.Steps[i].Name != "" {
			name = funnel.Steps[i].Name
		}

		line := t.Muted.Render(padLeft(itoa(step.Step), 2)+"  ") +
			t.Bold.Render(padRight(name, nameWidth)) +
			bar(barStyle, step.RelativeVisitors) + "  " +
			t.Bold.Render(padLeft(stats.FormatPercent(step.RelativeVisitors), 8)) +
			t.Text.Render(padLeft(stats.FormatShortNumber(float64(step.Visitors)), 12))

		if compare && i < len(result.Previous) {
			prev := result.Previous[i]
			line += t.Muted.Render(padLeft(stats.FormatPercent(prev.RelativeVisitors)+" "+stats.FormatShortNumber(float64(prev.Visitors)), 16)) + "  " +
				growth(t, float64(step.Visitors), float64(prev.Visitors), false)
		}

		lines = append(lines, line)

		// show the previous period as a second bar
		if compare && i < len(result.Previous) {
			lines = append(lines, padRight("", 4+nameWidth)+bar(previousStyle, result.Previous[i].RelativeVisitors)+t.Muted.Render("  previous period"))
		}

		if i < len(funnel.Steps) {
			description := stats.FunnelStepDescription(funnel.Steps[i].Fields)

			if len(description) > 0 {
				lines = append(lines, "    "+t.Muted.Render(truncate(strings.Join(description, " · "), width-4)))
			}
		}

		if i+1 < len(result.Steps) {
			next := result.Steps[i+1]
			drop := t.Muted.Render("    ↓ Dropped ") + t.Negative.Render(stats.FormatPercent(next.DropOff)) +
				t.Muted.Render(" ("+stats.FormatShortNumber(float64(next.Dropped))+" visitors)")

			if compare && i+1 < len(result.Previous) {
				prev := result.Previous[i+1]
				drop += t.Muted.Render("   previous "+stats.FormatPercent(prev.DropOff)+" ") + growth(t, next.DropOff, prev.DropOff, true)
			}

			lines = append(lines, "", drop, "")
		}
	}

	if len(result.Steps) > 0 {
		first, last := result.Steps[0], result.Steps[len(result.Steps)-1]
		lines = append(lines, "", t.Muted.Render("Total conversion rate: ")+t.AccentText.Render(stats.FormatPercent(safeDiv(float64(last.Visitors), float64(first.Visitors))))+
			t.Muted.Render(" ("+stats.FormatNumber(float64(last.Visitors))+" of "+stats.FormatNumber(float64(first.Visitors))+" visitors)"))
	}

	return lines
}
