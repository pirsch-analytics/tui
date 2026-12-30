package stats

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pirsch-analytics/tui/internal/api"
)

const dateLayout = "2006-01-02"

// Preset is a predefined period like on the dashboard.
type Preset struct {
	ID    string
	Label string
	Key   string
	Scale string

	// Seconds is set for periods relative to the current time (like live).
	Seconds int

	// Separator adds a separator after the preset in menus.
	Separator bool
}

// Presets are the periods available on the dashboard.
var Presets = []Preset{
	{ID: "live", Label: "Live", Key: "L", Seconds: 600},
	{ID: "hour", Label: "Past Hour", Key: "H", Seconds: 3600},
	{ID: "today", Label: "Today", Key: "T"},
	{ID: "yesterday", Label: "Yesterday", Key: "Y", Separator: true},
	{ID: "mtd", Label: "Month to Date", Key: "M"},
	{ID: "last_month", Label: "Last Month", Key: "N", Separator: true},
	{ID: "7d", Label: "Past 7 Days", Key: "W"},
	{ID: "14d", Label: "Past 14 Days", Key: "F"},
	{ID: "30d", Label: "Past 30 Days", Key: "O", Separator: true},
	{ID: "90d", Label: "Past Quarter", Key: "Q", Scale: "week"},
	{ID: "180d", Label: "Past Half Year", Key: "S", Scale: "month"},
	{ID: "365d", Label: "Past Year", Key: "P", Scale: "month", Separator: true},
	{ID: "ytd", Label: "Year to Date", Key: "R", Scale: "month"},
	{ID: "all", Label: "All Time", Key: "A", Scale: "month"},
}

// Comparison modes.
const (
	CompareNone     = ""
	ComparePrevious = "previous"
	CompareYear     = "year"
)

// Scales for the graph.
var Scales = []string{"day", "week", "month", "year"}

// Field is a filter value for a field of the dashboard filter, like "path" or "tag_author".
// The value can be prefixed by an operator: "!" (is not), "~" (contains), "^" (contains not).
type Field struct {
	Key   string
	Value string

	// Label is shown instead of the value if set (like the name of a conversion goal).
	Label string
}

// Filter is the state of the dashboard filter (period, comparison, and fields).
type Filter struct {
	Preset   string
	From     time.Time
	To       time.Time
	Seconds  int
	Compare  string
	Scale    string
	Fields   []Field
	Location *time.Location

	// VisitorID and SessionID filter a single session.
	VisitorID string
	SessionID string
}

// NewFilter returns a filter for the past seven days in the given location.
func NewFilter(location *time.Location) *Filter {
	if location == nil {
		location = time.Local
	}

	f := &Filter{Location: location, Scale: "day"}
	f.SetPreset("7d")
	return f
}

// Copy returns a copy of the filter.
func (f *Filter) Copy() *Filter {
	c := *f
	c.Fields = slices.Clone(f.Fields)
	return &c
}

// Today returns the current date in the location of the filter.
func (f *Filter) Today() time.Time {
	now := time.Now().In(f.Location)
	return date(now.Year(), now.Month(), now.Day())
}

// SetPreset sets the period to a preset.
func (f *Filter) SetPreset(id string) {
	today := f.Today()
	f.Preset = id
	f.Seconds = 0
	f.From, f.To = today, today
	days := func(n int) {
		f.From = today.AddDate(0, 0, -(n - 1))
	}

	for _, p := range Presets {
		if p.ID == id {
			f.Scale = "day"

			if p.Scale != "" {
				f.Scale = p.Scale
			}

			if p.Seconds > 0 {
				f.Seconds = p.Seconds
			}
		}
	}

	switch id {
	case "yesterday":
		f.From = today.AddDate(0, 0, -1)
		f.To = f.From
	case "mtd":
		f.From = date(today.Year(), today.Month(), 1)
	case "last_month":
		first := date(today.Year(), today.Month(), 1)
		f.From = first.AddDate(0, -1, 0)
		f.To = first.AddDate(0, 0, -1)
	case "7d":
		days(7)
	case "14d":
		days(14)
	case "30d":
		days(30)
	case "90d":
		days(90)
	case "180d":
		days(180)
	case "365d":
		days(365)
	case "ytd":
		f.From = date(today.Year(), 1, 1)
	case "all":
		f.From = date(2000, 1, 1)
	}
}

