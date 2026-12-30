package stats

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"time"

	"github.com/pirsch-analytics/tui/internal/api"
)

const sessionsLimit = 200

// Session is a session of a visitor.
type Session struct {
	VisitorID      string
	SessionID      string
	Start          time.Time
	Time           time.Time
	Duration       float64
	PageViews      float64
	Bounced        bool
	EntryPath      string
	ExitPath       string
	EntryTitle     string
	ExitTitle      string
	Hostname       string
	Language       string
	Country        string
	Region         string
	City           string
	Referrer       string
	ReferrerName   string
	OS             string
	OSVersion      string
	Browser        string
	BrowserVersion string
	Platform       string
	ScreenClass    string
	UTMSource      string
	UTMContent     string
	UTMMedium      string
	UTMCampaign    string
	UTMTerm        string
	Channel        string
	Extended       float64
}

var sessionAttributes = []string{"hostname", "language", "country", "region", "city", "referrer", "referrer_name",
	"os", "os_version", "browser", "browser_version", "platform", "screen_class",
	"utm_source", "utm_content", "utm_medium", "utm_campaign", "utm_term", "channel"}

// Sessions returns the sessions for the filter (most recent first).
func (s *Service) Sessions(ctx context.Context, f *Filter) ([]Session, error) {
	metrics := []api.Field{
		{Name: "start", Min: true},
		{Name: "duration", Max: true},
		{Name: "page_views", Max: true},
		{Name: "bounced", Min: true},
		{Name: "entry_path", Any: true},
		{Name: "exit_path", Any: true},
		{Name: "entry_title", Any: true},
		{Name: "exit_title", Any: true},
		{Name: "time", Max: true},
	}

	for _, name := range sessionAttributes {
		metrics = append(metrics, api.Field{Name: name, Any: true})
	}

	metrics = append(metrics, api.Field{Name: "extended", Max: true})
	resp, err := s.query(ctx, f, Options{}, query{
		metrics:    metrics,
		dimensions: api.Fields("visitor_id", "session_id"),
		orderBy:    []api.OrderBy{{Metric: &api.Field{Name: "time", Max: true}, Direction: "desc"}},
		limit:      sessionsLimit,
	})

	if err != nil {
		return nil, err
	}

	sessions := make([]Session, 0, len(resp.Results))

	for _, r := range resp.Results {
		m := r.Metrics
		a := func(i int) string { return str(at(m, 9+i)) }
		sessions = append(sessions, Session{
			VisitorID:      str(at(r.Dimensions, 0)),
			SessionID:      str(at(r.Dimensions, 1)),
			Start:          parseTime(at(m, 0)),
			Duration:       num(at(m, 1)),
			PageViews:      num(at(m, 2)),
			Bounced:        num(at(m, 3)) != 0,
			EntryPath:      str(at(m, 4)),
			ExitPath:       str(at(m, 5)),
			EntryTitle:     str(at(m, 6)),
			ExitTitle:      str(at(m, 7)),
			Time:           parseTime(at(m, 8)),
			Hostname:       a(0),
			Language:       a(1),
			Country:        a(2),
			Region:         a(3),
			City:           a(4),
			Referrer:       a(5),
			ReferrerName:   a(6),
			OS:             a(7),
			OSVersion:      a(8),
			Browser:        a(9),
			BrowserVersion: a(10),
			Platform:       a(11),
			ScreenClass:    a(12),
			UTMSource:      a(13),
			UTMContent:     a(14),
			UTMMedium:      a(15),
			UTMCampaign:    a(16),
			UTMTerm:        a(17),
			Channel:        a(18),
			Extended:       num(at(m, 9+len(sessionAttributes))),
		})
	}

	return sessions, nil
}

// SessionStep is a page view or event of a session.
type SessionStep struct {
	Time     time.Time
	Path     string
	Title    string
	Event    string
	Duration float64
	Meta     [][2]string
	Tags     [][2]string
}

// SessionSteps returns the page views and events of a session ordered by time.
func (s *Service) SessionSteps(ctx context.Context, f *Filter, visitorID, sessionID string) ([]SessionStep, error) {
	sf := f.Copy()
	sf.VisitorID = visitorID
	sf.SessionID = sessionID
	pages, err := s.query(ctx, sf, Options{}, query{
		dimensions: api.Fields("visitor_id", "session_id", "time", "path", "title", "tags"),
		orderBy:    []api.OrderBy{{Dimension: dim("time"), Direction: "asc"}},
		noPaginate: true,
	})

	if err != nil {
		return nil, err
	}

	events, err := s.query(ctx, sf, Options{}, query{
		dimensions: []api.Field{
			api.F("visitor_id"),
			api.F("session_id"),
			api.F("time"),
			api.F("event"),
			api.F("event_meta"),
			{Name: "event_meta_value", Path: "event_duration", Type: "int", Column: "duration_seconds"},
			api.F("path"),
			api.F("title"),
		},
		noPaginate: true,
	})

	if err != nil {
		return nil, err
	}

	var steps []SessionStep

	for _, r := range pages.Results {
		d := r.Dimensions
		steps = append(steps, SessionStep{
			Time:  parseTime(at(d, 2)),
			Path:  str(at(d, 3)),
			Title: str(at(d, 4)),
			Tags:  keyValues(at(d, 5)),
		})
	}

	// the duration of a page view is the time until the next page view
	for i := 0; i < len(steps)-1; i++ {
		steps[i].Duration = steps[i+1].Time.Sub(steps[i].Time).Round(time.Second).Seconds()
	}

	for _, r := range events.Results {
		d := r.Dimensions
		steps = append(steps, SessionStep{
			Time:     parseTime(at(d, 2)),
			Event:    str(at(d, 3)),
			Meta:     keyValues(at(d, 4)),
			Duration: num(at(d, 5)),
			Path:     str(at(d, 6)),
			Title:    str(at(d, 7)),
		})
	}

	sort.SliceStable(steps, func(i, j int) bool {
		return steps[i].Time.Before(steps[j].Time)
	})
	return steps, nil
}

