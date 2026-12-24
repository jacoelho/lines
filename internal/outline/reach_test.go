package outline_test

import (
	"math"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
)

func TestLinesEndOnTheOutlineOfTheirShape(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	const strokeWidth = 1.5
	shapes := map[string]diagram.Shape{
		"rounded": diagram.Rounded, "stadium": diagram.Stadium, "cylinder": diagram.Cylinder, "circle": diagram.Circle,
		"diamond": diagram.Diamond, "hexagon": diagram.Hexagon, "parallelogram": diagram.Parallelogram,
		"start dot": diagram.StartDot, "end dot": diagram.EndDot,
	}
	for name, shape := range shapes {
		sizes := map[string]diagram.Size{"wide": {Width: 120, Height: 48}, "tall": {Width: 60, Height: 144}}
		if shape == diagram.StartDot || shape == diagram.EndDot {
			sizes = map[string]diagram.Size{"square": {Width: 24, Height: 24}}
		}
		for form, size := range sizes {
			t.Run(name+" "+form, func(t *testing.T) {
				for _, ends := range linesFrom(size) {
					p, err := outline.Draw(diagram.Scene{
						Size:  size,
						Boxes: []diagram.Box{{ID: "a", Shape: shape, Rect: diagram.Rect{Width: size.Width, Height: size.Height}}},
						Lines: []diagram.Line{{ID: "l", From: "a", Points: ends}},
					}, face)
					if err != nil {
						t.Fatal(err)
					}
					var border, line outline.Path
					for _, e := range p.Elements {
						switch e.ID {
						case "a":
							border = e.Marks[0].Path
						case "l":
							line = e.Marks[0].Path
						}
					}
					if off := distance(border, line[0].Points[0]); off > strokeWidth {
						t.Errorf("the line from %v starts %.1f units from the outline", ends[0], off)
					}
				}
			})
		}
	}
}

// linesFrom returns straight lines that leave a rectangle at every grid step of its sides.
func linesFrom(size diagram.Size) [][]diagram.Point {
	const step, length = 6, 60
	var all [][]diagram.Point
	for x := step; x < size.Width; x += step {
		all = append(all, []diagram.Point{{X: x}, {X: x, Y: -length}}, []diagram.Point{{X: x, Y: size.Height}, {X: x, Y: size.Height + length}})
	}
	for y := step; y < size.Height; y += step {
		all = append(all, []diagram.Point{{Y: y}, {X: -length, Y: y}}, []diagram.Point{{X: size.Width, Y: y}, {X: size.Width + length, Y: y}})
	}
	return all
}

// distance returns how far p is from a closed path.
func distance(path outline.Path, p outline.Point) float64 {
	least := math.Inf(1)
	var start, at outline.Point
	to := func(q outline.Point) {
		dx, dy := q.X-at.X, q.Y-at.Y
		part := 0.0
		if square := dx*dx + dy*dy; square > 0 {
			part = min(1, max(0, ((p.X-at.X)*dx+(p.Y-at.Y)*dy)/square))
		}
		least = min(least, math.Hypot(p.X-at.X-part*dx, p.Y-at.Y-part*dy))
		at = q
	}
	for _, s := range path {
		switch s.Verb {
		case outline.MoveTo:
			start, at = s.Points[0], s.Points[0]
		case outline.LineTo:
			to(s.Points[0])
		case outline.CurveTo:
			const pieces = 32
			a, b, c, d := at, s.Points[0], s.Points[1], s.Points[2]
			for i := 1; i <= pieces; i++ {
				v := float64(i) / pieces
				u := 1 - v
				to(outline.Point{
					X: u*u*u*a.X + 3*u*u*v*b.X + 3*u*v*v*c.X + v*v*v*d.X,
					Y: u*u*u*a.Y + 3*u*u*v*b.Y + 3*u*v*v*c.Y + v*v*v*d.Y,
				})
			}
		case outline.Close:
			to(start)
		}
	}
	return least
}
