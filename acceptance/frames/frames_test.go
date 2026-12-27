package frames_test

import (
	"bytes"
	"fmt"
	imagepng "image/png"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/class"
	"github.com/jacoelho/lines/diagram/entity"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/diagram/sequence"
	"github.com/jacoelho/lines/diagram/state"
)

// ownerOf returns the ID of the box or line that shows word.
func ownerOf(t *testing.T, s diagram.Scene, word string) string {
	t.Helper()
	for _, r := range rows(s) {
		if slices.Contains(strings.Fields(r.text), word) {
			return r.owner
		}
	}
	t.Fatalf("no text shows %q", word)
	return ""
}

func boxShowing(t *testing.T, s diagram.Scene, word string) diagram.Box {
	t.Helper()
	id := ownerOf(t, s, word)
	for _, b := range s.Boxes {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("the text %q belongs to %q, want a box", word, id)
	return diagram.Box{}
}

func messageShowing(t *testing.T, s diagram.Scene, word string) diagram.Line {
	t.Helper()
	id := ownerOf(t, s, word)
	for _, l := range messages(s) {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("the text %q belongs to %q, want a message", word, id)
	return diagram.Line{}
}

func TestFramesNestAndMessagesAreNumbered(t *testing.T) {
	s := arrange(t, parse(t, drawing.Sample(t, "frames")))

	loop, alt := boxShowing(t, s, "loop"), boxShowing(t, s, "alt")
	if alt.Parent != loop.ID || !inside(alt.Rect, loop.Rect) {
		t.Errorf("alt %+v with parent %q is not inside loop %+v with ID %q", alt.Rect, alt.Parent, loop.Rect, loop.ID)
	}
	for _, word := range []string{"Go", "Stop"} {
		message := messageShowing(t, s, word)
		for name, frame := range map[string]diagram.Rect{"alt": alt.Rect, "loop": loop.Rect} {
			for _, p := range message.Points {
				if !inside(diagram.Rect{X: p.X, Y: p.Y}, frame) {
					t.Errorf("message %s has point %v outside the %s frame %+v", word, p, name, frame)
				}
			}
			for _, text := range s.Texts {
				if text.Owner == message.ID && !inside(text.Rect, frame) {
					t.Errorf("text %q of message %s at %+v is outside the %s frame %+v", text.Lines, word, text.Rect, name, frame)
				}
			}
		}
	}
	if ok, bad := rowWith(t, s, "[ok]"), rowWith(t, s, "[bad]"); bad.y <= ok.y {
		t.Errorf("[bad] is at height %d, want it below [ok] at %d", bad.y, ok.y)
	}
	for i, word := range []string{"Hi", "Go", "Stop", "One", "Two", "Three", "Four", "Five", "Six"} {
		id, number := messageShowing(t, s, word).ID, strconv.Itoa(i+1)
		var shown []string
		for _, r := range rows(s) {
			if r.owner == id {
				shown = append(shown, strings.Fields(r.text)...)
			}
		}
		if !slices.Contains(shown, number) {
			t.Errorf("message %s shows %q, want the number %s", word, shown, number)
		}
	}
	for _, kind := range []string{"opt", "par", "critical", "break"} {
		if shape := boxShowing(t, s, kind).Shape; shape != diagram.Container {
			t.Errorf("the box with the word %s has shape %v, want Container (%v)", kind, shape, diagram.Container)
		}
	}

	sameSequence(t, s, expected)
}

func sameSequence(t *testing.T, s diagram.Scene, want drawing.Drawing) {
	t.Helper()
	participants := []string{"Bob", "Alice", "Carl"}
	s.Lines = messages(s)
	got := drawing.FromScene(s)

	edges := func(d drawing.Drawing) map[string]int {
		count := map[string]int{}
		for _, e := range d.Edges {
			count[e.From+" to "+e.To]++
		}
		return count
	}
	same(t, "message", edges(got), edges(want))
	same(t, "word", words(got.Texts), words(want.Texts))

	// Frames have no names in the text, so their words identify them.
	frames := func(d drawing.Drawing) map[string]int {
		shown := map[string]string{"": "nothing"}
		for _, b := range d.Boxes {
			if b.Kind == "container" || b.Kind == "frame" {
				shown[b.ID] = strings.Join(slices.Sorted(maps.Keys(words(b.Texts))), " ")
			}
		}
		count := map[string]int{}
		for _, b := range d.Boxes {
			if b.Kind == "container" || b.Kind == "frame" {
				count[shown[b.ID]+" in "+shown[b.Parent]]++
			}
		}
		return count
	}
	same(t, "frame", frames(got), frames(want))

	lowest := 0
	for _, b := range s.Boxes {
		if !slices.Contains(participants, b.ID) {
			lowest = max(lowest, b.Rect.Y+b.Rect.Height)
		}
	}
	found := columns(s, participants...)
	for _, id := range participants {
		if len(found[id]) != 2 {
			t.Errorf("got %d boxes for %s, want 2", len(found[id]), id)
			continue
		}
		if found[id][1].Y < lowest {
			t.Errorf("the second box of %s starts at %d, want it below all frames and notes, which end at %d", id, found[id][1].Y, lowest)
		}
	}
}

func TestActivationAndNotesStandAtTheirParticipants(t *testing.T) {
	s := arrange(t, parse(t, `sequenceDiagram
  activate Bob
  Bob->>Alice: Ping
  Alice-->>Bob: Pong
  deactivate Bob
  Note over Bob,Alice: hold
  Note right of Alice: done
`))
	found := columns(s, "Bob", "Alice")
	if len(found["Bob"]) == 0 || len(found["Alice"]) == 0 {
		t.Fatalf("got boxes %+v, want Bob and Alice", s.Boxes)
	}
	bob, alice := centre(found["Bob"][0]), centre(found["Alice"][0])
	first, _ := heights(messageShowing(t, s, "Ping"))
	_, last := heights(messageShowing(t, s, "Pong"))

	var bars []diagram.Rect
	for _, b := range s.Boxes {
		if b.Shape == diagram.Activation {
			bars = append(bars, b.Rect)
		}
	}
	if len(bars) != 1 {
		t.Fatalf("got bars %+v, want 1", bars)
	}
	if bar := bars[0]; bar.X > bob || bar.X+bar.Width < bob {
		t.Errorf("the bar %+v is not on the lifeline of Bob at %d", bar, bob)
	}
	if bar := bars[0]; bar.Y > first || bar.Y+bar.Height < last {
		t.Errorf("the bar %+v does not cover the messages from %d to %d", bar, first, last)
	}

	hold, done := boxShowing(t, s, "hold").Rect, boxShowing(t, s, "done").Rect
	if hold.X > min(bob, alice) || hold.X+hold.Width < max(bob, alice) {
		t.Errorf("the note hold %+v does not cover the centres of Bob at %d and Alice at %d", hold, bob, alice)
	}
	if done.X < alice {
		t.Errorf("the note done %+v is not right of the centre of Alice at %d", done, alice)
	}
	for name, note := range map[string]diagram.Rect{"hold": hold, "done": done} {
		if note.Y < last {
			t.Errorf("the note %s starts at %d, want it below the messages, which end at %d", name, note.Y, last)
		}
	}
}

func TestDeepActivationsLeaveRoomForWhatIsBesideThem(t *testing.T) {
	s := arrange(t, parse(t, "sequenceDiagram\nparticipant A\nparticipant B\n"+strings.Repeat("activate A\n", 12)+
		"A->>B: over\nA->>A: self\nNote right of A: beside\n"+strings.Repeat("deactivate A\n", 12)))

	right := 0
	for _, b := range s.Boxes {
		if b.Shape == diagram.Activation {
			right = max(right, b.Rect.X+b.Rect.Width)
		}
	}
	other := centre(columns(s, "B")["B"][0])
	over := messageShowing(t, s, "over").Points
	if from, to := over[0].X, over[len(over)-1].X; from < right || to <= from {
		t.Errorf("the message runs from %d to %d, want it to start right of the bars, which end at %d, and to lead right", from, to, right)
	}
	if note := boxShowing(t, s, "beside").Rect; note.X < right || note.X+note.Width > other {
		t.Errorf("the note %+v is not between the bars, which end at %d, and the lifeline of B at %d", note, right, other)
	}
	for _, text := range s.Texts {
		if strings.Join(text.Lines, " ") == "self" && (text.Rect.X < right || text.Rect.X+text.Rect.Width > other) {
			t.Errorf("the text self %+v is not between the bars, which end at %d, and the lifeline of B at %d", text.Rect, right, other)
		}
	}
}

func TestNoteLeavesRoomForDeepActivationsOnTheLifelineBefore(t *testing.T) {
	for _, note := range []string{"Note left of B: beside", "Note over B: beside a long text", "Note over B,C: beside"} {
		s := arrange(t, parse(t, "sequenceDiagram\nparticipant A\nparticipant B\nparticipant C\n"+strings.Repeat("activate A\n", 12)+
			note+"\n"+strings.Repeat("deactivate A\n", 12)))
		right := 0
		for _, b := range s.Boxes {
			if b.Shape == diagram.Activation {
				right = max(right, b.Rect.X+b.Rect.Width)
			}
		}
		if box := boxShowing(t, s, "beside").Rect; box.X < right {
			t.Errorf("%s: the note starts at %d, and the bars end at %d", note, box.X, right)
		}
	}
}

func TestEveryKindIsDrawnInEveryOutput(t *testing.T) {
	for _, c := range []struct {
		text  string
		want  diagram.Diagram
		names []string
	}{
		{
			"flowchart LR\n  shopper --> basket\n  subgraph cloud\n    basket --> till[(Payments)]\n  end\n",
			flowchart.Diagram{}, []string{"shopper", "basket", "cloud", "Payments"},
		},
		{
			"sequenceDiagram\n  Dora->>Emil: Hi\n  loop daily\n    Emil-->>Dora: Yes\n  end\n  Note right of Emil: done\n",
			sequence.Diagram{}, []string{"Dora", "Emil"},
		},
		{
			"classDiagram\n  Vehicle <|-- Truck\n  Fleet \"1\" *-- \"many\" Vehicle : owns\n  namespace garage {\n    class Lift\n  }\n",
			class.Diagram{}, []string{"Vehicle", "Truck", "Fleet", "garage", "Lift"},
		},
		{
			"stateDiagram-v2\n  [*] --> Parked\n  Parked --> Moving : drive\n  state Moving {\n    [*] --> Slow\n    Slow --> Fast\n  }\n",
			state.Diagram{}, []string{"Parked", "Moving", "Slow", "Fast"},
		},
		{
			"erDiagram\n  AUTHOR ||--o{ BOOK : writes\n  BOOK {\n    string isbn PK\n  }\n",
			entity.Diagram{}, []string{"AUTHOR", "BOOK", "isbn"},
		},
	} {
		t.Run(fmt.Sprintf("%T", c.want), func(t *testing.T) {
			d := parse(t, c.text)
			if got, want := reflect.TypeOf(d), reflect.TypeOf(c.want); got != want {
				t.Fatalf("got a %v, want a %v", got, want)
			}
			o := renderAll(t, d)
			if _, err := imagepng.Decode(bytes.NewReader(o.png.Data)); err != nil {
				t.Errorf("PNG does not decode: %v", err)
			}
			for output, shown := range map[string]string{
				"SVG":      svgText(t, o.svg.Data),
				"terminal": strings.Join(o.terminal.Lines, "\n"),
			} {
				for _, name := range c.names {
					if !strings.Contains(shown, name) {
						t.Errorf("%s does not show %s:\n%s", output, name, shown)
					}
				}
			}
		})
	}
}
