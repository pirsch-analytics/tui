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

// menuOverlay shows a menu in a modal.
type menuOverlay struct {
	m        *mainModel
	menu     *menu
	width    int
	footer   string
	onSelect func(item menuItem) tea.Cmd
}

func (o *menuOverlay) Update(msg tea.Msg) (bool, tea.Cmd) {
	result, cmd := o.menu.Update(msg)

	switch result {
	case menuSelected:
		item, _, _ := o.menu.selected()
		return true, o.onSelect(item)
	case menuCanceled:
		return true, nil
	}

	return false, cmd
}

func (o *menuOverlay) View(width, height int) string {
	t := o.m.s.theme
	w := min(o.width, width-10)
	o.menu.height = max(3, min(len(o.menu.items)+2, height-12))
	content := o.menu.View(w)

	if o.footer != "" {
		content += "\n\n" + o.footer
	}

	return t.Modal.Width(w + 6).Render(content)
}

func newPeriodOverlay(m *mainModel) overlay {
	var items []menuItem

	for _, p := range stats.Presets {
		items = append(items, menuItem{Label: p.Label, Key: p.Key, Value: p.ID, Separator: p.Separator, Active: p.ID == m.filter.Preset})
	}

	items[len(items)-1].Separator = true
	items = append(items, menuItem{Label: "Custom Range…", Key: "C", Value: "custom", Active: m.filter.Preset == ""})
	o := &menuOverlay{m: m, menu: newMenu(m.s.theme, "Period", items, false), width: 40}
	o.footer = keyHelp(m.s.theme, "[", "previous", "]", "next period")
	o.onSelect = func(item menuItem) tea.Cmd {
		if item.Value == "custom" {
			m.overlay = newRangeOverlay(m)
			return nil
		}

		f := m.filter.Copy()
		f.SetPreset(item.Value)
		return m.setFilter(f)
	}
	return o
}

func newCompareOverlay(m *mainModel) overlay {
	items := []menuItem{
		{Label: "Disabled", Key: "X", Value: stats.CompareNone, Active: m.filter.Compare == stats.CompareNone},
		{Label: "Previous Period", Key: "R", Value: stats.ComparePrevious, Active: m.filter.Compare == stats.ComparePrevious},
		{Label: "Year Over Year", Key: "E", Value: stats.CompareYear, Active: m.filter.Compare == stats.CompareYear},
	}
	o := &menuOverlay{m: m, menu: newMenu(m.s.theme, "Compare", items, false), width: 40}

	if m.filter.IncludeTime() || m.filter.Preset == "all" {
		o.footer = m.s.theme.Muted.Render("Not available for the selected period.")
	}

	o.onSelect = func(item menuItem) tea.Cmd {
		f := m.filter.Copy()
		f.Compare = item.Value
		return m.setFilter(f)
	}
	return o
}

// rangeOverlay lets the user enter a custom date range.
type rangeOverlay struct {
	m     *mainModel
	from  textinput.Model
	to    textinput.Model
	focus int
	err   string
}

func newRangeOverlay(m *mainModel) overlay {
	o := &rangeOverlay{
		m:    m,
		from: newInput(m.s.theme, "YYYY-MM-DD", 12),
		to:   newInput(m.s.theme, "YYYY-MM-DD", 12),
	}
	o.from.SetValue(stats.FormatDate(m.filter.From))
	o.to.SetValue(stats.FormatDate(m.filter.To))
	o.from.CharLimit = 10
	o.to.CharLimit = 10
	o.from.Focus()
	return o
}

func (o *rangeOverlay) Update(msg tea.Msg) (bool, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			return true, nil
		case "tab", "shift+tab", "up", "down":
			o.focus = 1 - o.focus

			if o.focus == 0 {
				o.to.Blur()
				return false, o.from.Focus()
			}

			o.from.Blur()
			return false, o.to.Focus()
		case "enter":
			from, err := stats.ParseDate(o.from.Value())

			if err != nil {
				o.err = "The start date is invalid."
				return false, nil
			}

			to, err := stats.ParseDate(o.to.Value())

			if err != nil {
				o.err = "The end date is invalid."
				return false, nil
			}

			f := o.m.filter.Copy()
			f.SetRange(from, to)
			return true, o.m.setFilter(f)
		}
	}

	var cmd tea.Cmd

	if o.focus == 0 {
		o.from, cmd = o.from.Update(msg)
	} else {
		o.to, cmd = o.to.Update(msg)
	}

	return false, cmd
}

