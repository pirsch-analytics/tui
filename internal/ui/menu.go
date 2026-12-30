package ui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// menuItem is an entry of a menu.
type menuItem struct {
	Label     string
	Hint      string
	Key       string
	Value     string
	Separator bool
	Active    bool
}

// menu is a selectable list with an optional search.
type menu struct {
	t          *Theme
	title      string
	items      []menuItem
	filtered   []int
	cursor     int
	search     textinput.Model
	searchable bool
	height     int
	offset     int
}

type menuResult int

const (
	menuNone menuResult = iota
	menuSelected
	menuCanceled
)

func newMenu(t *Theme, title string, items []menuItem, searchable bool) *menu {
	m := &menu{
		t:          t,
		title:      title,
		items:      items,
		searchable: searchable,
		search:     newInput(t, "Search…", 36),
		height:     14,
	}

	if searchable {
		m.search.Prompt = "/ "
		m.search.Focus()
	}

	m.applySearch()

	for i, idx := range m.filtered {
		if m.items[idx].Active {
			m.cursor = i
		}
	}

	return m
}

func (m *menu) applySearch() {
	query := strings.ToLower(strings.TrimSpace(m.search.Value()))
	m.filtered = m.filtered[:0]

	for i, item := range m.items {
		if query == "" || strings.Contains(strings.ToLower(item.Label+" "+item.Hint), query) {
			m.filtered = append(m.filtered, i)
		}
	}

	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}
}

// selected returns the selected item.
func (m *menu) selected() (menuItem, int, bool) {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return menuItem{}, -1, false
	}

	idx := m.filtered[m.cursor]
	return m.items[idx], idx, true
}

func (m *menu) Update(msg tea.Msg) (menuResult, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			return menuCanceled, nil
		case "enter":
			if _, _, ok := m.selected(); ok {
				return menuSelected, nil
			}

			return menuNone, nil
		case "up", "ctrl+p", "shift+tab":
			m.move(-1)
			return menuNone, nil
		case "down", "ctrl+n", "tab":
			m.move(1)
			return menuNone, nil
		case "pgup":
			m.move(-m.height)
			return menuNone, nil
		case "pgdown":
			m.move(m.height)
			return menuNone, nil
		case "home":
			m.cursor = 0
			return menuNone, nil
		case "end":
			m.cursor = max(0, len(m.filtered)-1)
			return menuNone, nil
		}

		if !m.searchable {
			switch key.String() {
			case "k":
				m.move(-1)
			case "j":
				m.move(1)
			default:
				// select an item using its shortcut
				for i, idx := range m.filtered {
					if m.items[idx].Key != "" && strings.EqualFold(m.items[idx].Key, key.String()) {
						m.cursor = i
						return menuSelected, nil
					}
				}
			}

			return menuNone, nil
		}
	}

	if !m.searchable {
		return menuNone, nil
	}

	var cmd tea.Cmd
	before := m.search.Value()
	m.search, cmd = m.search.Update(msg)

	if m.search.Value() != before {
		m.cursor = 0
		m.applySearch()
	}

	return menuNone, cmd
}

func (m *menu) move(dir int) {
	if len(m.filtered) == 0 {
		return
	}

	m.cursor = max(0, min(len(m.filtered)-1, m.cursor+dir))
}

// View renders the menu with the given width.
func (m *menu) View(width int) string {
	t := m.t
	var lines []string

	if m.title != "" {
		lines = append(lines, t.Title.Render(m.title), "")
	}

	if m.searchable {
		lines = append(lines, m.search.View(), "")
	}

	if len(m.filtered) == 0 {
		lines = append(lines, t.Muted.Render("No results"))
		return strings.Join(lines, "\n")
	}

	if m.cursor < m.offset {
		m.offset = m.cursor
	} else if m.cursor >= m.offset+m.height {
		m.offset = m.cursor - m.height + 1
	}

	m.offset = max(0, min(m.offset, len(m.filtered)-m.height))
	end := min(len(m.filtered), m.offset+m.height)

	for i := m.offset; i < end; i++ {
		item := m.items[m.filtered[i]]
		prefix := "  "
		style := t.Text

		if i == m.cursor {
			prefix = t.Key.Render("› ")
			style = t.AccentText
		}

		label := item.Label

		if item.Active {
			label += " ✓"
		}

		keyWidth := 0
		keyText := ""

		if item.Key != "" {
			keyText = t.Muted.Render(" " + item.Key)
			keyWidth = 2
		}

		hint := ""
		labelWidth := width - 2 - keyWidth

		if item.Hint != "" {
			hintWidth := min(ansiWidth(item.Hint), max(0, width/2-2))
			labelWidth -= hintWidth + 2
			hint = "  " + t.Muted.Render(padLeft(item.Hint, hintWidth))
		}

		lines = append(lines, prefix+style.Render(padRight(label, labelWidth))+hint+keyText)

		if item.Separator && m.search.Value() == "" && i < end-1 {
			lines = append(lines, t.Muted.Render(strings.Repeat("─", width)))
		}
	}

	if len(m.filtered) > m.height {
		lines = append(lines, "", t.Muted.Render(padLeft(
			strings.Join([]string{itoa(m.cursor + 1), "/", itoa(len(m.filtered))}, ""), width)))
	}

	return strings.Join(lines, "\n")
}
