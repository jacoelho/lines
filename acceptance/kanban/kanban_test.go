package kanban_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/kanban"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) kanban.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(kanban.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a Kanban board", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d kanban.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d kanban.Diagram, width int) string {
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

func board() kanban.Diagram {
	return kanban.Diagram{Title: "Kitchen", Columns: []kanban.Column{
		{Title: "To do", Cards: []kanban.Card{{Text: "Choose the tiles for the wall"}, {Text: "Paint", Ticket: "K-14", Priority: kanban.Low}}},
		{Title: "Doing", Cards: []kanban.Card{{Text: "Pipes", Ticket: "K-9", Assignee: "Ana", Priority: kanban.VeryHigh}}},
		{Title: "Blocked"},
	}}
}

func TestTextBecomesABoard(t *testing.T) {
	cards := func(all ...kanban.Card) kanban.Diagram {
		return kanban.Diagram{Columns: []kanban.Column{{Title: "A", Cards: all}}}
	}
	for name, c := range map[string]struct {
		text string
		want kanban.Diagram
	}{
		"indentation decides": {"kanban\n\n  Todo\n    [One]\n        two[Two]\n\n\n   Three\n  id[In progress]\n", kanban.Diagram{Columns: []kanban.Column{
			{Title: "Todo", Cards: []kanban.Card{{Text: "One"}, {Text: "Two"}, {Text: "Three"}}}, {Title: "In progress"},
		}}},
		"tabs": {"kanban\n\tA\n\t\tb\n", cards(kanban.Card{Text: "b"})},
		"repeated IDs": {"kanban\na[A]\n b[B]\na[C]\n b[D]\n", kanban.Diagram{Columns: []kanban.Column{
			{Title: "A", Cards: []kanban.Card{{Text: "B"}}}, {Title: "C", Cards: []kanban.Card{{Text: "D"}}},
		}}},
		"shapes": {"kanban\nA\n a(1)\n b((2))\n c{{3}}\n d))4((\n e)5(\n f-)6(-\n (-7-)\n", cards(
			kanban.Card{Text: "1"}, kanban.Card{Text: "2"}, kanban.Card{Text: "3"}, kanban.Card{Text: "4"}, kanban.Card{Text: "5"}, kanban.Card{Text: "6"}, kanban.Card{Text: "7"},
		)},
		"quotes, characters and line breaks": {"kanban\nA\n a[\"b (c) [d]\"]\n e[f#35;<br>g]\n", cards(kanban.Card{Text: "b (c) [d]"}, kanban.Card{Text: "f#\ng"})},
		"data in one line": {"kanban\nA\n b[B]@{ ticket: MC-2037, assigned: 'O''Hara, Ann', priority: \"Very High\" } %% note\n", cards(
			kanban.Card{Text: "B", Ticket: "MC-2037", Assignee: "O'Hara, Ann", Priority: kanban.VeryHigh},
		)},
		"data in several lines": {"kanban\nA\n b[B]@{\n  ticket: 12\n  %% nobody\n  assigned: Ann, Bob\n  priority: Medium\n }\n c\n", cards(
			kanban.Card{Text: "B", Ticket: "12", Assignee: "Ann, Bob", Priority: kanban.Medium}, kanban.Card{Text: "c"},
		)},
		"data blocks after each other": {"kanban\nA\n b@{ticket: 'a}1'}@{ label: \"New {text}\" }\n", cards(kanban.Card{Text: "New {text}", Ticket: "a}1"})},
		"titles around the text": {"---\ntitle: Outside\n---\nkanban\n    accTitle: Short\n  accDescr: Long\n", kanban.Diagram{
			Title: "Outside", Accessible: diagram.Accessible{Title: "Short", Description: "Long"},
		}},
		"settings for the look": {"---\nconfig:\n  kanban:\n    ticketBaseUrl: 'https://a.b/#TICKET#'\n    sectionWidth: 300\n---\nkanban\nA\n b\n", cards(kanban.Card{Text: "b"})},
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
		"text after the keyword":   {"kanban Todo\n", 1, 8, mermaid.Syntax},
		"less indented than first": {"kanban\n    A\n      b\n  C\n", 4, 3, mermaid.Syntax},
		"empty label":              {"kanban\n  a[]\n", 2, 4, mermaid.Syntax},
		"empty quotes":             {"kanban\n  a[\"\"]\n", 2, 4, mermaid.Syntax},
		"bracket without an end":   {"kanban\n  a[b\n", 2, 4, mermaid.Syntax},
		"other end of a shape":     {"kanban\n  a[b)\n", 2, 6, mermaid.Syntax},
		"text after a shape":       {"kanban\n  a[b] c\n", 2, 8, mermaid.Syntax},
		"markdown":                 {"kanban\n  a[\"`**b**`\"]\n", 2, 5, mermaid.Unsupported},
		"data on a column":         {"kanban\n  a[A]@{ ticket: 1 }\n", 2, 7, mermaid.Unsupported},
		"data without an end":      {"kanban\nA\n b@{ ticket: 1\n", 3, 15, mermaid.Syntax},
		"unknown key":              {"kanban\nA\n b@{ ticket: 1, icon: bug }\n", 3, 17, mermaid.Unsupported},
		"unknown priority":         {"kanban\nA\n b@{\n  priority: urgent\n }\n", 4, 13, mermaid.Unsupported},
		"key twice":                {"kanban\nA\n b@{ ticket: 1, ticket: 2 }\n", 3, 17, mermaid.Syntax},
		"list as a value":          {"kanban\nA\n b@{ assigned: [a] }\n", 3, 16, mermaid.Syntax},
		"text after a quote":       {"kanban\nA\n b@{ ticket: 'a' b }\n", 3, 20, mermaid.Syntax},
		"class":                    {"kanban\nA\n b\n :::urgent\n", 4, 2, mermaid.Unsupported},
		"icon":                     {"kanban\nA\n b\n ::icon(bug)\n", 4, 2, mermaid.Unsupported},
		"unknown setting":          {"---\nconfig:\n  kanban:\n    order: up\n---\nkanban\nA\n", 4, 5, mermaid.Unsupported},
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
	for name, c := range map[string]struct {
		d  kanban.Diagram
		id string
	}{
		"column without a title": {kanban.Diagram{Columns: []kanban.Column{{Title: "A"}, {}}}, "column-2"},
		"card without a text":    {kanban.Diagram{Columns: []kanban.Column{{Title: "A", Cards: []kanban.Card{{Ticket: "1"}}}}}, "card-1-1"},
		"unknown priority":       {kanban.Diagram{Columns: []kanban.Column{{Title: "A", Cards: []kanban.Card{{Text: "a", Priority: 9}}}}}, "card-1-1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
	_, err := svg.Render(t.Context(), kanban.Diagram{Columns: []kanban.Column{{Title: "A", Cards: make([]kanban.Card, 5000)}}}, svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Got != 5001 {
		t.Errorf("got error %v, want a *diagram.LimitError with 5001 elements", err)
	}
}

func TestCardsStandInTheirColumnsInOrder(t *testing.T) {
	nodes := image(t, board(), 0).Nodes()
	first, second, third := nodes["column-1"], nodes["column-2"], nodes["column-3"]
	if first.X+first.Width >= second.X || second.X+second.Width >= third.X {
		t.Errorf("got the columns %v, %v and %v, want them from left to right", first, second, third)
	}
	if first.Width != second.Width || second.Width != third.Width || first.Height != second.Height || second.Height != third.Height {
		t.Errorf("got the columns %v, %v and %v, want one size", first, second, third)
	}
	if upper, lower := nodes["card-1-1"], nodes["card-1-2"]; upper.Y+upper.Height >= lower.Y {
		t.Errorf("got the cards %v and %v, want the first above", upper, lower)
	}
}

func TestCardShowsItsRemarks(t *testing.T) {
	s := image(t, board(), 0)
	for id, want := range map[string]string{"card-1-1": "", "card-1-2": "K-14, Low priority", "card-2-1": "K-9, Ana, Very high priority"} {
		var got []string
		for _, x := range s.Texts {
			if x.Owner == id && x.Role == diagram.MutedText {
				got = append(got, x.Lines...)
			}
		}
		if remarks := strings.Join(got, " "); remarks != want {
			t.Errorf("%s has the remarks %q, want %q", id, remarks, want)
		}
	}
}

func TestColumnsContinueBelowInANarrowMedium(t *testing.T) {
	s := image(t, board(), 480)
	nodes := s.Nodes()
	if s.Size.Width > 480 || nodes["column-1"].Y != nodes["column-2"].Y && nodes["column-1"].X != nodes["column-2"].X {
		t.Errorf("got the size %v with the columns %v and %v", s.Size, nodes["column-1"], nodes["column-2"])
	}
	if narrow := image(t, board(), 250); narrow.Size.Width > 250 || narrow.Nodes()["column-3"].Y <= narrow.Nodes()["column-1"].Y {
		t.Errorf("got the size %v with the third column at %v, want it below the first", narrow.Size, narrow.Nodes()["column-3"])
	}
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	many := kanban.Diagram{Title: "Many"}
	for i := range 14 {
		column := kanban.Column{Title: fmt.Sprint("Column ", i)}
		for k := range i % 5 {
			column.Cards = append(column.Cards, kanban.Card{Text: strings.Repeat("work ", k*4+1), Ticket: fmt.Sprint(k)})
		}
		many.Columns = append(many.Columns, column)
	}
	for name, d := range map[string]kanban.Diagram{
		"empty": {Title: "Nothing"}, "board": board(), "many": many,
		"long names": {Columns: []kanban.Column{{Title: strings.Repeat("long ", 40) + "title", Cards: []kanban.Card{
			{Text: strings.Repeat("w", 90), Assignee: strings.Repeat("name ", 30) + "end"}, {Text: "x\ny"},
		}}}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 200, 700} {
				s := image(t, d, width)
				inside(t, s)
				rects := s.Nodes()
				for i, b := range s.Boxes {
					if b.Parent != "" && !holds(rects[b.Parent], b.Rect) {
						t.Errorf("%s at %v is not in %s at %v", b.ID, b.Rect, b.Parent, rects[b.Parent])
					}
					for _, o := range s.Boxes[i+1:] {
						if b.ID != "" && o.ID != "" && b.Parent == o.Parent && cover(b.Rect, o.Rect) {
							t.Errorf("%s at %v covers %s at %v", b.ID, b.Rect, o.ID, o.Rect)
						}
					}
				}
				for _, x := range s.Texts {
					if x.Owner != "" && !holds(rects[x.Owner], x.Rect) {
						t.Errorf("%q at %v is not in %s at %v", x.Lines, x.Rect, x.Owner, rects[x.Owner])
					}
				}
				if !reflect.DeepEqual(image(t, d, width), s) {
					t.Error("a second drawing differs")
				}
			}
		})
	}
}

func TestEveryTextIsInTheOutputs(t *testing.T) {
	want := []string{"Kitchen", "To do", "Choose", "tiles", "wall", "Paint", "K-14", "Low", "Doing", "Pipes", "K-9", "Ana", "Very high", "Blocked"}
	page, err := svg.Render(t.Context(), board(), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if word := missing(string(page.Data), want); word != "" {
		t.Errorf("the SVG does not show %q", word)
	}
	for _, width := range []int{0, 30, 80} {
		shown := rows(t, board(), width)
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
	if _, err := svg.Render(ctx, board(), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestCardReadsTheSameOnSeveralLines(t *testing.T) {
	for _, card := range []string{"a[Buy a 19\" screen]", "Fix bug "} {
		one := read(t, "kanban\n  Todo\n    "+card+"@{ ticket: 12 }")
		several := read(t, "kanban\n  Todo\n    "+card+"@{\n      ticket: 12\n    }")
		if !reflect.DeepEqual(one, several) {
			t.Errorf("%s: got %+v on several lines, want %+v", card, several, one)
		}
	}
}
