package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/pirsch-analytics/tui/internal/api"
)

// Service loads the statistics of a dashboard using API version 2.
// The requests follow the statistics shown on the dashboard, so that the results are the same.
type Service struct {
	Client    *api.Client
	Dashboard api.Dashboard
}

// NewService creates a new service for the dashboard.
func NewService(client *api.Client, dashboard api.Dashboard) *Service {
	return &Service{Client: client, Dashboard: dashboard}
}

// Location returns the timezone of the dashboard.
func (s *Service) Location() *time.Location {
	if s.Dashboard.Timezone != "" {
		if loc, err := time.LoadLocation(s.Dashboard.Timezone); err == nil {
			return loc
		}
	}

	return time.Local
}

// Options are the options for loading a table, like the search and sort order.
type Options struct {
	Search string
	Sort   string
	Asc    bool
	Offset int
	Limit  int

	// Detail is set if the table is shown in the detail view (with all columns).
	Detail bool
}

// query is a report for the dashboard filter.
type query struct {
	metrics      []api.Field
	dimensions   []api.Field
	orderBy      []api.OrderBy
	search       *api.Field
	searchInputs []string
	sort         map[string]*api.OrderBy
	compare      bool
	noPaginate   bool
	limit        int
	filter       []api.Filter
	setFilter    bool
	period       *api.Period
}

func (s *Service) report(ctx context.Context, req *api.ReportRequest) (*api.ReportResponse, error) {
	return s.Client.Report(ctx, s.Dashboard.ID, req)
}

func (s *Service) query(ctx context.Context, f *Filter, o Options, q query) (*api.ReportResponse, error) {
	period := f.Period(q.compare)

	if q.period != nil {
		period = *q.period
	}

	reportFilter := f.ReportFilter()

	if q.setFilter {
		reportFilter = q.filter
	}

	searchInputs := q.searchInputs

	if searchInputs == nil && strings.TrimSpace(o.Search) != "" {
		searchInputs = []string{strings.TrimSpace(o.Search)}
	}

	if q.search != nil && len(searchInputs) > 0 {
		group := make([]api.Filter, 0, len(searchInputs))

		for _, input := range searchInputs {
			group = append(group, api.Filter{Dimension: q.search, Operator: "contains", Values: []any{input}})
		}

		reportFilter = append(reportFilter, api.Filter{Operator: "or", Filter: group})
	}

	orderBy := q.orderBy

	if q.sort != nil && o.Sort != "" {
		if target, ok := q.sort[o.Sort]; ok {
			orderBy = nil

			if target != nil {
				t := *target
				t.Direction = "desc"

				if o.Asc {
					t.Direction = "asc"
				}

				orderBy = []api.OrderBy{t}
			}
		}
	}

	req := &api.ReportRequest{
		Period:     period,
		Metrics:    q.metrics,
		Dimensions: q.dimensions,
		Filter:     reportFilter,
		OrderBy:    orderBy,
	}

	if q.limit > 0 {
		req.Pagination = &api.Pagination{Offset: o.Offset, Limit: q.limit}
	} else if !q.noPaginate && (o.Offset > 0 || o.Limit > 0) {
		req.Pagination = &api.Pagination{Offset: o.Offset, Limit: o.Limit}
	}

	return s.report(ctx, req)
}

// Totals are the totals for the period.
type Totals struct {
	Visitors   float64
	Views      float64
	Sessions   float64
	Bounces    float64
	BounceRate float64
	CR         float64
	TimeSpent  float64
}

// Overview are the totals for the period and the growth compared to the previous period.
type Overview struct {
	Current  Totals
	Previous Totals
	HasCR    bool

	// TimeSpentLabel describes the time spent (session duration, time on page, or event duration).
	TimeSpentLabel string
}

// Overview loads the totals and growth like the dashboard.
func (s *Service) Overview(ctx context.Context, f *Filter) (*Overview, error) {
	includeCR := len(f.ReportFilter()) > 0
	var period api.Period

	if f.IncludeTime() {
		period = f.Period(false)
	} else {
		// limit the period to the dates statistics are available for
		resp, err := s.query(ctx, f, Options{}, query{metrics: api.Fields("visitors"), noPaginate: true})

		if err != nil {
			return nil, err
		}

		from := resp.Period.From.Format(dateLayout)
		to := resp.Period.To.Format(dateLayout)
		period = api.Period{From: from, To: to}

		if from == to && from == f.Today().Format(dateLayout) {
			// compare today to the same time of the same day of the previous week
			midnight := time.Date(f.From.Year(), f.From.Month(), f.From.Day(), 0, 0, 0, 0, f.Location)
			period = api.Period{From: midnight.UTC().Format(time.RFC3339), To: time.Now().UTC().Format(time.RFC3339)}
		}
	}

	previous := previousPeriod(period, f.Today().Format(dateLayout))
	overview := &Overview{HasCR: includeCR, TimeSpentLabel: s.timeSpentLabel(f)}
	var err error

	if overview.Current, err = s.totals(ctx, f, period, includeCR); err != nil {
		return nil, err
	}

	if overview.Previous, err = s.totals(ctx, f, previous, includeCR); err != nil {
		return nil, err
	}

	return overview, nil
}

