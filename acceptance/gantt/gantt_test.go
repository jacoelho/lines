package gantt_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/gantt"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const plan = `gantt
title Garden
section Ground
Dig :done, dig, 2025-03-03, 4d
Plant seeds :crit, active, plant, after dig, 6d
section Harvest
First fruit :milestone, 2025-03-13, 0d
Frost :vert, 2025-03-09, 0d
`

func read(t *testing.T, text string) gantt.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(gantt.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a Gantt chart", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d gantt.Diagram, width int) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := outline.Medium(face)
	m.MaxWidth = width
	s, err := d.Arrange(t.Context(), m, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func rows(t *testing.T, d gantt.Diagram, width int) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

func words(s diagram.Scene) string {
	var all []string
	for _, x := range s.Texts {
		all = append(all, x.Lines...)
	}
	return strings.Join(all, " ")
}

func at(t *testing.T, text string) time.Time {
	t.Helper()
	layout := "2006-01-02"
	if len(text) > len(layout) {
		layout = "2006-01-02 15:04"
	}
	got, err := time.Parse(layout, text)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func span(t *testing.T, from, to string) gantt.Span {
	t.Helper()
	return gantt.Span{Start: at(t, from), End: at(t, to)}
}

// spans writes the times of all tasks, one after the other.
func spans(d gantt.Diagram, layout string) []string {
	var all []string
	for _, s := range d.Sections {
		for _, task := range s.Tasks {
			all = append(all, task.Span.Start.Format(layout)+" "+task.Span.End.Format(layout))
		}
	}
	return all
}

func TestTextBecomesAGanttChart(t *testing.T) {
	want := gantt.Diagram{
		Title: "Garden",
		Sections: []gantt.Section{
			{Name: "Ground", Tasks: []gantt.Task{
				{ID: "dig", Name: "Dig", Span: span(t, "2025-03-03", "2025-03-07"), Progress: gantt.Done},
				{ID: "plant", Name: "Plant seeds", Span: span(t, "2025-03-07", "2025-03-13"), Progress: gantt.Active, Critical: true},
			}},
			{Name: "Harvest", Tasks: []gantt.Task{
				{Name: "First fruit", Span: span(t, "2025-03-13", "2025-03-13"), Kind: gantt.Milestone},
				{Name: "Frost", Span: span(t, "2025-03-09", "2025-03-09"), Kind: gantt.Marker},
			}},
		},
	}
	if got := read(t, plan); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestTasksGetTheirTimes(t *testing.T) {
	const day, clock = "01-02", "15:04"
	for name, c := range map[string]struct {
		text, layout string
		want         []string
	}{
		"start after another task and after the one before":          {"A :a, 2014-01-01, 30d\nB :after a, 20d\nC :2d\n", day, []string{"01-01 01-31", "01-31 02-20", "02-20 02-22"}},
		"after the last and until the first of several":              {"A :a, 2017-07-20, 1w\nB :crit, b, 2017-07-23, 1d\nC :active, c, after b a, 1d\nD :2017-07-20, until b c\n", day, []string{"07-20 07-27", "07-23 07-24", "07-27 07-28", "07-20 07-23"}},
		"references to later tasks":                                  {"A :a, after b, 1d\nB :b, 2025-01-05, 1d\n", day, []string{"01-06 01-07", "01-05 01-06"}},
		"the weekend can start on friday":                            {"excludes weekends\nweekend friday\nA :2025-03-06, 2d\n", day, []string{"03-06 03-10"}},
		"weekends make tasks longer":                                 {"excludes weekends\nA :a, 2014-01-09, 3d\nB :after a, 5d\n", day, []string{"01-09 01-14", "01-14 01-21"}},
		"a bar ends before free days and the next starts after them": {"excludes weekends, 2019-02-06\nexcludes friday\nA :2019-02-01, 1d\nB :2d\nC :7d\nD :2019-02-13, 2d\n", day, []string{"02-01 02-02", "02-04 02-06", "02-07 02-20", "02-13 02-15"}},
		"included days are worked":                                   {"excludes sunday, 2025-03-08\nincludes 2025-03-09\nA :2025-03-07, 3d\n", day, []string{"03-07 03-11"}},
		"written ends do not move":                                   {"excludes weekends\nA :2025-03-07, 2025-03-09\n", day, []string{"03-07 03-09"}},
		"written ends include their day":                             {"inclusiveEndDates\nA :2025-03-03, 2025-03-04\nB :1d\n", day, []string{"03-03 03-05", "03-05 03-06"}},
		"months keep the day if they can":                            {"A :2024-01-31, 1M\nB :1y\n", day, []string{"01-31 02-29", "02-29 02-28"}},
		"times of a day":                                             {"dateFormat HH:mm\nA :17:49, 2m\nB :1.5h\nC :30s\n", clock, []string{"17:49 17:51", "17:51 19:21", "19:21 19:21"}},
		"names of months and halves":                                 {"dateFormat D MMM YYYY h:mm a\nA :3 Mar 2025 12:15 am, 4 mar 2025 1:05 PM\n", "02T15:04", []string{"03T00:15 04T13:05"}},
		"time zones":                                                 {"dateFormat YYYY-MM-DDTHH:mmZ\nA :2025-03-03T01:00+02:00, 1h\n", "02T15:04", []string{"02T23:00 03T00:00"}},
		"parts of a second":                                          {"dateFormat ss.SS\nA :01.25, 01.50\n", "05.000", []string{"01.250 01.500"}},
		"milliseconds across midnight":                               {"dateFormat x\nA :-1, 1234\n", "02T15:04:05.000", []string{"31T23:59:59.999 01T00:00:01.234"}},
		"two digit year and quarter":                                 {"dateFormat YY-Q\nA :69-4, 1d\nB :68-2, 1d\n", "2006-01-02", []string{"1969-10-01 1969-10-02", "2068-04-01 2068-04-02"}},
		"leap day by ordinal":                                        {"dateFormat YYYY-DDD\nA :2024-060, 1d\n", day, []string{"02-29 03-01"}},
		"west of UTC":                                                {"dateFormat HH:mmZZ\nA :21:45-0330, 1h\n", "02T15:04", []string{"02T01:15 02T02:15"}},
		"seconds since 1970":                                         {"dateFormat X\nA :0, 71\n", "04:05", []string{"00:00 01:11"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := spans(read(t, "gantt\n"+c.text), c.layout); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestStatementsAndSettingsSetTheAxis(t *testing.T) {
	want := gantt.Axis{Format: "%d.%m.", Every: gantt.Interval{Count: 2, Unit: gantt.Week}, WeekStart: time.Monday, Top: true}
	const task = "A :2025-03-03, 4d\n"
	for name, text := range map[string]string{
		"statements": "gantt\naxisFormat %d.%m.\nTICKINTERVAL 2week\nweekday monday\ntopAxis\n" + task,
		"settings":   "---\nconfig:\n  gantt:\n    axisFormat: \"%d.%m.\"\n    tickInterval: 2week\n    weekday: monday\n    topAxis: true\n    barHeight: 30\n---\ngantt\n" + task,
		"one line":   "gantt; axisFormat %d.%m.; tickInterval 2week; weekday monday; topAxis; " + task,
	} {
		if got := read(t, text).Axis; got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
	for _, text := range []string{"---\ndisplayMode: compact\n---\ngantt\n", "%%{init: {\"gantt\": {\"displayMode\": \"compact\"}}}%%\ngantt\n"} {
		if !read(t, text+task).Compact {
			t.Errorf("%q does not make a compact chart", text)
		}
	}
}

func TestExcludedDaysOfTheTasksAreInTheChart(t *testing.T) {
	d := read(t, "gantt\nexcludes weekends 2025-03-10\nA :2025-03-05, 5d\n")
	if want := []gantt.Span{span(t, "2025-03-08", "2025-03-11")}; !reflect.DeepEqual(d.Excluded, want) {
		t.Errorf("got %v, want %v", d.Excluded, want)
	}
}

func TestTheTextNeverSetsThePresent(t *testing.T) {
	if d := read(t, "gantt\ntodayMarker stroke-width:5px,stroke:#0f0\nA :2025-03-03, 4d\n"); !d.Now.IsZero() {
		t.Errorf("got the present %v from a text", d.Now)
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	const a = "gantt\nA :a, 2025-03-03, 1d\n"
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"no task":                          {"gantt\ntitle Plan\n", 1, 1, mermaid.Syntax},
		"task without a colon":             {"gantt\nA\n", 2, 1, mermaid.Syntax},
		"task without data":                {"gantt\nA :\n", 2, 4, mermaid.Syntax},
		"section without a name":           {"gantt\nsection\nA :2025-03-03, 1d\n", 2, 1, mermaid.Syntax},
		"four items":                       {"gantt\nA :a, 2025-03-03, 1d, 2d\n", 2, 23, mermaid.Syntax},
		"empty item":                       {"gantt\nA :a, , 1d\n", 2, 7, mermaid.Syntax},
		"first task without start":         {"gantt\nA :3d\n", 2, 4, mermaid.Syntax},
		"date in another format":           {"gantt\nA :03/03/2025, 1d\n", 2, 4, mermaid.Syntax},
		"date not in the calendar":         {"gantt\nA :2025-02-30, 1d\n", 2, 4, mermaid.Syntax},
		"no duration":                      {"gantt\nA :2025-03-03, 1 day\n", 2, 16, mermaid.Syntax},
		"part of a month":                  {"gantt\nA :2025-03-03, 1.5M\n", 2, 16, mermaid.Unsupported},
		"end before the start":             {"gantt\nA :2025-03-03, 2025-03-02\n", 2, 16, mermaid.Syntax},
		"end after the year 9999":          {"gantt\nA :2025-03-03, 9000y\n", 2, 16, mermaid.Unsupported},
		"ID of two tasks":                  {a + "B :a, 2025-03-03, 1d\n", 3, 4, mermaid.Syntax},
		"unknown ID":                       {a + "B :after a c, 1d\n", 3, 12, mermaid.Syntax},
		"tasks that wait in a loop":        {"gantt\nA :a, after b, 1d\nB :b, after a, 1d\n", 3, 13, mermaid.Syntax},
		"unknown excluded day":             {"gantt\nexcludes weekends, weekdays\nA :2025-03-03, 1d\n", 2, 20, mermaid.Syntax},
		"every day excluded":               {"gantt\nexcludes monday tuesday wednesday thursday friday weekends\nA :2025-03-03, 1d\n", 3, 16, mermaid.Unsupported},
		"day zero":                         {"gantt\ndateFormat YYYY-DDD\nA :2024-000, 1d\n", 3, 4, mermaid.Syntax},
		"past year end":                    {"gantt\ndateFormat YYYY-DDD\nA :2023-366, 1d\n", 3, 4, mermaid.Syntax},
		"unknown month name":               {"gantt\ndateFormat MMMM\nA :Notamonth, 1d\n", 3, 4, mermaid.Syntax},
		"past noon on a twelve hour clock": {"gantt\ndateFormat hh A\nA :13 PM, 1d\n", 3, 4, mermaid.Syntax},
		"unknown date format":              {"gantt\ndateFormat YYYY-ww\nA :2025-03, 1d\n", 2, 17, mermaid.Unsupported},
		"unknown axis format":              {"gantt\naxisFormat %d %E\n" + "A :2025-03-03, 1d\n", 2, 15, mermaid.Unsupported},
		"unknown interval":                 {"gantt\ntickInterval 0day\nA :2025-03-03, 1d\n", 2, 14, mermaid.Syntax},
		"unknown day":                      {"---\nconfig:\n  gantt:\n    weekday: noday\n---\n" + a, 4, 14, mermaid.Syntax},
		"unknown display mode":             {"---\ndisplayMode: tight\n---\n" + a, 2, 1, mermaid.Unsupported},
		"click":                            {a + "click a href \"https://example.com\"\n", 3, 1, mermaid.Unsupported},
		"line that is only a date":         {a + "2025-03-03\n", 3, 1, mermaid.Syntax},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != c.line || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line %d, column %d", err, c.reason, c.line, c.column)
			}
		})
	}
}

func TestInvalidChartsAreRefused(t *testing.T) {
	march := span(t, "2025-03-03", "2025-03-04")
	of := func(tasks ...gantt.Task) gantt.Diagram {
		return gantt.Diagram{Sections: []gantt.Section{{Tasks: tasks}}}
	}
	with := func(change func(*gantt.Diagram)) gantt.Diagram {
		d := of(gantt.Task{Name: "A", Span: march})
		change(&d)
		return d
	}
	for name, c := range map[string]struct {
		d  gantt.Diagram
		id string
	}{
		"no task":          {gantt.Diagram{}, ""},
		"no name":          {of(gantt.Task{ID: "a", Span: march}), "a"},
		"same ID":          {of(gantt.Task{ID: "a", Name: "A", Span: march}, gantt.Task{ID: "a", Name: "B", Span: march}), "a"},
		"end before start": {of(gantt.Task{ID: "a", Name: "A", Span: gantt.Span{Start: march.End, End: march.Start}}), "a"},
		"no end":           {of(gantt.Task{Name: "A", Span: gantt.Span{Start: march.Start}}), "A"},
		"far future":       {of(gantt.Task{Name: "A", Span: gantt.Span{Start: march.Start, End: time.Unix(1<<60, 0)}}), "A"},
		"unknown kind":     {of(gantt.Task{Name: "A", Span: march, Kind: 9}), "A"},
		"unknown progress": {of(gantt.Task{Name: "A", Span: march, Progress: -1}), "A"},
		"unknown weekday":  {with(func(d *gantt.Diagram) { d.Axis.WeekStart = 7 }), ""},
		"unknown unit":     {with(func(d *gantt.Diagram) { d.Axis.Every = gantt.Interval{Count: 1, Unit: 99} }), ""},
		"interval of zero": {with(func(d *gantt.Diagram) { d.Axis.Every = gantt.Interval{Unit: gantt.Day} }), ""},
		"unknown verb":     {with(func(d *gantt.Diagram) { d.Axis.Format = "%d %" }), ""},
		"excluded span":    {with(func(d *gantt.Diagram) { d.Excluded = []gantt.Span{{Start: march.End, End: march.Start}} }), ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			invalid, ok := errors.AsType[*diagram.InvalidError](err)
			if !ok {
				t.Fatalf("got error %v, want a *diagram.InvalidError", err)
			}
			if invalid.ID != c.id {
				t.Errorf("the error names %q, want %q", invalid.ID, c.id)
			}
		})
	}
}

func TestExtremeChartsAreDrawnOrRefusedForTheirSize(t *testing.T) {
	first, last := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	d := gantt.Diagram{Sections: []gantt.Section{{Tasks: []gantt.Task{
		{Name: "All", Span: gantt.Span{Start: first, End: last}}, {Name: "End", Span: gantt.Span{Start: last, End: last}},
	}}}}
	for _, every := range []gantt.Interval{{}, {Count: 1 << 62, Unit: gantt.Week}, {Count: 1 << 62, Unit: gantt.Year}, {Count: 1 << 62}} {
		d.Axis.Every = every
		s := image(t, d, 0)
		all, end := s.Nodes()["All"], s.Nodes()["End"]
		if end.X+end.Width != all.X+all.Width || end.Width >= all.Width {
			t.Errorf("%v: got the bars %v and %v, want the same end", every, all, end)
		}
	}
	d.Axis.Every = gantt.Interval{Count: 1, Unit: gantt.Millisecond}
	if _, err := svg.Render(t.Context(), d, svg.Options{}); !isLimit(err) {
		t.Errorf("a date for each millisecond: got error %v, want a *diagram.LimitError", err)
	}
	d.Axis.Every = gantt.Interval{}
	d.Sections[0].Tasks = slices.Repeat(d.Sections[0].Tasks, 3000)
	if _, err := svg.Render(t.Context(), d, svg.Options{}); !isLimit(err) {
		t.Errorf("6000 tasks: got error %v, want a *diagram.LimitError", err)
	}
}

func isLimit(err error) bool {
	_, ok := errors.AsType[*diagram.LimitError](err)
	return ok
}

func near(a, b, by int) bool { return max(a-b, b-a) <= by }

func TestBarsMeasureTheirTime(t *testing.T) {
	for _, width := range []int{0, 1000, 500} {
		nodes := image(t, read(t, plan), width).Nodes()
		dig, plant, fruit := nodes["dig"], nodes["plant"], nodes["First fruit"]
		if !near(6*dig.Width, 4*plant.Width, 10) || !near(dig.X+dig.Width, plant.X, 1) {
			t.Errorf("width %d: got the bars %v and %v, want 4 and 6 parts that follow each other", width, dig, plant)
		}
		if !near(fruit.X+fruit.Width/2, plant.X+plant.Width, 1) {
			t.Errorf("width %d: the milestone %v is not at the end of %v", width, fruit, plant)
		}
		if dig.Y+dig.Height > plant.Y || plant.Y+plant.Height > fruit.Y {
			t.Errorf("width %d: the rows of %v, %v and %v overlap", width, dig, plant, fruit)
		}
	}
}

func TestTaskNamesFollowTheirBars(t *testing.T) {
	d := read(t, `gantt
