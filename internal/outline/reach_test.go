package outline_test

import (
	"math"
	"testing"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
)

func TestLinesEndOnTheOutlineOfTheirShape(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	const strokeWidth = 1.5
	shapes := map[string]lines.Shape{
		"rounded": lines.Rounded, "stadium": lines.Stadium, "cylinder": lines.Cylinder, "circle": lines.Circle,
		"diamond": lines.Diamond, "hexagon": lines.Hexagon, "parallelogram": lines.Parallelogram,
		"start dot": lines.StartDot, "end dot": lines.EndDot,
	}
	for name, shape := range shapes {
		sizes := map[string]lines.Size{"wide": {Width: 120, Height: 48}, "tall": {Width: 60, Height: 144}}
		if shape == lines.StartDot || shape == lines.EndDot {
			sizes = map[string]lines.Size{"square": {Width: 24, Height: 24}}
		}
		for form, size := range sizes {
			t.Run(name+" "+form, func(t *testing.T) {
				for _, ends := range linesFrom(size) {
					p, err := outline.Draw(lines.Scene{
						Size:  size,
						Boxes: []lines.Box{{ID: "a", Shape: shape, Rect: lines.Rect{Width: size.Width, Height: size.Height}}},
						Lines: []lines.Line{{ID: "l", From: "a", Points: ends}},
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
func linesFrom(size lines.Size) [][]lines.Point {
	const step, length = 6, 60
	var all [][]lines.Point
	for x := step; x < size.Width; x += step {
		all = append(all, []lines.Point{{X: x}, {X: x, Y: -length}}, []lines.Point{{X: x, Y: size.Height}, {X: x, Y: size.Height + length}})
	}
	for y := step; y < size.Height; y += step {
		all = append(all, []lines.Point{{Y: y}, {X: -length, Y: y}}, []lines.Point{{X: size.Width, Y: y}, {X: size.Width + length, Y: y}})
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