func (o *rangeOverlay) View(width, height int) string {
	t := o.m.s.theme
	label := func(text string, focused bool) string {
		if focused {
			return t.AccentText.Render(padRight(text, 6))
		}

		return t.Muted.Render(padRight(text, 6))
	}
	lines := []string{
		t.Title.Render("Custom Range"),
		"",
		label("From", o.focus == 0) + o.from.View(),
		label("To", o.focus == 1) + o.to.View(),
	}

	if o.err != "" {
		lines = append(lines, "", t.Error.Render(o.err))
	}

	lines = append(lines, "", keyHelp(t, "tab", "switch", "enter", "apply", "esc", "cancel"))
	return t.Modal.Render(strings.Join(lines, "\n"))
}

type optionsMsg struct {
	key     string
	options []string
	err     error
}

const (
	filterStateList = iota
	filterStateField
	filterStateOperator
	filterStateValue
)

type operator struct {
	label  string
	prefix string
}

var textOperators = []operator{
	{"is", ""},
	{"is not", "!"},
	{"contains", "~"},
	{"doesn't contain", "^"},
}

var numericOperators = []operator{
	{"is", ""},
	{"greater than", ">"},
	{"greater than or equal", ">="},
	{"less than", "<"},
	{"less than or equal", "<="},
}

var numericFields = map[string]bool{
	"page_views":   true,
	"duration":     true,
	"time_on_page": true,
}

// filterOverlay shows the filter and lets the user add or remove filters.
type filterOverlay struct {
	m           *mainModel
	state       int
	menu        *menu
	field       stats.FilterField
	operator    operator
	input       textinput.Model
	options     []string
	optionsKey  string
	loading     bool
	suggestions []string
	suggestion  int
	err         string
}

func newFilterOverlay(m *mainModel) overlay {
	o := &filterOverlay{m: m, input: newInput(m.s.theme, "Value", 46)}

	if len(m.filter.Fields) == 0 {
		o.showFields()
	} else {
		o.showList()
	}

	return o
}

func (o *filterOverlay) showList() {
	o.state = filterStateList
	var items []menuItem

	for i, field := range o.m.filter.Fields {
		items = append(items, menuItem{Label: stats.FieldValueLabel(field), Value: itoa(i)})
	}

	if len(items) > 0 {
		items[len(items)-1].Separator = true
	}

	items = append(items, menuItem{Label: "Add Filter…", Key: "A", Value: "add"})

	if len(o.m.filter.Fields) > 0 {
		items = append(items, menuItem{Label: "Clear Filter", Key: "X", Value: "clear"})
	}

	o.menu = newMenu(o.m.s.theme, "Filter", items, false)
}

func (o *filterOverlay) showFields() {
	o.state = filterStateField
	var items []menuItem

	for _, f := range stats.FilterFields {
		items = append(items, menuItem{Label: f.Label, Value: f.Key})
	}

	o.menu = newMenu(o.m.s.theme, "Add Filter", items, true)
}

func (o *filterOverlay) showOperators() {
	o.state = filterStateOperator
	var items []menuItem

	switch {
	case o.field.Key == "platform":
		for _, p := range []string{"desktop", "mobile", "unknown"} {
			items = append(items, menuItem{Label: "is " + stats.PlatformName(p), Value: p}, menuItem{Label: "is not " + stats.PlatformName(p), Value: "!" + p})
		}
	case o.field.Key == "bounced":
		items = append(items, menuItem{Label: "Yes", Value: "1"}, menuItem{Label: "No", Value: "0"})
	case o.field.Key == "pattern":
		items = append(items, menuItem{Label: "matches", Value: ""}, menuItem{Label: "doesn't match", Value: "!"})
	case numericFields[o.field.Key]:
		for _, op := range numericOperators {
			items = append(items, menuItem{Label: op.label, Value: op.prefix})
		}
	default:
		for _, op := range textOperators {
			items = append(items, menuItem{Label: op.label, Value: op.prefix})
		}
	}

	o.menu = newMenu(o.m.s.theme, o.field.Label, items, false)
}

func (o *filterOverlay) showValue() tea.Cmd {
	o.state = filterStateValue
	o.input.SetValue("")
	o.suggestion = -1
	o.err = ""
	cmd := o.input.Focus()

	if o.field.Options == "" || o.operator.prefix == "~" || o.operator.prefix == "^" {
		o.options = nil
		o.updateSuggestions()
		return cmd
	}

	key := o.field.Options + "|" + o.m.filter.Key()

	if o.optionsKey == key {
		o.updateSuggestions()
		return cmd
	}

	o.optionsKey = key
	o.options = nil
	o.loading = true
	svc, ctx, f := o.m.svc, o.m.ctx, o.m.filter.Copy()
	f.RemoveField(o.field.Key)
	dimension := api.F(o.field.Options)
	return tea.Batch(cmd, func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		options, err := svc.Options(ctx, f, dimension, "")
		return optionsMsg{key: key, options: options, err: err}
	})
}

