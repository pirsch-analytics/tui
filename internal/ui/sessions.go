package ui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/pirsch-analytics/tui/internal/stats"
)

type sessionsMsg struct {
	key      string
	sessions []stats.Session
	err      error
}

type sessionStepsMsg struct {
	key   string
	steps []stats.SessionStep
	err   error
}

// sessionsView lists the sessions and shows the page views and events of a selected session.
type sessionsView struct {
	m        *mainModel
	key      string
	sessions []stats.Session
	err      error
	loading  bool
	selected int
	offset   int
	height   int

	open        *stats.Session
	stepsKey    string
	steps       []stats.SessionStep
	stepsErr    error
	stepsOffset int
}

func newSessionsView(m *mainModel) *sessionsView {
	return &sessionsView{m: m}
}

func (v *sessionsView) reset() {
	v.key = ""
	v.stepsKey = ""
}

func (v *sessionsView) ensure() tea.Cmd {
	f := v.m.filter.Copy()
	key := f.Key()
	var cmds []tea.Cmd

	if v.key != key {
		v.key = key
		v.loading = true
		v.err = nil
		svc, ctx := v.m.svc, v.m.ctx
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(ctx, requestTimeout)
			defer cancel()
			sessions, err := svc.Sessions(ctx, f)
			return sessionsMsg{key: key, sessions: sessions, err: err}
		})
	}

	if v.open != nil {
		cmds = append(cmds, v.loadSteps())
	}

	return tea.Batch(cmds...)
}

func (v *sessionsView) loadSteps() tea.Cmd {
	if v.open == nil {
		return nil
	}

	f := v.m.filter.Copy()
	session := *v.open
	key := session.VisitorID + "|" + session.SessionID + "|" + f.Key()

	if v.stepsKey == key {
		return nil
	}

	v.stepsKey = key
	v.steps = nil
	v.stepsErr = nil
	v.stepsOffset = 0
	svc, ctx := v.m.svc, v.m.ctx

	// the steps of a session are loaded for the whole period of the session
	f.Fields = nil
	f.SetRange(session.Start.In(f.Location), session.Time.In(f.Location))
	f.Compare = stats.CompareNone
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		steps, err := svc.SessionSteps(ctx, f, session.VisitorID, session.SessionID)
		return sessionStepsMsg{key: key, steps: steps, err: err}
	}
}

func (v *sessionsView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case sessionsMsg:
		if msg.key == v.key {
			v.loading = false
			v.sessions, v.err = msg.sessions, msg.err

			if v.selected >= len(v.sessions) {
				v.selected = max(0, len(v.sessions)-1)
			}
		}

		return v.m.handleError(msg.err)
	case sessionStepsMsg:
		if msg.key == v.stepsKey {
			v.steps, v.stepsErr = msg.steps, msg.err
		}

		return v.m.handleError(msg.err)
	case tea.KeyPressMsg:
		if v.open != nil {
			switch msg.String() {
			case "esc", "backspace", "left", "h":
				v.open = nil
			case "up", "k":
				v.stepsOffset = max(0, v.stepsOffset-1)
			case "down", "j":
				v.stepsOffset++
			case "pgup", "ctrl+u":
				v.stepsOffset = max(0, v.stepsOffset-v.height)
			case "pgdown", "ctrl+d":
				v.stepsOffset += v.height
			case "home", "g":
				v.stepsOffset = 0
			}

			return nil
		}

		switch msg.String() {
		case "up", "k":
			v.selected = max(0, v.selected-1)
		case "down", "j":
			v.selected = min(max(0, len(v.sessions)-1), v.selected+1)
		case "pgup", "ctrl+u":
			v.selected = max(0, v.selected-max(1, v.height-1))
		case "pgdown", "ctrl+d":
			v.selected = min(max(0, len(v.sessions)-1), v.selected+max(1, v.height-1))
		case "home", "g":
			v.selected = 0
		case "end", "G":
			v.selected = max(0, len(v.sessions)-1)
		case "enter", "right", "l", "d", "space":
			if v.selected < len(v.sessions) {
				session := v.sessions[v.selected]
				v.open = &session
				return v.loadSteps()
			}
		}
	}

	return nil
}

func (v *sessionsView) help() string {
	t := v.m.s.theme

	if v.open != nil {
		return keyHelp(t, "↑/↓", "scroll", "esc", "back", "p", "period", "f", "filter", "?", "help", "q", "quit")
	}

	return keyHelp(t, "↑/↓", "select", "enter", "show session", "p", "period", "f", "filter", "r", "refresh", "?", "help", "q", "quit")
}

