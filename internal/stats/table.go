package stats

import (
	"context"
	"math"
	"slices"
	"strings"

	"github.com/pirsch-analytics/tui/internal/api"
)

// Kind is the type of a column value.
type Kind int

const (
	// KindNumber is a number shortened for panels (like 1.2k).
	KindNumber Kind = iota

	// KindPercent is a fraction shown as percentage.
	KindPercent

	// KindSeconds is a duration in seconds.
	KindSeconds
)

// Format formats a value for the kind.
func (k Kind) Format(v float64, short bool) string {
	switch k {
	case KindPercent:
		return FormatPercent(v)
	case KindSeconds:
		return FormatSeconds(v)
	}

	if short {
		return FormatShortNumber(v)
	}

	return FormatNumber(v)
}

// Column is a value column of a table.
type Column struct {
	Title string
	Kind  Kind

	// Sort is the sort key (empty if the column can't be sorted).
	Sort string

	// ReverseGrowth is set if a decrease is positive (like the bounce rate).
	ReverseGrowth bool

	// Compact columns are shown in the panels of the dashboard.
	Compact bool

	// Detail columns are only shown in the detail view.
	Detail bool
}

// Row is a row of a table.
type Row struct {
	Label   string
	Detail  string
	Values  []float64
	Compare []float64

	// Bar is the relative share (0-1) shown as a bar behind the label.
	Bar float64

	// Filter are the fields set when the row is selected.
	Filter []Field

	// DrillValue is the value for the drill-down filter field.
	DrillValue string
}

// Table is the result for a statistic.
type Table struct {
	Rows    []Row
	Compare bool
}

// Drill is a drill-down from a row to another statistic (like from a browser to its versions).
type Drill struct {
	Title string
	Key   string
	Stat  func() *Stat
}

// Stat defines a statistic shown in a panel tab and the detail view.
type Stat struct {
	ID         string
	Tab        string
	Title      string
	LabelTitle string
	LabelSort  string
	Columns    []Column
	Drill      *Drill

	// Searchable is set if the table can be searched.
	Searchable bool

	load func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error)
}

// Load loads the table for the filter.
func (st *Stat) Load(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
	return st.load(ctx, s, f, o)
}

// CompactColumns returns the indices of the columns shown in panels.
func (st *Stat) CompactColumns() []int {
	var cols []int

	for i, c := range st.Columns {
		if c.Compact {
			cols = append(cols, i)
		}
	}

	return cols
}

// Panel is a panel on the dashboard with one or more tabs.
type Panel struct {
	ID    string
	Title string
	Stats []*Stat
}

// Panels returns the panels of the dashboard.
func Panels() []Panel {
	return []Panel{
		{ID: "pages", Title: "Pages", Stats: []*Stat{PagesStat(), EntryPagesStat(), ExitPagesStat(), HostnamesStat()}},
		{ID: "sources", Title: "Sources", Stats: []*Stat{ReferrerStat(), ChannelStat()}},
		{ID: "utm", Title: "UTM", Stats: []*Stat{
			metaStat("utm_source", "Source", "UTM Source", "UTM Source", nil),
			metaStat("utm_medium", "Medium", "UTM Medium", "UTM Medium", nil),
			metaStat("utm_campaign", "Campaign", "UTM Campaign", "UTM Campaign", nil),
			metaStat("utm_content", "Content", "UTM Content", "UTM Content", nil),
			metaStat("utm_term", "Term", "UTM Term", "UTM Term", nil),
		}},
		{ID: "goals", Title: "Conversion Goals", Stats: []*Stat{GoalsStat()}},
		{ID: "events", Title: "Events", Stats: []*Stat{EventsStat(), EventPagesStat(), TagsStat()}},
		{ID: "location", Title: "Location", Stats: []*Stat{CountryStat(), RegionStat(), CityStat(), LanguageStat()}},
		{ID: "devices", Title: "Devices", Stats: []*Stat{OSStat(), BrowserStat(), PlatformStat(), ScreenStat()}},
	}
}

var trafficColumns = []Column{
	{Title: "Visitors", Sort: "visitors", Compact: true},
	{Title: "Visitors %", Kind: KindPercent, Sort: "relative_visitors", Compact: true},
	{Title: "Views", Sort: "views"},
	{Title: "Views %", Kind: KindPercent, Sort: "relative_views"},
	{Title: "Sessions", Sort: "sessions"},
	{Title: "Bounces", Sort: "bounces"},
	{Title: "Bounce Rate", Kind: KindPercent, Sort: "bounce_rate", ReverseGrowth: true},
}

var trafficSort = map[string]*api.OrderBy{
	"visitors":          {Metric: dim("visitors")},
	"views":             {Metric: dim("page_views")},
	"sessions":          {Metric: dim("sessions")},
	"bounces":           {Metric: dim("bounces")},
	"relative_visitors": {Metric: dim("relative_visitors")},
	"relative_views":    {Metric: dim("relative_views")},
	"bounce_rate":       {Metric: dim("bounce_rate")},
}

