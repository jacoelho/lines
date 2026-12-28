// Package gantt describes Gantt charts: tasks as bars over a time axis.
package gantt

import (
	"cmp"
	"context"
	"time"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a Gantt chart. It has a row for each task, with its name on or beside its bar where space permits. Times are shown
// in UTC, to the millisecond.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Sections   []Section
	Excluded   []Span // days without work, which are shaded; a terminal leaves them out when it cannot show them apart
	Axis       Axis
	Compact    bool      // tasks of a section share a row where their bars and names have room, with each name above its bar
	Now        time.Time // where a line marks the present; there is none for the zero value and outside the time of the tasks
}

// Section is a group of tasks.
type Section struct {
	Name  string // empty for tasks outside a named section
	Tasks []Task
}

// Task is a piece of work, or a point in time.
type Task struct {
	ID       string // the zero value takes the name, with #2 and so on for the next tasks of that name
	Name     string
	Span     Span
	Kind     Kind
	Progress Progress
	Critical bool
}

// Span is the time from Start up to End, which is not before Start. Both are in the years 0 to 9999.
type Span struct{ Start, End time.Time }

// Kind says what a task is.
type Kind int

// The kinds of task.
const (
	Work      Kind = iota
	Milestone      // one sign in the middle of the span
	Marker         // a line at the start of the span through all rows, without a row and without progress
)

// Progress says how far a task is.
type Progress int

// The stages of progress.
const (
	Planned Progress = iota
	Active
	Done
)

// Axis sets the dates along the chart.
type Axis struct {
	// Format writes a date with the verbs of strftime, such as %Y-%m-%d. The zero value fits the distance between dates.
	Format    string
	Every     Interval // the zero value is a distance at which the dates have room
	WeekStart time.Weekday
	Top       bool // dates also above the chart
}

// Interval is the distance between two dates of an axis. Dates that have no room are left out.
type Interval struct {
	Count int // at least 1
	Unit  Unit
}

// Unit is a unit of time.
type Unit int

// The units.
const (
	Millisecond Unit = iota
	Second
	Minute
	Hour
	Day
	Week
	Month
	Year
)

var (
	earliest = time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
	latest   = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
)

// Usable reports whether a chart can have the span.
func (s Span) Usable() bool {
	return !s.Start.Before(earliest) && !s.End.Before(s.Start) && s.End.Before(latest)
}

// Arrange places the chart for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := d.validate(); err != nil {
		return diagram.Scene{}, err
	}
	s, err := d.chart(ctx, m)
	if err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) validate() error {
	invalid := func(id, reason string) error { return &diagram.InvalidError{ID: id, Reason: reason} }
	total := len(d.Sections) + len(d.Excluded)
	for _, s := range d.Sections {
		total += len(s.Tasks)
	}
	if err := limit.Elements(total); err != nil {
		return err
	}
	if err := validate.Known(d.Axis.WeekStart, "", time.Sunday, time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday); err != nil {
		return err
	}
	if err := validate.Known(d.Axis.Every.Unit, "", Millisecond, Second, Minute, Hour, Day, Week, Month, Year); err != nil {
		return err
	}
	if every := d.Axis.Every; every != (Interval{}) && every.Count < 1 {
		return invalid("", "the interval of the axis is not at least 1")
	}
	if _, bad := BadFormat(d.Axis.Format); bad {
		return invalid("", "the format of the axis has an unknown verb or is too long")
	}
	const badSpan = "the span does not lead from a time in the years 0 to 9999 to one that is not before it"
	tasks, known := 0, map[string]bool{}
	for _, s := range d.Sections {
		tasks += len(s.Tasks)
		for _, t := range s.Tasks {
			id := cmp.Or(t.ID, t.Name)
			if t.Name == "" {
				return invalid(id, "a task has no name")
			}
			if t.ID != "" && known[t.ID] {
				return invalid(id, "ID is used for two tasks")
			}
			known[t.ID] = true
			if err := validate.Known(t.Kind, id, Work, Milestone, Marker); err != nil {
				return err
			}
			if err := validate.Known(t.Progress, id, Planned, Active, Done); err != nil {
				return err
			}
			if !t.Span.Usable() {
				return invalid(id, badSpan)
			}
		}
	}
	if tasks == 0 {
		return invalid("", "a Gantt chart needs a task")
	}
	for _, e := range d.Excluded {
		if !e.Usable() {
			return invalid("", "excluded days: "+badSpan)
		}
	}
	return nil
}