func (v *sessionsView) View(width, height int) string {
	if v.open != nil {
		return v.sessionView(width, height)
	}

	t := v.m.s.theme
	innerWidth := width - 4
	count := ""

	if v.loading {
		count = v.m.spinner.View()
	} else if v.sessions != nil {
		count = itoa(len(v.sessions)) + " most recent sessions"
	}

	title := spaceBetween(t.Title.Render("Sessions"), t.Muted.Render(count), innerWidth)
	lines := []string{""}
	rowsHeight := max(1, height-2-1-1-1)
	v.height = rowsHeight

	switch {
	case v.err != nil:
		lines = append(lines, t.Error.Render(truncate(errorMessage(v.err), innerWidth)))
	case v.sessions == nil:
		lines = append(lines, v.m.spinner.View()+t.Muted.Render(" Loading…"))
	case len(v.sessions) == 0:
		lines = append(lines, t.Muted.Render("No sessions for this period."))
	default:
		if v.selected < v.offset {
			v.offset = v.selected
		} else if v.selected >= v.offset+rowsHeight {
			v.offset = v.selected - rowsHeight + 1
		}

		timeW, viewsW, durationW := 14, 7, 11
		rest := innerWidth - 1 - timeW - viewsW - durationW
		pagesW := max(16, rest*45/100)
		locationW := max(8, rest*20/100)
		deviceW := max(8, rest*17/100)
		sourceW := max(0, rest-pagesW-locationW-deviceW)
		col := func(s string, w int) string {
			return padRight(s, w-1) + " "
		}
		header := " " + padRight("Time", timeW) + col("Entry → Exit", pagesW) + padLeft("Views", viewsW) + padLeft("Duration", durationW) + "  " +
			col("Location", locationW-2) + col("Device", deviceW) + col("Source", sourceW)
		lines = append(lines, t.Muted.Render(truncate(header, innerWidth)))
		end := min(len(v.sessions), v.offset+rowsHeight)

		for i := v.offset; i < end; i++ {
			s := v.sessions[i]
			sel := i == v.selected
			style := t.Text

			if sel {
				style = t.Selected
			}

			pages := s.EntryPath

			if s.ExitPath != "" && s.ExitPath != s.EntryPath {
				pages += " → " + s.ExitPath
			}

			duration := stats.FormatSeconds(s.Duration)

			if s.Bounced {
				duration = "bounced"
			}

			location := stats.CountryName(s.Country)

			if s.City != "" {
				location = s.City + ", " + strings.ToUpper(s.Country)
			}

			device := strings.TrimSpace(s.Browser + " · " + s.OS)

			if s.Browser == "" && s.OS == "" {
				device = stats.PlatformName(s.Platform)
			}

			source := s.ReferrerName

			if source == "" {
				source = trimURL(s.Referrer)
			}

			if source == "" && s.UTMSource != "" {
				source = s.UTMSource
			}

			if source == "" {
				source = s.Channel
			}

			prefix := " "

			if sel {
				prefix = t.Key.Render("›")
			}

			main := padRight(s.Start.In(v.m.filter.Location).Format("Jan 02 15:04"), timeW) +
				col(pages, pagesW) +
				padLeft(stats.FormatNumber(s.PageViews), viewsW) +
				padLeft(duration, durationW) + "  "
			meta := col(location, locationW-2) + col(device, deviceW) + col(source, sourceW)
			line := prefix + style.Render(main) + t.Muted.Render(meta)

			if sel {
				line = prefix + t.Selected.Render(main+meta)
			}

			lines = append(lines, truncate(line, innerWidth))
		}
	}

	return box(t, title, strings.Join(lines, "\n"), width, height, true)
}

