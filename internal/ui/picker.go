package ui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/pirsch-analytics/tui/internal/api"
)

// pickerModel lets the user select a dashboard.
type pickerModel struct {
	s          *shared
	dashboards []api.Dashboard
	menu       *menu
	cancelable bool
}

func dashboardMenu(t *Theme, dashboards []api.Dashboard, active string) *menu {
	items := make([]menuItem, 0, len(dashboards))

	for _, d := range dashboards {
		hint := ""

		if d.DisplayName != "" && d.DisplayName != d.Hostname {
			hint = d.Hostname
		}

		items = append(items, menuItem{Label: d.Name(), Hint: hint, Value: d.ID, Active: d.ID == active})
	}

	return newMenu(t, "Select a Dashboard", items, true)
}

func newPickerModel(s *shared, dashboards []api.Dashboard, cancelable bool) *pickerModel {
	return &pickerModel{
		s:          s,
		dashboards: dashboards,
		menu:       dashboardMenu(s.theme, dashboards, s.config.Dashboard),
		cancelable: cancelable,
	}
}

func (m *pickerModel) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+l" {
		return func() tea.Msg { return logoutMsg{} }
	}

	result, cmd := m.menu.Update(msg)

	switch result {
	case menuSelected:
		_, idx, _ := m.menu.selected()
		dashboard := m.dashboards[idx]
		return func() tea.Msg { return openDashboardMsg{dashboard: dashboard} }
	case menuCanceled:
		if m.cancelable {
			for _, d := range m.dashboards {
				if d.ID == m.s.config.Dashboard {
					return func() tea.Msg { return openDashboardMsg{dashboard: d} }
				}
			}
		}

		return tea.Quit
	}

	return cmd
}

func (m *pickerModel) View() string {
	t := m.s.theme
	m.menu.height = max(3, min(len(m.dashboards), m.s.height-14))
	width := min(70, m.s.width-8)
	content := lipgloss.JoinVertical(lipgloss.Left, logo(t), "", m.menu.View(width))
	help := keyHelp(t, "↑/↓", "select", "enter", "open", "type", "search", "ctrl+l", "log out", "esc", "back")
	return lipgloss.JoinVertical(lipgloss.Left,
		centered(m.s.width, m.s.height-1, t.Modal.Width(width+6).Render(content)),
		lipgloss.PlaceHorizontal(m.s.width, lipgloss.Center, help),
	)
}
