package ui

import (
	"errors"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/pirsch-analytics/tui/internal/api"
	"github.com/pirsch-analytics/tui/internal/stats"
)

// kpi is a metric shown in the overview and graph.
type kpi struct {
	title   string
	kind    stats.Kind
	reverse bool
	value   func(stats.Totals) float64
	series  func(*stats.Series) []stats.Point
}

func kpiList(hasCR bool, timeLabel string) []kpi {
	list := []kpi{
		{title: "Unique Visitors", value: func(t stats.Totals) float64 { return t.Visitors }, series: func(s *stats.Series) []stats.Point { return s.Visitors }},
		{title: "Page Views", value: func(t stats.Totals) float64 { return t.Views }, series: func(s *stats.Series) []stats.Point { return s.Views }},
		{title: "Sessions", value: func(t stats.Totals) float64 { return t.Sessions }, series: func(s *stats.Series) []stats.Point { return s.Sessions }},
		{title: "Bounce Rate", kind: stats.KindPercent, reverse: true, value: func(t stats.Totals) float64 { return t.BounceRate }, series: func(s *stats.Series) []stats.Point { return s.BounceRate }},
		{title: timeLabel, kind: stats.KindSeconds, value: func(t stats.Totals) float64 { return t.TimeSpent }, series: func(s *stats.Series) []stats.Point { return s.TimeSpent }},
	}

	if hasCR {
		list = append(list, kpi{title: "Conversion Rate", kind: stats.KindPercent, value: func(t stats.Totals) float64 { return t.CR }, series: func(s *stats.Series) []stats.Point { return s.CR }})
	}

	return list
}

func errorMessage(err error) string {
	var apiErr *api.Error

	if errors.As(err, &apiErr) {
		if apiErr.Code == "requires_plus" {
			return "This feature requires Pirsch Plus."
		}

		return apiErr.Error()
	}

	return err.Error()
}

func (d *dashboardView) graphView(width, height int) string {
	t := d.m.s.theme
	focused := d.focus == focusGraph
	innerWidth := width - 4
	innerHeight := height - 2
	kpis := d.kpis()
	active := d.kpiIndex()
	fk := d.m.filter.Key()
	scale := cases(d.m.filter.EffectiveScale())
	title := spaceBetween(t.Title.Render("Overview"), t.Muted.Render("Scale: ")+t.Text.Render(scale)+t.Muted.Render(" (t)"), innerWidth)
	lines := []string{title, ""}

	// key metrics
	ov := d.m.get("overview|" + fk)
	cellWidth := innerWidth / len(kpis)
	var titles, values []string

	for i, k := range kpis {
		name := truncate(k.title, cellWidth-2)

		if i == active {
			if focused {
				name = t.TabActive.Render(name)
			} else {
				name = t.Bold.Underline(true).Render(name)
			}
		} else {
			name = t.Muted.Render(name)
		}

		titles = append(titles, padRight(name, cellWidth))
		value := ""

		switch {
		case ov == nil || ov.loading:
			value = d.m.spinner.View()
		case ov.err != nil:
			value = t.Error.Render("–")
		default:
			o := ov.data.(*stats.Overview)
			current, previous := k.value(o.Current), k.value(o.Previous)
			value = t.Bold.Render(k.kind.Format(current, false)) + " " + growth(t, current, previous, k.reverse)
		}

		values = append(values, padRight(value, cellWidth))
	}

	lines = append(lines, strings.Join(titles, ""), strings.Join(values, ""), "")
	chartHeight := innerHeight - len(lines) - 2
	series := d.m.get("series|" + fk)

	switch {
	case series == nil || series.loading:
		lines = append(lines, "", d.m.spinner.View()+t.Muted.Render(" Loading…"))
	case series.err != nil:
		lines = append(lines, "", t.Error.Render(truncate(errorMessage(series.err), innerWidth)))
	default:
		s := series.data.(*stats.Series)
		points := kpis[active].series(s)

		if d.cursor >= len(points) {
			d.cursor = -1
		}

		lines = append(lines, chart(t, points, kpis[active], s.Dimension, innerWidth, chartHeight, d.cursor)...)
	}

	if ov != nil && ov.err != nil {
		lines = append(lines, t.Error.Render(truncate(errorMessage(ov.err), innerWidth)))
	}

	return box(t, "", strings.Join(lines, "\n"), width, height, focused)
}