func (v *sessionsView) sessionView(width, height int) string {
	t := v.m.s.theme
	s := v.open
	innerWidth := width - 4
	loc := v.m.filter.Location
	title := spaceBetween(t.Title.Render("Session"), t.Muted.Render("Visitor "+s.VisitorID), innerWidth)
	field := func(label, value string) string {
		if value == "" {
			value = "–"
		}

		return t.Muted.Render(padRight(label, 14)) + t.Text.Render(value)
	}
	location := stats.CountryName(s.Country)

	if s.Region != "" {
		location = s.Region + ", " + location
	}

	if s.City != "" {
		location = s.City + ", " + location
	}

	referrer := s.ReferrerName

	if s.Referrer != "" && trimURL(s.Referrer) != s.ReferrerName {
		referrer = strings.TrimSpace(referrer + " " + trimURL(s.Referrer))
	}

	var utm []string

	for _, kv := range [][2]string{{"source", s.UTMSource}, {"medium", s.UTMMedium}, {"campaign", s.UTMCampaign}, {"content", s.UTMContent}, {"term", s.UTMTerm}} {
		if kv[1] != "" {
			utm = append(utm, kv[0]+"="+kv[1])
		}
	}

	bounced := "No"

	if s.Bounced {
		bounced = "Yes"
	}

	meta := []string{
		field("Start", s.Start.In(loc).Format("Mon, Jan 2, 2006 15:04:05")),
		field("Duration", stats.FormatSeconds(s.Duration)+"  ("+stats.FormatNumber(s.PageViews)+" page views, bounced: "+bounced+")"),
		field("Location", location),
		field("Language", languageLabel(s.Language)),
		field("Device", strings.TrimSpace(strings.Join([]string{s.Browser, s.BrowserVersion, "·", s.OS, s.OSVersion, "·", stats.PlatformName(s.Platform), stats.ScreenClassName(s.ScreenClass)}, " "))),
		field("Referrer", referrer),
		field("Channel", s.Channel),
		field("UTM", strings.Join(utm, ", ")),
		field("Hostname", s.Hostname),
	}

	// two columns for the metadata if there is enough space
	var lines []string
	lines = append(lines, "")

	if innerWidth >= 120 {
		half := (len(meta) + 1) / 2
		colWidth := innerWidth / 2

		for i := 0; i < half; i++ {
			left := padRight(meta[i], colWidth)
			right := ""

			if i+half < len(meta) {
				right = meta[i+half]
			}

			lines = append(lines, truncate(left+right, innerWidth))
		}
	} else {
		for _, line := range meta {
			lines = append(lines, truncate(line, innerWidth))
		}
	}

	lines = append(lines, "", t.Title.Render("Timeline"), "")
	stepsHeight := max(1, height-2-1-len(lines))
	v.height = stepsHeight

	switch {
	case v.stepsErr != nil:
		lines = append(lines, t.Error.Render(truncate(errorMessage(v.stepsErr), innerWidth)))
	case v.steps == nil:
		lines = append(lines, v.m.spinner.View()+t.Muted.Render(" Loading…"))
	default:
		var stepLines []string

		for i, step := range v.steps {
			timeText := t.Muted.Render(step.Time.In(loc).Format("15:04:05") + "  ")

			if step.Event != "" {
				line := timeText + t.Key.Render("◆ ") + t.Bold.Render(step.Event)

				if step.Duration > 0 {
					line += t.Muted.Render("  " + stats.FormatSeconds(step.Duration))
				}

				line += t.Muted.Render("  on " + step.Path)
				stepLines = append(stepLines, truncate(line, innerWidth))

				for _, kv := range step.Meta {
					stepLines = append(stepLines, truncate("            "+t.Muted.Render(kv[0]+": ")+t.Text.Render(kv[1]), innerWidth))
				}
			} else {
				line := timeText + t.Positive.Render("● ") + t.Text.Render(step.Path)

				if step.Title != "" {
					line += t.Muted.Render("  " + step.Title)
				}

				if step.Duration > 0 {
					line += t.Muted.Render("  · " + stats.FormatSeconds(step.Duration))
				}

				stepLines = append(stepLines, truncate(line, innerWidth))

				for _, kv := range step.Tags {
					stepLines = append(stepLines, truncate("            "+t.Muted.Render("tag "+kv[0]+": ")+t.Text.Render(kv[1]), innerWidth))
				}
			}

			if i < len(v.steps)-1 {
				stepLines = append(stepLines, t.Muted.Render("          │"))
			}
		}

		if len(stepLines) == 0 {
			stepLines = append(stepLines, t.Muted.Render("No page views or events found."))
		}

		v.stepsOffset = max(0, min(v.stepsOffset, len(stepLines)-stepsHeight))
		end := min(len(stepLines), v.stepsOffset+stepsHeight)
		lines = append(lines, stepLines[v.stepsOffset:end]...)
	}

	return box(t, title, strings.Join(lines, "\n"), width, height, true)
}

func trimURL(s string) string {
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	return strings.TrimSuffix(s, "/")
}

func languageLabel(code string) string {
	if code == "" {
		return ""
	}

	return stats.LanguageName(code)
}
