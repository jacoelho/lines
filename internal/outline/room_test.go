package outline_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
)

func TestTextsLieInsideTheOutlineOfTheirShape(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := diagram.Medium{
		Measure: func(string, diagram.TextRole) diagram.Size { return diagram.Size{Width: 90, Height: 20} },
		Gap:     diagram.Size{Width: 20, Height: 20},
		Padding: diagram.Size{Width: 16, Height: 12},
	}
	for shape := flowchart.Rectangle; shape <= flowchart.EndDot; shape++ {
		if shape.Symbol() {
			continue
		}
		s, err := flowchart.Diagram{Nodes: []flowchart.Node{{ID: "a", Label: "text", Shape: shape}}}.Arrange(t.Context(), m, diagram.Options{})
		if err != nil {
			t.Fatal(err)
		}
		text := s.Texts[0].Rect
		text.X, text.Y = text.X+outline.Margin, text.Y+outline.Margin
		for _, e := range outline.Draw(s, face).Elements {
			if e.ID != "a" || len(e.Marks) == 0 {
				continue
			}
			front := e.Marks[0]
			for _, m := range e.Marks {
				if !m.Fill.None() {
					front = m
				}
			}
			if len(front.Path) == 0 || front.Fill.None() {
				continue
			}
			for _, p := range []outline.Point{
				{X: float64(text.X), Y: float64(text.Y)}, {X: float64(text.X + text.Width), Y: float64(text.Y)},
				{X: float64(text.X), Y: float64(text.Y + text.Height)}, {X: float64(text.X + text.Width), Y: float64(text.Y + text.Height)},
			} {
				if !inside(front.Path, p) {
					t.Errorf("shape %d: the corner %v of the text %+v is outside of the shape, box %+v", shape, p, text, s.Boxes[0].Rect)
				}
			}
		}
	}
}

// inside counts the sides of a closed path to the right of p.
func inside(path outline.Path, p outline.Point) bool {
	in := false
	var start, at outline.Point
	for _, s := range path {
		for _, to := range flat(s, start, at) {
			if s.Verb == outline.MoveTo {
				start = to
			} else if (at.Y > p.Y) != (to.Y > p.Y) && p.X < at.X+(p.Y-at.Y)/(to.Y-at.Y)*(to.X-at.X) {
				in = !in
			}
			at = to
		}
	}
	return in
}
