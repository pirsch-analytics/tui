package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/pirsch-analytics/tui/internal/api"
	"github.com/pirsch-analytics/tui/internal/stats"
)

const activeVisitorsInterval = time.Second * 30

const (
	viewDashboard = iota
	viewSessions
	viewJourney
	viewFunnels
)

var viewNames = []string{"Dashboard", "Sessions", "Journey", "Funnels"}

// entry is a cached result of a request.
type entry struct {
	data    any
	err     error
	loading bool
}

type (
	loadedMsg struct {
		key  string
		data any
		err  error
	}
	activeVisitorsMsg struct {
		visitors int
		err      error
	}
	activeVisitorsTickMsg struct{}
	statusMsg             struct{ text string }
	clearStatusMsg        struct{ id int }
)

// overlay is a modal shown on top of the current view.
type overlay interface {
	Update(msg tea.Msg) (bool, tea.Cmd)
	View(width, height int) string
}

// mainModel is the screen for a dashboard.
type mainModel struct {
	s              *shared
	svc            *stats.Service
	filter         *stats.Filter
	ctx            context.Context
	cancel         context.CancelFunc
	view           int
	cache          map[string]*entry
	spinner        spinner.Model
	overlay        overlay
	dash           *dashboardView
	details        []*detailView
	sessions       *sessionsView
	journey        *journeyView
	funnels        *funnelsView
	activeVisitors int
	activeLoaded   bool
	multiple       bool
	status         string
	statusID       int
}

func newMainModel(s *shared, dashboard api.Dashboard, multiple bool) *mainModel {
	ctx, cancel := context.WithCancel(context.Background())
	svc := stats.NewService(s.client, dashboard)
	m := &mainModel{
		s:        s,
		svc:      svc,
		filter:   stats.NewFilter(svc.Location()),
		ctx:      ctx,
		cancel:   cancel,
		cache:    make(map[string]*entry),
		spinner:  spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(lipgloss.NewStyle().Foreground(s.theme.Accent))),
		multiple: multiple,
	}
	m.dash = newDashboardView(m)
	m.sessions = newSessionsView(m)
	m.journey = newJourneyView(m)
	m.funnels = newFunnelsView(m)
	return m
}

func (m *mainModel) close() {
	m.cancel()
}

func (m *mainModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.loadActiveVisitors(), m.dash.ensure())
}

// load runs the function and stores the result in the cache (if not loaded yet).
func (m *mainModel) load(key string, fn func(ctx context.Context) (any, error)) tea.Cmd {
	if _, ok := m.cache[key]; ok {
		return nil
	}

	m.cache[key] = &entry{loading: true}
	ctx := m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		data, err := fn(ctx)
		return loadedMsg{key: key, data: data, err: err}
	}
}

// get returns the cached entry for the key.
func (m *mainModel) get(key string) *entry {
	return m.cache[key]
}

func (m *mainModel) loadActiveVisitors() tea.Cmd {
	svc, ctx := m.svc, m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		visitors, err := svc.ActiveVisitors(ctx)
		return activeVisitorsMsg{visitors: visitors, err: err}
	}
}

// setFilter replaces the filter and reloads the statistics of the current view.
func (m *mainModel) setFilter(f *stats.Filter) tea.Cmd {
	m.filter = f
	return m.reloadView()
}

func (m *mainModel) reloadView() tea.Cmd {
	var cmds []tea.Cmd

	if len(m.details) > 0 && m.view == viewDashboard {
		cmds = append(cmds, m.details[len(m.details)-1].reload())
	}

	switch m.view {
	case viewDashboard:
		cmds = append(cmds, m.dash.ensure())
	case viewSessions:
		cmds = append(cmds, m.sessions.ensure())
	case viewJourney:
		cmds = append(cmds, m.journey.ensure())
	case viewFunnels:
		cmds = append(cmds, m.funnels.ensure())
	}

	return tea.Batch(cmds...)
}

// refresh clears the cache and reloads everything.
func (m *mainModel) refresh() tea.Cmd {
	m.cache = make(map[string]*entry)
	m.sessions.reset()
	m.journey.reset()
	return tea.Batch(m.reloadView(), m.loadActiveVisitors())
}

// applyField sets the filter fields (like clicking an entry on the dashboard).
func (m *mainModel) applyFields(fields []stats.Field) tea.Cmd {
	if len(fields) == 0 {
		return nil
	}

	f := m.filter.Copy()

	for i, field := range fields {
		if i == 0 && (field.Key == "path" || field.Key == "pattern") {
			f.RemoveField("pattern")
			f.RemoveField("path")
		}

		f.SetField(field.Key, field.Value, field.Label)
	}

	return tea.Batch(m.setFilter(f), m.setStatus("Filter: "+stats.FieldValueLabel(fields[len(fields)-1])))
}

