package score

import "github.com/jacoelho/lines/internal/layout/graph"

// Visual counts opportunities as well as matches. An absent relationship has no weight.
type Visual struct {
	Alignment, Symmetry, Routing, Spacing Measure
	Through, Returns                      Measure
	FanCentre, Facing, Attachments        Measure
}

// Measure counts matches among comparable features.
type Measure struct{ Matches, Total int }

func (m *Measure) count(match bool) {
	m.Total++
	if match {
		m.Matches++
	}
}

func (m Measure) penalty(weight int) int {
	if m.Total == 0 {
		return 0
	}
	return ((m.Total-m.Matches)*weight + m.Total/2) / m.Total
}

type neighbours struct {
	rect               graph.Rect
	decision           bool
	incoming, outgoing [2]int
	in, out            int
}

type connection struct {
	first, second int
	count         int
}

// Inspect measures each distinct pair of connected boxes once for alignment.
// Only two independent destinations at the same rank form a comparable fork.
func Inspect(d graph.Drawing, gapX, gapY int) Visual {
	var v Visual
	nodes, links := v.connections(d)
	grid := graph.Grid(graph.Size{Width: gapX, Height: gapY})
	v.fan(d, nodes, grid)
	for _, a := range nodes {
		if a.out == 2 {
			x, y := d.Edges[a.outgoing[0]], d.Edges[a.outgoing[1]]
			b, c := nodes[x.To], nodes[y.To]
			if b.in == 1 && c.in == 1 {
				v.branches(a.rect, b.rect, c.rect, x.Points, y.Points, grid, false)
			}
		}
		if a.in == 2 {
			x, y := d.Edges[a.incoming[0]], d.Edges[a.incoming[1]]
			b, c := nodes[x.From], nodes[y.From]
			if b.out == 1 && c.out == 1 {
				v.branches(a.rect, b.rect, c.rect, x.Points, y.Points, grid, true)
			}
		}
	}
	for _, c := range links {
		if c.count != 2 {
			continue
		}
		e := d.Edges[c.first]
		a, b := nodes[e.From].rect, nodes[e.To].rect

		other := d.Edges[c.second]
		if e.From == other.From {
			continue
		}
		if v.returnPair(nodes, links, d.Edges, e, other) || v.returnPair(nodes, links, d.Edges, other, e) {
			continue
		}
		if aligned(a, b) {
			v.Symmetry.count(mirrored(a, b, e.Points, other.Points))
		}
	}
	return v
}

func (v *Visual) connections(d graph.Drawing) (map[string]neighbours, map[[2]string]connection) {
	nodes := make(map[string]neighbours, len(d.Boxes))
	for _, b := range d.Boxes {
		nodes[b.ID] = neighbours{rect: b.Rect, decision: b.Decision}
	}
	links := make(map[[2]string]connection, len(d.Edges))
	for i, e := range d.Edges {
		a, from := nodes[e.From]
		b, to := nodes[e.To]
		if !from || !to || e.From == e.To {
			continue
		}
		if a.out < 2 {
			a.outgoing[a.out] = i
		}
		if b.in < 2 {
			b.incoming[b.in] = i
		}
		a.out++
		b.in++
		nodes[e.From], nodes[e.To] = a, b
		key := [2]string{min(e.From, e.To), max(e.From, e.To)}
		c := links[key]
		if c.count == 0 {
			c.first = i
			v.Alignment.count(aligned(a.rect, b.rect))
		}
		if c.count == 1 {
			c.second = i
		}
		c.count++
		links[key] = c
		v.Routing.count(len(e.Points) == 2)
	}
	return nodes, links
}

func aligned(a, b graph.Rect) bool {
	return a.X+a.Right() == b.X+b.Right() || a.Y+a.Bottom() == b.Y+b.Bottom()
}

func (v *Visual) branches(a, b, c graph.Rect, first, second []graph.Point, grid graph.Pitch, inward bool) {
	if len(first) < 2 || len(second) < 2 {
		return
	}
	x, y := first[0], second[0]
	if inward {
		x, y = first[len(first)-1], second[len(second)-1]
	}
	if b.X+b.Right() == c.X+c.Right() {
		a, b, c = a.Transposed(), b.Transposed(), c.Transposed()
		x.X, x.Y = x.Y, x.X
		y.X, y.Y = y.Y, y.X
		grid.X = grid.Y
	}
	if b.Y+b.Bottom() != c.Y+c.Bottom() || (a.Bottom() > min(b.Y, c.Y) && a.Y < max(b.Bottom(), c.Bottom())) {
		return
	}
	if !inward {
		v.balance(a.X+a.Right(), b.X, b.Right(), c.X, c.Right(), grid.X)
	}
	v.Attachments.count(x.X != y.X && x.X+y.X == a.X+a.Right() && x.Y == y.Y)
}

