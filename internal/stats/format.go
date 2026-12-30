package stats

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// Unknown is shown for empty values.
const Unknown = "Unknown"

// FormatNumber formats a number with thousands separators (like 12,345).
func FormatNumber(n float64) string {
	if math.IsNaN(n) {
		return "-"
	}

	n = math.Floor(n*100) / 100
	s := strconv.FormatFloat(math.Abs(n), 'f', -1, 64)
	intPart, frac, _ := strings.Cut(s, ".")
	var sb strings.Builder

	if n < 0 {
		sb.WriteByte('-')
	}

	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			sb.WriteByte(',')
		}

		sb.WriteRune(c)
	}

	if frac != "" {
		sb.WriteByte('.')
		sb.WriteString(frac)
	}

	return sb.String()
}

// FormatShortNumber formats and shortens a number (like 1.2k or 3.45M).
func FormatShortNumber(n float64) string {
	if math.IsNaN(n) {
		return "-"
	}

	if n < 1000 {
		return FormatNumber(n)
	}

	if n < 1000*1000 {
		return strconv.FormatFloat(math.Floor(n/1000*10)/10, 'f', 1, 64) + "k"
	}

	return strconv.FormatFloat(math.Floor(n/1000000*100)/100, 'f', 2, 64) + "M"
}

// FormatPercent formats a fraction as a percentage (like 12.3%).
func FormatPercent(n float64) string {
	if math.IsNaN(n) {
		return "-"
	}

	if math.Round(n*1000)/1000 > 0 && n < 0.001 {
		return "< 0.1%"
	}

	return strconv.FormatFloat(math.Round(n*1000)/10, 'f', -1, 64) + "%"
}

// FormatSeconds formats a duration in seconds (like 1m 30s).
func FormatSeconds(seconds float64) string {
	if math.IsNaN(seconds) {
		return "-"
	}

	s := int(math.Trunc(seconds))

	if s <= 0 {
		return "0"
	}

	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}

	if s < 3600 {
		return fmt.Sprintf("%dm %ds", s/60, s%60)
	}

	return fmt.Sprintf("%dh %dm %ds", s/3600, (s%3600)/60, s%60)
}

// FormatGrowth formats a growth (like +12.3% or -4%).
func FormatGrowth(growth float64) string {
	if math.IsNaN(growth) || math.IsInf(growth, 0) {
		return ""
	}

	sign := "+"

	if growth < 0 {
		sign = "-"
	}

	return sign + FormatPercent(math.Abs(growth))
}

// Growth calculates the relative growth between the current and previous value (like the dashboard).
func Growth(current, previous float64) float64 {
	if current == 0 && previous == 0 {
		return 0
	} else if previous == 0 {
		return 1
	}

	return (current - previous) / previous
}

// CountryName returns the English name for an ISO country code.
func CountryName(code string) string {
	if code == "" {
		return Unknown
	}

	region, err := language.ParseRegion(strings.ToUpper(code))

	if err != nil {
		return strings.ToUpper(code)
	}

	if name := display.English.Regions().Name(region); name != "" {
		return name
	}

	return strings.ToUpper(code)
}

// LanguageName returns the English name for an ISO language code.
func LanguageName(code string) string {
	if code == "" {
		return Unknown
	}

	tag, err := language.Parse(code)

	if err != nil {
		return code
	}

	if name := display.English.Languages().Name(tag); name != "" {
		return name
	}

	return code
}

// ScreenClassName returns the label for a screen class.
func ScreenClassName(class string) string {
	switch class {
	case "XXL":
		return "XXL (Ultra Wide)"
	case "XL":
		return "XL (Desktop)"
	case "L":
		return "L (Laptop)"
	case "M":
		return "M (Tablet)"
	case "S":
		return "S (Small Tablet)"
	case "XS":
		return "XS (Phone)"
	case "":
		return Unknown
	}

	return class
}

// PlatformName returns the label for a platform.
func PlatformName(platform string) string {
	switch platform {
	case "desktop":
		return "Desktop"
	case "mobile":
		return "Mobile"
	}

	return Unknown
}