func (s *Service) timeSpentLabel(f *Filter) string {
	if f.HasField("event") {
		return "Event Duration"
	} else if f.HasField("path") {
		return "Time on Page"
	}

	return "Session Duration"
}

func (s *Service) totals(ctx context.Context, f *Filter, period api.Period, includeCR bool) (Totals, error) {
	metrics := api.Fields("visitors", "page_views", "sessions", "bounces", "bounce_rate")

	if includeCR {
		metrics = append(metrics, api.F("cr"))
	}

	resp, err := s.query(ctx, f, Options{}, query{metrics: metrics, period: &period, noPaginate: true})

	if err != nil {
		return Totals{}, err
	}

	var t Totals

	if len(resp.Results) > 0 {
		m := resp.Results[0].Metrics
		t = Totals{
			Visitors:   num(at(m, 0)),
			Views:      num(at(m, 1)),
			Sessions:   num(at(m, 2)),
			Bounces:    num(at(m, 3)),
			BounceRate: num(at(m, 4)),
		}

		if includeCR {
			t.CR = num(at(m, 5))
		}
	}

	// total event duration, average time on page, or average session duration
	q := query{period: &period, noPaginate: true}
	events := f.HasField("event")

	if events {
		q.dimensions = []api.Field{{Name: "event_meta", Path: "event_duration", Type: "int", Function: "sum"}}
	} else if f.HasField("path") {
		q.metrics = api.Fields("avg_time_on_page")
	} else {
		q.metrics = api.Fields("avg_session_duration")
	}

	resp, err = s.query(ctx, f, Options{}, q)

	if err != nil {
		return Totals{}, err
	}

	if len(resp.Results) > 0 {
		if events {
			t.TimeSpent = math.Trunc(num(at(resp.Results[0].Dimensions, 0)))
		} else {
			t.TimeSpent = math.Trunc(num(at(resp.Results[0].Metrics, 0)))
		}
	}

	return t, nil
}

// previousPeriod returns the period before the given period (like the dashboard).
// A single day is compared to the same day of the previous week.
func previousPeriod(period api.Period, today string) api.Period {
	isDate := func(s string) bool { return len(s) == 10 }
	parse := func(s string) time.Time {
		if isDate(s) {
			t, _ := time.Parse(dateLayout, s)
			return t
		}

		t, _ := time.Parse(time.RFC3339, s)
		return t
	}
	dates := isDate(period.From) && isDate(period.To)
	format := func(t time.Time) string {
		if dates {
			return t.Format(dateLayout)
		}

		return t.UTC().Format(time.RFC3339)
	}
	from, to := parse(period.From), parse(period.To)
	week := time.Hour * 24 * 7
	day := time.Hour * 24

	if from.Equal(to) {
		if dates && period.To == today {
			return api.Period{
				From: from.Add(-week).UTC().Format(time.RFC3339),
				To:   time.Now().Add(-week).UTC().Format(time.RFC3339),
			}
		}

		return api.Period{From: format(from.Add(-week)), To: format(to.Add(-week))}
	}

	length := to.Sub(from)

	if length >= day {
		to = from.Add(-day)
		from = to.Add(-length)
	} else {
		from = from.Add(-day)
		to = to.Add(-day)
	}

	return api.Period{From: format(from), To: format(to)}
}

// Point is a value of a time series.
type Point struct {
	Time  time.Time
	Value float64
}

// Series are the time series for the graph.
type Series struct {
	Dimension  string
	Visitors   []Point
	Views      []Point
	Sessions   []Point
	BounceRate []Point
	CR         []Point
	TimeSpent  []Point
	HasCR      bool
}

