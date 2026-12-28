package mermaid

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// dateLayout reads dates that are written in a format of Mermaid. Fields that the format leaves out are those of the
// start of 1970.
type dateLayout struct {
	pattern *regexp.Regexp
	fields  []string // of the groups of the pattern
}

const longestDateFormat = 100

var dateField = regexp.MustCompile(`^(?:\[[^\]]*\]|YYYY|YY|Q|Do|D{1,4}|M{1,4}|HH?|hh?|[aA]|mm?|ss?|S{1,3}|ZZ?|[xX])`)

var datePatterns = map[string]string{
	"YYYY": `(\d{4})`, "YY": `(\d\d)`, "Q": `([1-4])`,
	"M": `(\d\d?)`, "MM": `(\d\d)`, "MMM": `([A-Za-z]{3})`, "MMMM": `([A-Za-z]+)`,
	"D": `(\d\d?)`, "DD": `(\d\d)`, "Do": `(\d\d?)(?:st|nd|rd|th)`, "DDD": `(\d{1,3})`, "DDDD": `(\d{3})`,
	"H": `(\d\d?)`, "HH": `(\d\d)`, "h": `(\d\d?)`, "hh": `(\d\d)`, "a": `([AaPp][Mm])`, "A": `([AaPp][Mm])`,
	"m": `(\d\d?)`, "mm": `(\d\d)`, "s": `(\d\d?)`, "ss": `(\d\d)`,
	"S": `(\d)`, "SS": `(\d\d)`, "SSS": `(\d{3})`, "Z": `(Z|[+-]\d\d:?\d\d)`, "ZZ": `(Z|[+-]\d\d:?\d\d)`,
	"X": `(-?\d{1,12}(?:\.\d{1,3})?)`, "x": `(-?\d{1,15})`,
}

// newDateLayout returns the index of the first part of the format that it does not know, and -1 when it knows all.
func newDateLayout(format string) (l dateLayout, unknown int) {
	if len(format) > longestDateFormat {
		return l, longestDateFormat
	}
	var pattern strings.Builder
	for i := 0; i < len(format); {
		field := dateField.FindString(format[i:])
		part, known := datePatterns[field]
		switch c := format[i]; {
		case known:
			pattern.WriteString(part)
			l.fields = append(l.fields, field)
		case field != "":
			pattern.WriteString(regexp.QuoteMeta(field[1 : len(field)-1]))
		case c != 'T' && (c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'):
			return l, i
		default:
			field = format[i : i+1]
			pattern.WriteString(regexp.QuoteMeta(field))
		}
		i += len(field)
	}
	var err error
	if l.pattern, err = regexp.Compile("^(?:" + pattern.String() + ")$"); err != nil {
		return l, 0
	}
	return l, -1
}

// read reads a date as UTC, and refuses one that is not in the calendar.
func (l dateLayout) read(text string) (at time.Time, ok bool) {
	found := l.pattern.FindStringSubmatch(text)
	if found == nil {
		return at, false
	}
	d := calendarDate{year: 1970, month: 1, day: 1}
	for i, field := range l.fields {
		written := found[i+1]
		n := digits(written)
		switch field {
		case "YYYY":
			d.year = n
		case "YY":
			d.year = expandYear(n)
		case "Q":
			d.month = 3*n - 2
		case "M", "MM":
			d.month = n
		case "MMM", "MMMM":
			if d.month = monthNamed(written, field == "MMM"); d.month == 0 {
				return at, false
			}
		case "D", "DD", "Do":
			d.day = n
		case "DDD", "DDDD":
			if d.dayOfYear = n; n == 0 {
				return at, false
			}
		case "H", "HH":
			d.hour = n
		case "h", "hh":
			if d.hour = n; n < 1 || n > 12 {
				return at, false
			}
		case "a", "A":
			d.half = strings.ToLower(written)
		case "m", "mm":
			d.minute = n
		case "s", "ss":
			d.second = n
		case "S", "SS", "SSS":
			d.fraction = digits((written + "00")[:3])
		case "Z", "ZZ":
			if d.offset = n/100*60 + n%100; written[0] == '-' {
				d.offset = -d.offset
			}
		case "X":
			seconds, err := strconv.ParseFloat(written, 64)
			return time.UnixMilli(int64(math.Round(seconds * 1000))).UTC(), err == nil
		case "x":
			ms, err := strconv.ParseInt(written, 10, 64)
			return time.UnixMilli(ms).UTC(), err == nil
		}
	}
	return d.utc()
}

type calendarDate struct {
	year, month, day, dayOfYear            int
	hour, minute, second, fraction, offset int
	half                                   string
}

func (d calendarDate) utc() (at time.Time, ok bool) {
	if d.half != "" && d.hour > 12 || d.hour > 23 || d.minute > 59 || d.second > 59 {
		return at, false
	}
	hour, month, day := d.hour, d.month, d.day
	switch {
	case d.half == "am" && hour == 12:
		hour = 0
	case d.half == "pm" && hour < 12:
		hour += 12
	}
	if d.dayOfYear > 0 {
		month, day = 1, d.dayOfYear
	}
	at = time.Date(d.year, time.Month(month), day, hour, d.minute, d.second, d.fraction*int(time.Millisecond), time.UTC)
	if at.Year() != d.year || d.dayOfYear == 0 && (int(at.Month()) != d.month || at.Day() != d.day) {
		return at, false
	}
	return at.Add(-time.Duration(d.offset) * time.Minute), true
}

func expandYear(n int) int {
	if n <= 68 {
		return 2000 + n
	}
	return 1900 + n
}

// digits reads the digits in a text as one number.
func digits(text string) int {
	n := 0
	for _, r := range text {
		if r >= '0' && r <= '9' {
			n = 10*n + int(r-'0')
		}
	}
	return n
}

func monthNamed(name string, short bool) int {
	for m := time.January; m <= time.December; m++ {
		full := m.String()
		if short {
			full = full[:3]
		}
		if strings.EqualFold(name, full) {
			return int(m)
		}
	}
	return 0
}

var durationText = regexp.MustCompile(`^(\d+(?:\.\d+)?)(ms|[smhdwMy])$`)

var durationUnits = map[string]time.Duration{
	"ms": time.Millisecond, "s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour, "w": 7 * 24 * time.Hour,
}

const mostMonths = 10_000 * 12

// after returns the time that a duration after another one leads to. A month or a year follows the calendar and keeps
// the day of the month where it can. It is not usable when it has a part of a month or leads too far.
func after(start time.Time, duration []string) (end time.Time, usable bool) {
	n, err := strconv.ParseFloat(duration[1], 64)
	if err != nil {
		return end, false
	}
	unit, fixed := durationUnits[duration[2]]
	if fixed {
		ms := math.Round(n * float64(unit/time.Millisecond))
		if ms > mostMonths*31*24*3_600_000 {
			return end, false
		}
		return time.UnixMilli(start.UnixMilli() + int64(ms)).UTC(), true
	}
	if duration[2] == "y" {
		n *= 12
	}
	if n > mostMonths || n != math.Trunc(n) {
		return end, false
	}
	year, month, day := start.Date()
	month += time.Month(int(n))
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	hour, minute, second := start.Clock()
	return time.Date(year, month, min(day, lastDay), hour, minute, second, start.Nanosecond(), time.UTC), true
}
