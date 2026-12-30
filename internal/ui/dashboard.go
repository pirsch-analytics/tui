package ui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/pirsch-analytics/tui/internal/stats"
)

const (
	panelRows        = 10
	panelHeight      = panelRows + 4
	graphHeight      = 18
	twoColumnsWidth  = 110
	focusGraph       = 0
	compactValueCols = 9
	growthWidth      = 9
)

type rect struct {
	x, y, w, h int
}

// dashboardView shows the graph and panels like the dashboard.
type dashboardView struct {
	m          *mainModel
	panels     []stats.Panel
	focus      int
	tab        []int
	selected   []int
	kpi        int
	cursor     int
	offset     int
	lastHeight int
	lastWidth  int
}

func newDashboardView(m *mainModel) *dashboardView {
	panels := stats.Panels()
	return &dashboardView{
		m:        m,
		panels:   panels,
		tab:      make([]int, len(panels)),
		selected: make([]int, len(panels)),
		cursor:   -1,
	}
}

// items returns the number of focusable items (graph, panels, and weekdays).
func (d *dashboardView) items() int {
	return len(d.panels) + 2
}

func (d *dashboardView) weekdaysIndex() int {
	return len(d.panels) + 1
}

func tableKey(st *stats.Stat, f *stats.Filter) string {
	return "table|" + st.ID + "|" + f.Key()
}

// ensure loads all statistics shown on the dashboard that haven't been loaded yet.
func (d *dashboardView) ensure() tea.Cmd {
	m := d.m
	f := m.filter.Copy()
	svc := m.svc
	fk := f.Key()
	cmds := []tea.Cmd{
		m.load("overview|"+fk, func(ctx context.Context) (any, error) { return svc.Overview(ctx, f) }),
		m.load("series|"+fk, func(ctx context.Context) (any, error) { return svc.Series(ctx, f) }),
		m.load("weekdays|"+fk, func(ctx context.Context) (any, error) { return svc.Weekdays(ctx, f) }),
	}

	for i, panel := range d.panels {
		cmds = append(cmds, d.loadTable(panel.Stats[d.tab[i]], f))
	}

	return tea.Batch(cmds...)
}

func (d *dashboardView) loadTable(st *stats.Stat, f *stats.Filter) tea.Cmd {
	svc := d.m.svc
	return d.m.load(tableKey(st, f), func(ctx context.Context) (any, error) {
		return st.Load(ctx, svc, f, stats.Options{Limit: panelRows})
	})
}

func (d *dashboardView) table(i int) (*stats.Table, *entry) {
	e := d.m.get(tableKey(d.panels[i].Stats[d.tab[i]], d.m.filter))

	if e == nil || e.loading || e.err != nil {
		return nil, e
	}

	table, _ := e.data.(*stats.Table)
	return table, e
}

func (d *dashboardView) layout(width int) []rect {
	rects := make([]rect, d.items())
	rects[focusGraph] = rect{0, 0, width, graphHeight}
	y := graphHeight

	if width >= twoColumnsWidth {
		left := width / 2
		right := width - left

		for i := 1; i < d.items(); i += 2 {
			rects[i] = rect{0, y, left, panelHeight}

			if i+1 < d.items() {
				rects[i+1] = rect{left, y, right, panelHeight}
			}

			y += panelHeight
		}
	} else {
		for i := 1; i < d.items(); i++ {
			rects[i] = rect{0, y, width, panelHeight}
			y += panelHeight
		}
	}

	return rects
}

func (d *dashboardView) contentHeight(width int) int {
	rects := d.layout(width)
	last := rects[len(rects)-1]
	return last.y + last.h
}

// scrollToFocus scrolls the view, so that the focused item is visible.
func (d *dashboardView) scrollToFocus() {
	if d.lastHeight <= 0 {
		return
	}

	r := d.layout(d.lastWidth)[d.focus]

	if r.y < d.offset {
		d.offset = r.y
	} else if r.y+r.h > d.offset+d.lastHeight {
		d.offset = r.y + r.h - d.lastHeight
	}

	d.clampOffset()
}

