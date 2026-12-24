package state_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/state"
	"github.com/jacoelho/lines/render/terminal"
)

func dots(s diagram.Scene, shape diagram.Shape, parent string) []diagram.Box {
	var found []diagram.Box
	for _, b := range s.Boxes {
		if b.Shape == shape && b.Parent == parent {
			found = append(found, b)
		}
	}
	return found
}

func TestEachLevelHasItsOwnStartAndEnd(t *testing.T) {
	d := parse(t, `stateDiagram-v2
  [*] --> Idle
  Idle --> Active : go
  Active --> [*]
  state Active {
    [*] --> Run
    Run --> [*]
  }
`)
	if _, ok := d.(state.Diagram); !ok {
		t.Fatalf("got a %T, want a state.Diagram", d)
	}
	renderAll(t, d)
	s := arrange(t, d)

	active := box(t, s, "Active").Rect
	for _, parent := range []string{"", "Active"} {
		for _, c := range []struct {
			name  string
			shape diagram.Shape
		}{{"StartDot", diagram.StartDot}, {"EndDot", diagram.EndDot}} {
			found := dots(s, c.shape, parent)
			if len(found) != 1 {
				t.Errorf("got %d boxes %s with parent %q, want 1", len(found), c.name, parent)
			}
			for _, b := range found {
				if within := inside(b.Rect, active); within != (parent == "Active") {
					t.Errorf("%s with parent %q at %+v: inside Active %+v is %v", c.name, parent, b.Rect, active, within)
				}
			}
		}
	}
	if run := box(t, s, "Run").Rect; !inside(run, active) {
		t.Errorf("Run %+v is not inside Active %+v", run, active)
	}
	if texts := drawing.FromScene(s).Texts; !slices.Contains(texts, "go") {
		t.Errorf("got texts %q, want the label go", texts)
	}
}

func TestRegionsStandSideBySide(t *testing.T) {
	s := arrange(t, parse(t, drawing.Sample(t, "state")))

	lamps := []diagram.Rect{box(t, s, "LampOff").Rect, box(t, s, "LampOn").Rect}
	fans := []diagram.Rect{box(t, s, "FanOff").Rect, box(t, s, "FanOn").Rect}
	for _, dot := range dots(s, diagram.StartDot, "Active") {
		for _, l := range s.Lines {
			switch {
			case l.From == dot.ID && l.To == "LampOff":
				lamps = append(lamps, dot.Rect)
			case l.From == dot.ID && l.To == "FanOff":
				fans = append(fans, dot.Rect)
			}
		}
	}
	if len(lamps) != 3 || len(fans) != 3 {
		t.Fatalf("got %d boxes in the lamp region and %d in the fan region, want 3 and 3, each with a start dot", len(lamps), len(fans))
	}
	left, right := lamps[0].X+lamps[0].Width, fans[0].X
	for i := range lamps {
		left, right = max(left, lamps[i].X+lamps[i].Width), min(right, fans[i].X)
	}
	if left > right {
		t.Errorf("the lamp region ends at %d and the fan region starts at %d, want it left of the fan region", left, right)
	}
	dividers := 0
	for _, l := range s.Lines {
		if l.From != "" || l.To != "" || l.Stroke != diagram.Dashed || len(l.Points) != 2 {
			continue
		}
		if a, b := l.Points[0], l.Points[1]; a.X == b.X && a.Y != b.Y && a.X >= left && a.X <= right {
			dividers++
		}
	}
	if dividers != 1 {
		t.Errorf("got %d vertical dashed lines between %d and %d, want 1; lines are %+v", dividers, left, right, s.Lines)
	}

	for id, want := range map[string]diagram.Shape{"pick": diagram.Diamond, "split": diagram.Bar, "meet": diagram.Bar} {
		if got := box(t, s, id).Shape; got != want {
			t.Errorf("%s has shape %v, want %v", id, got, want)
		}
	}
	idle, _ := drawing.FromScene(s).Box("Idle")
	if got := strings.Join(idle.Texts, " "); got != "Waiting for work" {
		t.Errorf("Idle shows %q, want %q", got, "Waiting for work")
	}

	var note diagram.Box
	for _, text := range s.Texts {
		if strings.Join(text.Lines, " ") == "waiting" {
			note = box(t, s, text.Owner)
		}
	}
	if note.ID == "" {
		t.Fatal("no box shows the note waiting")
	}
	if edge := idle.X + idle.Width; float64(note.Rect.X) < edge {
		t.Errorf("the note starts at %d, want it right of Idle, which ends at %v", note.Rect.X, edge)
	}

	sameStates(t, drawing.FromScene(s), expected, note.ID)
}

