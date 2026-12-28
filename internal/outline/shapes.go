package outline

import (
	"math"

	"github.com/jacoelho/lines/diagram"
)

// figure is a shape as curves. The bodies are filled, from the back to the front, and the details are only lines.
type figure struct {
	bodies  []Path
	details []Path
	open    bool // the bodies have no fill and no line of their own
}

const (
	inset     = 8.0  // of a line beside an edge
	cut       = 12.0 // of a corner
	fold      = 5.0  // between the sheets of a stack
	bend      = 10.0 // of a wave or a bent side
	braceSize = 12.0
)

// figureOf returns the curves of the shapes that have no case in shapeMarks, and false for any other shape.
func figureOf(s diagram.Shape, r diagram.Rect) (figure, bool) {
	x0, y0, x1, y1 := edges(r)
	w, h, c := x1-x0, y1-y0, centre(r)
	slope, bent, corner := proportions(w, h)
	if p := cornered(s, r); p != nil {
		return figure{bodies: []Path{p}}, true
	}
	whole := func() Path { return rectangle(x0, y0, x1, y1) }
	column := func() Path { return polyline(Point{x0 + inset, y0}, Point{x0 + inset, y1}) }
	row := func() Path { return polyline(Point{x0, y0 + inset}, Point{x1, y0 + inset}) }
	body := func(p Path, details ...Path) (figure, bool) {
		return figure{bodies: []Path{p}, details: details}, true
	}
	open := func(details ...Path) (figure, bool) {
		return figure{bodies: []Path{whole()}, details: details, open: true}, true
	}
	switch s {
	case diagram.DoubleCircle:
		return body(ellipse(c, w/2, h/2), ellipse(c, max(0, w/2-5), max(0, h/2-5)))
	case diagram.Ellipse:
		return body(ellipse(c, w/2, h/2))
	case diagram.Document:
		return body(sheet(x0, y0, x1, y1))
	case diagram.LinedDocument:
		page, foot := sheet(x0, y0, x1, y1), Point{x0 + inset, y1}
		up, _ := entry(page, foot, Point{0, -1})
		return body(page, polyline(Point{x0 + inset, y0}, foot.add(Point{0, -up})))
	case diagram.TaggedDocument:
		page, foot := sheet(x0, y0, x1, y1), Point{x1 - corner, y1}
		up, _ := entry(page, foot, Point{0, -1})
		return body(page, polyline(Point{x1, y1 - bend/2 - corner}, foot.add(Point{0, -up})))
	case diagram.Documents:
		return figure{bodies: stack(r, sheet)}, true
	case diagram.StackedRectangle:
		return figure{bodies: stack(r, rectangle)}, true
	case diagram.Delay:
		return body(append(Path{{MoveTo, []Point{{x0, y0}}}, {LineTo, []Point{{x1 - min(h, w)/2, y0}}}}.
			bulge(min(h, w)/2, y0, y1), Segment{LineTo, []Point{{x0, y1}}}, Segment{Verb: Close}))
	case diagram.HorizontalCylinder:
		return body(horizontalCylinder(r))
	case diagram.LinedCylinder:
		marks := cylinder(r, Paint{}, Paint{})
		lower := diagram.Rect{X: r.X, Y: r.Y + int(inset), Width: r.Width, Height: r.Height}
		return body(marks[0].Path, marks[1].Path, cylinder(lower, Paint{}, Paint{})[1].Path)
	case diagram.DataStore:
		return open(
			polyline(Point{x0, y0}, Point{x1, y0}), polyline(Point{x0, y1}, Point{x1, y1}),
		)
	case diagram.PlainText:
		return open()
	case diagram.LeftBrace:
		return open(brace(x0, y0, y1, 1))
	case diagram.RightBrace:
		return open(brace(x1, y0, y1, -1))
	case diagram.Braces:
		return open(brace(x0, y0, y1, 1), brace(x1, y0, y1, -1))
	case diagram.Cloud:
		return body(frilled(r, 26, bump))
	case diagram.Bang:
		return body(frilled(r, 13, point))
	case diagram.LinedRectangle:
		return body(whole(), column())
	case diagram.DividedRectangle:
		return body(whole(), row())
	case diagram.WindowPane:
		return body(whole(), column(), row())
	case diagram.TaggedRectangle:
		return body(whole(), polyline(Point{x1, y1 - corner}, Point{x1 - corner, y1}))
	case diagram.PaperTape:
		top, bottom := y0+bend/2, y1-bend/2
		return body(Path{{MoveTo, []Point{{x0, top}}}, ripple(x0, x1, top), {LineTo, []Point{{x1, bottom}}}, ripple(x1, x0, bottom), {Verb: Close}})
	case diagram.StoredData:
		return body(append(append(Path{{MoveTo, []Point{{x0 + bent, y0}}}, {LineTo, []Point{{x1, y0}}}}.bulge(-bent, y0, y1),
			Segment{LineTo, []Point{{x0 + bent, y1}}}).bulge(-bent, y1, y0), Segment{Verb: Close}))
	case diagram.Display:
		return body(append(Path{{MoveTo, []Point{{x0, c.Y}}}, {LineTo, []Point{{x0 + slope, y0}}}, {LineTo, []Point{{x1 - slope, y0}}}}.
			bulge(slope, y0, y1), Segment{LineTo, []Point{{x0 + slope, y1}}}, Segment{Verb: Close}))
	case diagram.CrossedCircle:
		x, y := w/2*math.Sqrt2/2, h/2*math.Sqrt2/2
		return body(ellipse(c, w/2, h/2),
			polyline(Point{c.X - x, c.Y - y}, Point{c.X + x, c.Y + y}), polyline(Point{c.X - x, c.Y + y}, Point{c.X + x, c.Y - y}))
	}
	return symbolOf(s, r)
}