func (o *filterOverlay) optionLabel(value string) string {
	switch o.field.Key {
	case "country":
		return value + " (" + stats.CountryName(value) + ")"
	case "language":
		return value + " (" + stats.LanguageName(value) + ")"
	}

	return value
}

func (o *filterOverlay) updateSuggestions() {
	query := strings.ToLower(strings.TrimSpace(o.input.Value()))
	o.suggestions = o.suggestions[:0]

	for _, option := range o.options {
		if query == "" || strings.Contains(strings.ToLower(o.optionLabel(option)), query) {
			o.suggestions = append(o.suggestions, option)
		}
	}

	if o.suggestion >= len(o.suggestions) {
		o.suggestion = len(o.suggestions) - 1
	}
}

func (o *filterOverlay) apply(fields ...stats.Field) tea.Cmd {
	f := o.m.filter.Copy()

	for _, field := range fields {
		if field.Key == "platform" || field.Key == "bounced" {
			f.SetField(field.Key, field.Value, "")
		} else {
			f.AddField(field.Key, field.Value, "")
		}
	}

	return o.m.setFilter(f)
}

func (o *filterOverlay) Update(msg tea.Msg) (bool, tea.Cmd) {
	if msg, ok := msg.(optionsMsg); ok {
		if msg.key == o.optionsKey {
			o.loading = false
			o.options = msg.options

			if msg.err != nil {
				o.err = errorMessage(msg.err)
			}

			o.updateSuggestions()
		}

		return false, nil
	}

	if o.state == filterStateValue {
		return o.updateValue(msg)
	}

	result, cmd := o.menu.Update(msg)

	if key, ok := msg.(tea.KeyPressMsg); ok && o.state == filterStateList && (key.String() == "delete" || key.String() == "backspace") {
		item, _, _ := o.menu.selected()

		if item.Value != "add" && item.Value != "clear" {
			result = menuSelected
		}
	}

	switch result {
	case menuCanceled:
		if o.state == filterStateList || (o.state == filterStateField && len(o.m.filter.Fields) == 0) {
			return true, nil
		}

		if o.state == filterStateOperator {
			o.showFields()
		} else {
			o.showList()
		}

		return false, nil
	case menuSelected:
		item, _, _ := o.menu.selected()

		switch o.state {
		case filterStateList:
			switch item.Value {
			case "add":
				o.showFields()
				return false, nil
			case "clear":
				f := o.m.filter.Copy()
				f.Fields = nil
				return true, o.m.setFilter(f)
			default:
				f := o.m.filter.Copy()
				i := atoi(item.Value)

				if i < len(f.Fields) {
					f.Fields = append(f.Fields[:i], f.Fields[i+1:]...)
				}

				cmd := o.m.setFilter(f)

				if len(f.Fields) == 0 {
					return true, cmd
				}

				o.showList()
				return false, cmd
			}
		case filterStateField:
			for _, f := range stats.FilterFields {
				if f.Key == item.Value {
					o.field = f
				}
			}

			o.showOperators()
			return false, nil
		case filterStateOperator:
			if o.field.Key == "platform" || o.field.Key == "bounced" {
				return true, o.apply(stats.Field{Key: o.field.Key, Value: item.Value})
			}

			o.operator = operator{label: item.Label, prefix: item.Value}
			return false, o.showValue()
		}
	}

	return false, cmd
}

func (o *filterOverlay) updateValue(msg tea.Msg) (bool, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			o.input.Blur()
			o.showOperators()
			return false, nil
		case "up", "ctrl+p":
			o.suggestion = max(-1, o.suggestion-1)
			return false, nil
		case "down", "ctrl+n", "tab":
			o.suggestion = min(len(o.suggestions)-1, o.suggestion+1)
			return false, nil
		case "enter":
			value := strings.TrimSpace(o.input.Value())

			if o.suggestion >= 0 && o.suggestion < len(o.suggestions) {
				value = o.suggestions[o.suggestion]
			}

			if value == "" {
				o.err = "Please enter a value."
				return false, nil
			}

			return true, o.apply(stats.Field{Key: o.field.Key, Value: o.operator.prefix + value})
		}
	}

	var cmd tea.Cmd
	before := o.input.Value()
	o.input, cmd = o.input.Update(msg)

	if before != o.input.Value() {
		o.suggestion = -1
		o.updateSuggestions()
	}

	return false, cmd
}

