package mermaid

import (
	"strings"
	"time"

	"github.com/jacoelho/lines/diagram/gantt"
	"github.com/jacoelho/lines/internal/limit"
)

// moment is a time that can depend on other tasks.
type moment struct {
	at    time.Time
	state momentState
}

type momentState int

const (
	unknownMoment momentState = iota
	openMoment                // it is being worked out, so what depends on it here leads back to itself
	knownMoment
)

const (
	dayLength  = 24 * time.Hour
	mostWalked = 1_000_000 // days of all tasks together that are looked up among the excluded ones
)

// days are days of the week and of the calendar.
type days struct {
	weekdays [7]bool
	dates    map[int64]bool // by the day since 1970
}

func dayOf(t time.Time) int64 {
	day := t.Unix() / 86400
	if t.Unix()%86400 < 0 {
		day--
	}
	return day
}

func (d days) has(t time.Time) bool { return d.weekdays[t.Weekday()] || d.dates[dayOf(t)] }

type scheduler struct {
	*ganttReader
	dates            dateLayout
	excluded, worked days
	walked           int
}

func (s *scheduler) closed(t time.Time) bool { return s.excluded.has(t) && !s.worked.has(t) }

// schedule works out the times of all tasks and puts them into the chart, with the excluded days between them.
func (r *ganttReader) schedule() error {
	s := scheduler{ganttReader: r}
	var err error
	var unknown int
	if s.dates, unknown = newDateLayout(r.dateFormat.text); unknown >= 0 {
		return r.doc.src.fail(Unsupported, r.dateFormat.at+offset(unknown), r.dateFormat.text[unknown:])
	}
	if s.excluded, err = s.readDays(r.excludes); err != nil {
		return err
	}
	if s.worked, err = s.readDays(r.includes); err != nil {
		return err
	}
	var from, to time.Time
	for i := range r.tasks {
		if _, err := s.endOf(i, r.tasks[i].until); err != nil {
			return err
		}
		t := &r.tasks[i]
		if i == 0 || t.Span.Start.Before(from) {
			from = t.Span.Start
		}
		if i == 0 || t.Span.End.After(to) {
			to = t.Span.End
		}
		section := &r.chart.Sections[t.section]
		section.Tasks = append(section.Tasks, t.Task)
	}
	return s.shade(from, to)
}

var isoDate, _ = newDateLayout("YYYY-MM-DD")

func (s *scheduler) readDays(words []passage) (days, error) {
	d := days{dates: map[int64]bool{}}
	for _, w := range words {
		if strings.EqualFold(w.text, "weekends") {
			d.weekdays[s.weekend], d.weekdays[(s.weekend+1)%7] = true, true
			continue
		}
		if day := weekdayNamed(w.text); day >= 0 {
			d.weekdays[day] = true
			continue
		}
		date, ok := s.dates.read(w.text)
		if !ok {
			date, ok = isoDate.read(w.text)
		}
		if !ok {
			return days{}, w.refuse(s.doc.src, Syntax)
		}
		d.dates[dayOf(date)] = true
	}
	return d, nil
}

// shade adds the excluded days to the chart, those that follow each other as one span.
func (s *scheduler) shade(from, to time.Time) error {
	if len(s.excludes) == 0 {
		return nil
	}
	spans := &s.chart.Excluded
	for day := from.Truncate(dayLength); day.Before(to); day = day.Add(dayLength) {
		if !s.closed(day) {
			continue
		}
		next := gantt.Span{Start: day, End: day.Add(dayLength)}
		if n := len(*spans); n > 0 && (*spans)[n-1].End.Equal(day) {
			next.Start = (*spans)[n-1].Start
			*spans = (*spans)[:n-1]
		}
		if !next.Usable() {
			break
		}
		*spans = append(*spans, next)
		if err := limit.Elements(len(s.chart.Sections) + len(s.tasks) + len(*spans)); err != nil {
			return err
		}
	}
	return nil
}