// symbolOf returns the curves of the symbols and people.
func symbolOf(s diagram.Shape, r diagram.Rect) (figure, bool) {
	_, y0, _, y1 := edges(r)
	h, x := y1-y0, centre(r).X
	body := func(p Path, details ...Path) (figure, bool) {
		return figure{bodies: []Path{p}, details: details}, true
	}
	radius := h * 0.4
	disc := Point{x, y1 - radius}
	switch s {
	case diagram.C4Person:
		card, head, corner := personParts(r)
		return figure{bodies: []Path{ellipse(Point{x, y0 + head}, head, head), roundedRect(card, corner)}}, true
	case diagram.Person:
		head, shoulder, hip := h*0.19, y0+h*0.48, y0+h*0.66
		return body(ellipse(Point{x, y0 + head}, head, head),
			polyline(Point{x, y0 + 2*head}, Point{x, hip}),
			polyline(Point{x - h*0.3, shoulder}, Point{x + h*0.3, shoulder}),
			polyline(Point{x - h*0.26, y1}, Point{x, hip}, Point{x + h*0.26, y1}))
	case diagram.Boundary:
		middle, wall := disc.add(Point{0.4 * radius, 0}), x-1.4*radius
		return body(ellipse(middle, radius, radius),
			polyline(Point{wall, middle.Y - 0.6*radius}, Point{wall, middle.Y + 0.6*radius}),
			polyline(Point{wall, middle.Y}, Point{middle.X - radius, middle.Y}))
	case diagram.Control:
		top := y1 - 2*radius
		return body(ellipse(disc, radius, radius), polyline(Point{x + 5, top - 5}, Point{x - 2, top}, Point{x + 5, top + 5}))
	case diagram.Entity:
		return body(ellipse(disc, radius, radius), polyline(Point{x - radius, y1}, Point{x + radius, y1}))
	}
	return figure{}, false
}

func personParts(r diagram.Rect) (card diagram.Rect, headRadius, cornerRadius float64) {
	diameter := min(diagram.C4HeadDiameter, r.Width, r.Height/2)
	r.Y += diameter
	r.Height -= diameter
	return r, float64(diameter) / 2, min(8, float64(r.Width)/2, float64(r.Height)/2)
}