// SetRange sets a custom date range.
func (f *Filter) SetRange(from, to time.Time) {
	if from.After(to) {
		from, to = to, from
	}

	f.Preset = ""
	f.Seconds = 0
	f.From = date(from.Year(), from.Month(), from.Day())
	f.To = date(to.Year(), to.Month(), to.Day())
}

// Shift moves the period forward (dir > 0) or backward (dir < 0) by its length.
// Periods relative to the current time can't be moved.
func (f *Filter) Shift(dir int) bool {
	if f.Seconds > 0 || f.Preset == "all" {
		return false
	}

	switch f.Preset {
	case "mtd", "last_month":
		from := f.From.AddDate(0, dir, 0)
		to := date(from.Year(), from.Month()+1, 1).AddDate(0, 0, -1)
		f.Preset, f.From, f.To = "", from, to
	case "ytd":
		from := f.From.AddDate(dir, 0, 0)
		f.Preset, f.From, f.To = "", from, date(from.Year(), 12, 31)
	default:
		length := f.Days()
		f.Preset = ""
		f.From = f.From.AddDate(0, 0, dir*length)
		f.To = f.To.AddDate(0, 0, dir*length)
	}

	if today := f.Today(); f.From.After(today) {
		f.SetPreset("today")
	} else if f.To.After(today) {
		f.To = today
	}

	return true
}

// Days returns the number of days in the period.
func (f *Filter) Days() int {
	return int(f.To.Sub(f.From).Hours()/24) + 1
}

// IncludeTime returns true if the period is relative to the current time (like live).
func (f *Filter) IncludeTime() bool {
	return f.Seconds > 0
}

// PeriodLabel returns a description of the period.
func (f *Filter) PeriodLabel() string {
	for _, p := range Presets {
		if p.ID == f.Preset {
			return p.Label
		}
	}

	if f.From.Equal(f.To) {
		return f.From.Format("Jan 2, 2006")
	}

	if f.From.Year() == f.To.Year() {
		return f.From.Format("Jan 2") + " – " + f.To.Format("Jan 2, 2006")
	}

	return f.From.Format("Jan 2, 2006") + " – " + f.To.Format("Jan 2, 2006")
}

// CompareLabel returns a description of the comparison period.
func (f *Filter) CompareLabel() string {
	from, to, ok := f.ComparePeriod()

	if !ok {
		return ""
	}

	if from.Equal(to) {
		return from.Format("Jan 2, 2006")
	}

	return from.Format("Jan 2, 2006") + " – " + to.Format("Jan 2, 2006")
}

// ComparePeriod returns the comparison period if enabled.
func (f *Filter) ComparePeriod() (time.Time, time.Time, bool) {
	if f.IncludeTime() || f.Preset == "all" {
		return time.Time{}, time.Time{}, false
	}

	switch f.Compare {
	case ComparePrevious:
		to := f.From.AddDate(0, 0, -1)
		return to.AddDate(0, 0, -(f.Days() - 1)), to, true
	case CompareYear:
		return f.From.AddDate(-1, 0, 0), f.To.AddDate(-1, 0, 0), true
	}

	return time.Time{}, time.Time{}, false
}

// Period returns the period for a report. The comparison period is only added if requested.
func (f *Filter) Period(compare bool) api.Period {
	if f.Seconds > 0 {
		now := time.Now().UTC()
		return api.Period{
			From: now.Add(-time.Duration(f.Seconds) * time.Second).Format(time.RFC3339),
			To:   now.Format(time.RFC3339),
		}
	}

	period := api.Period{
		From: f.From.Format(dateLayout),
		To:   f.To.Format(dateLayout),
	}

	if compare {
		if from, to, ok := f.ComparePeriod(); ok {
			period.Compare = &api.ComparePeriod{
				From: from.Format(dateLayout),
				To:   to.Format(dateLayout),
			}
		}
	}

	return period
}

// HasCompare returns true if a comparison period is set.
func (f *Filter) HasCompare() bool {
	_, _, ok := f.ComparePeriod()
	return ok
}

// SetField sets the value for the field, replacing existing values.
func (f *Filter) SetField(key, value, label string) {
	f.RemoveField(key)
	f.Fields = append(f.Fields, Field{Key: key, Value: value, Label: label})
}

// AddField adds a value for the field. Values of the same field are combined using OR.
func (f *Filter) AddField(key, value, label string) {
	for _, field := range f.Fields {
		if field.Key == key && field.Value == value {
			return
		}
	}

	f.Fields = append(f.Fields, Field{Key: key, Value: value, Label: label})
}

