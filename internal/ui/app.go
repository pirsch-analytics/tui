package ui

import (
	"context"
	"errors"
	"slices"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/pirsch-analytics/tui/internal/api"
	"github.com/pirsch-analytics/tui/internal/config"
)

const requestTimeout = time.Second * 75

// Options are the options to start the app.
type Options struct {
	Client *api.Client
	Config *config.Config

	// Theme is the name of the theme. The auto theme detects whether the terminal has a dark background.
	Theme string

	// Dashboard is the ID or hostname of the dashboard to open.
	Dashboard string

	// StoreCredentials is set if the credentials passed with the client should be stored.
	StoreCredentials bool
}

// shared is the state shared by all screens.
type shared struct {
	client *api.Client
	config *config.Config
	theme  *Theme
	width  int
	height int
}

type screen int

const (
	screenLoading screen = iota
	screenLogin
	screenPicker
	screenMain
)

type (
	dashboardsMsg struct {
		dashboards []api.Dashboard
		err        error
	}
	loggedInMsg        struct{}
	logoutMsg          struct{}
	unauthorizedMsg    struct{}
	openDashboardMsg   struct{ dashboard api.Dashboard }
	switchDashboardMsg struct{}
)

// App is the root model of the TUI.
type App struct {
	s          *shared
	screen     screen
	spinner    spinner.Model
	login      *loginModel
	picker     *pickerModel
	main       *mainModel
	dashboards []api.Dashboard
	dashboard  string
	err        error
	themeName  string
	themeReady bool
}

type themeTimeoutMsg struct{}

// New creates the app.
func New(options Options) *App {
	s := &shared{
		client: options.Client,
		config: options.Config,
		theme:  NewTheme(options.Theme, true),
		width:  80,
		height: 24,
	}
	app := &App{
		s:          s,
		spinner:    spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(lipgloss.NewStyle().Foreground(s.theme.Accent))),
		dashboard:  options.Dashboard,
		themeName:  options.Theme,
		themeReady: options.Theme != ThemeAuto && options.Theme != "",
	}

	if app.dashboard == "" {
		app.dashboard = options.Config.Dashboard
	}

	if options.StoreCredentials {
		app.storeCredentials(true)
	}

	if options.Client.Secret() == "" && options.Client.SessionToken() == "" {
		app.showLogin("")
	} else {
		app.screen = screenLoading
	}

	return app
}

// Init implements tea.Model.
func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{a.spinner.Tick}

	if !a.themeReady {
		// the background color is only set after the terminal has been queried for its own background color
		cmds = append(cmds, tea.RequestBackgroundColor, tea.Tick(time.Second, func(time.Time) tea.Msg { return themeTimeoutMsg{} }))
	}

	if a.screen == screenLoading {
		cmds = append(cmds, a.loadDashboards())
	} else if a.login != nil {
		cmds = append(cmds, a.login.Init())
	}

	return tea.Batch(cmds...)
}

func (a *App) setTheme(theme *Theme) {
	a.themeReady = true
	a.s.theme = theme
	a.spinner.Style = lipgloss.NewStyle().Foreground(theme.Accent)

	if a.login != nil {
		a.login.applyTheme()
	}
}

func (a *App) loadDashboards() tea.Cmd {
	client := a.s.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		dashboards, err := client.Dashboards(ctx)
		return dashboardsMsg{dashboards: dashboards, err: err}
	}
}

func (a *App) showLogin(message string) {
	a.screen = screenLogin
	a.login = newLoginModel(a.s, message)
	a.main = nil
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.s.width, a.s.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
	case tea.BackgroundColorMsg:
		if !a.themeReady {
			a.setTheme(NewTheme(a.themeName, msg.IsDark()))
		}

		return a, nil
	case themeTimeoutMsg:
		a.themeReady = true
		return a, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		a.spinner, cmd = a.spinner.Update(msg)
		return a, cmd
	case loggedInMsg:
		a.storeCredentials(a.login != nil && a.login.stayLoggedIn)
		a.screen = screenLoading
		a.err = nil
		return a, a.loadDashboards()
	case dashboardsMsg:
		return a, a.handleDashboards(msg)
	case openDashboardMsg:
		return a, a.openDashboard(msg.dashboard)
	case switchDashboardMsg:
		a.picker = newPickerModel(a.s, a.dashboards, true)
		a.screen = screenPicker
		return a, nil
	case unauthorizedMsg:
		a.s.client.ClearCredentials()
		a.s.config.ClearCredentials()
		_ = a.s.config.Save()
		a.showLogin("Your session has expired or the client secret is invalid. Please log in again.")
		return a, a.login.Init()
	case logoutMsg:
		// the session is ended in the background using a copy of the client, as the credentials are removed now
		client := a.s.client.Clone()
		a.s.client.ClearCredentials()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
			defer cancel()
			_ = client.Logout(ctx)
		}()
		a.s.config.ClearCredentials()
		_ = a.s.config.Save()
		a.showLogin("You have been logged out.")
		return a, a.login.Init()
	}

	var cmd tea.Cmd

	switch a.screen {
	case screenLoading:
		if key, ok := msg.(tea.KeyPressMsg); ok {
			if key.String() == "q" || key.String() == "esc" {
				return a, tea.Quit
			}

			if a.err != nil && key.String() == "r" {
				a.err = nil
				return a, a.loadDashboards()
			}

			if a.err != nil && key.String() == "l" {
				a.showLogin("")
				return a, a.login.Init()
			}
		}
	case screenLogin:
		cmd = a.login.Update(msg)
	case screenPicker:
		cmd = a.picker.Update(msg)
	case screenMain:
		cmd = a.main.Update(msg)
	}

	return a, cmd
}

