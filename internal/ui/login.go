package ui

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	loginModeUser = iota
	loginModeSecret
)

const (
	focusMode = iota
	focusEmail
	focusPassword
	focusSecret
	focusStay
	focusSubmit
)

type loginResultMsg struct {
	err error
}

type loginModel struct {
	s            *shared
	mode         int
	focus        int
	email        textinput.Model
	password     textinput.Model
	secret       textinput.Model
	stayLoggedIn bool
	loading      bool
	spinner      spinner.Model
	message      string
	err          string
}

func newLoginModel(s *shared, message string) *loginModel {
	t := s.theme
	m := &loginModel{
		s:            s,
		focus:        focusEmail,
		email:        newInput(t, "you@example.com", 40),
		password:     newInput(t, "Password", 40),
		secret:       newInput(t, "prsh_…", 40),
		stayLoggedIn: true,
		spinner:      spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(lipgloss.NewStyle().Foreground(t.Accent))),
		message:      message,
	}
	m.password.EchoMode = textinput.EchoPassword
	m.password.EchoCharacter = '•'
	m.secret.EchoMode = textinput.EchoPassword
	m.secret.EchoCharacter = '•'
	return m
}

func newInput(t *Theme, placeholder string, width int) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = placeholder
	input.SetWidth(width)
	styles := textinput.DefaultStyles(t.Dark)
	styles.Focused.Text = t.Text
	styles.Blurred.Text = t.Text
	styles.Focused.Placeholder = t.Muted.Faint(true)
	styles.Blurred.Placeholder = t.Muted.Faint(true)
	styles.Focused.Prompt = t.Key
	styles.Blurred.Prompt = t.Muted
	styles.Focused.Suggestion = t.Muted
	styles.Blurred.Suggestion = t.Muted
	styles.Cursor.Color = t.Accent
	input.SetStyles(styles)
	return input
}

// applyTheme updates the styles of the inputs after the theme has changed.
func (m *loginModel) applyTheme() {
	t := m.s.theme
	inputs := []*textinput.Model{&m.email, &m.password, &m.secret}
	placeholders := []string{"you@example.com", "Password", "prsh_…"}

	for i, input := range inputs {
		updated := newInput(t, placeholders[i], 40)
		updated.SetValue(input.Value())
		updated.EchoMode = input.EchoMode
		updated.EchoCharacter = input.EchoCharacter

		if input.Focused() {
			updated.Focus()
		}

		*input = updated
	}

	m.spinner.Style = lipgloss.NewStyle().Foreground(t.Accent)
}

func (m *loginModel) Init() tea.Cmd {
	return tea.Batch(m.updateFocus(), m.spinner.Tick)
}

func (m *loginModel) focusOrder() []int {
	if m.mode == loginModeUser {
		return []int{focusMode, focusEmail, focusPassword, focusStay, focusSubmit}
	}

	return []int{focusMode, focusSecret, focusStay, focusSubmit}
}

func (m *loginModel) moveFocus(dir int) tea.Cmd {
	order := m.focusOrder()
	i := 0

	for j, f := range order {
		if f == m.focus {
			i = j
		}
	}

	i = (i + dir + len(order)) % len(order)
	m.focus = order[i]
	return m.updateFocus()
}

func (m *loginModel) updateFocus() tea.Cmd {
	m.email.Blur()
	m.password.Blur()
	m.secret.Blur()

	switch m.focus {
	case focusEmail:
		return m.email.Focus()
	case focusPassword:
		return m.password.Focus()
	case focusSecret:
		return m.secret.Focus()
	}

	return nil
}

func (m *loginModel) switchMode() tea.Cmd {
	m.mode = 1 - m.mode
	m.err = ""
	return nil
}

