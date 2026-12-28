package venn

import (
	"cmp"
	"math"
	"slices"

	"github.com/jacoelho/lines/diagram"
)

const (
	leastRadius = 40
	apart       = 16  // between circles that have nothing in common
	halvings    = 40  // of the range that holds a distance
	rounds      = 400 // of moving circles towards their distances
)

type circle struct {
	place
	r float64
}

// on returns the point of the circle at an angle.
func (c circle) on(angle float64) place {
	sin, cos := math.Sincos(angle)
	return place{c.x + float64(c.r*cos), c.y + float64(c.r*sin)}
}

type place struct{ x, y float64 }

// side is a part of a circle on the outline of an overlap.
type side struct {
	from, middle, to place
	centre           diagram.Point
}

// pair says how far apart two circles should be.
type pair struct {
	a, b     int
	distance float64
	shared   float64 // part of the smaller circle, 0 for sets with nothing in common
}

// circles places a circle for each set, the largest one with the given radius.
func circles(regions []region, sets int, radius float64) []circle {
	largest := 0.0
	for _, r := range regions[:sets] {
		largest = max(largest, r.size)
	}
	radii := make([]float64, sets)
	for i, r := range regions[:sets] {
		radii[i] = max(leastRadius, math.Round(radius*math.Sqrt(r.size/largest)))
	}
	pairs := pairsOf(regions, radii)
	centres, order := ring(radii, pairs)
	for range rounds {
		for _, p := range pairs {
			centres[p.a], centres[p.b] = p.approach(centres[p.a], centres[p.b])
		}
	}
	level(centres, order)
	left, top := math.Inf(1), math.Inf(1)
	for i, c := range centres {
		left, top = min(left, c.x-radii[i]), min(top, c.y-radii[i])
	}
	placed := make([]circle, sets)
	for i, c := range centres {
		r := radii[i]
		placed[i] = circle{place: place{max(r, math.Round(c.x-left)), max(r, math.Round(c.y-top))}, r: r}
	}
	return placed
}

func pairsOf(regions []region, radii []float64) []pair {
	var pairs []pair
	for a := range radii {
		for b := a + 1; b < len(radii); b++ {
			p := pair{a: a, b: b}
			small, both := min(regions[a].size, regions[b].size), members(1<<a|1<<b)
			for _, r := range regions[len(radii):] {
				if r.in == both {
					p.shared = r.size / small
					break
				}
				if r.in&both == both {
					p.shared = max(p.shared, 0.25, r.size/small)
				}
			}
			p.distance = distance(radii[a], radii[b], p.shared)
			pairs = append(pairs, p)
		}
	}
	return pairs
}

// distance returns how far apart two circles are that share a part of the smaller one.
func distance(r, s, shared float64) float64 {
	if shared == 0 {
		return r + s + apart
	}
	small := min(r, s)
	want := shared * math.Pi * small * small
	near, far := max(r, s)-small, r+s
	for range halvings {
		middle := (near + far) / 2
		if lens(r, s, middle) > want {
			near = middle
		} else {
			far = middle
		}
	}
	return near
}

// lens returns the area that two circles at some distance have in common.
func lens(r, s, d float64) float64 {
	if d >= r+s {
		return 0
	}
	if small := min(r, s); d <= max(r, s)-small {
		return math.Pi * small * small
	}
	part := func(r, s float64) float64 {
		cos := (d*d + r*r - s*s) / (2 * d * r)
		half := math.Acos(max(-1, min(1, cos)))
		return r * r * (half - math.Sin(2*half)/2)
	}
	return part(r, s) + part(s, r)
}

// ring puts the circles around a point, with each one beside the one that it shares most with. The first two are at the
// top, from left to right. It returns their centres and order.
func ring(radii []float64, pairs []pair) ([]place, []int) {
	shared := func(a, b int) float64 {
		for _, p := range pairs {
			if p.a == min(a, b) && p.b == max(a, b) {
				return p.shared
			}
		}
		return 0
	}
	order := []int{0}
	around := 0.0
	for _, r := range radii {
		around += 2*r + apart
	}
	for len(order) < len(radii) {
		next, last := -1, order[len(order)-1]
		for i := range radii {
			if !slices.Contains(order, i) && (next < 0 || shared(last, i) > shared(last, next)) {
				next = i
			}
		}
		order = append(order, next)
	}
	step := 2 * math.Pi / float64(len(radii))
	centres := make([]place, len(radii))
	rim := circle{r: around / (2 * math.Pi)}
	for at, i := range order {
		centres[i] = rim.on(-math.Pi/2 + step*(float64(at)-0.5))
	}
	return centres, order
}

// level turns all circles until the first two of the order are at one height, the first one on the left.
func level(centres []place, order []int) {
	if len(order) < 2 {
		return
	}
	first, second := centres[order[0]], centres[order[1]]
	sin, cos := math.Sincos(math.Atan2(first.y-second.y, second.x-first.x))
	for i, c := range centres {
		centres[i] = place{float64(c.x*cos) - float64(c.y*sin), float64(c.x*sin) + float64(c.y*cos)}
	}
}