// RemoveField removes all values for the field.
func (f *Filter) RemoveField(key string) {
	f.Fields = slices.DeleteFunc(f.Fields, func(field Field) bool {
		return field.Key == key
	})
}

// HasField returns true if the field is set.
func (f *Filter) HasField(key string) bool {
	return slices.ContainsFunc(f.Fields, func(field Field) bool {
		return field.Key == key
	})
}

// FieldValues returns the values for the field.
func (f *Filter) FieldValues(key string) []string {
	var values []string

	for _, field := range f.Fields {
		if field.Key == key {
			values = append(values, field.Value)
		}
	}

	return values
}

// Key returns a string identifying the filter, used for caching.
func (f *Filter) Key() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s|%s|%s|%d|%s|%s|%s|%s", f.Preset, f.From.Format(dateLayout), f.To.Format(dateLayout), f.Seconds, f.Compare, f.Scale, f.VisitorID, f.SessionID)

	for _, field := range f.Fields {
		fmt.Fprintf(&sb, "|%s=%s", field.Key, field.Value)
	}

	return sb.String()
}

// ReportFilter converts the filter fields to filters for API version 2.
func (f *Filter) ReportFilter() []api.Filter {
	result := ToReportFilter(f.Fields)

	if f.VisitorID != "" {
		result = append(result, api.Filter{Dimension: dim("visitor_id"), Operator: "is", Values: []any{f.VisitorID}})
	}

	if f.SessionID != "" {
		result = append(result, api.Filter{Dimension: dim("session_id"), Operator: "is", Values: []any{f.SessionID}})
	}

	return result
}

// PeriodDimension returns the dimension used for time series.
func (f *Filter) PeriodDimension() string {
	scale := f.EffectiveScale()

	if scale != "day" {
		return scale
	} else if f.IncludeTime() {
		return "minute"
	} else if f.From.Equal(f.To) {
		return "hour"
	}

	return "day"
}

// EffectiveScale returns the scale for the time series depending on the length of the period.
func (f *Filter) EffectiveScale() string {
	scale := f.Scale

	if !slices.Contains(Scales, scale) || scale == "day" || f.IncludeTime() {
		return "day"
	}

	diff := f.Days() - 1
	index := slices.Index(Scales, scale)

	if diff < 6 {
		return "day"
	} else if index >= 1 && diff < 27 {
		return "week"
	} else if index >= 2 && diff < 363 {
		return "month"
	}

	return scale
}

var fieldDimensions = map[string]bool{
	"hostname":        true,
	"path":            true,
	"entry_path":      true,
	"exit_path":       true,
	"language":        true,
	"country":         true,
	"region":          true,
	"city":            true,
	"referrer":        true,
	"referrer_name":   true,
	"channel":         true,
	"os":              true,
	"os_version":      true,
	"browser":         true,
	"browser_version": true,
	"screen_class":    true,
	"utm_source":      true,
	"utm_medium":      true,
	"utm_campaign":    true,
	"utm_term":        true,
	"utm_content":     true,
	"event":           true,
	"event_meta_key":  true,
}

var numericDimensions = map[string]bool{
	"page_views":     true,
	"duration":       true,
	"bounced":        true,
	"session_events": true,
	"time_on_page":   true,
}