func (d *dashboardView) clampOffset() {
	d.offset = max(0, min(d.offset, d.contentHeight(d.lastWidth)-d.lastHeight))
}

func (d *dashboardView) setFocus(focus int) {
	d.focus = max(0, min(d.items()-1, focus))
	d.scrollToFocus()
}

func (d *dashboardView) kpis() []kpi {
	e := d.m.get("overview|" + d.m.filter.Key())
	hasCR := false
	timeLabel := "Session Duration"

	if e != nil && e.data != nil {
		ov := e.data.(*stats.Overview)
		hasCR = ov.HasCR
		timeLabel = ov.TimeSpentLabel
	}

	return kpiList(hasCR, timeLabel)
}

func (d *dashboardView) Update(msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)

	if !ok {
		return nil
	}

	panel := d.focus - 1
	isPanel := panel >= 0 && panel < len(d.panels)

	switch key.String() {
	case "tab":
		d.setFocus((d.focus + 1) % d.items())
	case "shift+tab":
		d.setFocus((d.focus - 1 + d.items()) % d.items())
	case "down", "j":
		if isPanel {
			if table, _ := d.table(panel); table != nil && d.selected[panel] < min(panelRows, len(table.Rows))-1 {
				d.selected[panel]++
				return nil
			}
		}

		d.setFocus(d.focus + 1)
	case "up", "k":
		if isPanel && d.selected[panel] > 0 {
			d.selected[panel]--
			return nil
		}

		d.setFocus(d.focus - 1)
	case "left", "h", "right", "l":
		dir := 1

		if key.String() == "left" || key.String() == "h" {
			dir = -1
		}

		if d.focus == focusGraph {
			kpis := d.kpis()
			d.kpi = (d.kpi + dir + len(kpis)) % len(kpis)
			d.cursor = -1
		} else if isPanel {
			n := len(d.panels[panel].Stats)
			d.tab[panel] = (d.tab[panel] + dir + n) % n
			d.selected[panel] = 0
			return d.loadTable(d.panels[panel].Stats[d.tab[panel]], d.m.filter.Copy())
		}
	case ",", ".", "<", ">":
		if d.focus == focusGraph {
			d.moveCursor(key.String() == "." || key.String() == ">")
		}
	case "esc":
		d.cursor = -1
	case "enter":
		if isPanel {
			if table, _ := d.table(panel); table != nil && d.selected[panel] < len(table.Rows) {
				return d.m.applyFields(table.Rows[d.selected[panel]].Filter)
			}
		}
	case "d", "space":
		if isPanel {
			st := d.panels[panel].Stats[d.tab[panel]]
			return d.m.openDetail(st, nil, st.Title)
		}
	case "pgdown", "ctrl+d":
		d.offset += max(1, d.lastHeight-2)
		d.clampOffset()
	case "pgup", "ctrl+u":
		d.offset -= max(1, d.lastHeight-2)
		d.clampOffset()
	case "home", "g":
		d.setFocus(0)
		d.offset = 0
	case "end", "G":
		d.setFocus(d.items() - 1)
	}

	return nil
}

func (d *dashboardView) moveCursor(forward bool) {
	e := d.m.get("series|" + d.m.filter.Key())

	if e == nil || e.data == nil {
		return
	}

	points := d.kpis()[d.kpiIndex()].series(e.data.(*stats.Series))

	if len(points) == 0 {
		return
	}

	if d.cursor < 0 {
		d.cursor = len(points) - 1
	} else if forward {
		d.cursor = min(len(points)-1, d.cursor+1)
	} else {
		d.cursor = max(0, d.cursor-1)
	}
}

func (d *dashboardView) kpiIndex() int {
	kpis := d.kpis()

	if d.kpi >= len(kpis) {
		d.kpi = 0
	}

	return d.kpi
}