var metaColumns = []Column{
	{Title: "Visitors", Sort: "visitors", Compact: true},
	{Title: "Visitors %", Kind: KindPercent, Sort: "relative_visitors", Compact: true},
}

func metaSort(field, dimension string) map[string]*api.OrderBy {
	return map[string]*api.OrderBy{
		field:               {Dimension: dim(dimension)},
		"visitors":          {Metric: dim("visitors")},
		"relative_visitors": {Metric: dim("relative_visitors")},
	}
}

func unknownLabel(s string) string {
	if s == "" {
		return Unknown
	}

	return s
}

func filterValue(s string) string {
	if s == "" {
		return "null"
	}

	return s
}

// mapResults maps the report results and adds the statistics for the comparison period.
// Results that only exist in the comparison period are skipped.
func mapResults(resp *api.ReportResponse, fn func(r api.ReportResult) Row) *Table {
	compare := slices.ContainsFunc(resp.Results, func(r api.ReportResult) bool { return r.CompareMetrics != nil })
	table := &Table{Compare: compare}

	for _, r := range resp.Results {
		if compare && allZero(r.Metrics) {
			continue
		}

		row := fn(r)

		if compare {
			prev := fn(api.ReportResult{Dimensions: r.Dimensions, Metrics: r.CompareMetrics})
			row.Compare = prev.Values
		}

		table.Rows = append(table.Rows, row)
	}

	return table
}

func values(m []any, indices ...int) []float64 {
	v := make([]float64, 0, len(indices))

	for _, i := range indices {
		v = append(v, num(at(m, i)))
	}

	return v
}

// PagesStat returns the statistic for pages.
func PagesStat() *Stat {
	return pagesStat("pages", "Pages", "Pages", "path")
}

// EventPagesStat returns the statistic for pages events have been triggered on.
func EventPagesStat() *Stat {
	return pagesStat("event_pages", "Event Pages", "Event Pages", "event_path")
}

func pagesStat(id, tab, title, dimension string) *Stat {
	columns := slices.Clone(trafficColumns)
	columns = append(columns, Column{Title: "Time on Page", Kind: KindSeconds, Detail: true})
	return &Stat{
		ID:         id,
		Tab:        tab,
		Title:      title,
		LabelTitle: "Path",
		LabelSort:  "path",
		Columns:    columns,
		Searchable: true,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			metrics := api.Fields("visitors", "page_views", "sessions", "bounces", "relative_visitors", "relative_views", "bounce_rate")

			if o.Detail {
				metrics = append(metrics, api.F("avg_time_on_page"))
			}

			sort := map[string]*api.OrderBy{"path": {Dimension: dim(dimension)}}

			for k, v := range trafficSort {
				sort[k] = v
			}

			resp, err := s.query(ctx, f, o, query{
				metrics:    metrics,
				dimensions: api.Fields(dimension),
				orderBy:    []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}, {Dimension: dim(dimension), Direction: "asc"}},
				search:     dim(dimension),
				sort:       sort,
				compare:    true,
			})

			if err != nil {
				return nil, err
			}

			return mapResults(resp, func(r api.ReportResult) Row {
				path := str(at(r.Dimensions, 0))
				v := values(r.Metrics, 0, 4, 1, 5, 2, 3, 6)

				if o.Detail {
					v = append(v, math.Trunc(num(at(r.Metrics, 7))))
				}

				return Row{
					Label:  unknownLabel(path),
					Values: v,
					Bar:    num(at(r.Metrics, 4)),
					Filter: []Field{{Key: "path", Value: filterValue(path)}},
				}
			}), nil
		},
	}
}

// EntryPagesStat returns the statistic for entry pages.
func EntryPagesStat() *Stat {
	return entryExitStat(true)
}

// ExitPagesStat returns the statistic for exit pages.
func ExitPagesStat() *Stat {
	return entryExitStat(false)
}

