package png

import (
	"image"
	"math"
	"slices"

	"github.com/jacoelho/lines/internal/outline"
)

// loop is a line of straight pieces, in pixels.
type loop struct {
	points []outline.Point
	ends   ends
}

type ends int

const (
	open ends = iota
	closed
)

// fewestSteps is enough to make a circle around a label look smooth.
const fewestSteps = 16

func flatten(p outline.Path, scale float64) []loop {
	var loops []loop
	scaled := func(q outline.Point) outline.Point { return outline.Point{X: q.X * scale, Y: q.Y * scale} }
	for _, s := range p {
		if s.Verb == outline.MoveTo {
			loops = append(loops, loop{points: []outline.Point{scaled(s.Points[0])}})
			continue
		}
		l := &loops[len(loops)-1]
		switch s.Verb {
		case outline.Close:
			l.ends = closed
		case outline.LineTo:
			l.points = append(l.points, scaled(s.Points[0]))
		case outline.CurveTo:
			a, b, c, d := l.points[len(l.points)-1], scaled(s.Points[0]), scaled(s.Points[1]), scaled(s.Points[2])
			length := math.Hypot(b.X-a.X, b.Y-a.Y) + math.Hypot(c.X-b.X, c.Y-b.Y) + math.Hypot(d.X-c.X, d.Y-c.Y)
			steps := max(fewestSteps, int(1.2*math.Sqrt(length))) // the distance to the true curve stays below a sixth of a pixel
			for i := 1; i <= steps; i++ {
				t := float64(i) / float64(steps)
				u := 1 - t
				l.points = append(l.points, outline.Point{
					X: u*u*u*a.X + 3*u*u*t*b.X + 3*u*t*t*c.X + t*t*t*d.X,
					Y: u*u*u*a.Y + 3*u*u*t*b.Y + 3*u*t*t*c.Y + t*t*t*d.Y,
				})
			}
		}
	}
	for i := range loops {
		loops[i].clean()
	}
	return loops
}

// clean removes points that repeat the one before.
func (l *loop) clean() {
	kept := l.points[:1]
	for _, p := range l.points[1:] {
		if last := kept[len(kept)-1]; math.Hypot(p.X-last.X, p.Y-last.Y) > 1e-6 {
			kept = append(kept, p)
		}
	}
	first, last := kept[0], kept[len(kept)-1]
	if l.ends == closed && len(kept) > 1 && math.Hypot(first.X-last.X, first.Y-last.Y) <= 1e-6 {
		kept = kept[:len(kept)-1]
	}
	l.points = kept
}

// frame returns the four sides of a rectangle's outline.
func frame(r image.Rectangle, width float64) []loop {
	h := width / 2
	x0, y0, x1, y1 := float64(r.Min.X), float64(r.Min.Y), float64(r.Max.X), float64(r.Max.Y)
	box := func(x0, y0, x1, y1 float64) loop {
		return loop{[]outline.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}, closed}
	}
	return []loop{
		box(x0-h, y0-h, x1+h, y0+h), box(x0-h, y1-h, x1+h, y1+h),
		box(x0-h, y0+h, x0+h, y1-h), box(x1-h, y0+h, x1+h, y1-h),
	}
}

// dashes cuts a line into its visible pieces.
func dashes(l loop, pattern []float64, scale float64) []loop {
	if len(pattern) == 0 {
		return []loop{l}
	}
	if l.ends == closed {
		l = loop{points: append(slices.Clip(l.points), l.points[0])}
	}
	var parts []loop
	part := []outline.Point{l.points[0]}
	step, left := 0, pattern[0]*scale
	for i := 1; i < len(l.points); i++ {
		a, b := l.points[i-1], l.points[i]
		length := math.Hypot(b.X-a.X, b.Y-a.Y)
		for at := 0.0; at < length; {
			move := min(left, length-at)
			at += move
			left -= move
			p := outline.Point{X: a.X + (b.X-a.X)*at/length, Y: a.Y + (b.Y-a.Y)*at/length}
			if step%2 == 0 {
				part = append(part, p)
			}
			if left > 0 {
				continue
			}
			if step%2 == 0 {
				parts = append(parts, loop{points: part})
			}
			part = []outline.Point{p}
			step++
			left = pattern[step%len(pattern)] * scale
		}
	}
	if step%2 == 0 && len(part) > 1 {
		parts = append(parts, loop{points: part})
	}
	for i := range parts {
		parts[i].clean()
	}
	return parts
}

// miterLimit is the default of SVG.
const miterLimit = 4

func (c *canvas) stroke(l loop, width float64, paint outline.Paint) {
	n := len(l.points)
	if n < 2 {
		return
	}
	h := width / 2
	normal := func(i int) outline.Point {
		a, b := l.points[i%n], l.points[(i+1)%n]
		d := math.Hypot(b.X-a.X, b.Y-a.Y)
		return outline.Point{X: -(b.Y - a.Y) / d, Y: (b.X - a.X) / d}
	}
	side := func(points []outline.Point, k float64) []outline.Point {
		for i, p := range l.points {
			var in, out outline.Point
			switch {
			case l.ends == open && i == 0:
				out = normal(0)
				in = out
			case l.ends == open && i == n-1:
				in = normal(n - 2)
				out = in
			default:
				in, out = normal((i+n-1)%n), normal(i)
			}
			// The corner lies on the sum of both normals, further out the sharper the bend is.
			sum := outline.Point{X: in.X + out.X, Y: in.Y + out.Y}
			square := sum.X*sum.X + sum.Y*sum.Y
			if square*miterLimit*miterLimit < 4 {
				points = append(points, outline.Point{X: p.X + k*in.X, Y: p.Y + k*in.Y}, outline.Point{X: p.X + k*out.X, Y: p.Y + k*out.Y})
				continue
			}
			points = append(points, outline.Point{X: p.X + 2*k*sum.X/square, Y: p.Y + 2*k*sum.Y/square})
		}
		return points
	}
	points := side(slices.Grow(c.strokePoints[:0], 2*n), h)
	split := len(points)
	points = side(points, -h)
	slices.Reverse(points[split:])
	c.strokePoints = points
	if l.ends == closed {
		c.area([]loop{{points[:split], closed}, {points[split:], closed}}, paint)
	} else {
		c.area([]loop{{points, closed}}, paint)
	}
}

func (c *canvas) area(loops []loop, p outline.Paint) {
	low, high := outline.Point{X: math.Inf(1), Y: math.Inf(1)}, outline.Point{X: math.Inf(-1), Y: math.Inf(-1)}
	for _, l := range loops {
		for _, q := range l.points {
			low = outline.Point{X: min(low.X, q.X), Y: min(low.Y, q.Y)}
			high = outline.Point{X: max(high.X, q.X), Y: max(high.Y, q.Y)}
		}
	}
	if len(loops) == 0 {
		return
	}
	r := image.Rect(int(math.Floor(low.X)), int(math.Floor(low.Y)), int(math.Ceil(high.X))+1, int(math.Ceil(high.Y))+1)
	pen := &c.pen
	pen.Reset(r.Dx(), r.Dy())
	at := func(q outline.Point) (x, y float32) {
		return float32(q.X - float64(r.Min.X)), float32(q.Y - float64(r.Min.Y))
	}
	for _, l := range loops {
		pen.MoveTo(at(l.points[0]))
		for _, q := range l.points[1:] {
			pen.LineTo(at(q))
		}
		pen.ClosePath()
	}
	pen.Draw(c.image, r, c.source(p), image.Point{})
}
