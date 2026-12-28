package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/gantt"
	"github.com/jacoelho/lines/internal/limit"
)

const ganttSection = "config.gantt."

var (
	compactModes = map[string]bool{"compact": true, "": false}
	// Mermaid reads the mode in both places.
	compactChart  = choice[bool]{name: "displayMode", values: compactModes}
	compactGantt  = choice[bool]{name: ganttSection + "displayMode", values: compactModes}
	ganttTopAxis  = choice[bool]{name: ganttSection + "topAxis", values: map[string]bool{"true": true, "false": false}}
	ganttSettings = []string{"axisFormat", "tickInterval", "weekday"} // statements that are settings as well
)

var ganttGrammar = grammar{
	read: readGantt, section: "gantt",
	looks: []string{
		"titleTopMargin", "barHeight", "barGap", "topPadding", "rightPadding", "leftPadding", "gridLineStartPadding", "sectionFontSize", "numberSectionStyles",
	},
	accepts: func(s setting) bool {
		name, scoped := strings.CutPrefix(s.name(), ganttSection)
		return compactChart.accepts(s) || compactGantt.accepts(s) || ganttTopAxis.accepts(s) || scoped && slices.Contains(ganttSettings, name)
	},
	colors: []themeVariable{
		{"taskBkgColor", series(0)}, {"activeTaskBkgColor", series(3)}, {"critBkgColor", series(7)}, {"doneTaskBkgColor", series(8)},
	},
}

const weekdayNames = "(sunday|monday|tuesday|wednesday|thursday|friday|saturday)"

var (
	ganttText    = regexp.MustCompile(`(?i)^(title|section)\s+`)
	ganttValue   = regexp.MustCompile(`(?i)^(dateFormat|axisFormat|tickInterval|includes|excludes|todayMarker)\s+`)
	ganttWeekday = regexp.MustCompile(`(?i)^(weekday)\s+` + weekdayNames + `\b`)
	ganttWeekend = regexp.MustCompile(`(?i)^weekend\s+(friday|saturday)\b`)
	ganttSwitch  = regexp.MustCompile(`(?i)^(inclusiveEndDates|topAxis)\b`)
	ganttClick   = regexp.MustCompile(`(?i)^click\s`)
	ganttDate    = regexp.MustCompile(`^\d{4}-\d\d-\d\d\b`)
	ganttWord    = regexp.MustCompile(`[^\s,]+`)
	ganttTick    = regexp.MustCompile(`^([1-9]\d*)(millisecond|second|minute|hour|day|week|month|year|decade)$`)
)

var tickUnits = map[string]gantt.Interval{
	"millisecond": {Count: 1, Unit: gantt.Millisecond}, "second": {Count: 1, Unit: gantt.Second}, "minute": {Count: 1, Unit: gantt.Minute},
	"hour": {Count: 1, Unit: gantt.Hour}, "day": {Count: 1, Unit: gantt.Day}, "week": {Count: 1, Unit: gantt.Week},
	"month": {Count: 1, Unit: gantt.Month}, "year": {Count: 1, Unit: gantt.Year}, "decade": {Count: 10, Unit: gantt.Year},
}

// passage is a part of the text with its place, for an error.
type passage struct {
	text string
	at   offset
}

func (p passage) refuse(src source, r Reason) error { return src.fail(r, p.at, p.text) }

// words returns what stands between the blanks and commas of a passage.
func (p passage) words() []passage {
	var found []passage
	for _, ends := range ganttWord.FindAllStringIndex(p.text, -1) {
		found = append(found, passage{p.text[ends[0]:ends[1]], p.at + offset(ends[0])})
	}
	return found
}

type ganttReader struct {
	doc                document
	chart              gantt.Diagram
	title              string
	dateFormat         passage
	excludes, includes []passage
	weekend            time.Weekday // its first day
	inclusive          bool         // a written end includes its day
	tasks              []ganttTask
	byID               map[string]int
}