// FieldLabel returns the label for a filter field.
func FieldLabel(key string) string {
	switch {
	case strings.HasPrefix(key, "tag_"):
		return "Tag " + key[4:]
	case strings.HasPrefix(key, "meta_"):
		return "Metadata " + key[5:]
	case strings.HasPrefix(key, "session_events_"):
		return "Event Count " + strings.TrimPrefix(key, "session_events_")
	}

	for _, f := range FilterFields {
		if f.Key == key {
			return f.Label
		}
	}

	return key
}

// FilterField is a field that can be filtered on the dashboard.
type FilterField struct {
	Key   string
	Label string

	// Options is the dimension to load suggestions for (if any).
	Options string
}

// FilterFields are the fields that can be added to the filter manually.
var FilterFields = []FilterField{
	{Key: "path", Label: "Page", Options: "path"},
	{Key: "entry_path", Label: "Entry Page", Options: "entry_path"},
	{Key: "exit_path", Label: "Exit Page", Options: "exit_path"},
	{Key: "pattern", Label: "Page Pattern (Regex)"},
	{Key: "hostname", Label: "Hostname", Options: "hostname"},
	{Key: "referrer", Label: "Referrer", Options: "referrer"},
	{Key: "referrer_name", Label: "Referrer Name", Options: "referrer_name"},
	{Key: "channel", Label: "Channel", Options: "channel"},
	{Key: "utm_source", Label: "UTM Source", Options: "utm_source"},
	{Key: "utm_medium", Label: "UTM Medium", Options: "utm_medium"},
	{Key: "utm_campaign", Label: "UTM Campaign", Options: "utm_campaign"},
	{Key: "utm_content", Label: "UTM Content", Options: "utm_content"},
	{Key: "utm_term", Label: "UTM Term", Options: "utm_term"},
	{Key: "event", Label: "Event", Options: "event"},
	{Key: "event_meta_key", Label: "Event Metadata Key", Options: "event_meta_key"},
	{Key: "tag", Label: "Tag", Options: "tag_key"},
	{Key: "country", Label: "Country", Options: "country"},
	{Key: "region", Label: "Region", Options: "region"},
	{Key: "city", Label: "City", Options: "city"},
	{Key: "language", Label: "Language", Options: "language"},
	{Key: "os", Label: "Operating System", Options: "os"},
	{Key: "os_version", Label: "OS Version", Options: "os_version"},
	{Key: "browser", Label: "Browser", Options: "browser"},
	{Key: "browser_version", Label: "Browser Version", Options: "browser_version"},
	{Key: "platform", Label: "Platform"},
	{Key: "screen_class", Label: "Screen Class", Options: "screen_class"},
	{Key: "page_views", Label: "Session Page Views"},
	{Key: "duration", Label: "Session Duration (Seconds)"},
	{Key: "bounced", Label: "Bounced"},
	{Key: "time_on_page", Label: "Time on Page (Seconds)"},
}

// FieldValueLabel returns the label for a filter value (with the operator).
func FieldValueLabel(field Field) string {
	value := field.Value
	operator := "is"

	switch {
	case strings.HasPrefix(value, "!"):
		operator, value = "is not", value[1:]
	case strings.HasPrefix(value, "~"):
		operator, value = "contains", value[1:]
	case strings.HasPrefix(value, "^"):
		operator, value = "doesn't contain", value[1:]
	case strings.HasPrefix(value, ">="):
		operator, value = "≥", value[2:]
	case strings.HasPrefix(value, "<="):
		operator, value = "≤", value[2:]
	case strings.HasPrefix(value, ">"):
		operator, value = ">", value[1:]
	case strings.HasPrefix(value, "<"):
		operator, value = "<", value[1:]
	}

	if field.Key == "pattern" {
		operator = strings.Replace(operator, "is", "matches", 1)
	}

	if field.Label != "" {
		value = field.Label
	} else if strings.EqualFold(value, "null") || value == "" {
		value = Unknown
	} else {
		switch field.Key {
		case "country":
			value = CountryName(value)
		case "language":
			value = LanguageName(value)
		case "platform":
			value = PlatformName(value)
		case "screen_class":
			value = ScreenClassName(value)
		}
	}

	return fmt.Sprintf("%s %s %s", FieldLabel(field.Key), operator, value)
}