// proportions returns the reach of a slope, a bend and a cut corner in a shape.
func proportions(w, h float64) (slope, bent, corner float64) {
	return h / 4, min(bend, w/4, h/2), min(cut, w/3, h/3)
}

// cornered returns the outline of a shape that has only corners, and nil for any other shape.
func cornered(s diagram.Shape, r diagram.Rect) Path {
	x0, y0, x1, y1 := edges(r)
	w, h, c := x1-x0, y1-y0, centre(r)
	slope, bent, corner := proportions(w, h)
	switch s {
	case diagram.LeanLeft:
		return polygon(Point{x0, y0}, Point{x1 - slope, y0}, Point{x1, y1}, Point{x0 + slope, y1})
	case diagram.Trapezoid:
		return polygon(Point{x0 + slope, y0}, Point{x1 - slope, y0}, Point{x1, y1}, Point{x0, y1})
	case diagram.InvertedTrapezoid:
		return polygon(Point{x0, y0}, Point{x1, y0}, Point{x1 - slope, y1}, Point{x0 + slope, y1})
	case diagram.Asymmetric:
		return polygon(Point{x0, y0}, Point{x1, y0}, Point{x1, y1}, Point{x0, y1}, Point{x0 + bent, c.Y})
	case diagram.Triangle:
		return polygon(Point{c.X, y0}, Point{x1, y1}, Point{x0, y1})
	case diagram.FlippedTriangle:
		return polygon(Point{x0, y0}, Point{x1, y0}, Point{c.X, y1})
	case diagram.SlopedRectangle:
		return polygon(Point{x0, y0 + bent}, Point{x1, y0}, Point{x1, y1}, Point{x0, y1})
	case diagram.Card:
		return polygon(Point{x0 + corner, y0}, Point{x1, y0}, Point{x1, y1}, Point{x0, y1}, Point{x0, y0 + corner})
	case diagram.LoopLimit:
		return polygon(Point{x0, y0 + corner}, Point{x0 + corner, y0}, Point{x1 - corner, y0}, Point{x1, y0 + corner}, Point{x1, y1}, Point{x0, y1})
	case diagram.Hourglass:
		return polygon(Point{x0, y0}, Point{x1, y0}, Point{x0, y1}, Point{x1, y1})
	case diagram.Bolt:
		at := func(x, y float64) Point { return Point{x0 + x*w, y0 + y*h} }
		return polygon(at(0.55, 0), at(0.15, 0.58), at(0.45, 0.58), at(0.35, 1), at(0.85, 0.4), at(0.55, 0.4), at(0.75, 0))
	}
	return nil
}

// horizontalCylinder returns the outline and the near end.
func horizontalCylinder(r diagram.Rect) (around, end Path) {
	x0, y0, x1, y1 := edges(r)
	depth := capHeight(x1 - x0)
	around = Path{{MoveTo, []Point{{x0 + depth, y0}}}, {LineTo, []Point{{x1 - depth, y0}}}}.bulge(depth, y0, y1)
	around = append(append(around, Segment{LineTo, []Point{{x0 + depth, y1}}}).bulge(-depth, y1, y0), Segment{Verb: Close})
	return around, Path{{MoveTo, []Point{{x1 - depth, y0}}}}.bulge(-depth, y0, y1)
}

// stack returns three sheets, the last one in front.
func stack(r diagram.Rect, sheet func(x0, y0, x1, y1 float64) Path) []Path {
	x0, y0, x1, y1 := edges(r)
	return []Path{
		sheet(x0+2*fold, y0, x1, y1-2*fold), sheet(x0+fold, y0+fold, x1-fold, y1-fold), sheet(x0, y0+2*fold, x1-2*fold, y1),
	}
}

// sheet is a page with a wave below.
func sheet(x0, y0, x1, y1 float64) Path {
	bottom := y1 - bend/2
	return Path{
		{MoveTo, []Point{{x0, y0}}}, {LineTo, []Point{{x1, y0}}}, {LineTo, []Point{{x1, bottom}}}, ripple(x1, x0, bottom), {Verb: Close},
	}
}