// ToReportFilter converts filter fields to filters for API version 2 (like the dashboard).
// Values of the same field are combined using OR, different fields using AND.
func ToReportFilter(fields []Field) []api.Filter {
	var keys []string
	values := make(map[string][]string)

	for _, field := range fields {
		if _, ok := values[field.Key]; !ok {
			keys = append(keys, field.Key)
		}

		if field.Value != "" && !slices.Contains(values[field.Key], field.Value) {
			values[field.Key] = append(values[field.Key], field.Value)
		}
	}

	var result []api.Filter

	for _, key := range keys {
		v := values[key]

		if len(v) == 0 {
			continue
		}

		switch {
		case fieldDimensions[key]:
			result = addGroup(result, mapValues(v, func(s string) api.Filter { return fieldFilter(api.F(key), s, true) }))
		case key == "tag":
			result = addGroup(result, mapValues(v, func(s string) api.Filter { return fieldFilter(api.F("tag_key"), s, true) }))
		case key == "pattern":
			result = addGroup(result, mapValues(v, func(s string) api.Filter {
				if after, ok := strings.CutPrefix(s, "!"); ok {
					return api.Filter{Dimension: dim("path"), Operator: "matches_not", Values: []any{after}}
				}

				return api.Filter{Dimension: dim("path"), Operator: "matches", Values: []any{s}}
			}))
		case key == "platform":
			value := strings.ToLower(v[0])
			operator := "is"

			if after, ok := strings.CutPrefix(value, "!"); ok {
				operator, value = "is_not", after
			}

			result = append(result, api.Filter{Dimension: dim("platform"), Operator: operator, Values: []any{value}})
		case strings.HasPrefix(key, "tag_"):
			d := api.Field{Name: "tag_value", Key: key[4:]}
			result = addGroup(result, mapValues(v, func(s string) api.Filter { return fieldFilter(d, s, false) }))
		case strings.HasPrefix(key, "meta_"):
			d := api.Field{Name: "event_meta_value", Path: key[5:]}
			var group []api.Filter

			for _, s := range v {
				if operator, value := parseOperator(s); isComparison(operator) {
					result = append(result, api.Filter{Dimension: &d, Operator: operator, Values: []any{value}})
				} else {
					group = append(group, fieldFilter(d, s, false))
				}
			}

			result = addGroup(result, group)
		case numericDimensions[key]:
			result = addNumeric(result, api.F(key), v)
		case strings.HasPrefix(key, "session_events_"):
			result = addNumeric(result, api.Field{Name: "session_events", Event: strings.TrimPrefix(key, "session_events_")}, v)
		}
	}

	return result
}

func mapValues(values []string, fn func(string) api.Filter) []api.Filter {
	result := make([]api.Filter, 0, len(values))

	for _, v := range values {
		result = append(result, fn(v))
	}

	return result
}

func fieldFilter(dimension api.Field, value string, unknownToEmpty bool) api.Filter {
	operator := "is"

	if after, ok := strings.CutPrefix(value, "!"); ok {
		operator, value = "is_not", after
	} else if after, ok := strings.CutPrefix(value, "~"); ok {
		return api.Filter{Dimension: &dimension, Operator: "contains", Values: []any{after}}
	} else if after, ok := strings.CutPrefix(value, "^"); ok {
		return api.Filter{Dimension: &dimension, Operator: "contains_not", Values: []any{after}}
	}

	if unknownToEmpty && strings.EqualFold(value, "null") {
		value = ""
	}

	return api.Filter{Dimension: &dimension, Operator: operator, Values: []any{value}}
}

func addGroup(result []api.Filter, filter []api.Filter) []api.Filter {
	if len(filter) > 0 {
		result = append(result, api.Filter{Operator: "or", Filter: filter})
	}

	return result
}

func addNumeric(result []api.Filter, dimension api.Field, values []string) []api.Filter {
	var group []api.Filter

	for _, v := range values {
		operator, value := parseOperator(v)

		if value == "" {
			continue
		}

		d := dimension

		if operator == "is" {
			group = append(group, api.Filter{Dimension: &d, Operator: operator, Values: []any{value}})
		} else {
			result = append(result, api.Filter{Dimension: &d, Operator: operator, Values: []any{value}})
		}
	}

	return addGroup(result, group)
}

func parseOperator(v string) (string, string) {
	v = strings.TrimSpace(v)

	switch {
	case strings.HasPrefix(v, ">="):
		return "greater_or_equal", strings.TrimSpace(v[2:])
	case strings.HasPrefix(v, "<="):
		return "less_or_equal", strings.TrimSpace(v[2:])
	case strings.HasPrefix(v, ">"):
		return "greater", strings.TrimSpace(v[1:])
	case strings.HasPrefix(v, "<"):
		return "less", strings.TrimSpace(v[1:])
	case strings.HasPrefix(v, "!"):
		return "is_not", strings.TrimSpace(v[1:])
	case strings.HasPrefix(v, "~"):
		return "contains", v[1:]
	case strings.HasPrefix(v, "^"):
		return "contains_not", v[1:]
	}

	return "is", v
}

func isComparison(operator string) bool {
	return operator == "greater" || operator == "greater_or_equal" || operator == "less" || operator == "less_or_equal"
}

func dim(name string) *api.Field {
	f := api.F(name)
	return &f
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// ParseDate parses a date in the format YYYY-MM-DD.
func ParseDate(s string) (time.Time, error) {
	return time.Parse(dateLayout, strings.TrimSpace(s))
}

// FormatDate formats a date as YYYY-MM-DD.
func FormatDate(t time.Time) string {
	return t.Format(dateLayout)
}
