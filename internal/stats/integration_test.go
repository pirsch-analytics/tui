package stats

import (
	"context"
	"os"
	"testing"

	"github.com/pirsch-analytics/tui/internal/api"
)

// TestIntegration runs all statistics against a server.
// It is skipped unless PIRSCH_TEST_URL and either PIRSCH_TEST_SECRET or PIRSCH_TEST_EMAIL and PIRSCH_TEST_PASSWORD are set.
func TestIntegration(t *testing.T) {
	baseURL := os.Getenv("PIRSCH_TEST_URL")

	if baseURL == "" {
		t.Skip("PIRSCH_TEST_URL not set")
	}

	client, err := api.NewClient(api.ClientConfig{BaseURL: baseURL, Insecure: os.Getenv("PIRSCH_TEST_INSECURE") != ""})

	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	if secret := os.Getenv("PIRSCH_TEST_SECRET"); secret != "" {
		client.SetSecret(secret)
	} else if _, err := client.Login(ctx, os.Getenv("PIRSCH_TEST_EMAIL"), os.Getenv("PIRSCH_TEST_PASSWORD"), false); err != nil {
		t.Fatal(err)
	} else {
		t.Cleanup(func() { _ = client.Logout(context.Background()) })
	}

	dashboards, err := client.Dashboards(ctx)

	if err != nil || len(dashboards) == 0 {
		t.Fatalf("no dashboards: %v", err)
	}

	s := NewService(client, dashboards[0])

	for _, compare := range []string{CompareNone, ComparePrevious} {
		f := NewFilter(s.Location())
		f.Compare = compare

		if _, err := s.Overview(ctx, f); err != nil {
			t.Fatalf("overview: %v", err)
		}

		if _, err := s.Series(ctx, f); err != nil {
			t.Fatalf("series: %v", err)
		}

		if _, err := s.Weekdays(ctx, f); err != nil {
			t.Fatalf("weekdays: %v", err)
		}

		for _, panel := range Panels() {
			for _, st := range panel.Stats {
				for _, detail := range []bool{false, true} {
					table, err := st.Load(ctx, s, f, Options{Limit: 10, Detail: detail})

					if err != nil {
						t.Fatalf("%s (compare %q): %v", st.ID, compare, err)
					}

					for _, row := range table.Rows {
						if len(row.Values) != len(st.Columns) && (len(row.Values) != len(st.Columns)-1 || detail) {
							t.Fatalf("%s: %d values for %d columns", st.ID, len(row.Values), len(st.Columns))
						}
					}

					if st.Drill != nil && len(table.Rows) > 0 && table.Rows[0].DrillValue != "" {
						df := f.Copy()
						df.SetField(st.Drill.Key, table.Rows[0].DrillValue, "")

						if _, err := st.Drill.Stat().Load(ctx, s, df, Options{Limit: 10, Detail: detail}); err != nil {
							t.Fatalf("drill %s: %v", st.ID, err)
						}
					}
				}
			}
		}
	}

	f := NewFilter(s.Location())
	sessions, err := s.Sessions(ctx, f)

	if err != nil {
		t.Fatalf("sessions: %v", err)
	}

	if len(sessions) > 0 {
		if _, err := s.SessionSteps(ctx, f, sessions[0].VisitorID, sessions[0].SessionID); err != nil {
			t.Fatalf("session steps: %v", err)
		}
	}

	journey, err := s.Journey(ctx, f, nil, false, "", 10)

	if err != nil {
		t.Fatalf("journey: %v", err)
	}

	if len(journey.Actions) > 0 {
		if _, err := s.Journey(ctx, f, []JourneyStep{{Path: journey.Actions[0].Path}}, false, "", 10); err != nil {
			t.Fatalf("journey next: %v", err)
		}
	}

	funnels, err := s.Funnels(ctx)

	if err != nil {
		t.Fatalf("funnels: %v", err)
	}

	for _, funnel := range funnels {
		cf := f.Copy()
		cf.Compare = ComparePrevious

		if _, err := s.Funnel(ctx, cf, funnel); err != nil {
			t.Fatalf("funnel %s: %v", funnel.Name, err)
		}
	}

	f.SetField("path", "/", "")

	if _, err := s.Overview(ctx, f); err != nil {
		t.Fatalf("overview with filter: %v", err)
	}

	if _, err := s.Options(ctx, f, api.F("path"), ""); err != nil {
		t.Fatalf("options: %v", err)
	}
}