// approach moves both circles of a pair by half of what is wrong with their distance. Sets with nothing in common can be
// further apart.
func (p pair) approach(a, b place) (place, place) {
	x, y := b.x-a.x, b.y-a.y
	d := math.Hypot(x, y)
	if p.shared == 0 && d >= p.distance {
		return a, b
	}
	if d == 0 {
		x, d = 1, 1
	}
	part := (d - p.distance) / d / 2
	return place{a.x + x*part, a.y + y*part}, place{b.x - x*part, b.y - y*part}
}

// clearance returns the least distance from a rectangle to the edge of a region: to its own circles from inside, and to
// the others from outside. It is negative for a rectangle that is not completely in the region.
func clearance(placed []circle, in members, x, y, width, height float64) float64 {
	least := math.Inf(1)
	for i, c := range placed {
		dx, dy := math.Abs(x-c.x), math.Abs(y-c.y)
		if in.has(i) {
			least = min(least, c.r-math.Hypot(dx+width/2, dy+height/2))
		} else {
			least = min(least, math.Hypot(max(0, dx-width/2), max(0, dy-height/2))-c.r)
		}
	}
	return least
}

const (
	grid  = 4
	slope = 0.1 // room to give up for a place that is closer to the middle height of the region by one unit
)

// spot returns the middle of a place in a region where a rectangle has much room around it, and that room.
func spot(placed []circle, in members, width, height float64) (x, y, room float64) {
	left, top, right, bottom := math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)
	for i, c := range placed {
		if in.has(i) {
			left, top, right, bottom = max(left, c.x-c.r), max(top, c.y-c.r), min(right, c.x+c.r), min(bottom, c.y+c.r)
		}
	}
	middle, best := (top+bottom)/2, math.Inf(-1)
	room = best
	for py := middle - math.Floor((middle-top)/grid)*grid; py <= bottom; py += grid {
		for px := left; px <= right; px += grid {
			found := clearance(placed, in, px, py, width, height)
			if score := found - float64(slope*math.Abs(py-middle)); score > best {
				x, y, room, best = px, py, found, score
			}
		}
	}
	return x, y, room
}

// point rounds a place to whole units.
func point(x, y float64) diagram.Point {
	return diagram.Point{X: int(math.Round(x)), Y: int(math.Round(y))}
}

// shape returns the area that all circles of a region have in common, and false when there is none.
func shape(placed []circle, in members) (diagram.Area, bool) {
	var own []circle
	for i, c := range placed {
		if in.has(i) && !slices.Contains(own, c) {
			own = append(own, c)
		}
	}
	within := func(x, y float64) bool {
		return !slices.ContainsFunc(own, func(c circle) bool { return math.Hypot(x-c.x, y-c.y) > c.r+1e-6 })
	}
	for _, c := range own {
		if !slices.ContainsFunc(own, func(o circle) bool { return math.Hypot(o.x-c.x, o.y-c.y)+c.r > o.r+1e-6 }) {
			left, right := point(c.x-c.r, c.y), point(c.x+c.r, c.y)
			centre := point(c.x, c.y)
			return diagram.Area{Start: left, Edges: []diagram.AreaEdge{
				{To: right, Bend: diagram.Clockwise, Centre: centre}, {To: left, Bend: diagram.Clockwise, Centre: centre},
			}}, true
		}
	}
	var sides []side
	x, y := 0.0, 0.0
	for _, c := range own {
		var cuts []float64
		for _, o := range own {
			d := math.Hypot(o.x-c.x, o.y-c.y)
			if o == c || d == 0 || d >= c.r+o.r || d <= math.Abs(c.r-o.r) {
				continue
			}
			toward, half := math.Atan2(o.y-c.y, o.x-c.x), math.Acos((d*d+c.r*c.r-o.r*o.r)/(2*d*c.r))
			cuts = append(cuts, angle(toward-half), angle(toward+half))
		}
		slices.Sort(cuts)
		for i, from := range cuts {
			turn := angle(cuts[(i+1)%len(cuts)] - from)
			middle := c.on(from + turn/2)
			if turn > 0 && within(middle.x, middle.y) {
				sides = append(sides, side{c.on(from), middle, c.on(from + turn), point(c.x, c.y)})
				x, y = x+middle.x, y+middle.y
			}
		}
	}
	if len(sides) == 0 {
		return diagram.Area{}, false
	}
	x, y = x/float64(len(sides)), y/float64(len(sides))
	slices.SortFunc(sides, func(a, b side) int {
		return cmp.Compare(math.Atan2(a.middle.y-y, a.middle.x-x), math.Atan2(b.middle.y-y, b.middle.x-x))
	})
	area := diagram.Area{Start: point(sides[0].from.x, sides[0].from.y)}
	for _, s := range sides {
		area.Edges = append(area.Edges, diagram.AreaEdge{To: point(s.to.x, s.to.y), Bend: diagram.Clockwise, Centre: s.centre})
	}
	return area, true
}

func angle(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}