func (d *dashboardView) help() string {
	t := d.m.s.theme

	if d.focus == focusGraph {
		return keyHelp(t, "tab/↓", "next panel", "←/→", "metric", ",/.", "inspect", "t", "scale", "p", "period", "c", "compare", "f", "filter", "?", "help", "q", "quit")
	}

	if d.focus == d.weekdaysIndex() {
		return keyHelp(t, "tab/↑↓", "panels", "p", "period", "f", "filter", "?", "help", "q", "quit")
	}

	return keyHelp(t, "↑/↓", "select", "←/→", "tabs", "enter", "filter", "d", "details", "tab", "next panel", "p", "period", "f", "filter", "?", "help")
}

func (d *dashboardView) View(width, height int) string {
	// the last column is reserved for the scroll indicator
	width--
	d.lastWidth, d.lastHeight = width, height
	d.clampOffset()
	rects := d.layout(width)
	rendered := make([]string, len(rects))
	rendered[focusGraph] = d.graphView(rects[focusGraph].w, rects[focusGraph].h)

	for i := range d.panels {
		rendered[i+1] = d.panelView(i, rects[i+1].w, rects[i+1].h)
	}

	wi := d.weekdaysIndex()
	rendered[wi] = d.weekdaysView(rects[wi].w, rects[wi].h)
	var rows []string
	rows = append(rows, rendered[focusGraph])

	if width >= twoColumnsWidth {
		for i := 1; i < len(rendered); i += 2 {
			if i+1 < len(rendered) {
				rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, rendered[i], rendered[i+1]))
			} else {
				rows = append(rows, rendered[i])
			}
		}
	} else {
		rows = append(rows, rendered[1:]...)
	}

	lines := strings.Split(strings.Join(rows, "\n"), "\n")
	end := min(len(lines), d.offset+height)
	visible := lines[min(d.offset, len(lines)):end]

	// scroll indicator
	if total := len(lines); total > height && len(visible) > 0 {
		pos := int(float64(d.offset) / float64(total-height) * float64(height-1))

		for i := range visible {
			mark := " "

			if i == pos {
				mark = d.m.s.theme.Key.Render("▐")
			}

			visible[i] = padRight(visible[i], width) + mark
		}
	}

	return strings.Join(visible, "\n")
}

func (d *dashboardView) panelView(i, width, height int) string {
	t := d.m.s.theme
	panel := d.panels[i]
	focused := d.focus == i+1
	st := panel.Stats[d.tab[i]]
	innerWidth := width - 4
	names := make([]string, 0, len(panel.Stats))

	for _, s := range panel.Stats {
		names = append(names, s.Tab)
	}

	title := tabs(t, names, d.tab[i], focused)

	if len(panel.Stats) == 1 {
		title = t.Title.Render(panel.Title)
	}

	if focused {
		title = spaceBetween(title, t.Muted.Render("d details"), innerWidth)
	}

	table, e := d.table(i)
	var lines []string

	switch {
	case e == nil || e.loading:
		lines = append(lines, "", d.m.spinner.View()+t.Muted.Render(" Loading…"))
	case e.err != nil:
		lines = append(lines, "", t.Error.Render(truncate(errorMessage(e.err), innerWidth)))
	case table == nil || len(table.Rows) == 0:
		lines = append(lines, "", t.Muted.Render("No data for this period."))
	default:
		lines = append(lines, renderTable(t, st, table, compactColumns(st), innerWidth, panelRows, 0, d.selected[i], focused, true, -1, false)...)
	}

	return box(t, title, strings.Join(lines, "\n"), width, height, focused)
}

func compactColumns(st *stats.Stat) []int {
	return st.CompactColumns()
}