var blocks = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// chart renders a bar chart for the points.
func chart(t *Theme, points []stats.Point, k kpi, dimension string, width, height, cursor int) []string {
	if len(points) == 0 {
		return []string{"", t.Muted.Render("No data for this period.")}
	}

	var maxValue float64

	for _, p := range points {
		maxValue = max(maxValue, p.Value)
	}

	labels := axisLabels(k, maxValue)
	labelWidth := 0

	for _, l := range labels {
		labelWidth = max(labelWidth, ansiWidth(l))
	}

	chartWidth := width - labelWidth - 2

	// combine points into buckets if there are more points than columns
	type bucket struct {
		value float64
		time  time.Time
		start int
		end   int
	}
	var buckets []bucket

	if len(points) > chartWidth {
		for c := 0; c < chartWidth; c++ {
			start := c * len(points) / chartWidth
			end := max(start+1, (c+1)*len(points)/chartWidth)
			var sum float64

			for _, p := range points[start:end] {
				sum += p.Value
			}

			buckets = append(buckets, bucket{value: sum / float64(end-start), time: points[start].Time, start: start, end: end})
		}

		maxValue = 0

		for _, b := range buckets {
			maxValue = max(maxValue, b.value)
		}

		labels = axisLabels(k, maxValue)
	} else {
		for i, p := range points {
			buckets = append(buckets, bucket{value: p.Value, time: p.Time, start: i, end: i + 1})
		}
	}

	colWidth := max(1, chartWidth/len(buckets))
	barWidth := colWidth

	if colWidth >= 3 {
		barWidth = colWidth - 1
	}

	if colWidth >= 8 {
		barWidth = colWidth - 2
	}

	heights := make([]int, len(buckets))

	for i, b := range buckets {
		if maxValue > 0 {
			heights[i] = int(math.Round(b.value / maxValue * float64(height*8)))

			if b.value > 0 && heights[i] == 0 {
				heights[i] = 1
			}
		}
	}

	cursorBucket := -1

	for i, b := range buckets {
		if cursor >= b.start && cursor < b.end {
			cursorBucket = i
		}
	}

	barStyle := lipgloss.NewStyle().Foreground(t.Accent)
	cursorStyle := lipgloss.NewStyle().Foreground(t.Primary)
	lines := make([]string, 0, height+2)

	for row := 0; row < height; row++ {
		level := height - 1 - row
		label := ""

		switch row {
		case 0:
			label = labels[0]
		case height / 2:
			label = labels[1]
		case height - 1:
			label = labels[2]
		}

		var sb strings.Builder
		sb.WriteString(t.Muted.Render(padLeft(label, labelWidth) + " ┤"))
		var segment strings.Builder
		segmentCursor := false
		flush := func() {
			if segment.Len() == 0 {
				return
			}

			if segmentCursor {
				sb.WriteString(cursorStyle.Render(segment.String()))
			} else {
				sb.WriteString(barStyle.Render(segment.String()))
			}

			segment.Reset()
		}

		for i, h := range heights {
			isCursor := i == cursorBucket

			if isCursor != segmentCursor {
				flush()
				segmentCursor = isCursor
			}

			fill := h - level*8
			char := ' '

			if fill >= 8 {
				char = blocks[8]
			} else if fill > 0 {
				char = blocks[fill]
			}

			segment.WriteString(strings.Repeat(string(char), barWidth))
			segment.WriteString(strings.Repeat(" ", colWidth-barWidth))
		}

		flush()
		lines = append(lines, sb.String())
	}

	// x-axis labels
	axisWidth := colWidth * len(buckets)
	axis := []rune(strings.Repeat(" ", axisWidth))
	place := func(pos int, text string) {
		r := []rune(text)
		pos = max(0, min(pos, axisWidth-len(r)))

		for i := range r {
			if pos+i < len(axis) {
				axis[pos+i] = r[i]
			}
		}
	}
	first := formatPeriod(buckets[0].time, dimension, false)
	last := formatPeriod(buckets[len(buckets)-1].time, dimension, false)
	place(0, first)

	if len(buckets) > 1 {
		place(axisWidth-len([]rune(last)), last)
	}

	if len(buckets) > 2 {
		middle := formatPeriod(buckets[len(buckets)/2].time, dimension, false)
		pos := (len(buckets)/2)*colWidth + barWidth/2 - len([]rune(middle))/2

		if pos > len([]rune(first))+2 && pos+len([]rune(middle))+2 < axisWidth-len([]rune(last)) {
			place(pos, middle)
		}
	}

	lines = append(lines, t.Muted.Render(strings.Repeat(" ", labelWidth+2)+string(axis)))

	if cursor >= 0 && cursor < len(points) {
		p := points[cursor]
		lines = append(lines, strings.Repeat(" ", labelWidth+2)+t.AccentText.Render(formatPeriod(p.Time, dimension, true))+t.Muted.Render(": ")+t.Bold.Render(k.kind.Format(p.Value, false))+t.Muted.Render(" "+k.title))
	} else {
		lines = append(lines, "")
	}

	return lines
}

func formatPeriod(tm time.Time, dimension string, long bool) string {
	tm = tm.UTC()

	switch dimension {
	case "minute":
		return tm.Format("15:04")
	case "hour":
		if long {
			return tm.Format("Mon, Jan 2 15:00")
		}

		return tm.Format("15:00")
	case "week":
		if long {
			return "Week of " + tm.Format("Jan 2, 2006")
		}

		return tm.Format("Jan 2")
	case "month":
		return tm.Format("Jan 2006")
	case "year":
		return tm.Format("2006")
	}

	if long {
		return tm.Format("Mon, Jan 2, 2006")
	}

	return tm.Format("Jan 2")
}

func axisLabels(k kpi, maxValue float64) []string {
	middle := maxValue / 2

	if k.kind == stats.KindNumber {
		middle = math.Round(middle)
	}

	return []string{k.kind.Format(maxValue, true), k.kind.Format(middle, true), k.kind.Format(0, true)}
}
