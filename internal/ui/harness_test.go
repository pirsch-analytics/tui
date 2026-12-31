package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/cursor"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/pirsch-analytics/tui/internal/api"
	"github.com/pirsch-analytics/tui/internal/config"
)

// driver runs the app without a terminal, so that the screens can be tested.
type driver struct {
	t    *testing.T
	app  *App
	msgs chan tea.Msg
}

func newDriver(t *testing.T, app *App, width, height int) *driver {
	d := &driver{t: t, app: app, msgs: make(chan tea.Msg, 1000)}
	d.send(tea.WindowSizeMsg{Width: width, Height: height})
	d.exec(app.Init())
	return d
}

func (d *driver) exec(cmd tea.Cmd) {
	if cmd == nil {
		return
	}

	go func() {
		msg := cmd()

		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				d.exec(c)
			}

			return
		}

		switch msg.(type) {
		case nil, spinner.TickMsg, activeVisitorsTickMsg, cursor.BlinkMsg:
			return
		}

		d.msgs <- msg
	}()
}

func (d *driver) send(msg tea.Msg) {
	_, cmd := d.app.Update(msg)
	d.exec(cmd)
}

func (d *driver) key(keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg

		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "shift+tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "space":
			msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		case "pgdown":
			msg = tea.KeyPressMsg{Code: tea.KeyPgDown}
		case "ctrl+l":
			msg = tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl}
		default:
			r := []rune(k)[0]
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}

		d.send(msg)
	}
}

func (d *driver) typeText(s string) {
	for _, r := range s {
		d.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// settle processes messages until no message arrived for the duration.
func (d *driver) settle(quiet time.Duration) {
	deadline := time.After(time.Second * 20)

	for {
		select {
		case msg := <-d.msgs:
			d.send(msg)
		case <-time.After(quiet):
			return
		case <-deadline:
			d.t.Log("settle: deadline reached")
			return
		}
	}
}

func (d *driver) dump(name string) string {
	view := d.app.View().Content
	dir := os.Getenv("PIRSCH_TEST_DUMP")

	if dir != "" {
		_ = os.WriteFile(filepath.Join(dir, name+".txt"), []byte(ansi.Strip(view)), 0o644)
		_ = os.WriteFile(filepath.Join(dir, name+".ansi"), []byte(view), 0o644)
	}

	return ansi.Strip(view)
}

// TestScreens logs in and walks through the screens.
// It is skipped unless PIRSCH_TEST_URL, PIRSCH_TEST_EMAIL, and PIRSCH_TEST_PASSWORD are set.
func TestScreens(t *testing.T) {
	baseURL := os.Getenv("PIRSCH_TEST_URL")

	if baseURL == "" {
		t.Skip("PIRSCH_TEST_URL not set")
	}

	client, err := api.NewClient(api.ClientConfig{BaseURL: baseURL, Insecure: true})

	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := config.Load(filepath.Join(t.TempDir(), "config.json"))
	width, height := 160, 60

	if os.Getenv("PIRSCH_TEST_NARROW") != "" {
		width, height = 90, 40
	}

	app := New(Options{Client: client, Config: cfg, Theme: ThemeDark})
	d := newDriver(t, app, width, height)
	d.settle(time.Millisecond * 200)

	if !strings.Contains(d.dump("01_login"), "Log in") {
		t.Fatal("login screen expected")
	}

	d.typeText(os.Getenv("PIRSCH_TEST_EMAIL"))
	d.key("tab")
	d.typeText(os.Getenv("PIRSCH_TEST_PASSWORD"))
	d.key("enter")
	d.settle(time.Second * 2)
	out := d.dump("02_dashboard")

	if !strings.Contains(out, "Unique Visitors") {
		t.Fatal("dashboard expected")
	}

	if cfg.Session == "" {
		t.Fatal("session expected to be stored")
	}

	steps := []struct {
		name string
		keys []string
	}{
		{"03_graph_metric", []string{"right", ",", ","}},
		{"04_pages_panel", []string{"tab", "down", "down"}},
		{"05_pages_tab_entry", []string{"right"}},
		{"06_details", []string{"d"}},
		{"07_details_sort", []string{"s", "s"}},
		{"08_details_back", []string{"esc"}},
		{"09_scroll", []string{"tab", "tab", "tab", "tab", "tab"}},
		{"10_devices_browser", []string{"tab", "right"}},
		{"11_browser_details", []string{"d"}},
		{"12_browser_versions", []string{"right"}},
		{"13_back", []string{"esc", "esc"}},
		{"14_filter_entry", []string{"enter"}},
		{"15_period", []string{"p"}},
		{"16_period_30d", []string{"o"}},
		{"17_compare", []string{"c", "r"}},
		{"18_filter_overlay", []string{"f"}},
		{"19_filter_add", []string{"a"}},
		{"20_filter_field", []string{"enter", "enter"}},
		{"21_filter_value", []string{"esc", "esc", "esc", "esc"}},
		{"22_events", []string{"g", "tab", "tab", "tab", "tab", "tab", "d"}},
		{"23_event_meta", []string{"right"}},
		{"24_back", []string{"esc", "esc", "F"}},
		{"25_sessions", []string{"2"}},
		{"26_session", []string{"enter"}},
		{"27_journey", []string{"esc", "3"}},
		{"28_journey_next", []string{"enter"}},
		{"29_journey_next2", []string{"down", "enter"}},
		{"30_funnels", []string{"4"}},
		{"30_funnels_compare", []string{"c", "r"}},
		{"30_funnels_open", []string{"enter"}},
		{"30_funnels_back", []string{"esc", "c", "x"}},
		{"31_help", []string{"1", "?"}},
		{"32_live", []string{"esc", "p", "l"}},
		{"33_today", []string{"p", "t"}},
	}

	for _, step := range steps {
		d.key(step.keys...)
		d.settle(time.Second * 2)
		d.dump(step.name)
	}

	// end the session
	d.key("ctrl+l")
	d.settle(time.Second)

	if !strings.Contains(d.dump("34_logout"), "logged out") {
		t.Fatal("logout expected")
	}
}

// TestSecretLogin logs in using a client secret.
// It is skipped unless PIRSCH_TEST_URL and PIRSCH_TEST_SECRET are set.
func TestSecretLogin(t *testing.T) {
	baseURL, secret := os.Getenv("PIRSCH_TEST_URL"), os.Getenv("PIRSCH_TEST_SECRET")

	if baseURL == "" || secret == "" {
		t.Skip("PIRSCH_TEST_URL or PIRSCH_TEST_SECRET not set")
	}

	client, err := api.NewClient(api.ClientConfig{BaseURL: baseURL, Insecure: true})

	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := config.Load(filepath.Join(t.TempDir(), "config.json"))
	app := New(Options{Client: client, Config: cfg, Theme: ThemeLight})
	d := newDriver(t, app, 140, 50)
	d.settle(time.Millisecond * 200)
	d.key("shift+tab", "right", "tab")
	d.typeText(secret)
	d.key("enter")
	d.settle(time.Second * 2)

	if out := d.dump("secret_dashboard"); !strings.Contains(out, "Unique Visitors") {
		t.Fatal("dashboard expected")
	}

	if cfg.Secret != secret || cfg.Session != "" {
		t.Fatal("secret expected to be stored")
	}

	d.key("ctrl+l")
	d.settle(time.Millisecond * 500)

	if out := d.dump("secret_logout"); !strings.Contains(out, "logged out") || cfg.Secret != "" {
		t.Fatal("logout expected")
	}
}
