package ui

import (
	"context"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/pirsch-analytics/tui/internal/stats"
)

const detailPageSize = 100

type detailLoadedMsg struct {
	id    int
	seq   int
	table *stats.Table
	err   error
}

// detailView shows all entries of a statistic with all columns, search, and sorting (like the details on the dashboard).
type detailView struct {
	m         *mainModel
	id        int
	stat      *stats.Stat
	extra     []stats.Field
	title     string
	table     *stats.Table
	err       error
	loading   bool
	seq       int
	selected  int
	offset    int
	search    textinput.Model
	searching bool
	query     string
	sortCol   int
	asc       bool
	limit     int
	height    int
}

var detailIDs int

func (m *mainModel) openDetail(st *stats.Stat, extra []stats.Field, title string) tea.Cmd {
	detailIDs++
	d := &detailView{
		m:       m,
		id:      detailIDs,
		stat:    st,
		extra:   extra,
		title:   title,
		search:  newInput(m.s.theme, "Search…", 40),
		sortCol: -1,
		limit:   detailPageSize,
	}
	d.search.Prompt = "/ "
	m.details = append(m.details, d)
	return d.reload()
}

func (d *detailView) filter() *stats.Filter {
	f := d.m.filter.Copy()

	for _, field := range d.extra {
		f.SetField(field.Key, field.Value, field.Label)
	}

	return f
}

func (d *detailView) sortKey() string {
	if d.sortCol == -2 {
		return d.stat.LabelSort
	}

	if d.sortCol >= 0 && d.sortCol < len(d.stat.Columns) {
		return d.stat.Columns[d.sortCol].Sort
	}

	return ""
}

func (d *detailView) reload() tea.Cmd {
	d.seq++
	d.loading = true
	d.err = nil
	id, seq := d.id, d.seq
	st, svc, f := d.stat, d.m.svc, d.filter()
	options := stats.Options{
		Search: d.query,
		Sort:   d.sortKey(),
		Asc:    d.asc,
		Limit:  d.limit,
		Detail: true,
	}
	ctx := d.m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		table, err := st.Load(ctx, svc, f, options)
		return detailLoadedMsg{id: id, seq: seq, table: table, err: err}
	}
}

func (d *detailView) loaded(msg detailLoadedMsg) {
	if msg.id != d.id || msg.seq != d.seq {
		return
	}

	d.loading = false
	d.table, d.err = msg.table, msg.err

	if d.table != nil && d.selected >= len(d.table.Rows) {
		d.selected = max(0, len(d.table.Rows)-1)
	}
}

func (d *detailView) rows() []stats.Row {
	if d.table == nil {
		return nil
	}

	return d.table.Rows
}

// sortColumns returns the sortable columns (-2 is the label).
func (d *detailView) sortColumns() []int {
	cols := []int{-1}

	if d.stat.LabelSort != "" {
		cols = append(cols, -2)
	}

	for i, c := range d.stat.Columns {
		if c.Sort != "" {
			cols = append(cols, i)
		}
	}

	return cols
}