// renderTable renders the header and rows of a table.
func renderTable(t *Theme, st *stats.Stat, table *stats.Table, cols []int, width, rows, offset, selected int, focused, compact bool, sortCol int, asc bool) []string {
	colWidths := make([]int, len(cols))
	valueWidth := 0

	for i, c := range cols {
		w := max(compactValueCols, ansiWidth(st.Columns[c].Title)+2)

		if !compact {
			w = max(w, 12)
		}

		if table.Compare && (i == 0 || !compact) {
			w += growthWidth
		}

		colWidths[i] = w
		valueWidth += w
	}

	// drop columns if the table is too narrow
	for len(cols) > 1 && width-valueWidth < 20 {
		valueWidth -= colWidths[len(colWidths)-1]
		cols = cols[:len(cols)-1]
		colWidths = colWidths[:len(colWidths)-1]
	}

	labelWidth := max(10, width-valueWidth-1)
	labelTitle := st.LabelTitle

	if sortCol == -2 {
		labelTitle += sortArrow(asc)
	}

	header := t.Muted.Render(padRight(" "+labelTitle, labelWidth+1))

	for i, c := range cols {
		title := st.Columns[c].Title

		if sortCol == c {
			title = sortArrow(asc) + title
		}

		header += t.Muted.Render(padLeft(title, colWidths[i]))
	}

	lines := []string{header}
	end := min(len(table.Rows), offset+rows)

	for r := offset; r < end; r++ {
		row := table.Rows[r]
		sel := focused && r == selected
		prefix := " "

		if sel {
			prefix = t.Key.Render("›")
		}

		line := prefix + barLabel(t, row.Label, row.Detail, labelWidth, row.Bar, sel)

		for i, c := range cols {
			col := st.Columns[c]
			value := ""

			if c < len(row.Values) {
				value = col.Kind.Format(row.Values[c], compact)
			}

			style := t.Text

			if sel {
				style = t.Selected
			}

			if table.Compare && (i == 0 || !compact) && c < len(row.Compare) && c < len(row.Values) {
				g := growth(t, row.Values[c], row.Compare[c], col.ReverseGrowth)
				line += style.Render(padLeft(value, colWidths[i]-growthWidth)) + " " + padRight(g, growthWidth-1)
			} else {
				line += style.Render(padLeft(value, colWidths[i]))
			}
		}

		lines = append(lines, line)
	}

	return lines
}

func sortArrow(asc bool) string {
	if asc {
		return "▲ "
	}

	return "▼ "
}

func (d *dashboardView) weekdaysView(width, height int) string {
	t := d.m.s.theme
	focused := d.focus == d.weekdaysIndex()
	innerWidth := width - 4
	e := d.m.get("weekdays|" + d.m.filter.Key())
	title := t.Title.Render("Weekdays")
	var lines []string

	switch {
	case e == nil || e.loading:
		lines = append(lines, "", d.m.spinner.View()+t.Muted.Render(" Loading…"))
	case e.err != nil:
		lines = append(lines, "", t.Error.Render(truncate(errorMessage(e.err), innerWidth)))
	default:
		lines = append(lines, heatmap(t, e.data.(*[7][24]float64), innerWidth)...)
	}

	return box(t, title, strings.Join(lines, "\n"), width, height, focused)
}

var weekdayNames = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

func heatmap(t *Theme, grid *[7][24]float64, width int) []string {
	cell := max(1, min(3, (width-5)/24))
	var maxValue float64

	for _, day := range grid {
		for _, v := range day {
			maxValue = max(maxValue, v)
		}
	}

	header := "     "

	for h := 0; h < 24; h += 3 {
		header += padRight(itoa(h), cell*3)
	}

	lines := []string{"", t.Muted.Render(truncate(header, width))}

	for day, name := range weekdayNames {
		line := t.Muted.Render(padRight(name, 5))

		for h := 0; h < 24; h++ {
			v := 0.0

			if maxValue > 0 {
				v = grid[day][h] / maxValue
			}

			line += lipgloss.NewStyle().Background(t.heat(v)).Render(strings.Repeat(" ", cell))
		}

		lines = append(lines, line)
	}

	legend := t.Muted.Render("     Less ")

	for _, v := range []float64{0, 0.25, 0.5, 0.75, 1} {
		legend += lipgloss.NewStyle().Background(t.heat(v)).Render("  ")
	}

	legend += t.Muted.Render(" More") + t.Muted.Render("   max. "+stats.FormatNumber(maxValue)+" visitors/hour")
	lines = append(lines, "", truncate(legend, width))
	return lines
}
