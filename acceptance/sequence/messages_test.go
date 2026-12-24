package sequence_test

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/sequence"
	"github.com/jacoelho/lines/render/terminal"
)

func TestMessagesFollowTheirOrder(t *testing.T) {
	plain := drawing.Sample(t, "messages")
	inGo := func(rows sequence.Rows) diagram.Diagram {
		return sequence.Diagram{Rows: rows, Steps: []sequence.Step{
			sequence.Message{From: "Bob", To: "Alice", Text: "Hi"},
			sequence.Message{From: "Alice", To: "Carl", Text: "Go", Line: sequence.Dotted},
			sequence.Message{From: "Carl", To: "Carl", Text: "validate"},
		}}
	}
	for _, c := range []struct {
		name    string
		diagram diagram.Diagram
		order   []string
		rows    int
	}{
		{"plain", parse(t, plain), []string{"Bob", "Alice", "Carl"}, 2},
		{"declared", parse(t, strings.Replace(plain, "sequenceDiagram\n", "sequenceDiagram\n  participant Alice\n", 1)), []string{"Alice", "Bob", "Carl"}, 2},
		{"init", parse(t, "%%{init: {\"sequence\": {\"mirrorActors\": false}}}%%\n"+plain), []string{"Bob", "Alice", "Carl"}, 1},
		{"front matter", parse(t, "---\nconfig:\n  sequence:\n    mirrorActors: false\n---\n"+plain), []string{"Bob", "Alice", "Carl"}, 1},
		{"Go", inGo(sequence.TopOnly), []string{"Bob", "Alice", "Carl"}, 1},
		{"Go mirrored", inGo(sequence.TopAndBottom), []string{"Bob", "Alice", "Carl"}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, ok := c.diagram.(sequence.Diagram); !ok {
				t.Fatalf("got a %T, want a sequence.Diagram", c.diagram)
			}
			renderAll(t, c.diagram)
			s := arrange(t, c.diagram)
			checkMessages(t, s)
			checkParticipants(t, s, c.order, c.rows)

			var scenes [2]diagram.Scene
			for i, seed := range []uint64{1, 7} {
				var err error
				if scenes[i], err = c.diagram.Arrange(t.Context(), imageMedium(), diagram.Options{Seeds: []uint64{seed}}); err != nil {
					t.Fatalf("Arrange with seed %d failed: %v", seed, err)
				}
			}
			if !reflect.DeepEqual(scenes[0], scenes[1]) {
				t.Errorf("seeds 1 and 7 give different scenes\n1: %+v\n7: %+v", scenes[0], scenes[1])
			}
		})
	}

	t.Run("content", func(t *testing.T) {
		s := arrange(t, parse(t, plain))
		s.Lines = messages(s)
		got, want := drawing.FromScene(s), expected
		boxes := func(d drawing.Drawing) map[string]int {
			count := map[string]int{}
			for _, b := range d.Boxes {
				count[b.ID]++
			}
			return count
		}
		edges := func(d drawing.Drawing) map[string]int {
			count := map[string]int{}
			for _, e := range d.Edges {
				count[e.From+" to "+e.To]++
			}
			return count
		}
		same(t, "participant", boxes(got), boxes(want))
		same(t, "message", edges(got), edges(want))
		same(t, "word", words(got.Texts), words(want.Texts))
	})
}

func checkMessages(t *testing.T, s diagram.Scene) {
	t.Helper()
	last, lastTop := "", 0
	for _, ends := range [][2]string{{"Bob", "Alice"}, {"Alice", "Carl"}, {"Carl", "Carl"}} {
		var found []diagram.Line
		for _, l := range messages(s) {
			if l.From == ends[0] && l.To == ends[1] {
				found = append(found, l)
			}
		}
		if len(found) != 1 {
			t.Fatalf("got %d messages from %s to %s, want 1", len(found), ends[0], ends[1])
		}
		name := ends[0] + " to " + ends[1]
		top, _ := heights(found[0])
		if last != "" && top <= lastTop {
			t.Errorf("message %s is at height %d, want it below %s at %d", name, top, last, lastTop)
		}
		last, lastTop = name, top

		if ends[0] == ends[1] {
			column := columns(s, "Carl")["Carl"]
			if len(column) == 0 {
				t.Fatal("no box for Carl")
			}
			middle, right := centre(column[0]), false
			for _, p := range found[0].Points {
				if p.X < middle {
					t.Errorf("the message of Carl to itself has point %v, want none left of its centre at %d", p, middle)
				}
				right = right || p.X > middle+1
			}
			if !right {
				t.Errorf("the message of Carl to itself has points %v, want one right of its centre at %d", found[0].Points, middle)
			}
		}
	}
}