func (m *mainModel) setStatus(text string) tea.Cmd {
	m.statusID++
	m.status = text
	id := m.statusID
	return tea.Tick(time.Second*3, func(time.Time) tea.Msg { return clearStatusMsg{id: id} })
}

func (m *mainModel) setView(view int) tea.Cmd {
	m.view = view
	return m.reloadView()
}

func (m *mainModel) handleError(err error) tea.Cmd {
	if errors.Is(err, api.ErrUnauthorized) {
		return func() tea.Msg { return unauthorizedMsg{} }
	}

	return nil
}

// inputFocused returns true if a text input of the current view has the focus.
func (m *mainModel) inputFocused() bool {
	if m.view == viewDashboard && len(m.details) > 0 {
		return m.details[len(m.details)-1].searching
	}

	if m.view == viewFunnels {
		return m.funnels.searching
	}

	return false
}

// claims returns true if the current view handles the key itself.
func (m *mainModel) claims(key string) bool {
	if m.view == viewDashboard && len(m.details) > 0 {
		return key == "s" || key == "S"
	}

	return false
}

func (m *mainModel) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return cmd
	case loadedMsg:
		if e, ok := m.cache[msg.key]; ok {
			e.data, e.err, e.loading = msg.data, msg.err, false
		}

		if msg.err != nil {
			return m.handleError(msg.err)
		}

		// load the statistics of the selected funnel once the funnels have been loaded
		if msg.key == funnelsKey && m.view == viewFunnels {
			return m.funnels.ensure()
		}

		return nil
	case activeVisitorsMsg:
		if msg.err == nil {
			m.activeVisitors = msg.visitors
			m.activeLoaded = true
		}

		return tea.Batch(m.handleError(msg.err), tea.Tick(activeVisitorsInterval, func(time.Time) tea.Msg { return activeVisitorsTickMsg{} }))
	case activeVisitorsTickMsg:
		// periods relative to the current time (like live) are updated automatically
		if m.filter.IncludeTime() && m.overlay == nil {
			return m.refresh()
		}

		return m.loadActiveVisitors()
	case clearStatusMsg:
		if msg.id == m.statusID {
			m.status = ""
		}

		return nil
	case statusMsg:
		return m.setStatus(msg.text)
	case detailLoadedMsg:
		for _, d := range m.details {
			d.loaded(msg)
		}

		return m.handleError(msg.err)
	case sessionsMsg, sessionStepsMsg:
		return m.sessions.Update(msg)
	case journeyMsg:
		return m.journey.Update(msg)
	case optionsMsg:
		if m.overlay != nil {
			_, cmd := m.overlay.Update(msg)
			return cmd
		}

		return nil
	}

	if m.overlay != nil {
		current := m.overlay
		closeOverlay, cmd := current.Update(msg)

		if closeOverlay && m.overlay == current {
			m.overlay = nil
		}

		return cmd
	}

	if key, ok := msg.(tea.KeyPressMsg); ok && !m.inputFocused() && !m.claims(key.String()) {
		if cmd, handled := m.handleGlobalKey(key); handled {
			return cmd
		}
	}

	switch m.view {
	case viewDashboard:
		if len(m.details) > 0 {
			return m.details[len(m.details)-1].Update(msg)
		}

		return m.dash.Update(msg)
	case viewSessions:
		return m.sessions.Update(msg)
	case viewJourney:
		return m.journey.Update(msg)
	case viewFunnels:
		return m.funnels.Update(msg)
	}

	return nil
}

func (m *mainModel) handleGlobalKey(key tea.KeyPressMsg) (tea.Cmd, bool) {
	switch key.String() {
	case "q":
		return tea.Quit, true
	case "?":
		m.overlay = newHelpOverlay(m)
		return nil, true
	case "p":
		m.overlay = newPeriodOverlay(m)
		return nil, true
	case "c":
		m.overlay = newCompareOverlay(m)
		return nil, true
	case "f":
		m.overlay = newFilterOverlay(m)
		return nil, true
	case "F":
		if len(m.filter.Fields) > 0 {
			f := m.filter.Copy()
			f.Fields = nil
			return tea.Batch(m.setFilter(f), m.setStatus("Filter cleared")), true
		}

		return nil, true
	case "s":
		if m.multiple {
			return func() tea.Msg { return switchDashboardMsg{} }, true
		}

		return m.setStatus("You only have access to one dashboard."), true
	case "r":
		return tea.Batch(m.refresh(), m.setStatus("Refreshed")), true
	case "1", "2", "3", "4":
		return m.setView(int(key.String()[0] - '1')), true
	case "[", "]":
		dir := -1

		if key.String() == "]" {
			dir = 1
		}

		f := m.filter.Copy()

		if f.Shift(dir) {
			return m.setFilter(f), true
		}

		return nil, true
	case "t":
		f := m.filter.Copy()
		index := 0

		for i, s := range stats.Scales {
			if s == f.Scale {
				index = i
			}
		}

		f.Scale = stats.Scales[(index+1)%len(stats.Scales)]
		cmd := m.setFilter(f)

		if eff := f.EffectiveScale(); eff != f.Scale {
			return tea.Batch(cmd, m.setStatus("Scale: "+cases(f.Scale)+" (the period is too short, showing "+eff+"s)")), true
		}

		return tea.Batch(cmd, m.setStatus("Scale: "+cases(f.Scale))), true
	case "ctrl+l":
		return func() tea.Msg { return logoutMsg{} }, true
	}

	return nil, false
}

