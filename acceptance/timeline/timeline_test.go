package timeline_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/timeline"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) timeline.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(timeline.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a timeline", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d timeline.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d timeline.Diagram, width int) string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(drawn.Lines, "\n")
}

func cover(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func holds(outer, inner diagram.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

func inside(t *testing.T, s diagram.Scene) {
	t.Helper()
	size := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}
	for _, b := range s.Boxes {
		if !holds(size, b.Rect) {
			t.Errorf("%q at %v is outside %v", b.ID, b.Rect, s.Size)
		}
	}
	for i, x := range s.Texts {
		if !holds(size, x.Rect) {
			t.Errorf("%q at %v is outside %v", x.Lines, x.Rect, s.Size)
		}
		for _, o := range s.Texts[i+1:] {
			if cover(x.Rect, o.Rect) {
				t.Errorf("%q covers %q", x.Lines, o.Lines)
			}
		}
	}
	for _, l := range s.Lines {
		for _, p := range l.Points {
			if p.X < 0 || p.Y < 0 || p.X > s.Size.Width || p.Y > s.Size.Height {
				t.Errorf("the line %q goes to %v, outside %v", l.ID, p, s.Size)
			}
		}
	}
}

// missing returns the first of the words that a text does not have.
func missing(text string, words []string) string {
	for _, word := range words {
		if !strings.Contains(text, word) {
			return word
		}
	}
	return ""
}

func ages() timeline.Diagram {
	return timeline.Diagram{Title: "Industry", Sections: []timeline.Section{
		{Name: "Steam", Periods: []timeline.Period{{Name: "1760", Events: []string{"Looms", "Railways"}}, {Name: "1840"}}},
		{Name: "Quiet"},
		{Name: "Networks", Periods: []timeline.Period{{Name: "1989", Events: []string{"Web pages for everyone who has a computer"}}}},
	}}
}

func TestTextBecomesATimeline(t *testing.T) {
	flat := func(periods ...timeline.Period) timeline.Diagram {
		return timeline.Diagram{Sections: []timeline.Section{{Periods: periods}}}
	}
	for name, c := range map[string]struct {
		text string
		want timeline.Diagram
	}{
		"events in one line and below": {"timeline\n  title Social media\n  2002 : LinkedIn\n  2004 : Facebook : Google\n       : Orkut\n", timeline.Diagram{
			Title: "Social media", Sections: []timeline.Section{{Periods: []timeline.Period{
				{Name: "2002", Events: []string{"LinkedIn"}}, {Name: "2004", Events: []string{"Facebook", "Google", "Orkut"}},
			}}},
		}},
		"sections": {"timeline TD\nfirst\nsection One\n  a\nSection Two\n", timeline.Diagram{Direction: timeline.Down, Sections: []timeline.Section{
			{Periods: []timeline.Period{{Name: "first"}}}, {Name: "One", Periods: []timeline.Period{{Name: "a"}}}, {Name: "Two"},
		}}},
		"colon without a blank is text": {"timeline LR\n  Day : at 12:30 : https://a.b\n", flat(timeline.Period{Name: "Day", Events: []string{"at 12:30", "https://a.b"}})},
		"line breaks and characters":    {"timeline\n  A<br>B #35;1 : C#58; D<br/>E\n", flat(timeline.Period{Name: "A\nB #1", Events: []string{"C: D\nE"}})},
		"comments":                      {"timeline %% a\n  # b\n  %% c\n  2001 # d : e\n", flat(timeline.Period{Name: "2001"})},
		"semicolons are text":           {"timeline\n  a; b : c;\n", flat(timeline.Period{Name: "a; b", Events: []string{"c;"}})},
		"titles around the text": {"---\ntitle: Outside\n---\ntimeline\n  accTitle: Short\n  accDescr: Long\n", timeline.Diagram{
			Title: "Outside", Accessible: diagram.Accessible{Title: "Short", Description: "Long"},
		}},
		"settings for the look": {"%%{init: {\"timeline\": {\"disableMulticolor\": true}}}%%\ntimeline\n  a\n", flat(timeline.Period{Name: "a"})},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"unknown direction":         {"timeline RL\n  a : b\n", 1, 10, mermaid.Unsupported},
		"event before a period":     {"timeline\n  : a\n", 2, 3, mermaid.Syntax},
		"event below a section":     {"timeline\n  a\n  section S\n  : b\n", 4, 3, mermaid.Syntax},
		"empty event":               {"timeline\n  a : b : \n", 2, 9, mermaid.Syntax},
		"empty event between":       {"timeline\n  a : : b\n", 2, 5, mermaid.Syntax},
		"colon joined to its event": {"timeline\n  a :b\n", 2, 5, mermaid.Syntax},
		"section without a name":    {"timeline\n  section\n", 2, 3, mermaid.Syntax},
		"text after a section":      {"timeline\n  section A: b\n", 2, 12, mermaid.Syntax},
		"title without text":        {"timeline\n  title\n", 2, 3, mermaid.Syntax},
		"keyword twice":             {"timeline\n  timeline\n", 2, 3, mermaid.Syntax},
		"unknown setting":           {"---\nconfig:\n  timeline:\n    order: up\n---\ntimeline\n  a\n", 4, 5, mermaid.Unsupported},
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

func TestInvalidDiagramIsRefused(t *testing.T) {
	one := func(p timeline.Period) timeline.Diagram {
		return timeline.Diagram{Sections: []timeline.Section{{Name: "A", Periods: []timeline.Period{p}}}}
	}
	for name, c := range map[string]struct {
		d  timeline.Diagram
		id string
	}{
		"direction":      {timeline.Diagram{Direction: 7}, ""},
		"empty section":  {timeline.Diagram{Sections: []timeline.Section{{Name: "A"}, {}}}, "section-2"},
		"unnamed period": {one(timeline.Period{Events: []string{"x"}}), "period-1-1"},
		"empty event":    {one(timeline.Period{Name: "p", Events: []string{"x", ""}}), "event-1-1-2"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
	_, err := svg.Render(t.Context(), one(timeline.Period{Name: "p", Events: make([]string, 5000)}), svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Got != 5002 {
		t.Errorf("got error %v, want a *diagram.LimitError with 5002 elements", err)
	}
}

func TestTimeRunsInTheOrderOfTheText(t *testing.T) {
	for _, c := range []struct {
		name string
		way  timeline.Direction
		at   func(diagram.Rect) (along, across int)
	}{
		{"right", timeline.Right, func(r diagram.Rect) (int, int) { return r.X, r.Y }},
		{"down", timeline.Down, func(r diagram.Rect) (int, int) { return r.Y, r.X }},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := ages()
			d.Direction = c.way
			nodes := image(t, d, 0).Nodes()
			before := -1
			for _, id := range []string{"period-1-1", "period-1-2", "section-2", "period-3-1"} {
				along, _ := c.at(nodes[id])
				if along <= before {
					t.Errorf("%s starts at %d, want it after %d", id, along, before)
				}
				before = along
			}
			section, inSection := c.at(nodes["section-1"])
			period, inPeriod := c.at(nodes["period-1-1"])
			_, inEvent := c.at(nodes["event-1-1-1"])
			if section != period || inSection >= inPeriod || inPeriod >= inEvent {
				t.Errorf("got the section at %d,%d, the period at %d,%d and the event at %d", section, inSection, period, inPeriod, inEvent)
			}
			if nodes["event-1-1-1"].Y >= nodes["event-1-1-2"].Y || nodes["event-1-1-1"].X != nodes["event-1-1-2"].X {
				t.Errorf("the events stand at %v and %v, want them below each other", nodes["event-1-1-1"], nodes["event-1-1-2"])
			}
		})
	}
}

func TestSectionReachesOverItsPeriods(t *testing.T) {
	nodes := image(t, ages(), 0).Nodes()
	section, first, last := nodes["section-1"], nodes["period-1-1"], nodes["period-1-2"]
	if section.X != first.X || section.X+section.Width != last.X+last.Width {
		t.Errorf("the section %v does not reach over %v to %v", section, first, last)
	}
}

func TestWideTimelineRunsDownWhenThatFits(t *testing.T) {
	d := timeline.Diagram{Sections: []timeline.Section{{Periods: []timeline.Period{
		{Name: "January", Events: []string{"Snow"}}, {Name: "February"}, {Name: "March"}, {Name: "April"}, {Name: "May"},
	}}}}
	wide, narrow := image(t, d, 1000).Nodes(), image(t, d, 300)
	if wide["period-1-1"].Y != wide["period-1-5"].Y {
		t.Error("the periods are below each other in a wide image")
	}
	if nodes := narrow.Nodes(); nodes["period-1-1"].X != nodes["period-1-5"].X || narrow.Size.Width > 300 {
		t.Errorf("a narrow image is %d wide with the periods at %v and %v", narrow.Size.Width, nodes["period-1-1"], nodes["period-1-5"])
	}
}

func TestSectionsHaveTheirOwnColours(t *testing.T) {
	series := func(d timeline.Diagram) map[string]int {
		found := map[string]int{}
		for _, b := range image(t, d, 0).Boxes {
			found[b.ID] = b.Style.Series
		}
		return found
	}
	if got := series(ages()); got["section-1"] != 1 || got["period-1-1"] != 1 || got["period-1-2"] != 1 || got["period-3-1"] != 3 {
		t.Errorf("got the colours %v, want those of the sections", got)
	}
	if got := series(read(t, "timeline\n  a\n  b\n")); got["period-1-1"] != 1 || got["period-1-2"] != 2 {
		t.Errorf("got the colours %v, want one for each period", got)
	}
	d, err := mermaid.Parse("---\nconfig:\n  themeVariables:\n    cScale0: '#102030'\n---\ntimeline\n  a\n", mermaid.Options{})
	if err != nil || d.Theme.Series[0] != diagram.RGB(0x10, 0x20, 0x30) {
		t.Errorf("got the first colour %v and error %v, want cScale0", d.Theme.Series[0], err)
	}
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	many := timeline.Diagram{Title: "Many"}
	for range 12 {
		many.Sections = append(many.Sections, ages().Sections...)
	}
	for name, d := range map[string]timeline.Diagram{
		"empty": {Title: "Nothing"}, "ages": ages(), "many": many,
		"long names": {Sections: []timeline.Section{{Name: strings.Repeat("age of ", 40) + "steam", Periods: []timeline.Period{
			{Name: strings.Repeat("long ", 40) + "period", Events: []string{strings.Repeat("w", 90), "x\ny"}},
		}}}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 200, 600} {
				for _, way := range []timeline.Direction{timeline.Right, timeline.Down} {
					d.Direction = way
					s := image(t, d, width)
					inside(t, s)
					for i, b := range s.Boxes {
						for _, o := range s.Boxes[i+1:] {
							if cover(b.Rect, o.Rect) {
								t.Errorf("%s at %v covers %s at %v", b.ID, b.Rect, o.ID, o.Rect)
							}
						}
					}
					if !reflect.DeepEqual(image(t, d, width), s) {
						t.Error("a second drawing differs")
					}
				}
			}
		})
	}
}

func TestEveryTextIsInTheOutputs(t *testing.T) {
	want := []string{"Industry", "Steam", "1760", "Looms", "Railways", "1840", "Quiet", "Networks", "1989", "Web", "pages", "everyone", "computer"}
	page, err := svg.Render(t.Context(), ages(), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if word := missing(string(page.Data), want); word != "" {
		t.Errorf("the SVG does not show %q", word)
	}
	for _, width := range []int{0, 40, 80} {
		shown := rows(t, ages(), width)
		if word := missing(shown, want); word != "" {
			t.Errorf("a terminal of width %d does not show %q:\n%s", width, word, shown)
		}
		for line := range strings.SplitSeq(shown, "\n") {
			if n := len([]rune(line)); width > 0 && n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, ages(), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestPeriodsMarkTheAxisInTheirOwnColours(t *testing.T) {
	for _, way := range []timeline.Direction{timeline.Right, timeline.Down} {
		d := read(t, "timeline\n  First : Start\n  Last\n")
		d.Direction = way
		s := image(t, d, 0)
		inside(t, s)
		var axis diagram.Point
		for _, line := range s.Lines {
			if line.ID == "axis" {
				axis = line.Points[0]
			}
		}
		dots := map[diagram.Point]int{}
		for _, b := range s.Boxes {
			switch {
			case b.Shape == diagram.StartDot:
				dots[diagram.Point{X: b.Rect.X + b.Rect.Width/2, Y: b.Rect.Y + b.Rect.Height/2}] = b.Style.Series
			case b.ID == "event-1-1-1":
				if !b.Style.Tint || b.Style.Series != 1 {
					t.Errorf("event does not carry the first period's tint: %+v", b.Style)
				}
			case b.Style.Tint:
				t.Errorf("%s needs a solid fill", b.ID)
			}
		}
		nodes := s.Nodes()
		for id, series := range map[string]int{"period-1-1": 1, "period-1-2": 2} {
			r := nodes[id]
			at := axis
			if way == timeline.Right {
				at.X = r.X + r.Width/2
			} else {
				at.Y = r.Y + r.Height/2
			}
			if dots[at] != series {
				t.Errorf("%s needs a series %d dot at %v, got %v", id, series, at, dots)
			}
		}
		s.Theme.Series[0] = diagram.RGB(10, 20, 30)
		if contrast := outline.ReviewContrast(s); contrast.Minimum < 4.5 {
			t.Errorf("labels on dark and light fills have contrast %g", contrast.Minimum)
		}
	}
}
