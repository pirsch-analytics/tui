package stats

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pirsch-analytics/tui/internal/api"
)

func TestToReportFilter(t *testing.T) {
	filter := ToReportFilter([]Field{
		{Key: "path", Value: "/"},
		{Key: "path", Value: "~blog"},
		{Key: "country", Value: "null"},
		{Key: "platform", Value: "!mobile"},
		{Key: "tag_author", Value: "John"},
		{Key: "meta_price", Value: ">10"},
		{Key: "page_views", Value: ">=2"},
		{Key: "pattern", Value: "(?i)^/signup$"},
		{Key: "tag", Value: "author"},
	})
	data, err := json.Marshal(filter)

	if err != nil {
		t.Fatal(err)
	}

	expected := `[{"operator":"or","filter":[{"dimension":"path","operator":"is","values":["/"]},{"dimension":"path","operator":"contains","values":["blog"]}]},` +
		`{"operator":"or","filter":[{"dimension":"country","operator":"is","values":[""]}]},` +
		`{"dimension":"platform","operator":"is_not","values":["mobile"]},` +
		`{"operator":"or","filter":[{"dimension":{"name":"tag_value","key":"author"},"operator":"is","values":["John"]}]},` +
		`{"dimension":{"name":"event_meta_value","path":"price"},"operator":"greater","values":["10"]},` +
		`{"dimension":"page_views","operator":"greater_or_equal","values":["2"]},` +
		`{"operator":"or","filter":[{"dimension":"path","operator":"matches","values":["(?i)^/signup$"]}]},` +
		`{"operator":"or","filter":[{"dimension":"tag_key","operator":"is","values":["author"]}]}]`

	if string(data) != expected {
		t.Fatalf("unexpected filter:\n%s\n%s", data, expected)
	}
}

func TestFieldMarshal(t *testing.T) {
	data, _ := json.Marshal([]api.Field{api.F("visitors"), {Name: "referrer", Any: true}})

	if string(data) != `["visitors",{"name":"referrer","any":true}]` {
		t.Fatalf("unexpected JSON: %s", data)
	}
}

func TestFilterPeriod(t *testing.T) {
	f := NewFilter(time.UTC)
	today := f.Today()

	if days := f.Days(); days != 7 {
		t.Fatalf("expected 7 days, got %d", days)
	}

	f.Compare = ComparePrevious
	period := f.Period(true)

	if period.To != FormatDate(today) || period.Compare == nil || period.Compare.To != FormatDate(today.AddDate(0, 0, -7)) {
		t.Fatalf("unexpected period: %+v %+v", period, period.Compare)
	}

	f.SetPreset("last_month")

	if f.From.Day() != 1 || f.To.AddDate(0, 0, 1).Day() != 1 {
		t.Fatalf("unexpected last month: %s - %s", f.From, f.To)
	}

	from := f.From
	f.Shift(-1)

	if !f.From.Equal(from.AddDate(0, -1, 0)) || f.To.AddDate(0, 0, 1).Day() != 1 {
		t.Fatalf("unexpected shifted month: %s - %s", f.From, f.To)
	}

	f.SetPreset("live")

	if !f.IncludeTime() || f.HasCompare() || f.PeriodDimension() != "minute" {
		t.Fatal("live period expected")
	}

	f.SetPreset("today")

	if f.PeriodDimension() != "hour" {
		t.Fatal("hour dimension expected")
	}

	f.SetPreset("365d")

	if f.EffectiveScale() != "month" {
		t.Fatalf("month scale expected, got %s", f.EffectiveScale())
	}
}

func TestPreviousPeriod(t *testing.T) {
	p := previousPeriod(api.Period{From: "2026-12-01", To: "2026-12-07"}, "2026-12-30")

	if p.From != "2026-11-24" || p.To != "2026-11-30" {
		t.Fatalf("unexpected previous period: %+v", p)
	}

	p = previousPeriod(api.Period{From: "2026-12-01", To: "2026-12-01"}, "2026-12-30")

	if p.From != "2026-11-24" || p.To != "2026-11-24" {
		t.Fatalf("unexpected previous day: %+v", p)
	}
}

func TestFormat(t *testing.T) {
	cases := map[string]string{
		FormatNumber(1234567):    "1,234,567",
		FormatShortNumber(1234):  "1.2k",
		FormatShortNumber(999):   "999",
		FormatShortNumber(2.5e6): "2.50M",
		FormatPercent(0.1234):    "12.3%",
		FormatPercent(0.0006):    "< 0.1%",
		FormatSeconds(3725):      "1h 2m 5s",
		FormatSeconds(42):        "42s",
		CountryName("de"):        "Germany",
		LanguageName("de"):       "German",
	}

	for got, expected := range cases {
		if got != expected {
			t.Fatalf("expected %q, got %q", expected, got)
		}
	}
}

func TestFunnelStepDescription(t *testing.T) {
	description := FunnelStepDescription(map[string]any{
		"path":       []any{"/", "/pricing"},
		"event_name": []any{"Sign Up"},
		"tags":       map[string]any{"author": "John"},
		"platform":   "mobile",
	})
	expected := []string{"Event is Sign Up", "Page is /, /pricing", "Platform is Mobile", "Tag author is John"}

	if len(description) != len(expected) {
		t.Fatalf("unexpected description: %v", description)
	}

	for i := range expected {
		if description[i] != expected[i] {
			t.Fatalf("expected %q, got %q", expected[i], description[i])
		}
	}
}

func TestFieldUnmarshal(t *testing.T) {
	var fields []api.Field

	if err := json.Unmarshal([]byte(`["path",{"name":"tag_value","key":"author"}]`), &fields); err != nil {
		t.Fatal(err)
	}

	if len(fields) != 2 || fields[0].Name != "path" || fields[1].Name != "tag_value" || fields[1].Key != "author" {
		t.Fatalf("unexpected fields: %+v", fields)
	}
}