func (m *mainModel) View() string {
	header := m.headerView()
	footer := m.footerView()
	height := max(1, m.s.height-lipgloss.Height(header)-lipgloss.Height(footer))
	var content string

	switch m.view {
	case viewDashboard:
		if len(m.details) > 0 {
			content = m.details[len(m.details)-1].View(m.s.width, height)
		} else {
			content = m.dash.View(m.s.width, height)
		}
	case viewSessions:
		content = m.sessions.View(m.s.width, height)
	case viewJourney:
		content = m.journey.View(m.s.width, height)
	case viewFunnels:
		content = m.funnels.View(m.s.width, height)
	}

	content = lipgloss.NewStyle().Width(m.s.width).Height(height).MaxHeight(height).Render(content)
	screen := lipgloss.JoinVertical(lipgloss.Left, header, content, footer)

	if m.overlay != nil {
		screen = placeOverlay(screen, m.overlay.View(m.s.width, m.s.height), m.s.width, m.s.height)
	}

	return screen
}

func (m *mainModel) headerView() string {
	t := m.s.theme
	width := m.s.width
	name := m.svc.Dashboard.Name()
	left := logo(t) + t.Muted.Render("  │  ") + t.Bold.Render(name)

	var right []string

	if m.activeLoaded {
		right = append(right, t.Positive.Render("●")+t.Text.Render(" "+stats.FormatNumber(float64(m.activeVisitors))+" live"))
	}

	period := t.Bold.Render(m.filter.PeriodLabel())

	if cmp := m.filter.CompareLabel(); cmp != "" {
		period += t.Muted.Render(" vs. ") + t.Text.Render(cmp)
	}

	right = append(right, period)
	rightText := strings.Join(right, t.Muted.Render("  │  "))
	line1 := spaceBetween(left, rightText, width)

	// view tabs
	var viewTabs []string

	for i, name := range viewNames {
		label := t.Muted.Render(itoa(i+1)+" ") + name

		if i == m.view {
			viewTabs = append(viewTabs, t.TabActive.Render(itoa(i+1)+" "+name))
		} else {
			viewTabs = append(viewTabs, t.TabInactive.Render(label))
		}
	}

	line2 := strings.Join(viewTabs, "   ")
	lines := []string{line1, "", line2}

	if len(m.filter.Fields) > 0 {
		var chips []string

		for _, field := range m.filter.Fields {
			chips = append(chips, t.Chip.Render(truncate(stats.FieldValueLabel(field), 50)))
		}

		filterLine := t.Muted.Render("Filter ") + strings.Join(chips, " ")
		lines = append(lines, truncate(filterLine, width))
	}

	lines = append(lines, t.Muted.Render(strings.Repeat("─", width)))
	return strings.Join(lines, "\n")
}

func (m *mainModel) footerView() string {
	t := m.s.theme
	var help string

	switch m.view {
	case viewDashboard:
		if len(m.details) > 0 {
			help = m.details[len(m.details)-1].help()
		} else {
			help = m.dash.help()
		}
	case viewSessions:
		help = m.sessions.help()
	case viewJourney:
		help = m.journey.help()
	case viewFunnels:
		help = m.funnels.help()
	default:
		help = keyHelp(t, "1-4", "views", "?", "help", "q", "quit")
	}

	if m.status != "" {
		help = t.AccentText.Render(m.status)
	}

	return truncate(" "+help, m.s.width)
}

// spaceBetween renders left and right aligned text on a single line.
func spaceBetween(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)

	if gap < 1 {
		return truncate(left+" "+right, width)
	}

	return left + strings.Repeat(" ", gap) + right
}

func cases(s string) string {
	if s == "" {
		return s
	}

	return strings.ToUpper(s[:1]) + s[1:]
}