func TestTransitionsBetweenRegionsLeaveThemSideBySide(t *testing.T) {
	s := arrange(t, parse(t, "stateDiagram-v2\nstate S {\n  a --> b\n  --\n  c --> d\n  b --> c\n}\n"))
	left := max(box(t, s, "a").Rect.X+box(t, s, "a").Rect.Width, box(t, s, "b").Rect.X+box(t, s, "b").Rect.Width)
	right := min(box(t, s, "c").Rect.X, box(t, s, "d").Rect.X)
	dividers := 0
	for _, l := range s.Lines {
		if l.From == "" && l.To == "" && l.Points[0].X > left && l.Points[0].X < right {
			dividers++
		}
	}
	if dividers != 1 {
		t.Errorf("got %d dividers between the regions, which end at %d and start at %d, want 1", dividers, left, right)
	}
}

func TestNotesAndDotsKeepApartFromStatesWithTheirNames(t *testing.T) {
	d := state.Diagram{
		States:      []state.State{{ID: "A"}, {ID: "A note 1"}, {ID: "[*]start"}},
		Transitions: []state.Transition{{From: state.StartEnd, To: "A"}},
		Notes:       []state.Note{{State: "A", Text: "x"}},
	}
	if s := arrange(t, d); len(s.Boxes) != 5 {
		t.Errorf("got %d boxes, want 3 states, a dot and a note", len(s.Boxes))
	}
}

func TestNoteKeepsItsSideWhenTheDiagramTurns(t *testing.T) {
	d := parse(t, "stateDiagram-v2\ndirection LR\nA --> B\nB --> C\nC --> D\nD --> E\nnote left of A: hello\n")
	out, err := terminal.Render(t.Context(), d, terminal.Options{Width: 30})
	if err != nil {
		t.Fatal(err)
	}
	if a, e := out.Nodes["A"], out.Nodes["E"]; e.Y <= a.Y {
		t.Fatalf("A is at %+v and E at %+v, want the diagram to lead down", a, e)
	}
	for id, r := range out.Nodes {
		if strings.Contains(id, "note") && r.X+r.Width > out.Nodes["A"].X {
			t.Errorf("the note at %+v is not left of A at %+v", r, out.Nodes["A"])
		}
	}
}

// sameStates compares dots by kind and parent, because their IDs are not part of the contract. A line from a
// state to its note is no transition.
func sameStates(t *testing.T, got, want drawing.Drawing, noteID string) {
	t.Helper()
	contents := func(d drawing.Drawing) (boxes, edges map[string]int) {
		boxes, edges = map[string]int{}, map[string]int{}
		names, notes := map[string]string{}, map[string]bool{}
		for _, b := range d.Boxes {
			switch {
			case b.Kind == "note" || b.ID == noteID:
				notes[b.ID] = true
				continue
			case b.Kind == "start" || b.Kind == "end":
				names[b.ID] = b.Kind
			default:
				names[b.ID] = b.Kind + " " + b.ID
			}
			names[b.ID] += " in " + b.Parent
			boxes[names[b.ID]]++
		}
		for _, e := range d.Edges {
			if !notes[e.From] && !notes[e.To] {
				edges[names[e.From]+" to "+names[e.To]]++
			}
		}
		return boxes, edges
	}
	gotBoxes, gotEdges := contents(got)
	wantBoxes, wantEdges := contents(want)
	same(t, "box", gotBoxes, wantBoxes)
	same(t, "edge", gotEdges, wantEdges)
	same(t, "word", words(got.Texts), words(want.Texts))
}
