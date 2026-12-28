package gantt

import (
	"strconv"
	"strings"
	"time"
)

const (
	milliseconds = 1000 // in a second
	dayLength    = 24 * 60 * 60 * milliseconds
	mostFormat   = 100 // bytes
)

// lengths holds the milliseconds of the units that always have the same length.
var lengths = map[Unit]int64{
	Millisecond: 1, Second: milliseconds, Minute: 60 * milliseconds, Hour: 60 * 60 * milliseconds, Day: dayLength, Week: 7 * dayLength,
}

func timeOf(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

// dates returns the times on an interval from one time to another in milliseconds, and stops after one more than most.
func (a Axis) dates(every Interval, from, to int64, most int) []int64 {
	var found []int64
	if every.Unit == Month || every.Unit == Year {
		const allMonths = 10000 * 12
		months := min(every.Count, allMonths)
		if every.Unit == Year {
			months = min(months*12, allMonths)
		}
		start := timeOf(from)
		for month := start.Year() * 12 / months * months; len(found) <= most; month += months {
			at := time.Date(0, time.Month(month+1), 1, 0, 0, 0, 0, time.UTC).UnixMilli()
			if at > to {
				break
			}
			if at >= from {
				found = append(found, at)
			}
		}
		return found
	}
	length := lengths[every.Unit]
	step := length * min(int64(every.Count), latest.UnixMilli()/length+1)
	at := ceil(from, step)
	switch every.Unit {
	case Day:
		at = ceil(from, dayLength)
	case Week:
		at = ceil(from, dayLength)
		at += int64(a.WeekStart-timeOf(at).Weekday()+7) % 7 * dayLength
	}
	for ; at <= to && len(found) <= most; at += step {
		found = append(found, at)
	}
	return found
}

// ceil returns the first multiple of a step that is not before a time.
func ceil(at, step int64) int64 {
	n := at / step
	if n*step < at {
		n++
	}
	return n * step
}

// usual are the intervals to choose from.
var usual = []Interval{
	{1, Millisecond}, {10, Millisecond}, {100, Millisecond},
	{1, Second}, {5, Second}, {15, Second}, {30, Second},
	{1, Minute}, {5, Minute}, {15, Minute}, {30, Minute},
	{1, Hour}, {3, Hour}, {6, Hour}, {12, Hour},
	{1, Day}, {2, Day}, {1, Week}, {2, Week}, {1, Month}, {3, Month},
	{1, Year}, {2, Year}, {5, Year}, {10, Year}, {20, Year}, {50, Year}, {100, Year}, {200, Year}, {500, Year}, {1000, Year}, {2000, Year}, {5000, Year},
}

// formatFor returns the format of the axis, and without one a format that tells dates on an interval apart.
func (a Axis) formatFor(every Interval, from, to int64) string {
	if a.Format != "" {
		return a.Format
	}
	const date = "%Y-%m-%d"
	clock := "%H:%M"
	switch every.Unit {
	case Day, Week, Month, Year:
		return date
	case Second:
		clock = "%H:%M:%S"
	case Millisecond:
		clock = "%H:%M:%S.%L"
	}
	if stamp("%x", timeOf(from)) == stamp("%x", timeOf(to)) {
		return clock
	}
	return date + " " + clock
}

// BadFormat returns the index of the first part of a format that an axis cannot have: a verb that is not known, or what
// is beyond the longest format, which has 100 bytes.
func BadFormat(format string) (index int, found bool) {
	for i := 0; i < min(len(format), mostFormat); i++ {
		if format[i] != '%' {
			continue
		}
		if _, length := verb(format[i:], time.Time{}); length > 0 {
			i += length - 1
			continue
		}
		return i, true
	}
	return mostFormat, len(format) > mostFormat
}

func stamp(format string, t time.Time) string {
	var b strings.Builder
	for format != "" {
		text, length := verb(format, t)
		if length == 0 {
			text, length = format[:1], 1
		}
		b.WriteString(text)
		format = format[length:]
	}
	return b.String()
}

// layouts holds the verbs that Go can write.
var layouts = map[byte]string{
	'a': "Mon", 'A': "Monday", 'b': "Jan", 'B': "January", 'c': "Mon Jan _2 15:04:05 2006", 'p': "PM",
	'x': "01/02/2006", 'X': "15:04:05", 'Z': "-0700",
}

// verb returns the text for the verb at the start of a format and the length of the verb, which is 0 without a known one.
// A sign after the % changes how a number is filled up: with nothing, spaces or zeros.
func verb(format string, t time.Time) (text string, length int) {
	if len(format) < 2 || format[0] != '%' {
		return "", 0
	}
	fill, signed := map[byte]string{'-': "", '_': " ", '0': "0"}[format[1]]
	length = 2
	if signed {
		length = 3
	}
	if len(format) < length {
		return "", 0
	}
	letter := format[length-1]
	if layout, ok := layouts[letter]; ok {
		return t.Format(layout), length
	}
	if !signed {
		fill = "0"
		if letter == 'e' {
			fill = " "
		}
	}
	text = formatVerb(letter, fill, t)
	if text == "" {
		return "", 0
	}
	return text, length
}

func formatVerb(letter byte, fill string, t time.Time) string {
	var text string
	number := func(value, width int) string {
		written := strconv.Itoa(value)
		return strings.Repeat(fill, max(0, width-len(written))) + written
	}
	weekday := int(t.Weekday())
	isoYear, isoWeek := t.ISOWeek()
	switch letter {
	case 'd', 'e':
		text = number(t.Day(), 2)
	case 'f':
		text = number(t.Nanosecond()/1000, 6)
	case 'g':
		text = number(isoYear%100, 2)
	case 'G':
		text = number(isoYear, 4)
	case 'H':
		text = number(t.Hour(), 2)
	case 'I':
		text = number((t.Hour()+11)%12+1, 2)
	case 'j':
		text = number(t.YearDay(), 3)
	case 'L':
		text = number(t.Nanosecond()/int(time.Millisecond), 3)
	case 'm':
		text = number(int(t.Month()), 2)
	case 'M':
		text = number(t.Minute(), 2)
	case 'q':
		text = strconv.Itoa((int(t.Month()) + 2) / 3)
	case 'Q':
		text = strconv.FormatInt(t.UnixMilli(), 10)
	case 's':
		text = strconv.FormatInt(t.Unix(), 10)
	case 'S':
		text = number(t.Second(), 2)
	case 'u':
		text = strconv.Itoa((weekday+6)%7 + 1)
	case 'U':
		text = number((t.YearDay()+6-weekday)/7, 2)
	case 'V':
		text = number(isoWeek, 2)
	case 'w':
		text = strconv.Itoa(weekday)
	case 'W':
		text = number((t.YearDay()+6-(weekday+6)%7)/7, 2)
	case 'y':
		text = number(t.Year()%100, 2)
	case 'Y':
		text = number(t.Year(), 4)
	case '%':
		text = "%"
	}
	return text
}
