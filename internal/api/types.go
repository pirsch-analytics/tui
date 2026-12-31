package api

import (
	"encoding/json"
	"time"
)

// Field is a dimension or metric of a report.
// It is encoded as a plain string if no parameters are set.
type Field struct {
	Name     string `json:"name"`
	Any      bool   `json:"any,omitempty"`
	Min      bool   `json:"min,omitempty"`
	Max      bool   `json:"max,omitempty"`
	Key      string `json:"key,omitempty"`
	Path     string `json:"path,omitempty"`
	Type     string `json:"type,omitempty"`
	Function string `json:"function,omitempty"`
	Column   string `json:"column,omitempty"`
	Event    string `json:"event,omitempty"`
}

// F returns a field without parameters.
func F(name string) Field {
	return Field{Name: name}
}

// Fields returns fields without parameters for the names.
func Fields(names ...string) []Field {
	fields := make([]Field, 0, len(names))

	for _, name := range names {
		fields = append(fields, F(name))
	}

	return fields
}

// MarshalJSON implements the json.Marshaler interface.
func (f Field) MarshalJSON() ([]byte, error) {
	if f == (Field{Name: f.Name}) {
		return json.Marshal(f.Name)
	}

	type field Field
	return json.Marshal(field(f))
}

// UnmarshalJSON implements the json.Unmarshaler interface.
// Fields are either a plain string or an object with parameters.
func (f *Field) UnmarshalJSON(data []byte) error {
	var name string

	if err := json.Unmarshal(data, &name); err == nil {
		*f = Field{Name: name}
		return nil
	}

	type field Field
	var v field

	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}

	*f = Field(v)
	return nil
}

// Filter filters a report by a dimension or combines filters using a group operator (and, or, not).
type Filter struct {
	Dimension *Field   `json:"dimension,omitempty"`
	Operator  string   `json:"operator"`
	Values    []any    `json:"values,omitempty"`
	Filter    []Filter `json:"filter,omitempty"`
}

// ComparePeriod is the comparison period of a report.
type ComparePeriod struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Period is the period of a report.
type Period struct {
	From     string         `json:"from,omitempty"`
	To       string         `json:"to,omitempty"`
	Timezone string         `json:"timezone,omitempty"`
	Compare  *ComparePeriod `json:"compare,omitempty"`
}

// OrderBy orders the results of a report by a dimension or metric.
type OrderBy struct {
	Dimension *Field `json:"dimension,omitempty"`
	Metric    *Field `json:"metric,omitempty"`
	Direction string `json:"direction,omitempty"`
}

// Pagination limits the results of a report.
type Pagination struct {
	Offset int `json:"offset,omitempty"`
	Limit  int `json:"limit,omitempty"`
}

// ReportRequest is the request for a report.
type ReportRequest struct {
	Period     Period      `json:"period"`
	Metrics    []Field     `json:"metrics,omitempty"`
	Dimensions []Field     `json:"dimensions,omitempty"`
	Filter     []Filter    `json:"filter,omitempty"`
	OrderBy    []OrderBy   `json:"order_by,omitempty"`
	Pagination *Pagination `json:"pagination,omitempty"`
}

// ResponsePeriod is the effective period of a response.
type ResponsePeriod struct {
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
	Timezone    string    `json:"timezone"`
	IncludeTime bool      `json:"include_time"`
}

// ReportResult is a single result of a report.
type ReportResult struct {
	Dimensions     []any `json:"dimensions"`
	Metrics        []any `json:"metrics"`
	CompareMetrics []any `json:"compare_metrics,omitempty"`
}

// ReportResponse is the response for a report.
type ReportResponse struct {
	Period     ResponsePeriod `json:"period"`
	Dimensions []string       `json:"dimensions"`
	Metrics    []string       `json:"metrics"`
	Results    []ReportResult `json:"results"`
}

// FunnelRequest is the request for a funnel.
type FunnelRequest struct {
	Period      Period     `json:"period"`
	Steps       [][]Filter `json:"steps"`
	Consecutive bool       `json:"consecutive,omitempty"`
	Reverse     bool       `json:"reverse,omitempty"`
}

