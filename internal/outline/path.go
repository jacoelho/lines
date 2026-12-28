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

func rectangle(x0, y0, x1, y1 float64) Path {
	return polygon(Point{x0, y0}, Point{x1, y0}, Point{x1, y1}, Point{x0, y1})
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

// wave adds a curve that is level at the end of p and at a point.
func (p Path) wave(to Point) Path {
	last := p[len(p)-1].Points
	from := last[len(last)-1]
	middle := (from.X + to.X) / 2
	return append(p, Segment{CurveTo, []Point{{middle, from.Y}, {middle, to.Y}, to}})
}

// arc adds the clockwise part of a circle between the end of p and a point. The two points can be at slightly different
// distances from the centre, because both are whole numbers.
func (p Path) arc(centre, to Point) Path {
	last := p[len(p)-1].Points
	from := last[len(last)-1]
	a, b := from.minus(centre), to.minus(centre)
	start, turn := math.Atan2(a.Y, a.X), math.Atan2(b.Y, b.X)-math.Atan2(a.Y, a.X)
	if turn < 0 {
		turn += 2 * math.Pi
	}
	steps := int(math.Ceil(turn / (math.Pi / 2)))
	if steps == 0 {
		return append(p, Segment{LineTo, []Point{to}})
	}
	step := turn / float64(steps)
	k := 4.0 / 3 * math.Tan(step/4)
	at := func(i int) Point {
		part := float64(i) / float64(steps)
		sin, cos := math.Sincos(start + float64(turn*part))
		return Point{cos, sin}.times(a.length() + float64((b.length()-a.length())*part))
	}
	for i := range steps {
		u, v := at(i), at(i+1)
		end := centre.add(v)
		if i == steps-1 {
			end = to
		}
		p = append(p, Segment{CurveTo, []Point{centre.add(u.add(Point{-u.Y, u.X}.times(k))), centre.add(v.add(Point{v.Y, -v.X}.times(k))), end}})
	}
	return p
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

// frill is how far the edge of a cloud or a bang goes in and out.
const frill = 8.0

// frilled returns an outline whose edge goes out to the rectangle and back to the line of the frill inside it, in parts
// about as long as the given length. The number of parts is odd on every side, so that the middle of the side touches the
// rectangle.
func frilled(r diagram.Rect, length float64, part func(from, to, out Point) []Segment) Path {
	x0, y0, x1, y1 := edges(r)
	deep := min(frill, (x1-x0)/4, (y1-y0)/4)
	x0, y0, x1, y1 = x0+deep, y0+deep, x1-deep, y1-deep
	corners := []Point{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}, {x0, y0}}
	path := Path{{MoveTo, corners[:1]}}
	for i, from := range corners[:4] {
		side := corners[i+1].minus(from)
		along := side.times(1 / side.length())
		out := Point{along.Y, -along.X}.times(deep)
		parts := 2*math.Floor(side.length()/length/2) + 1
		for k := range int(parts) {
			path = append(path, part(from.add(side.times(float64(k)/parts)), from.add(side.times(float64(k+1)/parts)), out)...)
		}
	}
	return append(path, Segment{Verb: Close})
}

func bump(from, to, out Point) []Segment {
	return []Segment{{CurveTo, []Point{from.along(out, 4.0/3), to.along(out, 4.0/3), to}}}
}

func point(from, to, out Point) []Segment {
	return []Segment{{LineTo, []Point{from.add(to).times(0.5).add(out)}}, {LineTo, []Point{to}}}
}
