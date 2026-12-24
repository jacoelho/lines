package outline_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
)

func TestTextsAndOtherLinesLeaveRoomForMarkers(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"crow's feet across": "erDiagram\n  direction LR\n  A |o--o{ B : has\n",
		"crow's feet down":   "erDiagram\n  direction TB\n  A |o--o{ B : has\n",
		"arrow":              "flowchart TB\n  a -->|go| b\n",
		"diamonds":           "classDiagram\n  direction TB\n  Order *-- Line : holds\n  Order o-- Tag\n  Order <|-- Sale\n",
	} {
		t.Run(name, func(t *testing.T) {
			d, err := mermaid.Parse(text, mermaid.Options{})
			if err != nil {
				t.Fatal(err)
			}
			m := outline.Medium(face)
			s, err := d.Arrange(t.Context(), m, diagram.Options{})
			if err != nil {
				t.Fatal(err)
			}
			type sign struct {
				line string
				rect diagram.Rect
			}
			var signs []sign
			for _, l := range s.Lines {
				last := len(l.Points) - 1
				for _, end := range []struct {
					marker   diagram.Marker
					tip, way diagram.Point
				}{{l.Tail, l.Points[0], l.Points[1]}, {l.Head, l.Points[last], l.Points[last-1]}} {
					if end.marker != diagram.NoMarker {
						signs = append(signs, sign{l.ID, signRect(m.MarkerSize(end.marker), end.tip, end.way)})
					}
				}
			}
			for i, a := range signs {
				for _, text := range s.Texts {
					if text.Owner == a.line && overlap(a.rect, text.Rect) {
						t.Errorf("the text %q at %+v covers the marker of %s at %+v", text.Lines, text.Rect, a.line, a.rect)
					}
				}
				for _, b := range signs[:i] {
					if overlap(a.rect, b.rect) {
						t.Errorf("the markers of %s at %+v and of %s at %+v overlap", a.line, a.rect, b.line, b.rect)
					}
				}
			}
		})
	}
}

// signRect returns the room of a marker whose tip is at one point, on a line that goes on to another.
func signRect(size diagram.Size, tip, way diagram.Point) diagram.Rect {
	across, along := size.Width, size.Height
	switch {
	case way.X > tip.X:
		return diagram.Rect{X: tip.X, Y: tip.Y - across/2, Width: along, Height: across}
	case way.X < tip.X:
		return diagram.Rect{X: tip.X - along, Y: tip.Y - across/2, Width: along, Height: across}
	case way.Y > tip.Y:
		return diagram.Rect{X: tip.X - across/2, Y: tip.Y, Width: across, Height: along}
	}
	return diagram.Rect{X: tip.X - across/2, Y: tip.Y - along, Width: across, Height: along}
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}