func entryExitStat(entry bool) *Stat {
	kind, title, countMetric := "exit", "Exit Pages", "exits"

	if entry {
		kind, title, countMetric = "entry", "Entry Pages", "entries"
	}

	dimension := kind + "_path"
	rateMetric := kind + "_rate"
	columns := []Column{
		{Title: cases(countMetric), Sort: countMetric, Compact: true},
		{Title: cases(kind) + " Rate", Kind: KindPercent, Sort: rateMetric, Compact: true},
		{Title: "Visitors", Sort: "visitors"},
		{Title: "Sessions"},
	}

	if entry {
		columns = append(columns, Column{Title: "Time on Page", Kind: KindSeconds, Detail: true})
	}

	return &Stat{
		ID:         kind + "_pages",
		Tab:        cases(kind),
		Title:      title,
		LabelTitle: "Path",
		LabelSort:  dimension,
		Columns:    columns,
		Searchable: true,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			metrics := api.Fields(countMetric, rateMetric, "visitors", "sessions")

			if entry {
				metrics = append(metrics, api.F("avg_time_on_page"))
			}

			resp, err := s.query(ctx, f, o, query{
				metrics:    metrics,
				dimensions: api.Fields(dimension),
				orderBy:    []api.OrderBy{{Metric: dim(countMetric), Direction: "desc"}, {Dimension: dim(dimension), Direction: "asc"}},
				search:     dim(dimension),
				sort: map[string]*api.OrderBy{
					"visitors":  {Metric: dim("visitors")},
					dimension:   {Dimension: dim(dimension)},
					countMetric: {Metric: dim(countMetric)},
					rateMetric:  {Metric: dim(rateMetric)},
				},
				compare: true,
			})

			if err != nil {
				return nil, err
			}

			table := mapResults(resp, func(r api.ReportResult) Row {
				path := str(at(r.Dimensions, 0))
				v := values(r.Metrics, 0, 1, 2, 3)

				if entry {
					v = append(v, math.Trunc(num(at(r.Metrics, 4))))
				}

				return Row{
					Label:  unknownLabel(path),
					Values: v,
					Bar:    num(at(r.Metrics, 1)),
					Filter: []Field{{Key: dimension, Value: filterValue(path)}},
				}
			})

			if err := s.setPageVisitorsSessions(ctx, f, table); err != nil {
				return nil, err
			}

			if o.Sort == "visitors" {
				slices.SortStableFunc(table.Rows, func(a, b Row) int {
					if o.Asc {
						return cmpFloat(a.Values[2], b.Values[2])
					}

					return cmpFloat(b.Values[2], a.Values[2])
				})
			}

			return table, nil
		},
	}
}

// setPageVisitorsSessions sets the total visitors and sessions for the paths of entry and exit pages (like the dashboard).
func (s *Service) setPageVisitorsSessions(ctx context.Context, f *Filter, table *Table) error {
	if len(table.Rows) == 0 {
		return nil
	}

	var paths []any

	for _, row := range table.Rows {
		paths = append(paths, row.Filter[0].Value)
	}

	var fields []Field

	for _, field := range f.Fields {
		if field.Key != "path" && field.Key != "entry_path" && field.Key != "exit_path" && field.Key != "pattern" && !strings.HasPrefix(field.Key, "tag_") {
			fields = append(fields, field)
		}
	}

	total := make(map[string][]float64)
	totalPrevious := make(map[string][]float64)
	const chunkSize = 1000

	for i := 0; i < len(paths); i += chunkSize {
		chunk := paths[i:min(i+chunkSize, len(paths))]

		for j := range chunk {
			if chunk[j] == "null" {
				chunk[j] = ""
			}
		}

		resp, err := s.query(ctx, f, Options{}, query{
			metrics:    api.Fields("visitors", "sessions"),
			dimensions: api.Fields("path"),
			filter:     append(ToReportFilter(fields), api.Filter{Dimension: dim("path"), Operator: "is", Values: chunk}),
			setFilter:  true,
			compare:    table.Compare,
			noPaginate: true,
		})

		if err != nil {
			return err
		}

		for _, r := range resp.Results {
			path := filterValue(str(at(r.Dimensions, 0)))

			if !allZero(r.Metrics) {
				total[path] = values(r.Metrics, 0, 1)
			}

			if r.CompareMetrics != nil {
				totalPrevious[path] = values(r.CompareMetrics, 0, 1)
			}
		}
	}

	for i := range table.Rows {
		row := &table.Rows[i]
		path := row.Filter[0].Value

		if t, ok := total[path]; ok {
			row.Values[2], row.Values[3] = t[0], t[1]
		}

		if row.Compare != nil {
			p := totalPrevious[path]

			if p == nil {
				p = []float64{0, 0}
			}

			row.Compare[2], row.Compare[3] = p[0], p[1]
		}
	}

	return nil
}

// HostnamesStat returns the statistic for hostnames.
func HostnamesStat() *Stat {
	return trafficStat("hostname", "Hostname", "Hostnames", "Hostname")
}

// ChannelStat returns the statistic for channels.
func ChannelStat() *Stat {
	return trafficStat("channel", "Channel", "Channels", "Channel")
}

func trafficStat(dimension, tab, title, labelTitle string) *Stat {
	return &Stat{
		ID:         dimension,
		Tab:        tab,
		Title:      title,
		LabelTitle: labelTitle,
		Columns:    trafficColumns,
		Searchable: true,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			resp, err := s.query(ctx, f, o, query{
				metrics:    api.Fields("visitors", "page_views", "sessions", "bounces", "relative_visitors", "relative_views", "bounce_rate"),
				dimensions: api.Fields(dimension),
				orderBy:    []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}, {Dimension: dim(dimension), Direction: "asc"}},
				search:     dim(dimension),
				sort:       trafficSort,
				compare:    true,
			})

			if err != nil {
				return nil, err
			}

			return mapResults(resp, func(r api.ReportResult) Row {
				value := str(at(r.Dimensions, 0))
				return Row{
					Label:  unknownLabel(value),
					Values: values(r.Metrics, 0, 4, 1, 5, 2, 3, 6),
					Bar:    num(at(r.Metrics, 4)),
					Filter: []Field{{Key: dimension, Value: filterValue(value)}},
				}
			}), nil
		},
	}
}

