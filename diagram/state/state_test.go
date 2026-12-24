package state_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
)

func arrange(t *testing.T, text string) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDashedLineJoinsANoteToItsState(t *testing.T) {
	for side, before := range map[string]bool{"left": true, "right": false} {
		t.Run(side, func(t *testing.T) {
			s := arrange(t, "stateDiagram-v2\n  [*] --> Idle\n  Idle --> [*]\n  note "+side+" of Idle : waits")
			boxes := map[string]diagram.Box{}
			note := ""
			for _, b := range s.Boxes {
				boxes[b.ID] = b
				if b.Shape == diagram.Note {
					note = b.ID
				}
			}
			found := 0
			for _, l := range s.Lines {
				if l.From != note && l.To != note {
					continue
				}
				found++
				if l.From != "Idle" && l.To != "Idle" || l.Stroke != diagram.Dashed || l.Head != diagram.NoMarker || l.Tail != diagram.NoMarker {
					t.Errorf("got the line %+v, want a dashed one to Idle without markers", l)
				}
			}
			if found != 1 {
				t.Errorf("got %d lines at the note, want 1", found)
			}
			if got := boxes[note].Rect.X < boxes["Idle"].Rect.X; got != before {
				t.Errorf("the note at %v is on the wrong side of Idle at %v", boxes[note].Rect, boxes["Idle"].Rect)
			}
		})
	}
}

const backup = `stateDiagram-v2
  state decide <<choice>>
  state split <<fork>>
  state together <<join>>
  [*] --> Check
  note right of Check : Runs every night
  Check --> decide
  decide --> Failed : errors
  decide --> split : clean
  split --> Copy
  split --> Index
  Copy --> together
  Index --> together
  together --> [*]
  Failed --> [*]`

// ends returns the points where lines meet the boxes of a shape, by box.
func ends(s diagram.Scene, shape diagram.Shape) map[string][]diagram.Point {
	met := map[string][]diagram.Point{}
	for _, b := range s.Boxes {
		for _, l := range s.Lines {
			if b.Shape == shape && l.From == b.ID {
				met[b.ID] = append(met[b.ID], l.Points[0])
			}
			if b.Shape == shape && l.To == b.ID {
				met[b.ID] = append(met[b.ID], l.Points[len(l.Points)-1])
			}
		}
	}
	return met
}

func TestLinesMeetTheLongSidesOfABar(t *testing.T) {
	s := arrange(t, backup)
	met := ends(s, diagram.Bar)
	if len(met) != 2 {
		t.Fatalf("lines meet %d bars, want 2", len(met))
	}
	for _, b := range s.Boxes {
		r := b.Rect
		for _, p := range met[b.ID] {
			onEnd := p.X <= r.X || p.X >= r.X+r.Width
			if r.Height > r.Width {
				onEnd = p.Y <= r.Y || p.Y >= r.Y+r.Height
			}
			if onEnd {
				t.Errorf("a line meets the bar %v at %v, on a short side", r, p)
			}
		}
	}
}

func TestEachLineHasItsOwnCornerOfAChoice(t *testing.T) {
	for name, text := range map[string]string{
		"no direction": backup,
		"downwards":    strings.Replace(backup, "stateDiagram-v2", "stateDiagram-v2\n  direction TB", 1),
	} {
		t.Run(name, func(t *testing.T) {
			s := arrange(t, text)
			for _, b := range s.Boxes {
				taken := map[diagram.Point]bool{}
				for _, p := range ends(s, diagram.Diamond)[b.ID] {
					if 2*(p.X-b.Rect.X) != b.Rect.Width && 2*(p.Y-b.Rect.Y) != b.Rect.Height {
						t.Errorf("a line meets the choice %v at %v, beside a corner", b.Rect, p)
					}
					if taken[p] {
						t.Errorf("two lines meet the choice at %v", p)
					}
					taken[p] = true
				}
			}
		})
	}
}