func checkParticipants(t *testing.T, s diagram.Scene, order []string, rows int) {
	t.Helper()
	first, last := 1<<30, -1<<30
	for _, l := range messages(s) {
		top, bottom := heights(l)
		first, last = min(first, top), max(last, bottom)
	}
	found := columns(s, order...)
	for i, id := range order {
		boxes := found[id]
		if len(boxes) != rows {
			t.Fatalf("got %d boxes for %s, want %d", len(boxes), id, rows)
		}
		if bottom := boxes[0].Y + boxes[0].Height; bottom > first {
			t.Errorf("the box of %s ends at %d, want it above all messages, which start at %d", id, bottom, first)
		}
		if rows == 2 {
			if boxes[1].Y < last {
				t.Errorf("the second box of %s starts at %d, want it below all messages, which end at %d", id, boxes[1].Y, last)
			}
			if a, b := centre(boxes[0]), centre(boxes[1]); a != b {
				t.Errorf("the boxes of %s have centres %d and %d, want them equal", id, a, b)
			}
		}
		if i > 0 && centre(found[order[i-1]][0]) >= centre(boxes[0]) {
			t.Errorf("%s is at %d and %s at %d, want %s on the left",
				order[i-1], centre(found[order[i-1]][0]), id, centre(boxes[0]), order[i-1])
		}
	}
}

func TestWideSequenceIsWrappedToTheTerminal(t *testing.T) {
	names := []string{"Shop", "Cart", "Bill", "Bank", "Post", "Mail"}
	texts := []string{
		"amber beach cabin dance eagle flame",
		"grape horse ivory jelly knife lemon",
		"mango night ocean piano queen river",
		"sugar table uncle video water xenon",
		"yacht zebra acorn bread chair dream",
	}
	d := sequence.Diagram{}
	for i, text := range texts {
		d.Steps = append(d.Steps, sequence.Message{From: names[i], To: names[i+1], Text: text})
	}

	natural, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatalf("terminal.Render with width 0 failed: %v", err)
	}
	if natural.Size.Width <= 120 {
		t.Errorf("width 0 gives %d columns, want more than 120", natural.Size.Width)
	}

	fitted, err := terminal.Render(t.Context(), d, terminal.Options{Width: 120})
	if err != nil {
		t.Fatalf("terminal.Render with width 120 failed: %v", err)
	}
	picture := strings.Join(fitted.Lines, "\n")
	if fitted.Size.Width > 120 {
		t.Errorf("width 120 gives %d columns, want at most 120:\n%s", fitted.Size.Width, picture)
	}
	for i, line := range fitted.Lines {
		if width := utf8.RuneCountInString(line); width > 120 {
			t.Errorf("width 120 gives %d columns in row %d, want at most 120:\n%s", width, i, picture)
		}
	}
	for i, name := range names {
		if _, ok := fitted.Nodes[name]; !ok {
			t.Fatalf("participant %s has no cells:\n%s", name, picture)
		}
		if i > 0 && fitted.Nodes[names[i-1]].X >= fitted.Nodes[name].X {
			t.Errorf("%s starts at column %d and %s at %d, want %s on the left:\n%s",
				names[i-1], fitted.Nodes[names[i-1]].X, name, fitted.Nodes[name].X, names[i-1], picture)
		}
	}
	for word := range strings.FieldsSeq(strings.Join(texts, " ")) {
		if !strings.Contains(picture, word) {
			t.Errorf("the word %s is missing:\n%s", word, picture)
		}
	}
}