func (o *filterOverlay) View(width, height int) string {
	t := o.m.s.theme
	w := min(56, width-10)

	if o.state != filterStateValue {
		o.menu.height = max(3, min(len(o.menu.items)+2, height-12))
		content := o.menu.View(w)

		if o.state == filterStateList {
			content += "\n\n" + keyHelp(t, "enter/del", "remove", "a", "add", "x", "clear", "esc", "close")
		}

		return t.Modal.Width(w + 6).Render(content)
	}

	lines := []string{
		t.Title.Render(o.field.Label + " " + o.operator.label),
		"",
		lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Accent).Padding(0, 1).Width(w).Render(o.input.View()),
	}

	if o.loading {
		lines = append(lines, o.m.spinner.View()+t.Muted.Render(" Loading suggestions…"))
	}

	maxSuggestions := max(3, min(10, height-16))
	start := max(0, o.suggestion-maxSuggestions+1)

	for i := start; i < len(o.suggestions) && i < start+maxSuggestions; i++ {
		label := o.optionLabel(o.suggestions[i])

		if i == o.suggestion {
			lines = append(lines, t.Key.Render("› ")+t.AccentText.Render(truncate(label, w-2)))
		} else {
			lines = append(lines, "  "+t.Text.Render(truncate(label, w-2)))
		}
	}

	if len(o.suggestions) > maxSuggestions {
		lines = append(lines, t.Muted.Render("  "+itoa(len(o.suggestions))+" suggestions"))
	}

	if o.err != "" {
		lines = append(lines, "", t.Error.Render(o.err))
	}

	lines = append(lines, "", keyHelp(t, "↑/↓", "suggestions", "enter", "apply", "esc", "back"))
	return t.Modal.Width(w + 6).Render(strings.Join(lines, "\n"))
}

// helpOverlay shows all key bindings.
type helpOverlay struct {
	m *mainModel
}

func newHelpOverlay(m *mainModel) overlay {
	return &helpOverlay{m: m}
}

func (o *helpOverlay) Update(msg tea.Msg) (bool, tea.Cmd) {
	_, ok := msg.(tea.KeyPressMsg)
	return ok, nil
}

func (o *helpOverlay) View(width, height int) string {
	t := o.m.s.theme
	colWidth := max(30, min(56, (width-14)/2))
	section := func(title string, pairs ...string) string {
		lines := []string{t.AccentText.Render(title)}

		for i := 0; i+1 < len(pairs); i += 2 {
			lines = append(lines, t.Key.Render(padRight(pairs[i], 17))+t.Text.Render(padRight(pairs[i+1], colWidth-17)))
		}

		return strings.Join(lines, "\n")
	}
	left := lipgloss.JoinVertical(lipgloss.Left,
		section("General",
			"1 2 3 4", "Dashboard, Sessions, Journey, Funnels",
			"p", "Select period",
			"[ / ]", "Previous / next period",
			"c", "Compare to previous period",
			"f", "Filter (add, remove)",
			"F", "Clear filter",
			"t", "Change graph scale",
			"s", "Switch dashboard",
			"r", "Refresh",
			"ctrl+l", "Log out",
			"q / ctrl+c", "Quit",
		),
		"",
		section("Dashboard",
			"tab / shift+tab", "Next / previous panel",
			"↑ ↓ / j k", "Select entry or panel",
			"← → / h l", "Switch tab or metric",
			", .", "Inspect graph values",
			"enter", "Filter by entry",
			"d / space", "Show details",
			"pgup / pgdown", "Scroll",
		),
	)
	right := lipgloss.JoinVertical(lipgloss.Left,
		section("Details",
			"/", "Search",
			"x", "Clear search",
			"s / S", "Sort column / direction",
			"→ / l", "Drill down (versions, …)",
			"enter", "Filter by entry",
			"esc / ←", "Back",
		),
		"",
		section("Sessions",
			"enter", "Show session",
			"esc", "Back to list",
		),
		"",
		section("Journey",
			"→ / enter", "Follow visitors",
			"←", "Previous step",
			"R", "Reverse (from exit pages)",
		),
		"",
		section("Funnels",
			"↑ ↓", "Select funnel",
			"J K / pgup pgdn", "Scroll funnel",
			"/", "Search",
		),
	)
	content := lipgloss.JoinVertical(lipgloss.Left,
		t.Title.Render("Keyboard Shortcuts"),
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right),
		"",
		t.Muted.Render("Press any key to close."),
	)
	return t.Modal.Render(content)
}

func atoi(s string) int {
	n := 0

	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}

		n = n*10 + int(c-'0')
	}

	return n
}