// ReferrerStat returns the statistic for referrers.
// Referrers are grouped by name, unless the filter contains a referrer or referrer name.
func ReferrerStat() *Stat {
	return &Stat{
		ID:         "referrer",
		Tab:        "Referrers",
		Title:      "Referrers",
		LabelTitle: "Referrer",
		LabelSort:  "referrer",
		Columns: []Column{
			{Title: "Visitors", Sort: "visitors", Compact: true},
			{Title: "Visitors %", Kind: KindPercent, Sort: "relative_visitors", Compact: true},
			{Title: "Sessions"},
			{Title: "Bounces"},
			{Title: "Bounce Rate", Kind: KindPercent, Sort: "bounce_rate", ReverseGrowth: true},
		},
		Drill: &Drill{
			Title: "Referrer URLs",
			Key:   "referrer_name",
			Stat:  ReferrerStat,
		},
		Searchable: true,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			byReferrer := f.HasField("referrer") || f.HasField("referrer_name")
			dimension := "referrer_name"

			if byReferrer {
				dimension = "referrer"
			}

			resp, err := s.query(ctx, f, o, query{
				metrics:    api.Fields("visitors", "sessions", "relative_visitors", "bounces", "bounce_rate"),
				dimensions: []api.Field{{Name: "referrer", Any: !byReferrer}, api.F("referrer_name")},
				orderBy:    []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}, {Dimension: dim(dimension), Direction: "asc"}},
				search:     dim(dimension),
				sort: map[string]*api.OrderBy{
					"referrer":          {Dimension: dim(dimension)},
					"visitors":          {Metric: dim("visitors")},
					"relative_visitors": {Metric: dim("relative_visitors")},
					"bounce_rate":       {Metric: dim("bounce_rate")},
				},
				compare: true,
			})

			if err != nil {
				return nil, err
			}

			return mapResults(resp, func(r api.ReportResult) Row {
				referrer := str(at(r.Dimensions, 0))
				name := str(at(r.Dimensions, 1))
				row := Row{
					Values: values(r.Metrics, 0, 2, 1, 3, 4),
					Bar:    num(at(r.Metrics, 2)),
				}

				if byReferrer || name == "" {
					row.Label = unknownLabel(trimProtocol(referrer))

					if referrer == "" && name == "" {
						row.Label = "Direct / None"
					}

					row.Filter = []Field{{Key: "referrer", Value: filterValue(referrer)}}

					if byReferrer && name != "" && name != referrer {
						row.Detail = name
					}
				} else {
					row.Label = name
					row.Filter = []Field{{Key: "referrer_name", Value: name}}
					row.DrillValue = name
				}

				return row
			}), nil
		},
	}
}

func trimProtocol(s string) string {
	s = strings.TrimPrefix(s, "https://")
	return strings.TrimPrefix(s, "http://")
}

func metaStat(dimension, tab, title, labelTitle string, label func(string) string) *Stat {
	return &Stat{
		ID:         dimension,
		Tab:        tab,
		Title:      title,
		LabelTitle: labelTitle,
		LabelSort:  dimension,
		Columns:    metaColumns,
		Searchable: label == nil,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			resp, err := s.query(ctx, f, o, query{
				metrics:    api.Fields("visitors", "relative_visitors"),
				dimensions: api.Fields(dimension),
				orderBy:    []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}, {Dimension: dim(dimension), Direction: "asc"}},
				search:     dim(dimension),
				sort:       metaSort(dimension, dimension),
				compare:    true,
			})

			if err != nil {
				return nil, err
			}

			return mapResults(resp, func(r api.ReportResult) Row {
				value := str(at(r.Dimensions, 0))
				l := unknownLabel(value)

				if label != nil {
					l = label(value)
				}

				return Row{
					Label:      l,
					Values:     values(r.Metrics, 0, 1),
					Bar:        num(at(r.Metrics, 1)),
					Filter:     []Field{{Key: dimension, Value: filterValue(value)}},
					DrillValue: filterValue(value),
				}
			}), nil
		},
	}
}

// CountryStat returns the statistic for countries.
func CountryStat() *Stat {
	return metaStat("country", "Countries", "Countries", "Country", CountryName)
}

// LanguageStat returns the statistic for languages.
func LanguageStat() *Stat {
	return metaStat("language", "Languages", "Languages", "Language", LanguageName)
}