func (v *Visual) balance(mid, l1, r1, l2, r2, pitch int) {
	if l1 > l2 {
		l1, l2, r1, r2 = l2, l1, r2, r1
	}
	v.Symmetry.count(abs(2*mid-l1-r1-l2-r2) <= 2*pitch)
	v.Spacing.count(abs(mid-r1-l2) <= pitch)
}

func mirrored(a, b graph.Rect, p, q []graph.Point) bool {
	if len(p) != 2 || len(q) != 2 {
		return false
	}
	if a.X+a.Right() == b.X+b.Right() {
		return p[0].X == p[1].X && q[0].X == q[1].X && p[0].X != q[0].X && p[0].X+q[0].X == a.X+a.Right()
	}
	return p[0].Y == p[1].Y && q[0].Y == q[1].Y && p[0].Y != q[0].Y && p[0].Y+q[0].Y == a.Y+a.Bottom()
}

// When both branches return to the same earlier box, symmetry belongs to the
// two return paths. The forward links should pass through the decision centre.
func (v *Visual) returnPair(nodes map[string]neighbours, links map[[2]string]connection, edges []graph.Edge, in, back graph.Edge) bool {
	decision := nodes[back.From]
	if !decision.decision || decision.out != 2 {
		return false
	}
	next := edges[decision.outgoing[0]].To
	if next == back.To {
		next = edges[decision.outgoing[1]].To
	}
	find := func(a, b string) (graph.Edge, bool) {
		c := links[[2]string{min(a, b), max(a, b)}]
		if c.count != 1 {
			return graph.Edge{}, false
		}
		e := edges[c.first]
		return e, e.From == a
	}
	out, ok := find(back.From, next)
	if !ok {
		return false
	}
	ret, ok := find(next, back.To)
	if !ok {
		return false
	}
	start, mid, end := nodes[back.To].rect, decision.rect, nodes[next].rect
	flat := abs(start.X+start.Right()-end.X-end.Right()) > abs(start.Y+start.Bottom()-end.Y-end.Bottom())
	across := func(p graph.Point) int {
		if flat {
			return p.Y
		}
		return p.X
	}
	axis := across(graph.Point{X: mid.X, Y: mid.Y}) + across(graph.Point{X: mid.Right(), Y: mid.Bottom()})
	for _, e := range []graph.Edge{in, out} {
		v.Through.count(len(e.Points) == 2 && 2*across(e.Points[0]) == axis && 2*across(e.Points[1]) == axis && aligned(nodes[e.From].rect, nodes[e.To].rect))
	}
	p, q := back.Points, ret.Points
	v.Returns.count(len(p) == 4 && len(q) == 4 && across(p[1]) == across(p[2]) && across(q[1]) == across(q[2]) && across(p[1]) != across(q[1]) && across(p[1])+across(q[1]) == axis)
	return true
}

func (v *Visual) fan(d graph.Drawing, nodes map[string]neighbours, grid graph.Pitch) {
	hub, inward, ok := graph.Fan(len(nodes), len(d.Edges), func(i int) (string, string) { e := d.Edges[i]; return e.From, e.To })
	if !ok {
		return
	}
	h, found := nodes[hub]
	if !found {
		return
	}
	leaf := func(e graph.Edge) graph.Rect {
		if inward {
			return nodes[e.From].rect
		}
		return nodes[e.To].rect
	}
	first, second := leaf(d.Edges[0]), leaf(d.Edges[1])
	flat := first.X+first.Right() == second.X+second.Right()
	axis := func(r graph.Rect) (int, int, int) {
		if flat {
			return r.Y + r.Bottom(), r.X, r.Right()
		}
		return r.X + r.Right(), r.Y, r.Bottom()
	}
	centre, start, end := axis(h.rect)
	low, a, b := axis(first)
	high, face := low, end
	if b <= start {
		face = start
	}
	for _, e := range d.Edges {
		mid, l, r := axis(leaf(e))
		if len(e.Points) < 2 || l+r != a+b || (face == start && r > start) || (face == end && l < end) {
			return
		}
		low, high = min(low, mid), max(high, mid)
	}
	pitch := grid.X
	if flat {
		pitch = grid.Y
	}
	v.FanCentre.count(abs(2*centre-low-high) <= 2*pitch)
	for _, e := range d.Edges {
		a, b := e.Points[0], e.Points[1]
		if inward {
			n := len(e.Points)
			a, b = e.Points[n-1], e.Points[n-2]
		}
		if flat {
			a.Y, b.Y = a.X, b.X
		}
		v.Facing.count(a.Y == face && (b.Y > face) == (face == end) && b.Y != face)
	}
}