func readGantt(doc document) (diagram.Diagram, error) {
	r := ganttReader{doc: doc, dateFormat: passage{text: "YYYY-MM-DD"}, weekend: time.Saturday, byID: map[string]int{}}
	r.chart.Compact = compactChart.lastOf(doc.settings) || compactGantt.lastOf(doc.settings)
	r.chart.Axis.Top = ganttTopAxis.lastOf(doc.settings)
	for _, s := range doc.settings {
		name, scoped := strings.CutPrefix(s.name(), ganttSection)
		if !scoped || !slices.Contains(ganttSettings, name) {
			continue
		}
		if err := r.set(strings.ToLower(name), passage{s.value, s.valueAt}); err != nil {
			return nil, err
		}
	}
	header := doc.afterKind
	header.skipSpace()
	header.take(";")
	header.skipSpace()
	header.start = header.at
	for line := &header; line != nil; line = r.doc.next() {
		if err := r.readLine(line); err != nil {
			return nil, err
		}
	}
	if len(r.tasks) == 0 {
		return nil, doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	if err := r.schedule(); err != nil {
		return nil, err
	}
	r.chart.Title, r.chart.Accessible = cmp.Or(r.title, doc.title), r.doc.accessible
	return r.chart, nil
}

// readLine reads statements up to the end of the line. A semicolon after a value or after the data of a task ends the
// statement, and one in a title or a name is text.
func (r *ganttReader) readLine(c *cursor) error {
	for !c.done() {
		if found, err := r.doc.readAccessible(c); found || err != nil {
			return err
		}
		if err := r.read(c); err != nil {
			return err
		}
		c.skipSpace()
		if !c.done() && !c.take(";") {
			return c.unexpected()
		}
		c.skipSpace()
		c.start = c.at
	}
	return nil
}

func (r *ganttReader) read(c *cursor) error {
	if m := c.takeMatch(ganttText); m != nil {
		text := label(c.rest())
		c.at = c.end
		if strings.EqualFold(m[1], "title") {
			r.title = text
			return nil
		}
		r.chart.Sections = append(r.chart.Sections, gantt.Section{Name: text})
		return limit.Elements(len(r.chart.Sections) + len(r.tasks))
	}
	if m := c.takeMatch(ganttValue); m != nil {
		word, stops := strings.ToLower(m[1]), "#;"
		if word == "todaymarker" {
			stops = ";"
		}
		value := c.takePassage(stops)
		if value.text == "" {
			return c.unexpected()
		}
		return r.set(word, value)
	}
	if m := c.takeMatch(ganttWeekday); m != nil {
		return r.set("weekday", passage{text: m[2]})
	}
	if m := c.takeMatch(ganttWeekend); m != nil {
		r.weekend = weekdayNamed(m[1])
		return nil
	}
	if m := c.takeMatch(ganttSwitch); m != nil {
		if strings.EqualFold(m[1], "topAxis") {
			r.chart.Axis.Top = true
		} else {
			r.inclusive = true
		}
		return nil
	}
	if ganttClick.MatchString(c.rest()) {
		return c.unsupported()
	}
	if ganttDate.MatchString(c.rest()) {
		return c.unexpected()
	}
	return r.readTask(c)
}

func (c *cursor) takePassage(stops string) passage {
	at := c.at
	text := c.takeWhile(func(r rune) bool { return !strings.ContainsRune(stops, r) })
	return passage{strings.TrimSpace(text), at}
}

// set takes the value of a statement, or that of the setting with its name.
func (r *ganttReader) set(word string, value passage) error {
	switch word {
	case "dateformat":
		r.dateFormat = value
	case "axisformat":
		if at, bad := gantt.BadFormat(value.text); bad {
			return r.doc.src.fail(Unsupported, value.at+offset(at), value.text[at:])
		}
		r.chart.Axis.Format = value.text
	case "tickinterval":
		m := ganttTick.FindStringSubmatch(value.text)
		if m == nil {
			return value.refuse(r.doc.src, Syntax)
		}
		count, err := strconv.Atoi(m[1])
		if err != nil || count > 1_000_000_000 {
			return value.refuse(r.doc.src, Unsupported)
		}
		unit := tickUnits[m[2]]
		r.chart.Axis.Every = gantt.Interval{Count: count * unit.Count, Unit: unit.Unit}
	case "weekday":
		day := weekdayNamed(value.text)
		if day < 0 {
			return value.refuse(r.doc.src, Syntax)
		}
		r.chart.Axis.WeekStart = day
	case "excludes":
		r.excludes = append(r.excludes, value.words()...)
	case "includes":
		r.includes = append(r.includes, value.words()...)
	}
	return nil
}

// weekdayNamed returns -1 for a name of no day.
func weekdayNamed(name string) time.Weekday {
	for day := time.Sunday; day <= time.Saturday; day++ {
		if strings.EqualFold(name, day.String()) {
			return day
		}
	}
	return -1
}

// ganttTask is a task as it is written. Its times are known after those of the tasks that it refers to.
type ganttTask struct {
	gantt.Task
	section    int
	from       passage // empty to start where the task before it ends
	until      passage
	start, end moment
}

// readTask reads a name and, after a colon, tags, an ID, a start and an end. Only the end is always there.
func (r *ganttReader) readTask(c *cursor) error {
	name, found := c.takeUntil(":")
	var t ganttTask
	t.Name = label(name)
	if !found || t.Name == "" {
		c.at = c.start
		return c.unexpected()
	}
	data := c.takePassage("#;")
	var parts []passage
	at := data.at
	for part := range strings.SplitSeq(string(r.doc.src[data.at:c.at]), ",") {
		text := strings.TrimLeft(part, " \t")
		p := passage{strings.TrimSpace(text), at + offset(len(part)-len(text))}
		at += offset(len(part) + 1)
		if len(parts) == 0 && t.tag(p.text) {
			continue
		}
		if p.text == "" {
			return r.doc.src.fail(Syntax, p.at, c.statement())
		}
		parts = append(parts, p)
	}
	switch len(parts) {
	case 0:
		return r.doc.src.fail(Syntax, data.at, c.statement())
	case 1:
		t.until = parts[0]
	case 2:
		t.from, t.until = parts[0], parts[1]
	case 3:
		t.ID, t.from, t.until = parts[0].text, parts[1], parts[2]
		if _, twice := r.byID[t.ID]; twice {
			return parts[0].refuse(r.doc.src, Syntax)
		}
		r.byID[t.ID] = len(r.tasks)
	default:
		return parts[3].refuse(r.doc.src, Syntax)
	}
	if t.from.text == "" && len(r.tasks) == 0 {
		return t.until.refuse(r.doc.src, Syntax)
	}
	if len(r.chart.Sections) == 0 {
		r.chart.Sections = []gantt.Section{{}}
	}
	t.section = len(r.chart.Sections) - 1
	r.tasks = append(r.tasks, t)
	return limit.Elements(len(r.chart.Sections) + len(r.tasks))
}

// tag takes a tag, and reports whether the text is one.
func (t *ganttTask) tag(text string) bool {
	switch text {
	case "active":
		t.Progress = max(t.Progress, gantt.Active)
	case "done":
		t.Progress = gantt.Done
	case "crit":
		t.Critical = true
	case "milestone":
		t.Kind = max(t.Kind, gantt.Milestone)
	case "vert":
		t.Kind = gantt.Marker
	default:
		return false
	}
	return true
}