func (d *detailView) Update(msg tea.Msg) tea.Cmd {
	if d.searching {
		if key, ok := msg.(tea.KeyPressMsg); ok {
			switch key.String() {
			case "enter":
				d.searching = false
				d.search.Blur()
				d.query = strings.TrimSpace(d.search.Value())
				d.selected, d.offset = 0, 0
				return d.reload()
			case "esc":
				d.searching = false
				d.search.Blur()
				d.search.SetValue(d.query)
				return nil
			}
		}

		var cmd tea.Cmd
		d.search, cmd = d.search.Update(msg)
		return cmd
	}

	key, ok := msg.(tea.KeyPressMsg)

	if !ok {
		return nil
	}

	rows := d.rows()

	switch key.String() {
	case "esc", "backspace", "left", "h":
		d.m.details = d.m.details[:len(d.m.details)-1]

		if len(d.m.details) == 0 {
			return d.m.dash.ensure()
		}

		return d.m.details[len(d.m.details)-1].reload()
	case "/":
		if d.stat.Searchable {
			d.searching = true
			return d.search.Focus()
		}
	case "x":
		if d.query != "" {
			d.query = ""
			d.search.SetValue("")
			d.selected, d.offset = 0, 0
			return d.reload()
		}
	case "up", "k":
		d.selected = max(0, d.selected-1)
	case "down", "j":
		d.selected = min(max(0, len(rows)-1), d.selected+1)
		return d.loadMore()
	case "pgup", "ctrl+u":
		d.selected = max(0, d.selected-max(1, d.height-1))
	case "pgdown", "ctrl+d":
		d.selected = min(max(0, len(rows)-1), d.selected+max(1, d.height-1))
		return d.loadMore()
	case "home", "g":
		d.selected = 0
	case "end", "G":
		d.selected = max(0, len(rows)-1)
		return d.loadMore()
	case "s":
		cols := d.sortColumns()

		if len(cols) > 1 {
			i := slices.Index(cols, d.sortCol)
			d.sortCol = cols[(i+1)%len(cols)]
			d.asc = d.sortCol == -2
			d.selected, d.offset = 0, 0
			return d.reload()
		}
	case "S":
		if d.sortCol != -1 {
			d.asc = !d.asc
			d.selected, d.offset = 0, 0
			return d.reload()
		}
	case "enter":
		if d.selected < len(rows) {
			fields := append(slices.Clone(d.extra), rows[d.selected].Filter...)
			d.m.details = nil
			return tea.Batch(d.m.applyFields(fields))
		}
	case "right", "l", "o":
		if d.stat.Drill != nil && d.selected < len(rows) && rows[d.selected].DrillValue != "" {
			row := rows[d.selected]
			extra := append(slices.Clone(d.extra), stats.Field{Key: d.stat.Drill.Key, Value: row.DrillValue, Label: row.Label})
			return d.m.openDetail(d.stat.Drill.Stat(), extra, d.title+" › "+row.Label+" › "+d.stat.Drill.Title)
		}
	}

	return nil
}

// loadMore loads the next page if the selection reached the end of the table.
func (d *detailView) loadMore() tea.Cmd {
	rows := d.rows()

	if d.loading || len(rows) < d.limit || d.selected < len(rows)-1 {
		return nil
	}

	d.limit += detailPageSize
	return d.reload()
}

func (d *detailView) help() string {
	t := d.m.s.theme

	if d.searching {
		return keyHelp(t, "enter", "search", "esc", "cancel")
	}

	pairs := []string{"↑/↓", "select", "enter", "filter"}

	if d.stat.Drill != nil {
		pairs = append(pairs, "→", d.stat.Drill.Title)
	}

	if d.stat.Searchable {
		pairs = append(pairs, "/", "search")
	}

	pairs = append(pairs, "s/S", "sort", "esc", "back", "p", "period", "f", "filter", "?", "help")
	return keyHelp(t, pairs...)
}

func (d *detailView) View(width, height int) string {
	t := d.m.s.theme
	innerWidth := width - 4
	count := ""

	if d.table != nil {
		count = itoa(len(d.table.Rows)) + " entries"

		if len(d.table.Rows) >= d.limit {
			count = itoa(len(d.table.Rows)) + "+ entries"
		}
	}

	if d.loading {
		count = d.m.spinner.View() + " " + count
	}

	title := spaceBetween(t.Title.Render(d.title), t.Muted.Render(count), innerWidth)
	lines := []string{""}

	if d.searching {
		lines = append(lines, d.search.View())
	} else if d.query != "" {
		lines = append(lines, t.Muted.Render("Search: ")+t.Text.Render(d.query)+t.Muted.Render("  (x to clear)"))
	} else if d.stat.Searchable {
		lines = append(lines, t.Muted.Render("Press / to search"))
	} else {
		lines = append(lines, "")
	}

	lines = append(lines, "")
	rowsHeight := max(1, height-2-1-len(lines)-1)
	d.height = rowsHeight

	switch {
	case d.err != nil:
		lines = append(lines, t.Error.Render(truncate(errorMessage(d.err), innerWidth)))
	case d.table == nil:
		lines = append(lines, d.m.spinner.View()+t.Muted.Render(" Loading…"))
	case len(d.table.Rows) == 0:
		lines = append(lines, t.Muted.Render("No data for this period."))
	default:
		if d.selected < d.offset {
			d.offset = d.selected
		} else if d.selected >= d.offset+rowsHeight {
			d.offset = d.selected - rowsHeight + 1
		}

		cols := make([]int, len(d.stat.Columns))

		for i := range cols {
			cols[i] = i
		}

		lines = append(lines, renderTable(t, d.stat, d.table, cols, innerWidth, rowsHeight, d.offset, d.selected, true, false, d.sortCol, d.asc)...)
	}

	return box(t, title, strings.Join(lines, "\n"), width, height, true)
}