// ripple is one wave that rises beside from and sinks beside to, each by half of bend.
func ripple(from, to, y float64) Segment {
	const control = bend / 2 / 0.2887 // the curve reaches this part of the distance of its control points
	middle := (from + to) / 2
	return Segment{CurveTo, []Point{{middle, y - control}, {middle, y + control}, {to, y}}}
}

// bulge adds half of an ellipse between two points above each other, depth to the right of them.
func (p Path) bulge(depth, from, to float64) Path {
	last := p[len(p)-1].Points
	x, middle := last[len(last)-1].X, (from+to)/2
	k, up := depth*quarterCircleControl, (to-from)/2*(1-quarterCircleControl)
	return append(p,
		Segment{CurveTo, []Point{{x + k, from}, {x + depth, from + up}, {x + depth, middle}}},
		Segment{CurveTo, []Point{{x + depth, to - up}, {x + k, to}, {x, to}}})
}

// brace has its point at x and opens to the right, or to the left with a side of -1.
func brace(x, y0, y1, side float64) Path {
	middle, half := (y0+y1)/2, min(braceSize/2, (y1-y0)/4)
	spine, tip := x+side*braceSize/2, x+side*braceSize
	return Path{
		{MoveTo, []Point{{tip, y0}}},
		{CurveTo, []Point{{spine, y0}, {spine, y0}, {spine, y0 + half}}},
		{LineTo, []Point{{spine, middle - half}}},
		{CurveTo, []Point{{spine, middle}, {spine, middle}, {x, middle}}},
		{CurveTo, []Point{{spine, middle}, {spine, middle}, {spine, middle + half}}},
		{LineTo, []Point{{spine, y1 - half}}},
		{CurveTo, []Point{{spine, y1}, {spine, y1}, {tip, y1}}},
	}
}

func (f figure) marks(fill, stroke Paint) []Mark {
	var marks []Mark
	for _, p := range f.bodies {
		m := Mark{Path: p, Fill: fill, Stroke: stroke, Width: lineWidth}
		if f.open {
			m.Stroke = Paint{}
		}
		if !m.Fill.None() || !m.Stroke.None() {
			marks = append(marks, m)
		}
	}
	for _, p := range f.details {
		marks = append(marks, Mark{Path: p, Stroke: stroke, Width: lineWidth})
	}
	return marks
}

// depth returns how far the nearest body is from p in a direction, or 0 when none is there.
func (f figure) depth(p, heading Point) float64 {
	least, found := math.Inf(1), false
	for _, body := range f.bodies {
		if away, hit := entry(body, p, heading); hit {
			least, found = min(least, away), true
		}
	}
	if !found {
		return 0
	}
	return least
}

// entry returns the distance from p to a closed path along one of the axes.
func entry(path Path, p, heading Point) (distance float64, found bool) {
	const pieces = 16
	distance = math.Inf(1)
	var start, at Point
	to := func(q Point) {
		a, b := at.minus(p), q.minus(p)
		at = q
		sideA, sideB := a.X*heading.Y-a.Y*heading.X, b.X*heading.Y-b.Y*heading.X
		if sideA*sideB > 0 || sideA == sideB {
			return
		}
		cross := a.add(b.minus(a).times(sideA / (sideA - sideB)))
		if away := cross.X*heading.X + cross.Y*heading.Y; away >= 0 {
			distance, found = min(distance, away), true
		}
	}
	for _, s := range path {
		switch s.Verb {
		case MoveTo:
			start, at = s.Points[0], s.Points[0]
		case LineTo:
			to(s.Points[0])
		case CurveTo:
			a, b, c, d := at, s.Points[0], s.Points[1], s.Points[2]
			for i := range pieces {
				v := float64(i+1) / pieces
				u := 1 - v
				to(a.times(u * u * u).add(b.times(3 * u * u * v)).add(c.times(3 * u * v * v)).add(d.times(v * v * v)))
			}
		case Close:
			to(start)
		}
	}
	return distance, found
}

// bare lists the shapes whose text is on the ground around them.
var bare = []diagram.Shape{diagram.PlainText, diagram.LeftBrace, diagram.RightBrace, diagram.Braces}
