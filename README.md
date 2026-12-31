# Pirsch Analytics TUI

A Terminal User Interface (TUI) for [Pirsch Analytics](https://pirsch.io). View your statistics and data right from your terminal!

The TUI is built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), and [Bubbles](https://github.com/charmbracelet/bubbles) and uses [API version 2](https://docs.pirsch.io/api-sdks/api) exclusively. The statistics are calculated the same way as on the dashboard, so the numbers in your terminal match the numbers in your browser.

## Features

* Log in using your email and password, or a client secret
* Stay logged in (optional)
* Switch between all dashboards you have access to
* Overview with unique visitors, page views, sessions, bounce rate, session duration (or time on page and event duration), and conversion rate, including the growth compared to the previous period
* Graphs for all metrics, scaled by day, week, month, or year
* All panels of the dashboard:
  * Pages, entry pages, exit pages, and hostnames
  * Referrers and channels
  * UTM source, medium, campaign, content, and term
  * Conversion goals
  * Events, event pages, and tags
  * Countries, regions, cities, and languages
  * Operating systems, browsers, platforms, and screens
  * Weekdays (heatmap)
* Detail views with all columns, search, sorting, and pagination, like the details on the dashboard
* Drill-downs: browser and OS versions, referrer URLs, event metadata, and tag values
* Sessions with all page views and events (timeline) and their metadata
* Visitor journey, starting at the entry pages or backwards from the exit pages
* Funnels stored on the dashboard with the conversion rate, visitors, and drop-off of each step (requires Pirsch Plus)
* Filter by clicking an entry, or add filters manually with suggestions (is, is not, contains, ...)
* All periods of the dashboard (live, today, past 7 days, ...), custom ranges, and moving the period back and forth
* Comparison to the previous period or the previous year
* The colors and themes of the dashboard (light, dark, and colorblind-friendly)

Funnels can't be created or edited in the TUI. Use the dashboard to manage them. The Google Search Console keywords aren't available, as they are not part of API version 2.

## Installation

Make sure you have [Go](https://go.dev) installed (the version is set in the `go.mod`), then run:

```sh
go install github.com/pirsch-analytics/tui/cmd/pirsch-tui@latest
```

Or clone the repository and build it yourself:

```sh
git clone https://github.com/pirsch-analytics/tui.git
cd tui
go build -o pirsch-tui ./cmd/pirsch-tui
```

## Usage

Start the TUI and log in:

```sh
pirsch-tui
```

### Login

You can log in in two ways. Press `ctrl+t` (or `←`/`→` on the tabs at the top of the form) to switch between them.

* **Email & Password:** log in as a user with the same credentials you use for the dashboard. You will have access to all dashboards, just like on the dashboard.
* **Client Secret:** enter the secret (`prsh_...`) of an API client. Clients can be created in the account, team, or dashboard settings (API version 2) and have access to all dashboards of their level. The client needs the `statistics:r` permission (the `viewer` role is sufficient), `goals:r` to show conversion goals, and `funnels:r` to show funnels.

If you check *Stay logged in*, the session or client secret is stored in the configuration file (only readable by your user), so that you don't have to log in again the next time you start the TUI. Log out using `ctrl+l` or by running `pirsch-tui -logout`.

You can also pass the client secret using the `PIRSCH_CLIENT_SECRET` environment variable to skip the login.

### Options

| Flag | Environment Variable | Description |
|---|---|---|
| `-url` | `PIRSCH_URL` | URL of the Pirsch API. Defaults to `https://api.pirsch.io`. |
| | `PIRSCH_CLIENT_SECRET` | Client secret to log in with. |
| `-dashboard` | | ID (`dash_...`) or hostname of the dashboard to open. |
| `-theme` | `PIRSCH_THEME` | `auto` (default), `dark`, `light`, `dark-colorblind`, or `light-colorblind`. The `auto` theme uses the light or dark theme depending on the background color of your terminal. |
| `-config` | | Path to the configuration file. Defaults to `pirsch-tui/config.json` in your user configuration directory (like `~/.config`). |
| `-logout` | | Remove the stored credentials and exit. |
| `-insecure` | | Skip the TLS certificate verification. Only use this for local development! |
| `-version` | | Print the version and exit. |

### Keyboard Shortcuts

Press `?` within the TUI to show all shortcuts.

| Key | Action |
|---|---|
| `1` `2` `3` `4` | Switch between Dashboard, Sessions, Journey, and Funnels |
| `p` | Select the period (with shortcuts like `t` for today or `w` for the past 7 days) |
| `[` / `]` | Move to the previous/next period |
| `c` | Compare to the previous period or year |
| `f` | Show, add, and remove filters |
| `F` | Clear the filter |
| `t` | Change the scale of the graph (day, week, month, year) |
| `s` | Switch the dashboard |
| `r` | Refresh |
| `ctrl+l` | Log out |
| `q` / `ctrl+c` | Quit |

**Dashboard**

| Key | Action |
|---|---|
| `tab` / `shift+tab` | Next/previous panel |
| `↑` `↓` / `j` `k` | Select an entry (or move to the next/previous panel) |
| `←` `→` / `h` `l` | Switch the tab of a panel or the metric of the graph |
| `,` `.` | Inspect the values of the graph |
| `enter` | Filter by the selected entry |
| `d` / `space` | Show the details of a panel |
| `pgup` / `pgdown` | Scroll |

**Details**

| Key | Action |
|---|---|
| `/` | Search |
| `x` | Clear the search |
| `s` / `S` | Sort by the next column / change the direction |
| `→` / `l` | Drill down (browser versions, OS versions, referrer URLs, event metadata, tag values) |
| `enter` | Filter by the selected entry |
| `esc` / `←` | Back |

**Funnels**

| Key | Action |
|---|---|
| `↑` `↓` / `j` `k` | Select a funnel |
| `J` `K` / `pgup` `pgdown` | Scroll the funnel |
| `enter` | Show the funnel (on narrow terminals) |
| `/` | Search by name or tag |

The filter of the dashboard applies to the first step of the funnel, like on the dashboard. If a comparison is set, the previous period is shown for each step.

**Sessions and Journey**

| Key | Action |
|---|---|
| `enter` | Show the selected session / follow the visitors to the next step |
| `esc` / `←` | Back to the list / previous step |
| `R` | Reverse the journey (backwards from the exit pages) |

## Development

The `Makefile` contains the common tasks:

| Command | Description |
|---|---|
| `make run` | Start the TUI using the Pirsch API. |
| `make run-dev` | Start the TUI using the local development server (`DEV_URL`, defaults to `https://localhost.com:9999`). |
| `make build` | Build the binary `pirsch-tui` for the current platform. |
| `make release` | Build the release binaries for Linux, macOS, and Windows (amd64 and arm64) and their checksums in `dist/`. The version is taken from the latest Git tag or can be set using `make release VERSION=v1.0.0`. |
| `make test` | Run `go vet` and the tests. |
| `make lint` | Run `golangci-lint`. |
| `make clean` | Remove the binaries. |

The packages are structured as follows:

| Package | Description |
|---|---|
| `cmd/pirsch-tui` | Entry point, flags, and configuration. |
| `internal/api` | Client for API version 2 (login, dashboards, goals, funnels, reports). |
| `internal/config` | Configuration file (stored credentials, last dashboard, theme). |
| `internal/stats` | Statistics of the dashboard built on top of the report and funnel endpoints (filter, periods, panels, sessions, journey). |
| `internal/ui` | Bubble Tea models (login, dashboard, details, sessions, journey, overlays) and the theme. |

The integration tests run against a server and are skipped unless the environment variables are set:

```sh
PIRSCH_TEST_URL=https://localhost.com:9999 \
PIRSCH_TEST_INSECURE=1 \
PIRSCH_TEST_EMAIL=max@mustermann.de \
PIRSCH_TEST_PASSWORD=123456 \
go test ./... -count=1
```

`PIRSCH_TEST_SECRET` tests the login using a client secret, and `PIRSCH_TEST_DUMP=<dir>` writes the rendered screens of the UI tests to a directory.

To use the TUI with a local development server, pass its URL and skip the certificate verification:

```sh
go run ./cmd/pirsch-tui -url https://localhost.com:9999 -insecure
```

## License

MIT