// Series loads the time series for the graph.
func (s *Service) Series(ctx context.Context, f *Filter) (*Series, error) {
	includeCR := len(f.ReportFilter()) > 0
	dimension := f.PeriodDimension()
	metrics := api.Fields("visitors", "sessions", "page_views", "bounces", "bounce_rate")

	if includeCR {
		metrics = append(metrics, api.F("cr"))
	}

	resp, err := s.query(ctx, f, Options{}, query{
		metrics:    metrics,
		dimensions: api.Fields(dimension),
		orderBy:    []api.OrderBy{{Dimension: dim(dimension), Direction: "asc"}},
		noPaginate: true,
	})

	if err != nil {
		return nil, err
	}

	series := &Series{Dimension: dimension, HasCR: includeCR}

	for _, r := range resp.Results {
		t := parseTime(at(r.Dimensions, 0))
		series.Visitors = append(series.Visitors, Point{t, num(at(r.Metrics, 0))})
		series.Sessions = append(series.Sessions, Point{t, num(at(r.Metrics, 1))})
		series.Views = append(series.Views, Point{t, num(at(r.Metrics, 2))})
		series.BounceRate = append(series.BounceRate, Point{t, num(at(r.Metrics, 4))})

		if includeCR {
			series.CR = append(series.CR, Point{t, num(at(r.Metrics, 5))})
		}
	}

	if !f.HasField("event") {
		metric := "avg_session_duration"

		if f.HasField("path") {
			metric = "avg_time_on_page"
		}

		resp, err = s.query(ctx, f, Options{}, query{
			metrics:    api.Fields(metric),
			dimensions: api.Fields(dimension),
			orderBy:    []api.OrderBy{{Dimension: dim(dimension), Direction: "asc"}},
			noPaginate: true,
		})

		if err != nil {
			return nil, err
		}

		for _, r := range resp.Results {
			series.TimeSpent = append(series.TimeSpent, Point{parseTime(at(r.Dimensions, 0)), math.Trunc(num(at(r.Metrics, 0)))})
		}
	}

	return series, nil
}

// ActiveVisitors returns the number of visitors within the past ten minutes.
func (s *Service) ActiveVisitors(ctx context.Context) (int, error) {
	now := time.Now().UTC()
	resp, err := s.report(ctx, &api.ReportRequest{
		Period: api.Period{
			From: now.Add(-time.Minute * 10).Format(time.RFC3339),
			To:   now.Format(time.RFC3339),
		},
		Metrics: api.Fields("visitors"),
	})

	if err != nil {
		return 0, err
	}

	if len(resp.Results) == 0 {
		return 0, nil
	}

	return int(num(at(resp.Results[0].Metrics, 0))), nil
}

// Weekdays returns the visitors by weekday (Monday = 0) and hour.
func (s *Service) Weekdays(ctx context.Context, f *Filter) (*[7][24]float64, error) {
	resp, err := s.query(ctx, f, Options{}, query{
		metrics:    api.Fields("visitors"),
		dimensions: api.Fields("weekday", "hour"),
		orderBy:    []api.OrderBy{{Dimension: dim("weekday"), Direction: "asc"}},
		noPaginate: true,
	})

	if err != nil {
		return nil, err
	}

	var grid [7][24]float64

	for _, r := range resp.Results {
		weekday := int(num(at(r.Dimensions, 0)))

		if weekday < 0 || weekday > 6 {
			continue
		}

		hour := timeComponent(at(r.Dimensions, 1), "hour")

		if hour >= 0 && hour < 24 {
			grid[weekday][hour] += num(at(r.Metrics, 0))
		}
	}

	return &grid, nil
}

// Options returns the values for a dimension (used for filter suggestions).
func (s *Service) Options(ctx context.Context, f *Filter, dimension api.Field, search string) ([]string, error) {
	resp, err := s.query(ctx, f, Options{Search: search, Limit: 200}, query{
		dimensions: []api.Field{dimension},
		orderBy:    []api.OrderBy{{Dimension: &dimension, Direction: "asc"}},
		search:     &dimension,
	})

	if err != nil {
		return nil, err
	}

	var options []string

	for _, r := range resp.Results {
		switch v := at(r.Dimensions, 0).(type) {
		case []any:
			for _, e := range v {
				options = append(options, str(e))
			}
		default:
			if value := str(v); value != "" {
				options = append(options, value)
			}
		}
	}

	return options, nil
}

func at(values []any, i int) any {
	if i < 0 || i >= len(values) {
		return nil
	}

	return values[i]
}

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case bool:
		if n {
			return 1
		}

		return 0
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	case json.Number:
		f, _ := n.Float64()
		return f
	}

	return 0
}

func str(v any) string {
	switch s := v.(type) {
	case nil:
		return ""
	case string:
		return s
	case float64:
		return strconv.FormatFloat(s, 'f', -1, 64)
	}

	return fmt.Sprint(v)
}

func parseTime(v any) time.Time {
	t, err := time.Parse(time.RFC3339, str(v))

	if err != nil {
		return time.Time{}
	}

	return t
}

// timeComponent returns the hour or minute of a time in the timezone of the report.
func timeComponent(v any, component string) int {
	s := str(v)

	if len(s) < 16 {
		return -1
	}

	var n int
	var err error

	if component == "hour" {
		n, err = strconv.Atoi(s[11:13])
	} else {
		n, err = strconv.Atoi(s[14:16])
	}

	if err != nil {
		return -1
	}

	return n
}

func allZero(values []any) bool {
	for _, v := range values {
		switch n := v.(type) {
		case nil:
		case float64:
			if n != 0 {
				return false
			}
		case string:
			if n != "" {
				return false
			}
		case bool:
			if n {
				return false
			}
		default:
			return false
		}
	}

	return true
}