// ScreenStat returns the statistic for screen classes.
func ScreenStat() *Stat {
	return metaStat("screen_class", "Screens", "Screens", "Screen Class", ScreenClassName)
}

// PlatformStat returns the statistic for platforms.
func PlatformStat() *Stat {
	st := metaStat("platform", "Platforms", "Platforms", "Platform", PlatformName)
	st.Searchable = false
	return st
}

// OSStat returns the statistic for operating systems.
func OSStat() *Stat {
	st := metaStat("os", "OS", "Operating Systems", "Operating System", nil)
	st.Drill = &Drill{Title: "Versions", Key: "os", Stat: func() *Stat { return versionStat("os", "os_version", "OS Versions") }}
	return st
}

// BrowserStat returns the statistic for browsers.
func BrowserStat() *Stat {
	st := metaStat("browser", "Browsers", "Browsers", "Browser", nil)
	st.Drill = &Drill{Title: "Versions", Key: "browser", Stat: func() *Stat { return versionStat("browser", "browser_version", "Browser Versions") }}
	return st
}

func versionStat(dimension, versionDimension, title string) *Stat {
	return &Stat{
		ID:         versionDimension,
		Tab:        "Versions",
		Title:      title,
		LabelTitle: "Version",
		LabelSort:  versionDimension,
		Columns:    metaColumns,
		Searchable: true,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			sort := metaSort(dimension, dimension)
			sort[versionDimension] = &api.OrderBy{Dimension: dim(versionDimension)}
			resp, err := s.query(ctx, f, o, query{
				metrics:    api.Fields("visitors", "relative_visitors"),
				dimensions: api.Fields(dimension, versionDimension),
				orderBy: []api.OrderBy{
					{Metric: dim("visitors"), Direction: "desc"},
					{Dimension: dim(dimension), Direction: "asc"},
					{Dimension: dim(versionDimension), Direction: "asc"},
				},
				search:  dim(versionDimension),
				sort:    sort,
				compare: true,
			})

			if err != nil {
				return nil, err
			}

			return mapResults(resp, func(r api.ReportResult) Row {
				name := str(at(r.Dimensions, 0))
				version := str(at(r.Dimensions, 1))
				return Row{
					Label:  unknownLabel(name) + " " + unknownLabel(version),
					Values: values(r.Metrics, 0, 1),
					Bar:    num(at(r.Metrics, 1)),
					Filter: []Field{{Key: dimension, Value: filterValue(name)}, {Key: versionDimension, Value: filterValue(version)}},
				}
			}), nil
		},
	}
}

// RegionStat returns the statistic for regions.
func RegionStat() *Stat {
	return locationStat("region", "Regions", "Region", []api.Field{{Name: "country", Any: true}, api.F("region")})
}

// CityStat returns the statistic for cities.
func CityStat() *Stat {
	return locationStat("city", "Cities", "City", []api.Field{{Name: "country", Any: true}, {Name: "region", Any: true}, api.F("city")})
}

func locationStat(dimension, title, labelTitle string, dimensions []api.Field) *Stat {
	return &Stat{
		ID:         dimension,
		Tab:        title,
		Title:      title,
		LabelTitle: labelTitle,
		LabelSort:  dimension,
		Columns:    metaColumns,
		Searchable: true,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			resp, err := s.query(ctx, f, o, query{
				metrics:    api.Fields("visitors", "relative_visitors"),
				dimensions: dimensions,
				orderBy:    []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}, {Dimension: dim(dimension), Direction: "asc"}},
				search:     dim(dimension),
				sort:       metaSort(dimension, dimension),
				compare:    true,
			})

			if err != nil {
				return nil, err
			}

			return mapResults(resp, func(r api.ReportResult) Row {
				value := str(at(r.Dimensions, len(dimensions)-1))
				var detail []string

				for i := len(dimensions) - 2; i >= 0; i-- {
					v := str(at(r.Dimensions, i))

					if v != "" {
						if dimensions[i].Name == "country" {
							v = CountryName(v)
						}

						detail = append(detail, v)
					}
				}

				return Row{
					Label:  unknownLabel(value),
					Detail: strings.Join(detail, ", "),
					Values: values(r.Metrics, 0, 1),
					Bar:    num(at(r.Metrics, 1)),
					Filter: []Field{{Key: dimension, Value: filterValue(value)}},
				}
			}), nil
		},
	}
}

var eventColumns = []Column{
	{Title: "Visitors", Sort: "visitors", Compact: true},
	{Title: "Count", Sort: "count", Compact: true},
	{Title: "Views", Sort: "views"},
	{Title: "CR", Kind: KindPercent, Sort: "cr"},
	{Title: "Avg. Duration", Kind: KindSeconds},
}