// FunnelStep is a step of a funnel.
type FunnelStep struct {
	Step                     int     `json:"step"`
	Visitors                 int     `json:"visitors"`
	RelativeVisitors         float64 `json:"relative_visitors"`
	PreviousVisitors         int     `json:"previous_visitors"`
	RelativePreviousVisitors float64 `json:"relative_previous_visitors"`
	Dropped                  int     `json:"dropped"`
	DropOff                  float64 `json:"drop_off"`
}

// FunnelResponse is the response for a funnel.
type FunnelResponse struct {
	Period ResponsePeriod `json:"period"`
	Steps  []FunnelStep   `json:"steps"`
}

// FunnelNextRequest is the request for the next steps of a funnel (visitor journey).
type FunnelNextRequest struct {
	Period      Period      `json:"period"`
	Steps       [][]Filter  `json:"steps"`
	Consecutive bool        `json:"consecutive,omitempty"`
	Reverse     bool        `json:"reverse,omitempty"`
	Search      string      `json:"search,omitempty"`
	Pagination  *Pagination `json:"pagination,omitempty"`
}

// FunnelNextAction is a page view or event following a funnel step.
type FunnelNextAction struct {
	Path     string `json:"path,omitempty"`
	Event    string `json:"event,omitempty"`
	Visitors int    `json:"visitors"`
}

// FunnelNextResponse is the response for the next steps of a funnel.
type FunnelNextResponse struct {
	Period          ResponsePeriod     `json:"period"`
	Visitors        int                `json:"visitors"`
	NoFurtherAction int                `json:"no_further_action"`
	Actions         []FunnelNextAction `json:"actions"`
}

// Dashboard is a dashboard the client has access to.
type Dashboard struct {
	ID          string   `json:"id"`
	Hostname    string   `json:"hostname"`
	DisplayName string   `json:"display_name,omitempty"`
	Timezone    string   `json:"timezone,omitempty"`
	TeamID      string   `json:"team_id,omitempty"`
	Permissions []string `json:"permissions"`
	Members     int      `json:"members,omitempty"`
}

// Name returns the display name or the hostname of the dashboard.
func (d Dashboard) Name() string {
	if d.DisplayName != "" {
		return d.DisplayName
	}

	return d.Hostname
}

// Goal is a conversion goal.
type Goal struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	PathPattern           string   `json:"path_pattern,omitempty"`
	Pattern               string   `json:"pattern,omitempty"`
	EventName             string   `json:"event_name,omitempty"`
	EventMetaKey          string   `json:"event_meta_key,omitempty"`
	EventMetaValue        string   `json:"event_meta_value,omitempty"`
	CustomMetricKey       string   `json:"custom_metric_key,omitempty"`
	CustomMetricType      string   `json:"custom_metric_type,omitempty"`
	VisitorGoal           *float64 `json:"visitor_goal"`
	CRGoal                *float64 `json:"cr_goal"`
	CustomMetricTotalGoal *float64 `json:"custom_metric_total_goal"`
	CustomMetricAvgGoal   *float64 `json:"custom_metric_avg_goal"`
	Tags                  []string `json:"tags"`
}

// Session is the session of a logged-in user.
type Session struct {
	UserID        string    `json:"user_id"`
	ExpiresAt     time.Time `json:"expires_at"`
	StayLoggedIn  bool      `json:"stay_logged_in"`
	ResetPassword bool      `json:"reset_password,omitempty"`
}

// FunnelDefinition is a funnel stored on the dashboard.
type FunnelDefinition struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Tags        []string               `json:"tags"`
	Consecutive bool                   `json:"consecutive"`
	Reverse     bool                   `json:"reverse"`
	Steps       []FunnelDefinitionStep `json:"steps"`
}

// FunnelDefinitionStep is a step of a funnel.
// The filter can be passed to the steps of a funnel request as is. The fields are the step definition as stored.
type FunnelDefinitionStep struct {
	Name   string         `json:"name"`
	Filter []Filter       `json:"filter"`
	Fields map[string]any `json:"fields"`
}
