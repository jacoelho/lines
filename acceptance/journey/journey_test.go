package journey_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/journey"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) journey.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(journey.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a user journey", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d journey.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d journey.Diagram, width int) string {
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

func visit() journey.Diagram {
	return journey.Diagram{Title: "Visit", Sections: []journey.Section{
		{Name: "Arrive", Tasks: []journey.Task{{Name: "Find the door", Score: 3, Actors: []string{"Reader"}}, {Name: "Greet", Score: 5, Actors: []string{"Librarian", "Reader"}}}},
		{Name: "Borrow", Tasks: []journey.Task{{Name: "Wait", Score: 0}, {Name: "Search", Score: 1, Actors: []string{"Volunteer"}}}},
	}}
}

func TestTextBecomesAJourney(t *testing.T) {
	flat := func(tasks ...journey.Task) journey.Diagram {
		return journey.Diagram{Sections: []journey.Section{{Tasks: tasks}}}
	}
	for name, c := range map[string]struct {
		text string
		want journey.Diagram
	}{
		"sections": {"journey\n  title My day\n  section Go to work\n    Make tea: 5: Me\n    Do work: 1: Me, Cat\n  section Go home\n", journey.Diagram{
			Title: "My day", Sections: []journey.Section{
				{Name: "Go to work", Tasks: []journey.Task{{Name: "Make tea", Score: 5, Actors: []string{"Me"}}, {Name: "Do work", Score: 1, Actors: []string{"Me", "Cat"}}}},
				{Name: "Go home"},
			},
		}},
		"without sections and actors": {"journey\n  Tea: 5\n  Milk : 0 :\n", flat(journey.Task{Name: "Tea", Score: 5}, journey.Task{Name: "Milk"})},
		"an actor named twice":        {"journey\n  Tea: 5: Me, , Cat,Me\n", flat(journey.Task{Name: "Tea", Score: 5, Actors: []string{"Me", "Cat"}})},
		"characters and line breaks":  {"journey\n  A#58;<br>B: 2: C#44; D\n", flat(journey.Task{Name: "A:\nB", Score: 2, Actors: []string{"C, D"}})},
		"comments":                    {"journey %% a\n  # b\n  Tea: 4: Me # c\n  %% d\n", flat(journey.Task{Name: "Tea", Score: 4, Actors: []string{"Me"}})},
		"titles around the text": {"---\ntitle: Outside\n---\njourney\n  accTitle: Short\n  accDescr: Long\n", journey.Diagram{
			Title: "Outside", Accessible: diagram.Accessible{Title: "Short", Description: "Long"},
		}},
		"settings for the look": {"---\nconfig:\n  journey:\n    taskMargin: 20\n    actorColours: ['#fff']\n---\njourney\n  Tea: 4\n", flat(journey.Task{Name: "Tea", Score: 4})},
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
		"text after the keyword": {"journey My day\n", 1, 9, mermaid.Syntax},
		"no score":               {"journey\n  Make tea\n", 2, 11, mermaid.Syntax},
		"empty score":            {"journey\n  Tea: : Me\n", 2, 8, mermaid.Syntax},
		"score in words":         {"journey\n  Tea: good: Me\n", 2, 8, mermaid.Syntax},
		"score too high":         {"journey\n  Tea: 6: Me\n", 2, 8, mermaid.Unsupported},
		"score below 0":          {"journey\n  Tea: -1\n", 2, 8, mermaid.Unsupported},
		"part of a score":        {"journey\n  Tea: 2.5\n", 2, 8, mermaid.Unsupported},
		"fourth part":            {"journey\n  Tea: 2: Me: Cat\n", 2, 13, mermaid.Syntax},
		"semicolon":              {"journey\n  Tea: 2: Me; Milk: 3\n", 2, 13, mermaid.Syntax},
		"section without a name": {"journey\n  section\n", 2, 3, mermaid.Syntax},
		"title without text":     {"journey\n  title\n", 2, 3, mermaid.Syntax},
		"task without a name":    {"journey\n  : 5: Me\n", 2, 3, mermaid.Syntax},
		"unknown setting":        {"---\nconfig:\n  journey:\n    faces: none\n---\njourney\n  Tea: 4\n", 4, 5, mermaid.Unsupported},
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
	one := func(task journey.Task) journey.Diagram {
		return journey.Diagram{Sections: []journey.Section{{Name: "A", Tasks: []journey.Task{task}}}}
	}
	for name, c := range map[string]struct {
		d  journey.Diagram
		id string
	}{
		"empty section":  {journey.Diagram{Sections: []journey.Section{{Name: "A"}, {}}}, "section-2"},
		"unnamed task":   {one(journey.Task{Score: 1}), "task-1-1"},
		"score below 0":  {one(journey.Task{Name: "a", Score: -1}), "task-1-1"},
		"score above 5":  {one(journey.Task{Name: "a", Score: 6}), "task-1-1"},
		"unnamed actor":  {one(journey.Task{Name: "a", Actors: []string{"b", ""}}), "task-1-1"},
		"repeated actor": {one(journey.Task{Name: "a", Actors: []string{"b", "c", "b"}}), "task-1-1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
	_, err := svg.Render(t.Context(), one(journey.Task{Name: "p", Actors: make([]string, 5000)}), svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Got != 5002 {
		t.Errorf("got error %v, want a *diagram.LimitError with 5002 elements", err)
	}
}

func TestABetterScoreStandsHigher(t *testing.T) {
	nodes := image(t, visit(), 0).Nodes()
	middle := func(id string) (x, y int) {
		r, found := nodes[id]
		if !found {
			t.Fatalf("no box %s", id)
		}
		return 2*r.X + r.Width, 2*r.Y + r.Height
	}
	_, five := middle("score-1-2")
	_, three := middle("score-1-1")
	_, one := middle("score-2-2")
	_, zero := middle("score-2-1")
	step := (zero - five) / 5
	if step <= 0 || three != five+2*step || one != five+4*step {
		t.Errorf("got the scores 5, 3, 1 and 0 at %d, %d, %d and %d, want equal steps down", five, three, one, zero)
	}
	before := -1
	for _, at := range []string{"1-1", "1-2", "2-1", "2-2"} {
		task, _ := middle("task-" + at)
		score, _ := middle("score-" + at)
		if max(task-score, score-task) > 2 || task <= before {
			t.Errorf("the task %s has its middle at %d and its score at %d, after a task at %d", at, task, score, before)
		}
		before = task
	}
}

func TestDotsTellWhoTakesPart(t *testing.T) {
	s := image(t, visit(), 0)
	nodes := s.Nodes()
	var got []string
	for _, b := range s.Boxes {
		if b.Shape != diagram.StartDot {
			continue
		}
		x, y := b.Rect.X+b.Rect.Width/2, b.Rect.Y+b.Rect.Height/2
		for _, text := range s.Texts {
			if text.Role != diagram.MemberText || y < text.Rect.Y || y > text.Rect.Y+text.Rect.Height {
				continue
			}
			for _, at := range []string{"1-1", "1-2", "2-1", "2-2"} {
				if r := nodes["task-"+at]; x > r.X && x < r.X+r.Width {
					got = append(got, at+" "+text.Lines[0])
				}
			}
		}
	}
	want := []string{"1-1 Reader", "1-2 Librarian", "1-2 Reader", "2-2 Volunteer"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got the dots %q, want %q", got, want)
	}
}

func TestSectionsTakeTheColoursOfTheSettings(t *testing.T) {
	d, err := mermaid.Parse("---\nconfig:\n  themeVariables:\n    fillType1: '#102030'\n---\njourney\n  Tea: 4\n", mermaid.Options{})
	if err != nil || d.Theme.Series[1] != diagram.RGB(0x10, 0x20, 0x30) {
		t.Errorf("got the second colour %v and error %v, want fillType1", d.Theme.Series[1], err)
	}
	for _, b := range image(t, visit(), 0).Boxes {
		if strings.HasPrefix(b.ID, "score-2") && b.Style.Series != 2 {
			t.Errorf("%s has the colour %d, want that of its section", b.ID, b.Style.Series)
		}
	}
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	many := journey.Diagram{Title: "Many"}
	for i := range 30 {
		many.Sections = append(many.Sections, journey.Section{Tasks: []journey.Task{{Name: fmt.Sprint("Task ", i), Score: i % 6, Actors: []string{fmt.Sprint("Actor ", i)}}}})
	}
	for name, d := range map[string]journey.Diagram{
		"empty": {Title: "Nothing"}, "only a section": {Sections: []journey.Section{{Name: "A"}}}, "visit": visit(), "many": many,
		"long names": {Sections: []journey.Section{{Name: strings.Repeat("part of ", 40) + "it", Tasks: []journey.Task{
			{Name: strings.Repeat("long ", 40) + "task", Actors: []string{strings.Repeat("w", 90), strings.Repeat("name ", 30) + "end", "x\ny"}},
		}}}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 200, 600} {
				s := image(t, d, width)
				inside(t, s)
				for i, b := range s.Boxes {
					for _, o := range s.Boxes[i+1:] {
						if cover(b.Rect, o.Rect) {
							t.Errorf("%q at %v covers %q at %v", b.ID, b.Rect, o.ID, o.Rect)
						}
					}
				}
				if !reflect.DeepEqual(image(t, d, width), s) {
					t.Error("a second drawing differs")
				}
			}
		})
	}
}

func TestTerminalHasARowForEachTask(t *testing.T) {
	want := []string{
		"          Visit", "",
		"Arrive",
		"  Find the door  ██████      3/5  Reader",
		"  Greet          ██████████  5/5  Librarian, Reader",
		"",
		"Borrow",
		"  Wait                       0/5",
		"  Search         ██          1/5  Volunteer",
	}
	got := strings.Split(rows(t, visit(), 0), "\n")
	if len(got) != len(want) || strings.TrimSpace(got[0]) != "Visit" || !reflect.DeepEqual(got[1:], want[1:]) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTerminalAlignsTasksOutsideASectionWithTheOthers(t *testing.T) {
	d := read(t, "journey\n  Wake up: 3: Me\n  section Work\n  Write: 4: Me\n")
	want := []string{
		"Wake up    ██████      3/5  Me",
		"",
		"Work",
		"  Write    ████████    4/5  Me",
	}
	if got := strings.Split(rows(t, d, 0), "\n"); !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestEveryTextIsInTheOutputs(t *testing.T) {
	want := []string{"Visit", "Arrive", "Find", "door", "Greet", "Borrow", "Wait", "Search", "Reader", "Librarian", "Volunteer"}
	page, err := svg.Render(t.Context(), visit(), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if word := missing(string(page.Data), want); word != "" {
		t.Errorf("the SVG does not show %q", word)
	}
	for _, width := range []int{45, 80} {
		shown := rows(t, visit(), width)
		if word := missing(shown, want); word != "" {
			t.Errorf("a terminal of width %d does not show %q:\n%s", width, word, shown)
		}
		for line := range strings.SplitSeq(shown, "\n") {
			if n := len([]rune(line)); n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, visit(), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestTaskOutsideEverySectionStandsApart(t *testing.T) {
	drawn := rows(t, journey.Diagram{Sections: []journey.Section{
		{Name: "Go", Tasks: []journey.Task{{Name: "Walk", Score: 3}}},
		{Tasks: []journey.Task{{Name: "Loose", Score: 2}}},
	}}, 0)
	if !strings.Contains(drawn, "\n\nLoose") {
		t.Errorf("the task does not start a part of its own:\n%s", drawn)
	}
}