// EventsStat returns the statistic for events.
func EventsStat() *Stat {
	return &Stat{
		ID:         "events",
		Tab:        "Events",
		Title:      "Events",
		LabelTitle: "Event",
		LabelSort:  "event_name",
		Columns:    eventColumns,
		Searchable: true,
		Drill: &Drill{
			Title: "Metadata",
			Key:   "event",
			Stat:  EventMetaKeysStat,
		},
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			load := func(f *Filter, o Options) (*Table, error) {
				resp, err := s.query(ctx, f, o, query{
					metrics: api.Fields("events", "visitors", "page_views", "cr"),
					dimensions: []api.Field{
						api.F("event"),
						{Name: "event_meta_key", Any: true},
						{Name: "event_meta", Path: "event_duration", Type: "float", Function: "avg"},
					},
					orderBy: []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}, {Metric: dim("events"), Direction: "desc"}},
					search:  dim("event"),
					sort: map[string]*api.OrderBy{
						"event_name": {Dimension: dim("event")},
						"count":      {Metric: dim("events")},
						"visitors":   {Metric: dim("visitors")},
						"views":      {Metric: dim("page_views")},
						"cr":         {Metric: dim("cr")},
					},
				})

				if err != nil {
					return nil, err
				}

				table := &Table{}

				for _, r := range resp.Results {
					name := str(at(r.Dimensions, 0))
					row := Row{
						Label:  name,
						Values: []float64{num(at(r.Metrics, 1)), num(at(r.Metrics, 0)), num(at(r.Metrics, 2)), num(at(r.Metrics, 3)), math.Trunc(num(at(r.Dimensions, 2)))},
						Filter: []Field{{Key: "event", Value: name}},
					}

					if keys, ok := at(r.Dimensions, 1).([]any); ok && len(keys) > 0 {
						row.DrillValue = name
						var k []string

						for _, key := range keys {
							k = append(k, str(key))
						}

						row.Detail = strings.Join(k, ", ")
					}

					table.Rows = append(table.Rows, row)
				}

				return table, nil
			}

			return withPreviousPeriod(f, o, load)
		},
	}
}

// EventMetaKeysStat returns the metadata keys of an event (the event must be set in the filter).
func EventMetaKeysStat() *Stat {
	return &Stat{
		ID:         "event_meta_keys",
		Tab:        "Metadata Keys",
		Title:      "Metadata Keys",
		LabelTitle: "Key",
		Columns:    eventColumns[:2],
		Drill: &Drill{
			Title: "Values",
			Key:   "event_meta_key",
			Stat:  EventMetadataStat,
		},
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			resp, err := s.query(ctx, f, o, query{
				metrics:    api.Fields("visitors", "events"),
				dimensions: api.Fields("event_meta_key"),
				orderBy:    []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}, {Dimension: dim("event_meta_key"), Direction: "asc"}},
			})

			if err != nil {
				return nil, err
			}

			table := &Table{}

			for _, r := range resp.Results {
				key := str(at(r.Dimensions, 0))

				if key == "" {
					continue
				}

				table.Rows = append(table.Rows, Row{
					Label:      key,
					Values:     values(r.Metrics, 0, 1),
					Filter:     []Field{{Key: "event_meta_key", Value: key}},
					DrillValue: key,
				})
			}

			return table, nil
		},
	}
}

// EventMetadataStat returns the metadata values for an event and key (both must be set in the filter).
func EventMetadataStat() *Stat {
	return &Stat{
		ID:         "event_metadata",
		Tab:        "Metadata",
		Title:      "Metadata",
		LabelTitle: "Value",
		Columns:    eventColumns,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			keys := f.FieldValues("event_meta_key")

			if len(f.FieldValues("event")) != 1 || len(keys) != 1 {
				return &Table{}, nil
			}

			load := func(f *Filter, o Options) (*Table, error) {
				resp, err := s.query(ctx, f, o, query{
					metrics: api.Fields("events", "visitors", "page_views", "cr"),
					dimensions: []api.Field{
						api.F("event"),
						{Name: "event_meta", Path: "event_duration", Type: "float", Function: "avg"},
						{Name: "event_meta_value", Path: keys[0], Column: "event_meta_field"},
					},
					orderBy: []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}, {Metric: dim("events"), Direction: "desc"}},
				})

				if err != nil {
					return nil, err
				}

				table := &Table{}

				for _, r := range resp.Results {
					value := str(at(r.Dimensions, 2))
					table.Rows = append(table.Rows, Row{
						Label:  unknownLabel(value),
						Values: []float64{num(at(r.Metrics, 1)), num(at(r.Metrics, 0)), num(at(r.Metrics, 2)), num(at(r.Metrics, 3)), math.Trunc(num(at(r.Dimensions, 1)))},
						Filter: []Field{{Key: "meta_" + keys[0], Value: value}},
					})
				}

				return table, nil
			}

			return withPreviousPeriod(f, o, load)
		},
	}
}

