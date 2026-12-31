package stats

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/pirsch-analytics/tui/internal/api"
)

// Funnels returns the funnels stored on the dashboard.
func (s *Service) Funnels(ctx context.Context) ([]api.FunnelDefinition, error) {
	funnels, err := s.Client.Funnels(ctx, s.Dashboard.ID)

	if err != nil {
		return nil, err
	}

	slices.SortStableFunc(funnels, func(a, b api.FunnelDefinition) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return funnels, nil
}

// FunnelResult are the statistics of a funnel for the period and the comparison period (if set).
type FunnelResult struct {
	Steps    []api.FunnelStep
	Previous []api.FunnelStep
}

// Funnel calculates the funnel for the filter (like the dashboard).
// The filter of the dashboard applies to the first step.
func (s *Service) Funnel(ctx context.Context, f *Filter, funnel api.FunnelDefinition) (*FunnelResult, error) {
	steps, err := s.funnel(ctx, f, funnel)

	if err != nil {
		return nil, err
	}

	result := &FunnelResult{Steps: steps}

	if from, to, ok := f.ComparePeriod(); ok {
		pf := f.Copy()
		pf.SetRange(from, to)
		pf.Compare = CompareNone

		if result.Previous, err = s.funnel(ctx, pf, funnel); err != nil {
			return nil, err
		}
	}

	return result, nil
}

func (s *Service) funnel(ctx context.Context, f *Filter, funnel api.FunnelDefinition) ([]api.FunnelStep, error) {
	req := &api.FunnelRequest{
		Period:      f.Period(false),
		Consecutive: funnel.Consecutive,
		Reverse:     funnel.Reverse,
	}

	for i, step := range funnel.Steps {
		filter := slices.Clone(step.Filter)

		if i == 0 {
			filter = append(filter, f.ReportFilter()...)
		}

		req.Steps = append(req.Steps, filter)
	}

	resp, err := s.Client.Funnel(ctx, s.Dashboard.ID, req)

	if err != nil {
		return nil, err
	}

	return resp.Steps, nil
}

// funnelFieldKeys maps the fields of a funnel step definition to the filter fields.
var funnelFieldKeys = map[string]string{
	"event_name":   "event",
	"path_pattern": "path_pattern",
	"path_regex":   "pattern",
}

// FunnelStepDescription describes the definition of a funnel step (like "Page is /pricing").
func FunnelStepDescription(fields map[string]any) []string {
	keys := make([]string, 0, len(fields))

	for key := range fields {
		keys = append(keys, key)
	}

	slices.Sort(keys)
	var description []string

	for _, key := range keys {
		switch value := fields[key].(type) {
		case map[string]any:
			prefix := map[string]string{"tags": "tag_", "event_meta": "meta_", "event_count": "session_events_"}[key]
			subKeys := make([]string, 0, len(value))

			for k := range value {
				subKeys = append(subKeys, k)
			}

			slices.Sort(subKeys)

			for _, k := range subKeys {
				description = append(description, describeField(prefix+k, []string{fmt.Sprint(value[k])}))
			}
		case []any:
			values := make([]string, 0, len(value))

			for _, v := range value {
				values = append(values, fmt.Sprint(v))
			}

			if len(values) > 0 {
				description = append(description, describeField(key, values))
			}
		case string:
			if value != "" {
				description = append(description, describeField(key, []string{value}))
			}
		}
	}

	return description
}

func describeField(key string, values []string) string {
	if k, ok := funnelFieldKeys[key]; ok {
		key = k
	}

	if key == "path_pattern" {
		return "Page Pattern matches " + strings.Join(values, ", ")
	}

	label := FieldValueLabel(Field{Key: key, Value: values[0]})

	if len(values) > 1 {
		var rest []string

		for _, v := range values[1:] {
			rest = append(rest, strings.TrimPrefix(FieldValueLabel(Field{Key: key, Value: v}), FieldLabel(key)+" is "))
		}

		label += ", " + strings.Join(rest, ", ")
	}

	return label
}
