package outline_test

import (
	"math"
	"slices"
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
		"C4 person": diagram.C4Person, "rounded": diagram.Rounded, "stadium": diagram.Stadium, "cylinder": diagram.Cylinder, "circle": diagram.Circle,
		"diamond": diagram.Diamond, "hexagon": diagram.Hexagon, "parallelogram": diagram.Parallelogram,
		"start dot": diagram.StartDot, "end dot": diagram.EndDot, "hourglass": diagram.Hourglass, "bolt": diagram.Bolt, "crossed circle": diagram.CrossedCircle,
		"lean left":           diagram.LeanLeft,
		"trapezoid":           diagram.Trapezoid,
		"inverted trapezoid":  diagram.InvertedTrapezoid,
		"double circle":       diagram.DoubleCircle,
		"asymmetric":          diagram.Asymmetric,
		"ellipse":             diagram.Ellipse,
		"document":            diagram.Document,
		"documents":           diagram.Documents,
		"stacked rectangle":   diagram.StackedRectangle,
		"triangle":            diagram.Triangle,
		"flipped triangle":    diagram.FlippedTriangle,
		"sloped rectangle":    diagram.SlopedRectangle,
		"delay":               diagram.Delay,
		"horizontal cylinder": diagram.HorizontalCylinder,
		"lined cylinder":      diagram.LinedCylinder,
		"card":                diagram.Card,
		"lined rectangle":     diagram.LinedRectangle,
		"divided rectangle":   diagram.DividedRectangle,
		"window pane":         diagram.WindowPane,
		"lined document":      diagram.LinedDocument,
		"tagged document":     diagram.TaggedDocument,
		"tagged rectangle":    diagram.TaggedRectangle,
		"paper tape":          diagram.PaperTape,
		"stored data":         diagram.StoredData,
		"display":             diagram.Display,
		"loop limit":          diagram.LoopLimit,
		"cloud":               diagram.Cloud,
		"bang":                diagram.Bang,
	}
	for name, shape := range shapes {
		sizes := map[string]diagram.Size{"wide": {Width: 120, Height: 48}, "tall": {Width: 60, Height: 144}}
		switch shape {
		case diagram.StartDot, diagram.EndDot, diagram.Hourglass, diagram.Bolt, diagram.CrossedCircle:
			sizes = map[string]diagram.Size{"square": {Width: 24, Height: 24}}
		}
		for form, size := range sizes {
			t.Run(name+" "+form, func(t *testing.T) {
				for _, ends := range linesFrom(size) {
					p := outline.Draw(diagram.Scene{
						Size:  size,
						Boxes: []diagram.Box{{ID: "a", Shape: shape, Rect: diagram.Rect{Width: size.Width, Height: size.Height}}},
						Lines: []diagram.Line{{ID: "l", From: "a", Points: ends}},
					}, face)
					var border, line outline.Path
					for _, e := range p.Elements {
						switch e.ID {
						case "a":
							border = e.Marks[0].Path
							switch shape {
							case diagram.C4Person:
								border = slices.Concat(border, e.Marks[1].Path)
							case diagram.Documents, diagram.StackedRectangle:
								border = slices.Concat(border, e.Marks[1].Path, e.Marks[2].Path)
							}
						case "l":
							line = e.Marks[0].Path
						}
					}
					if shape == diagram.C4Person {
						at := outline.Point{X: float64(ends[0].X + outline.Margin), Y: float64(ends[0].Y + outline.Margin)}
						if outline.Medium(face).Slants(shape, size, ends[0]) != (distance(border, at) > 0.05) {
							t.Errorf("attachment at %v disagrees with the drawn silhouette", ends[0])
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
		for _, q := range flat(s, start, at) {
			if s.Verb == outline.MoveTo {
				start, at = q, q
				continue
			}
			to(q)
		}
	}
	return least
}

// flat returns the ends of the straight pieces of a segment that starts at a point.
func flat(s outline.Segment, start, a outline.Point) []outline.Point {
	switch s.Verb {
	case outline.Close:
		return []outline.Point{start}
	case outline.CurveTo:
		const pieces = 32
		b, c, d := s.Points[0], s.Points[1], s.Points[2]
		points := make([]outline.Point, 0, pieces)
		for i := 1; i <= pieces; i++ {
			v := float64(i) / pieces
			u := 1 - v
			points = append(points, outline.Point{
				X: u*u*u*a.X + 3*u*u*v*b.X + 3*u*v*v*c.X + v*v*v*d.X,
				Y: u*u*u*a.Y + 3*u*u*v*b.Y + 3*u*v*v*c.Y + v*v*v*d.Y,
			})
		}
		return points
	}
	return s.Points
}