// keyValues returns the string values of a JSON object (or JSON string) as sorted key-value pairs.
func keyValues(v any) [][2]string {
	if s, ok := v.(string); ok {
		var m map[string]any

		if err := json.Unmarshal([]byte(s), &m); err != nil {
			return nil
		}

		v = m
	}

	m, ok := v.(map[string]any)

	if !ok {
		return nil
	}

	var kv [][2]string

	for key, value := range m {
		if value == nil {
			continue
		}

		kv = append(kv, [2]string{key, str(value)})
	}

	slices.SortFunc(kv, func(a, b [2]string) int {
		if a[0] < b[0] {
			return -1
		} else if a[0] > b[0] {
			return 1
		}

		return 0
	})
	return kv
}

// JourneyStep is a selected step of the visitor journey (a page or an event).
type JourneyStep struct {
	Path  string
	Event string
}

// JourneyAction is a page or event following (or preceding) the selected steps.
type JourneyAction struct {
	Path     string
	Event    string
	Visitors float64
}

// Journey is the result for the visitor journey.
type Journey struct {
	TotalVisitors   float64
	Visitors        float64
	NoFurtherAction float64
	Actions         []JourneyAction
}

// Journey returns the pages and events following the steps (like the dashboard).
// If no steps are set, the entry pages are returned, or the exit pages if reverse is set.
func (s *Service) Journey(ctx context.Context, f *Filter, steps []JourneyStep, reverse bool, search string, limit int) (*Journey, error) {
	if limit <= 0 {
		limit = 100
	}

	period := f.Period(false)
	baseFilter := f.ReportFilter()
	total, err := s.report(ctx, &api.ReportRequest{
		Period:  period,
		Metrics: api.Fields("visitors"),
		Filter:  baseFilter,
	})

	if err != nil {
		return nil, err
	}

	journey := &Journey{}

	if len(total.Results) > 0 {
		journey.TotalVisitors = num(at(total.Results[0].Metrics, 0))
	}

	if len(steps) == 0 {
		dimension := "entry_path"

		if reverse {
			dimension = "exit_path"
		}

		filter := slices.Clone(baseFilter)

		if search != "" {
			filter = append(filter, api.Filter{Dimension: dim(dimension), Operator: "contains", Values: []any{search}})
		}

		resp, err := s.report(ctx, &api.ReportRequest{
			Period:     period,
			Metrics:    api.Fields("visitors"),
			Dimensions: api.Fields(dimension),
			Filter:     filter,
			OrderBy: []api.OrderBy{
				{Metric: dim("visitors"), Direction: "desc"},
				{Dimension: dim(dimension), Direction: "asc"},
			},
			Pagination: &api.Pagination{Limit: limit},
		})

		if err != nil {
			return nil, err
		}

		journey.Visitors = journey.TotalVisitors

		for _, r := range resp.Results {
			journey.Actions = append(journey.Actions, JourneyAction{
				Path:     str(at(r.Dimensions, 0)),
				Visitors: num(at(r.Metrics, 0)),
			})
		}

		return journey, nil
	}

	req := &api.FunnelNextRequest{
		Period:      period,
		Consecutive: true,
		Reverse:     reverse,
		Search:      search,
		Pagination:  &api.Pagination{Limit: limit},
	}

	for i, step := range steps {
		var filter []api.Filter

		if step.Path != "" {
			filter = append(filter, api.Filter{Dimension: dim("path"), Operator: "is", Values: []any{step.Path}})
		} else {
			filter = append(filter, api.Filter{Dimension: dim("event"), Operator: "is", Values: []any{step.Event}})
		}

		if i == 0 {
			dimension := "entry_path"

			if reverse {
				dimension = "exit_path"
			}

			filter = append(filter, api.Filter{Dimension: dim(dimension), Operator: "is", Values: []any{step.Path}})
			filter = append(filter, baseFilter...)
		}

		req.Steps = append(req.Steps, filter)
	}

	resp, err := s.Client.FunnelNext(ctx, s.Dashboard.ID, req)

	if err != nil {
		return nil, err
	}

	journey.Visitors = float64(resp.Visitors)
	journey.NoFurtherAction = float64(resp.NoFurtherAction)

	for _, a := range resp.Actions {
		journey.Actions = append(journey.Actions, JourneyAction{Path: a.Path, Event: a.Event, Visitors: float64(a.Visitors)})
	}

	return journey, nil
}
