package outline

import (
	"math"

	"github.com/jacoelho/lines/diagram"
)

// Point is a position in drawing units.
type Point struct{ X, Y float64 }

func (p Point) add(q Point) Point              { return Point{p.X + q.X, p.Y + q.Y} }
func (p Point) times(k float64) Point          { return Point{p.X * k, p.Y * k} }
func (p Point) minus(q Point) Point            { return Point{p.X - q.X, p.Y - q.Y} }
func (p Point) length() float64                { return math.Hypot(p.X, p.Y) }
func (p Point) along(d Point, k float64) Point { return p.add(d.times(k)) }

// Verb is a step of a path. It takes as many points as its name says.
type Verb byte

// The verbs.
const (
	MoveTo  Verb = 'M'
	LineTo  Verb = 'L'
	CurveTo Verb = 'C' // two control points and the end
	Close   Verb = 'Z'
)

// Segment is one step of a path.
type Segment struct {
	Verb   Verb
	Points []Point
}

// Path is an outline as a list of steps.
type Path []Segment

func polygon(points ...Point) Path {
	return append(polyline(points...), Segment{Verb: Close})
}

func polyline(points ...Point) Path {
	p := Path{{MoveTo, points[:1]}}
	for i := range points[1:] {
		p = append(p, Segment{LineTo, points[i+1 : i+2]})
	}
	return p
}

// quarterCircleControl is 4/3·(√2−1): with control points this far along the tangents, a cubic curve approximates a
// quarter of the unit circle.
const quarterCircleControl = 0.5522847498

func ellipse(centre Point, rx, ry float64) Path {
	at := func(x, y float64) Point { return Point{centre.X + x*rx, centre.Y + y*ry} }
	return Path{
		{MoveTo, []Point{at(1, 0)}},
		{CurveTo, []Point{at(1, quarterCircleControl), at(quarterCircleControl, 1), at(0, 1)}},
		{CurveTo, []Point{at(-quarterCircleControl, 1), at(-1, quarterCircleControl), at(-1, 0)}},
		{CurveTo, []Point{at(-1, -quarterCircleControl), at(-quarterCircleControl, -1), at(0, -1)}},
		{CurveTo, []Point{at(quarterCircleControl, -1), at(1, -quarterCircleControl), at(1, 0)}},
		{Verb: Close},
	}
}

func roundedRect(r diagram.Rect, radius float64) Path {
	x0, y0, x1, y1 := edges(r)
	k := radius * (1 - quarterCircleControl)
	return Path{
		{MoveTo, []Point{{x0 + radius, y0}}},
		{LineTo, []Point{{x1 - radius, y0}}},
		{CurveTo, []Point{{x1 - k, y0}, {x1, y0 + k}, {x1, y0 + radius}}},
		{LineTo, []Point{{x1, y1 - radius}}},
		{CurveTo, []Point{{x1, y1 - k}, {x1 - k, y1}, {x1 - radius, y1}}},
		{LineTo, []Point{{x0 + radius, y1}}},
		{CurveTo, []Point{{x0 + k, y1}, {x0, y1 - k}, {x0, y1 - radius}}},
		{LineTo, []Point{{x0, y0 + radius}}},
		{CurveTo, []Point{{x0, y0 + k}, {x0 + k, y0}, {x0 + radius, y0}}},
		{Verb: Close},
	}
}

func edges(r diagram.Rect) (x0, y0, x1, y1 float64) {
	return float64(r.X), float64(r.Y), float64(r.X + r.Width), float64(r.Y + r.Height)
}

func centre(r diagram.Rect) Point {
	return Point{float64(r.X) + float64(r.Width)/2, float64(r.Y) + float64(r.Height)/2}
}
