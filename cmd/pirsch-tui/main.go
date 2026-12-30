package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/pirsch-analytics/tui/internal/api"
	"github.com/pirsch-analytics/tui/internal/config"
	"github.com/pirsch-analytics/tui/internal/ui"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run() error {
	baseURL := flag.String("url", "", "URL of the Pirsch API (default "+api.DefaultBaseURL+", or $PIRSCH_URL)")
	dashboard := flag.String("dashboard", "", "ID or hostname of the dashboard to open")
	theme := flag.String("theme", "", "theme: "+strings.Join(ui.Themes, ", ")+" (default auto)")
	insecure := flag.Bool("insecure", false, "skip the TLS certificate verification (for local development only)")
	configPath := flag.String("config", "", "path to the configuration file")
	logout := flag.Bool("logout", false, "remove the stored credentials and exit")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("pirsch-tui", version)
		return nil
	}

	cfg, err := config.Load(*configPath)

	if err != nil {
		return fmt.Errorf("error loading the configuration: %w", err)
	}

	if *logout {
		cfg.ClearCredentials()
		return cfg.Save()
	}

	url := firstNonEmpty(*baseURL, os.Getenv("PIRSCH_URL"), cfg.URL, api.DefaultBaseURL)
	client, err := api.NewClient(api.ClientConfig{
		BaseURL:   url,
		Insecure:  *insecure,
		UserAgent: "pirsch-tui/" + version,
	})

	if err != nil {
		return err
	}

	// the stored credentials are only used for the server they were created for
	if cfg.URL == "" || strings.TrimRight(cfg.URL, "/") == client.BaseURL() {
		if cfg.Secret != "" {
			client.SetSecret(cfg.Secret)
		} else if cfg.Session != "" {
			client.SetSession(cfg.Session)
		}
	}

	if secret := os.Getenv("PIRSCH_CLIENT_SECRET"); secret != "" {
		client.SetSecret(secret)
	}

	themeName := firstNonEmpty(*theme, os.Getenv("PIRSCH_THEME"), cfg.Theme, ui.ThemeAuto)

	if !slices.Contains(ui.Themes, themeName) {
		return fmt.Errorf("unknown theme %q (available: %s)", themeName, strings.Join(ui.Themes, ", "))
	}

	app := ui.New(ui.Options{
		Client:    client,
		Config:    cfg,
		Theme:     themeName,
		Dashboard: *dashboard,
	})
	_, err = tea.NewProgram(app).Run()
	return err
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}

	return ""
}