// startOf returns when a task starts. The passage is where another task asks for it.
func (s *scheduler) startOf(i int, by passage) (time.Time, error) {
	t := &s.tasks[i]
	switch t.start.state {
	case knownMoment:
		return t.start.at, nil
	case openMoment:
		return time.Time{}, by.refuse(s.doc.src, Syntax)
	}
	t.start.state = openMoment
	start, err := s.start(i)
	if err != nil {
		return time.Time{}, err
	}
	if !(gantt.Span{Start: start, End: start}).Usable() {
		return time.Time{}, t.from.refuse(s.doc.src, Unsupported)
	}
	t.start = moment{start, knownMoment}
	return start, nil
}

func (s *scheduler) start(i int) (time.Time, error) {
	t := &s.tasks[i]
	if t.from.text == "" {
		return s.endOf(i-1, t.until)
	}
	if ids := t.from.references("after"); ids != nil {
		return s.pick(ids, s.endOf, time.Time.After)
	}
	date, ok := s.dates.read(t.from.text)
	if !ok {
		return time.Time{}, t.from.refuse(s.doc.src, Syntax)
	}
	return date, nil
}

// endOf returns when a task ends and the next one can start. That is after the end of its bar when excluded days follow.
func (s *scheduler) endOf(i int, by passage) (time.Time, error) {
	t := &s.tasks[i]
	switch t.end.state {
	case knownMoment:
		return t.end.at, nil
	case openMoment:
		return time.Time{}, by.refuse(s.doc.src, Syntax)
	}
	t.end.state = openMoment
	start, err := s.startOf(i, by)
	if err != nil {
		return time.Time{}, err
	}
	drawn, end, err := s.end(t, start)
	if err != nil {
		return time.Time{}, err
	}
	if end.Before(start) {
		return time.Time{}, t.until.refuse(s.doc.src, Syntax)
	}
	t.Span = gantt.Span{Start: start, End: drawn}
	if !(gantt.Span{Start: start, End: end}).Usable() {
		return time.Time{}, t.until.refuse(s.doc.src, Unsupported)
	}
	t.end = moment{end, knownMoment}
	return end, nil
}

func (s *scheduler) end(t *ganttTask, start time.Time) (drawn, end time.Time, err error) {
	if ids := t.until.references("until"); ids != nil {
		end, err = s.pick(ids, s.startOf, time.Time.Before)
		return end, end, err
	}
	if date, ok := s.dates.read(t.until.text); ok {
		if s.inclusive {
			date = date.Add(dayLength)
		}
		return date, date, nil
	}
	duration := durationText.FindStringSubmatch(t.until.text)
	if duration == nil {
		return end, end, t.until.refuse(s.doc.src, Syntax)
	}
	end, usable := after(start, duration)
	if !usable {
		return end, end, t.until.refuse(s.doc.src, Unsupported)
	}
	return s.stretch(t, start, end)
}

// stretch moves an end by one day for each excluded day after the start. The bar ends before the excluded days that the
// end would come after without work between them.
func (s *scheduler) stretch(t *ganttTask, start, end time.Time) (drawn, moved time.Time, err error) {
	drawn = end
	if len(s.excludes) == 0 {
		return drawn, end, nil
	}
	closed := false
	for day := start.Add(dayLength); !day.After(end); day = day.Add(dayLength) {
		if s.walked++; s.walked > mostWalked {
			return drawn, end, t.until.refuse(s.doc.src, Unsupported)
		}
		if !closed {
			drawn = end
		}
		if closed = s.closed(day); closed {
			end = end.Add(dayLength)
		}
	}
	return drawn, end, nil
}

// references returns the IDs after a keyword, and nil without the keyword or without an ID.
func (p passage) references(keyword string) []passage {
	words := p.words()
	if len(words) < 2 || words[0].text != keyword {
		return nil
	}
	return words[1:]
}

// pick returns the time of the tasks with the IDs that comes first in an order.
func (s *scheduler) pick(ids []passage, of func(int, passage) (time.Time, error), first func(a, b time.Time) bool) (time.Time, error) {
	var picked time.Time
	for n, id := range ids {
		if err := s.doc.edges.add(); err != nil {
			return picked, err
		}
		i, known := s.byID[id.text]
		if !known {
			return picked, id.refuse(s.doc.src, Syntax)
		}
		at, err := of(i, id)
		if err != nil {
			return picked, err
		}
		if n == 0 || first(at, picked) {
			picked = at
		}
	}
	return picked, nil
}