section Workshop
Measure the space :short, 2025-03-01, 1d
Build :crit, long, after short, 30d
Open :milestone, opening, after long, 0d
`)
	s := image(t, d, 0)
	if contrast := outline.ReviewContrast(s); contrast.Below != 0 {
		t.Errorf("unreadable chart text: %+v", contrast)
	}
	nodes := s.Nodes()
	for _, id := range []string{"short", "long", "opening"} {
		i := slices.IndexFunc(s.Texts, func(text diagram.Text) bool { return text.Owner == id && text.Role == diagram.MemberText })
		if i < 0 {
			t.Fatalf("no name for %q", id)
		}
		name, bar := s.Texts[i].Rect, nodes[id]
		if !near(name.Y+name.Height/2, bar.Y+bar.Height/2, 1) {
			t.Errorf("%s: name %v not aligned with %v", id, name, bar)
		}
		switch id {
		case "short":
			if name.X <= bar.X+bar.Width || name.X > bar.X+bar.Width+name.Height {
				t.Errorf("name %v should follow short bar %v", name, bar)
			}
		case "long":
			if name.Width >= bar.Width || !near(name.X+name.Width/2, bar.X+bar.Width/2, 1) {
				t.Errorf("name %v should be centered in long bar %v", name, bar)
			}
		case "opening":
			if name.X+name.Width >= bar.X || name.X+name.Width < bar.X-name.Height {
				t.Errorf("name %v should precede milestone %v", name, bar)
			}
		}
	}
}

func TestEverythingIsInsideTheSceneAndNothingCoversAText(t *testing.T) {
	long := read(t, plan)
	long.Sections[0].Name = "Ground work before the season starts"
	long.Sections[0].Tasks[0].Name = "Dig over all of the beds behind the house"
	long.Now = at(t, "2025-03-09 12:00")
	long.Axis.Top = true
	long.Excluded = []gantt.Span{span(t, "2025-03-08", "2025-03-10"), span(t, "2020-01-01", "2030-01-01")}
	for _, compact := range []bool{false, true} {
		long.Compact = compact
		for _, width := range []int{0, 1200, 600, 300, 1} {
			s := image(t, long, width)
			whole := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}
			inside := func(what string, r diagram.Rect) {
				if r.X < 0 || r.Y < 0 || r.X+r.Width > whole.Width || r.Y+r.Height > whole.Height {
					t.Errorf("compact %v, width %d: %s at %v is outside %v", compact, width, what, r, whole)
				}
			}
			for _, b := range s.Boxes {
				inside("box "+b.ID, b.Rect)
			}
			for _, l := range s.Lines {
				for _, p := range l.Points {
					inside("line "+l.ID, diagram.Rect{X: p.X, Y: p.Y})
				}
			}
			for _, a := range s.Areas {
				for _, e := range a.Edges {
					inside("area", diagram.Rect{X: e.To.X, Y: e.To.Y})
				}
			}
			for i, x := range s.Texts {
				inside("text "+x.Lines[0], x.Rect)
				for _, box := range s.Boxes {
					a, b := x.Rect, box.Rect
					if box.Shape == diagram.Container || a.X >= b.X+b.Width || b.X >= a.X+a.Width || a.Y >= b.Y+b.Height || b.Y >= a.Y+a.Height {
						continue
					}
					if x.Owner != box.ID || box.Shape != diagram.Bar || a.X < b.X || a.Y < b.Y || a.X+a.Width > b.X+b.Width || a.Y+a.Height > b.Y+b.Height {
						t.Errorf("width %d: text %q at %v covers %s at %v", width, x.Lines, a, box.ID, b)
					}
				}
				for _, l := range s.Lines {
					if r, p, q := x.Rect, l.Points[0], l.Points[1]; r.X < p.X && p.X < r.X+r.Width && p.Y < r.Y+r.Height && r.Y < q.Y {
						t.Errorf("compact %v, width %d: the line from %v to %v runs through %q", compact, width, p, q, x.Lines)
					}
				}
				for _, y := range s.Texts[:i] {
					a, b := x.Rect, y.Rect
					if a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height {
						t.Errorf("compact %v, width %d: %q covers %q", compact, width, x.Lines, y.Lines)
					}
				}
			}
			if width >= 600 && s.Size.Width > width {
				t.Errorf("compact %v: the chart is %d wide, want at most %d", compact, s.Size.Width, width)
			}
		}
	}
}

func TestAllTextsAreInAnImageAndInATerminal(t *testing.T) {
	d := read(t, plan)
	d.Now = at(t, "2025-03-05")
	for _, compact := range []bool{false, true} {
		d.Compact = compact
		drawn := map[string]string{"image": words(image(t, d, 0)), "terminal": strings.Join(rows(t, d, 100), "\n")}
		for medium, got := range drawn {
			for _, want := range []string{"Garden", "Ground", "Harvest", "Dig", "Plant seeds", "First fruit", "Frost", "done", "critical, active", "now"} {
				if !strings.Contains(got, want) {
					t.Errorf("compact %v, %s: no %q in %q", compact, medium, want, got)
				}
			}
		}
	}
}

func TestTerminalDrawsBarsAsCells(t *testing.T) {
	d := read(t, "gantt\ndateFormat X\naxisFormat %s\nexcludes thursday\nA :0, 15\nB :active, 15, 60\nC :milestone, 30, 30\n")
	d.Excluded = nil
	got := rows(t, d, 0)
	bar := func(from, cells int) string { return strings.Repeat(" ", from) + strings.Repeat("█", cells) }
	plain := strings.NewReplacer("┆", " ")
	for i, want := range []string{"A          " + bar(0, 15), "B  active  " + bar(15, 45), "C          " + strings.Repeat(" ", 30) + "●"} {
		if line := strings.TrimRight(plain.Replace(got[i]), " "); line != want {
			t.Errorf("row %d: got %q, want %q", i, line, want)
		}
	}
	if dates := strings.Fields(got[3]); !slices.Equal(dates, []string{"0", "15", "30", "45", "60"}) {
		t.Errorf("got the dates %q", dates)
	}
}

func TestCompactTasksShareRowsOnlyWhereTheyHaveRoom(t *testing.T) {
	d := read(t, "---\ndisplayMode: compact\n---\ngantt\nsection S\nA :a1, 2014-01-01, 30d\nB :a2, 2014-01-20, 25d\nC :a3, 2014-02-10, 20d\n")
	nodes := image(t, d, 0).Nodes()
	if a, b, c := nodes["a1"], nodes["a2"], nodes["a3"]; a.Y != c.Y || a.Y+a.Height > b.Y {
		t.Errorf("got the bars %v, %v and %v, want the first and the last in one row above the other", a, b, c)
	}
	const short = "---\ndisplayMode: compact\n---\ngantt\nA :a, 2014-01-01, 2d\nB :b, 2014-01-06, 30d\n"
	nodes = image(t, read(t, short), 0).Nodes()
	if a, b := nodes["a"], nodes["b"]; a.Y != b.Y {
		t.Errorf("got the bars %v and %v, want one row", a, b)
	}
	nodes = image(t, read(t, strings.Replace(short, "A :", "A longer name for this task :", 1)), 0).Nodes()
	if a, b := nodes["a"], nodes["b"]; a.Y == b.Y {
		t.Errorf("the bars %v and %v share a row though the first name reaches the second bar", a, b)
	}
}

func TestExcludedDaysAreShadedWhereTheyAre(t *testing.T) {
	d := read(t, "gantt\nexcludes weekends\nWeek :week, 2025-03-03, 2025-03-08\nWeekend :end, 2025-03-08, 2025-03-10\nMore :more, 2025-03-10, 2025-03-15\n")
	s := image(t, d, 0)
	end := s.Nodes()["end"]
	if len(s.Areas) != 1 || s.Areas[0].Start.X != end.X || s.Areas[0].Edges[0].To.X != end.X+end.Width {
		t.Errorf("got the areas %+v, want one over %v", s.Areas, end)
	}
	got := rows(t, d, 0)
	bar := func(row string) string {
		return strings.TrimSpace(strings.ReplaceAll(row[len("excluded"):], "┆", " "))
	}
	if weekend, excluded := got[1], got[3]; !strings.HasPrefix(excluded, "excluded") || bar(weekend) == "" || bar(weekend) != bar(excluded) ||
		slices.Index([]rune(weekend), '█') != slices.Index([]rune(excluded), '█') {
		t.Errorf("got the rows %q and %q, want bars of the same cells", weekend, excluded)
	}
}

func TestThePresentIsALineOnlyDuringTheTasks(t *testing.T) {
	d := read(t, plan)
	d.Now = d.Sections[0].Tasks[0].Span.End
	s := image(t, d, 0)
	i := slices.IndexFunc(s.Lines, func(l diagram.Line) bool { return l.Stroke == diagram.Thick })
	if i < 0 || !near(s.Lines[i].Points[0].X, s.Nodes()["plant"].X, 1) {
		t.Errorf("got the lines %+v, want a thick one at %v", s.Lines, s.Nodes()["plant"])
	}
	d.Now = at(t, "2026-01-01")
	if s := image(t, d, 0); strings.Contains(words(s), "now") {
		t.Error("the present is marked though it is after all tasks")
	}
}

func TestStatesHaveDifferentColours(t *testing.T) {
	d := read(t, "gantt\nA :2025-03-03, 1d\nB :active, 1d\nC :crit, 1d\nD :done, 1d\n")
	colors := map[diagram.Style]bool{}
	for _, b := range image(t, d, 0).Boxes {
		if b.ID != "" {
			colors[b.Style] = true
		}
	}
	if len(colors) != 4 {
		t.Errorf("got %d colours, want 4", len(colors))
	}
}

func TestAxisWritesDates(t *testing.T) {
	d := gantt.Diagram{Sections: []gantt.Section{{Tasks: []gantt.Task{{Name: "A", Span: span(t, "2025-01-05 15:05", "2025-01-05 15:07")}}}}}
	d.Axis.Every = gantt.Interval{Count: 5, Unit: gantt.Minute}
	for format, want := range map[string]string{
		"%a %A": "Sun Sunday", "%b %B": "Jan January", "%d|%e|%-d|%_d": "05| 5|5| 5", "%H %I %p": "15 03 PM", "%j": "005", "%m/%y %Y": "01/25 2025",
		"%M:%S.%L": "05:00.000", "%U %W %V": "01 00 01", "%u %w": "7 0", "%x %X": "01/05/2025 15:05:00", "100%%": "100%", "%s": "1736089500",
		"%Q": "1736089500000", "%f": "000000", "%G-W%V %g": "2025-W01 25", "Q%q": "Q1", "%0e": "05",
	} {
		d.Axis.Format = format
		if got := words(image(t, d, 0)); !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want %q", format, got, want)
		}
	}
}

func TestSecondDrawingIsEqual(t *testing.T) {
	d := read(t, plan)
	if first, second := image(t, d, 600), image(t, d, 600); !reflect.DeepEqual(first, second) {
		t.Error("two drawings of one chart differ")
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	d := gantt.Diagram{}
	for i := range 2000 {
		d.Sections = append(d.Sections, gantt.Section{Tasks: []gantt.Task{{Name: fmt.Sprint(i), Kind: gantt.Marker, Span: span(t, "2025-03-03", "2025-03-04")}}})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, d, svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestShadedDaysTakeTheirShareOfALongChart(t *testing.T) {
	s := image(t, read(t, "gantt\nexcludes weekends\nLong :long, 2021-01-04, 2025-01-04\n"), 0)
	bar := s.Nodes()["long"]
	shaded := 0
	for _, a := range s.Areas {
		shaded += a.Edges[0].To.X - a.Start.X
	}
	if share := 100 * shaded / bar.Width; share < 20 || share > 37 {
		t.Errorf("weekends shade %d%% of the time, want about 2 of 7 days", share)
	}
}

func TestBarLabelContrast(t *testing.T) {
	d := read(t, "gantt\n dateFormat YYYY-MM-DD\n section Plan\n Draft :a1, 2025-01-06, 3d\n Review :after a1, 2d\n")
	s := image(t, d, 0)
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ fill, ink diagram.Color }{
		{diagram.Color{}, diagram.RGB(255, 255, 255)},
		{diagram.RGB(255, 255, 255), diagram.RGB(0x1c, 0x23, 0x33)},
	} {
		s.Theme.Series[0] = tc.fill
		if got := outline.ReviewContrast(s); got.Below != 0 {
			t.Errorf("unreadable labels: %+v", got)
		}
		pic := outline.Draw(s, face)
		labels := map[string]diagram.Color{}
		for _, element := range pic.Elements {
			for _, line := range element.Texts {
				labels[line.Text] = line.Paint.Color(pic.Colors)
			}
		}
		for _, label := range []string{"Draft", "Review"} {
			if labels[label] != tc.ink {
				t.Errorf("%s ink %v, want %v", label, labels[label], tc.ink)
			}
		}
	}
}
