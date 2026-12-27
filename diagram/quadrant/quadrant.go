// Package quadrant describes quadrant charts: points on two axes, in a square with four named parts.
package quadrant

import (
	"context"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a quadrant chart. In a terminal a point stands in the nearest cell of its quadrant, and a list below the
// chart has the points without room for their label.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	X, Y       Axis
	Quadrants  Quadrants
	Points     []Point
}

// Axis has the texts of the two halves of an axis. Each may be empty.
type Axis struct{ Low, High string }

// Quadrants has the texts of the four parts of the square. Each may be empty.
type Quadrants struct{ TopRight, TopLeft, BottomLeft, BottomRight string }

// Point is one mark. Two points can have the same label and the same place. A point on the line between two quadrants
// belongs to the right one or the top one.
type Point struct {
	Label  string
	X, Y   float64       // from 0 at the left and the bottom to 1
	Radius int           // in an image, up to MaxRadius, where 0 means 5
	Style  diagram.Style // without a Stroke the point has no border
}

// MaxRadius is the largest radius of a point.
const MaxRadius = 100

// maxPoints bounds the search for places of the labels, which compares each label with all others.
const maxPoints = 1_000

// Arrange places the quadrant chart for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := d.validate(); err != nil {
		return diagram.Scene{}, err
	}
	arrange := d.picture
	if lettering.InCells(m) {
		arrange = d.cells
	}
	s, err := arrange(ctx, m)
	if err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) validate() error {
	if err := limit.Check(diagram.Elements, len(d.Points), maxPoints); err != nil {
		return err
	}
	for i, p := range d.Points {
		switch {
		case p.Label == "":
			return &diagram.InvalidError{ID: pointID(i), Reason: "the point has no label"}
		case !(p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1):
			return &diagram.InvalidError{ID: pointID(i), Reason: "a coordinate is not a number from 0 to 1"}
		case p.Radius < 0 || p.Radius > MaxRadius:
			return &diagram.InvalidError{ID: pointID(i), Reason: "radius is not from 0 to " + strconv.Itoa(MaxRadius)}
		}
	}
	return nil
}

func pointID(i int) string { return "point-" + strconv.Itoa(i+1) }

func quadrantID(i int) string { return "quadrant-" + strconv.Itoa(i+1) }

// quadrant is one part of the square, with the number that Mermaid gives it.
type quadrant struct {
	id, text string
	column   int // 0 at the left
	row      int // 0 at the top
}

func (d Diagram) quadrants() [4]quadrant {
	return [4]quadrant{
		{quadrantID(0), d.Quadrants.TopRight, 1, 0},
		{quadrantID(1), d.Quadrants.TopLeft, 0, 0},
		{quadrantID(2), d.Quadrants.BottomLeft, 0, 1},
		{quadrantID(3), d.Quadrants.BottomRight, 1, 1},
	}
}

// overlap reports whether two rectangles cover each other or stand closer than a gap.
func overlap(a, b diagram.Rect, gap diagram.Size) bool {
	return a.X < b.X+b.Width+gap.Width && b.X < a.X+a.Width+gap.Width && a.Y < b.Y+b.Height+gap.Height && b.Y < a.Y+a.Height+gap.Height
}

func inside(r, outer diagram.Rect) bool {
	return r.X >= outer.X && r.Y >= outer.Y && r.X+r.Width <= outer.X+outer.Width && r.Y+r.Height <= outer.Y+outer.Height
}

func count(all []diagram.Rect, r diagram.Rect, gap diagram.Size) int {
	n := 0
	for _, other := range all {
		if overlap(r, other, gap) {
			n++
		}
	}
	return n
}

// below returns a place for a text of some size under a mark, with the middles below each other.
func below(mark diagram.Rect, size diagram.Size, gap int) diagram.Rect {
	return diagram.Rect{X: mark.X + (mark.Width-size.Width)/2, Y: mark.Y + mark.Height + gap, Width: size.Width, Height: size.Height}
}

func above(mark diagram.Rect, size diagram.Size, gap int) diagram.Rect {
	return diagram.Rect{X: mark.X + (mark.Width-size.Width)/2, Y: mark.Y - gap - size.Height, Width: size.Width, Height: size.Height}
}

func rightOf(mark diagram.Rect, size diagram.Size, gap int) diagram.Rect {
	return diagram.Rect{X: mark.X + mark.Width + gap, Y: mark.Y + (mark.Height-size.Height)/2, Width: size.Width, Height: size.Height}
}

func leftOf(mark diagram.Rect, size diagram.Size, gap int) diagram.Rect {
	return diagram.Rect{X: mark.X - gap - size.Width, Y: mark.Y + (mark.Height-size.Height)/2, Width: size.Width, Height: size.Height}
}