// withPreviousPeriod loads the statistics for the comparison period separately and adds them by label.
func withPreviousPeriod(f *Filter, o Options, load func(*Filter, Options) (*Table, error)) (*Table, error) {
	table, err := load(f, o)

	if err != nil {
		return nil, err
	}

	from, to, ok := f.ComparePeriod()

	if !ok {
		return setBars(table), nil
	}

	pf := f.Copy()
	pf.SetRange(from, to)
	pf.Compare = CompareNone
	previous, err := load(pf, Options{Search: o.Search})

	if err != nil {
		return nil, err
	}

	index := make(map[string][]float64)

	for _, row := range previous.Rows {
		index[row.Label] = row.Values
	}

	table.Compare = true

	for i := range table.Rows {
		if p, ok := index[table.Rows[i].Label]; ok {
			table.Rows[i].Compare = p
		} else {
			table.Rows[i].Compare = make([]float64, len(table.Rows[i].Values))
		}
	}

	return setBars(table), nil
}

// setBars sets the bar relative to the first value of the largest row.
func setBars(table *Table) *Table {
	var maxValue float64

	for _, row := range table.Rows {
		if len(row.Values) > 0 {
			maxValue = max(maxValue, row.Values[0])
		}
	}

	if maxValue > 0 {
		for i := range table.Rows {
			table.Rows[i].Bar = table.Rows[i].Values[0] / maxValue
		}
	}

	return table
}

var tagColumns = []Column{
	{Title: "Visitors", Sort: "visitors", Compact: true},
	{Title: "Visitors %", Kind: KindPercent, Sort: "relative_visitors", Compact: true},
	{Title: "Views", Sort: "views"},
	{Title: "Views %", Kind: KindPercent, Sort: "relative_views"},
}

// TagsStat returns the statistic for tag keys.
func TagsStat() *Stat {
	return &Stat{
		ID:         "tags",
		Tab:        "Tags",
		Title:      "Tags",
		LabelTitle: "Tag",
		LabelSort:  "key",
		Columns:    tagColumns,
		Searchable: true,
		Drill:      &Drill{Title: "Values", Key: "tag", Stat: TagValuesStat},
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			resp, err := s.query(ctx, f, o, query{
				metrics:    api.Fields("visitors", "page_views", "relative_visitors", "relative_views"),
				dimensions: api.Fields("tag_key"),
				orderBy:    tagOrder(api.F("tag_key")),
				search:     dim("tag_key"),
				sort: map[string]*api.OrderBy{
					"key":               {Dimension: dim("tag_key")},
					"visitors":          {Metric: dim("visitors")},
					"views":             {Metric: dim("page_views")},
					"relative_visitors": {Metric: dim("relative_visitors")},
					"relative_views":    {Metric: dim("relative_views")},
				},
				compare: true,
			})

			if err != nil {
				return nil, err
			}

			return mapResults(resp, func(r api.ReportResult) Row {
				key := str(at(r.Dimensions, 0))
				return Row{
					Label:      key,
					Values:     values(r.Metrics, 0, 2, 1, 3),
					Bar:        num(at(r.Metrics, 2)),
					Filter:     []Field{{Key: "tag", Value: key}},
					DrillValue: key,
				}
			}), nil
		},
	}
}

// TagValuesStat returns the values of a tag (the tag must be set in the filter).
func TagValuesStat() *Stat {
	return &Stat{
		ID:         "tag_values",
		Tab:        "Tag Values",
		Title:      "Tag Values",
		LabelTitle: "Value",
		Columns:    tagColumns,
		Searchable: true,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			tags := f.FieldValues("tag")

			if len(tags) == 0 {
				return &Table{}, nil
			}

			d := api.Field{Name: "tag_value", Key: tags[0]}
			resp, err := s.query(ctx, f, o, query{
				metrics:    api.Fields("visitors", "page_views", "relative_visitors", "relative_views"),
				dimensions: []api.Field{d},
				orderBy:    tagOrder(d),
				search:     &d,
				compare:    true,
			})

			if err != nil {
				return nil, err
			}

			return mapResults(resp, func(r api.ReportResult) Row {
				value := str(at(r.Dimensions, 0))
				return Row{
					Label:  unknownLabel(value),
					Values: values(r.Metrics, 0, 2, 1, 3),
					Bar:    num(at(r.Metrics, 2)),
					Filter: []Field{{Key: "tag_" + tags[0], Value: value}},
				}
			}), nil
		},
	}
}

func tagOrder(d api.Field) []api.OrderBy {
	return []api.OrderBy{
		{Metric: dim("visitors"), Direction: "desc"},
		{Dimension: &d, Direction: "asc"},
	}
}