func (a *App) handleDashboards(msg dashboardsMsg) tea.Cmd {
	if msg.err != nil {
		if errors.Is(msg.err, api.ErrUnauthorized) {
			a.s.client.ClearCredentials()
			a.s.config.ClearCredentials()
			_ = a.s.config.Save()
			a.showLogin("Your session has expired or the client secret is invalid. Please log in again.")
			return a.login.Init()
		}

		a.screen = screenLoading
		a.err = msg.err
		return nil
	}

	a.dashboards = msg.dashboards
	slices.SortStableFunc(a.dashboards, func(x, y api.Dashboard) int {
		if x.Name() < y.Name() {
			return -1
		} else if x.Name() > y.Name() {
			return 1
		}

		return 0
	})

	if len(a.dashboards) == 0 {
		a.screen = screenLoading
		a.err = errors.New("no dashboards found. Create a dashboard or check the permissions of the client")
		return nil
	}

	if len(a.dashboards) == 1 {
		return a.openDashboard(a.dashboards[0])
	}

	for _, d := range a.dashboards {
		if a.dashboard != "" && (d.ID == a.dashboard || d.Hostname == a.dashboard) {
			return a.openDashboard(d)
		}
	}

	a.picker = newPickerModel(a.s, a.dashboards, false)
	a.screen = screenPicker
	return nil
}

func (a *App) openDashboard(dashboard api.Dashboard) tea.Cmd {
	if a.main != nil {
		a.main.close()
	}

	a.dashboard = dashboard.ID

	if a.s.config.Dashboard != dashboard.ID {
		a.s.config.Dashboard = dashboard.ID
		_ = a.s.config.Save()
	}

	a.main = newMainModel(a.s, dashboard, len(a.dashboards) > 1)
	a.screen = screenMain
	return a.main.Init()
}

func (a *App) storeCredentials(store bool) {
	cfg := a.s.config
	cfg.ClearCredentials()

	if store {
		cfg.URL = a.s.client.BaseURL()
		cfg.Session = a.s.client.SessionToken()
		cfg.Secret = a.s.client.Secret()
	}

	_ = cfg.Save()
}

// View implements tea.Model.
func (a *App) View() tea.View {
	t := a.s.theme
	var content string

	switch a.screen {
	case screenLoading:
		if a.err != nil {
			content = centered(a.s.width, a.s.height, lipgloss.JoinVertical(lipgloss.Center,
				logo(t),
				"",
				t.Error.Render(truncate("Error: "+a.err.Error(), a.s.width-4)),
				"",
				keyHelp(t, "r", "retry", "l", "login", "q", "quit"),
			))
		} else {
			content = centered(a.s.width, a.s.height, lipgloss.JoinVertical(lipgloss.Center,
				logo(t),
				"",
				a.spinner.View()+t.Muted.Render(" Loading dashboards…"),
			))
		}
	case screenLogin:
		content = a.login.View()
	case screenPicker:
		content = a.picker.View()
	case screenMain:
		content = a.main.View()
	}

	v := tea.NewView(content)
	v.AltScreen = true

	if a.themeReady {
		v.BackgroundColor = t.Background
		v.ForegroundColor = t.Primary
	}

	v.WindowTitle = "Pirsch Analytics"

	if a.screen == screenMain && a.main != nil {
		v.WindowTitle = "Pirsch Analytics · " + a.main.svc.Dashboard.Name()
	}

	return v
}

func logo(t *Theme) string {
	return t.Logo.Render("Pirsch") + t.Muted.Render(" Analytics")
}