func (m *loginModel) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return cmd
	case loginResultMsg:
		m.loading = false

		if msg.err != nil {
			m.err = msg.err.Error()
			return nil
		}

		return func() tea.Msg { return loggedInMsg{} }
	case tea.KeyPressMsg:
		if m.loading {
			return nil
		}

		switch msg.String() {
		case "esc":
			return tea.Quit
		case "tab", "down":
			return m.moveFocus(1)
		case "shift+tab", "up":
			return m.moveFocus(-1)
		case "ctrl+t":
			return m.switchMode()
		case "enter":
			if m.focus == focusMode {
				return m.moveFocus(1)
			}

			return m.submit()
		case "left", "right", "space", "h", "l":
			if m.focus == focusMode {
				return m.switchMode()
			}

			if m.focus == focusStay && (msg.String() == "space") {
				m.stayLoggedIn = !m.stayLoggedIn
				return nil
			}
		}
	}

	var cmd tea.Cmd

	switch m.focus {
	case focusEmail:
		m.email, cmd = m.email.Update(msg)
	case focusPassword:
		m.password, cmd = m.password.Update(msg)
	case focusSecret:
		m.secret, cmd = m.secret.Update(msg)
	}

	return cmd
}

func (m *loginModel) submit() tea.Cmd {
	m.err = ""
	m.message = ""
	client := m.s.client

	if m.mode == loginModeSecret {
		secret := strings.TrimSpace(m.secret.Value())

		if secret == "" {
			m.err = "Please enter a client secret."
			return nil
		}

		client.SetSecret(secret)
		return func() tea.Msg { return loggedInMsg{} }
	}

	email, password := strings.TrimSpace(m.email.Value()), m.password.Value()

	if email == "" || password == "" {
		m.err = "Please enter your email address and password."
		return nil
	}

	m.loading = true
	stay := m.stayLoggedIn
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		_, err := client.Login(ctx, email, password, stay)
		return loginResultMsg{err: err}
	}
}

func (m *loginModel) View() string {
	t := m.s.theme
	label := func(text string, focused bool) string {
		if focused {
			return t.AccentText.Render(text)
		}

		return t.Muted.Render(text)
	}
	field := func(title string, input textinput.Model, focused bool) string {
		style := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Border).
			Padding(0, 1).
			Width(46)

		if focused {
			style = style.BorderForeground(t.Accent)
		}

		return label(title, focused) + "\n" + style.Render(input.View())
	}
	modeTabs := tabs(t, []string{"Email & Password", "Client Secret"}, m.mode, m.focus == focusMode)

	if m.focus == focusMode {
		modeTabs = t.Key.Render("‹ ") + modeTabs + t.Key.Render(" ›")
	} else {
		modeTabs = "  " + modeTabs + "  "
	}

	var parts []string
	parts = append(parts, logo(t), "", t.Title.Render("Log in to your account"), "", modeTabs, "")

	if m.mode == loginModeUser {
		parts = append(parts, field("Email", m.email, m.focus == focusEmail), field("Password", m.password, m.focus == focusPassword))
	} else {
		parts = append(parts,
			field("Client Secret", m.secret, m.focus == focusSecret),
			t.Muted.Render("Create a client in the account, team,"),
			t.Muted.Render("or dashboard settings (API v2)."),
		)
	}

	check := "[ ]"

	if m.stayLoggedIn {
		check = "[✓]"
	}

	stay := check + " Stay logged in"

	if m.focus == focusStay {
		stay = t.AccentText.Render(stay)
	} else {
		stay = t.Text.Render(stay)
	}

	button := t.ButtonStyle.Render("Log in")

	if m.focus != focusSubmit {
		button = lipgloss.NewStyle().Foreground(t.Primary).Background(t.Elevation).Padding(0, 2).Render("Log in")
	}

	if m.loading {
		button = m.spinner.View() + t.Muted.Render(" Logging in…")
	}

	parts = append(parts, "", stay, "", button)

	if m.err != "" {
		parts = append(parts, "", t.Error.Width(48).Align(lipgloss.Center).Render(m.err))
	} else if m.message != "" {
		parts = append(parts, "", t.Muted.Width(48).Align(lipgloss.Center).Render(m.message))
	}

	parts = append(parts, "", t.Muted.Render(truncate(m.s.client.BaseURL(), 48)))
	form := lipgloss.JoinVertical(lipgloss.Center, parts...)
	help := keyHelp(t, "tab", "next", "←/→", "switch login", "space", "toggle", "enter", "log in", "esc", "quit")
	return lipgloss.JoinVertical(lipgloss.Left,
		centered(m.s.width, m.s.height-1, form),
		lipgloss.PlaceHorizontal(m.s.width, lipgloss.Center, help),
	)
}