// GoalsStat returns the statistic for conversion goals.
func GoalsStat() *Stat {
	return &Stat{
		ID:         "goals",
		Tab:        "Goals",
		Title:      "Conversion Goals",
		LabelTitle: "Goal",
		Columns: []Column{
			{Title: "Visitors", Compact: true},
			{Title: "CR", Kind: KindPercent, Compact: true},
			{Title: "Views"},
			{Title: "Visitor Goal"},
			{Title: "CR Goal", Kind: KindPercent},
			{Title: "Custom Avg."},
			{Title: "Custom Total"},
		},
		Searchable: true,
		load: func(ctx context.Context, s *Service, f *Filter, o Options) (*Table, error) {
			goals, err := s.Client.Goals(ctx, s.Dashboard.ID)

			if err != nil {
				return nil, err
			}

			search := strings.ToLower(strings.TrimSpace(o.Search))
			from, to, compare := f.ComparePeriod()
			table := &Table{Compare: compare}

			for _, goal := range goals {
				if search != "" && !strings.Contains(strings.ToLower(goal.Name), search) {
					continue
				}

				row, err := s.loadGoal(ctx, f, goal)

				if err != nil {
					return nil, err
				}

				if compare {
					pf := f.Copy()
					pf.SetRange(from, to)
					pf.Compare = CompareNone
					prev, err := s.loadGoal(ctx, pf, goal)

					if err != nil {
						return nil, err
					}

					row.Compare = prev.Values
				}

				table.Rows = append(table.Rows, row)
			}

			slices.SortStableFunc(table.Rows, func(a, b Row) int {
				if c := cmpFloat(b.Values[0], a.Values[0]); c != 0 {
					return c
				}

				return strings.Compare(a.Label, b.Label)
			})

			if o.Limit > 0 && len(table.Rows) > o.Limit {
				table.Rows = table.Rows[:o.Limit]
			}

			return setBars(table), nil
		},
	}
}

func (s *Service) loadGoal(ctx context.Context, f *Filter, goal api.Goal) (Row, error) {
	fields := slices.Clone(f.Fields)
	var filter []Field

	if goal.Pattern != "" {
		fields = setField(fields, "pattern", goal.Pattern)
		filter = append(filter, Field{Key: "pattern", Value: goal.Pattern, Label: goal.PathPattern})
	}

	if goal.EventName != "" {
		fields = setField(fields, "event", goal.EventName)
		fields = slices.DeleteFunc(fields, func(field Field) bool { return strings.HasPrefix(field.Key, "meta_") })
		filter = append(filter, Field{Key: "event", Value: goal.EventName})

		if goal.EventMetaKey != "" && goal.EventMetaValue != "" {
			fields = setField(fields, "meta_"+goal.EventMetaKey, goal.EventMetaValue)
			filter = append(filter, Field{Key: "meta_" + goal.EventMetaKey, Value: goal.EventMetaValue})
		}
	}

	customMetric := goal.EventName != "" && goal.CustomMetricKey != "" && goal.CustomMetricType != ""
	metricType := "float"

	if goal.CustomMetricType == "integer" {
		metricType = "int"
	}

	var dimensions []api.Field

	if customMetric {
		dimensions = []api.Field{
			{Name: "event_meta", Path: goal.CustomMetricKey, Type: metricType, Function: "avg", Column: "custom_metric_avg"},
			{Name: "event_meta", Path: goal.CustomMetricKey, Type: metricType, Function: "sum", Column: "custom_metric_sum"},
		}
	}

	resp, err := s.query(ctx, f, Options{}, query{
		metrics:    api.Fields("visitors", "page_views", "cr"),
		dimensions: dimensions,
		orderBy:    []api.OrderBy{{Metric: dim("visitors"), Direction: "desc"}},
		filter:     ToReportFilter(fields),
		setFilter:  true,
		noPaginate: true,
	})

	if err != nil {
		return Row{}, err
	}

	var result api.ReportResult

	if len(resp.Results) > 0 {
		result = resp.Results[len(resp.Results)-1]
	}

	optional := func(v *float64, scale float64) float64 {
		if v == nil {
			return math.NaN()
		}

		return *v * scale
	}
	row := Row{
		Label: goal.Name,
		Values: []float64{
			num(at(result.Metrics, 0)),
			num(at(result.Metrics, 2)),
			num(at(result.Metrics, 1)),
			optional(goal.VisitorGoal, 1),
			optional(goal.CRGoal, 0.01),
			math.NaN(),
			math.NaN(),
		},
		Filter: filter,
	}

	if goal.PathPattern != "" {
		row.Detail = goal.PathPattern
	} else if goal.EventName != "" {
		row.Detail = goal.EventName
	}

	if customMetric {
		row.Values[5] = num(at(result.Dimensions, 0))
		row.Values[6] = num(at(result.Dimensions, 1))
	}

	return row, nil
}

func setField(fields []Field, key, value string) []Field {
	fields = slices.DeleteFunc(fields, func(f Field) bool { return f.Key == key })
	return append(fields, Field{Key: key, Value: value})
}

func cmpFloat(a, b float64) int {
	if a < b {
		return -1
	} else if a > b {
		return 1
	}

	return 0
}

func cases(s string) string {
	if s == "" {
		return s
	}

	return strings.ToUpper(s[:1]) + s[1:]
}
