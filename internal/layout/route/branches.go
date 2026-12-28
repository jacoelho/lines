package route

import "github.com/jacoelho/lines/internal/layout/graph"

type branchPort struct {
	side  heading
	steps int
}

func (r *router) port(l graph.LinkIndex, role endRole) branchPort {
	if ports, ok := r.branches[l]; ok {
		return ports[role]
	}
	p := r.paired[l]
	if role == arriving {
		p.side = p.side.opposite()
	}
	return branchPort{p.side, p.steps}
}

// A split or merge can share a preferred axis only if each leaf has a
// single link on the facing side.
func (r *router) branchPorts() map[graph.LinkIndex][2]branchPort {
	if !r.grid.Fine() {
		return nil
	}
	type pair struct {
		links [2]graph.LinkIndex
		count int
	}
	groups := make([][2]pair, len(r.p.Items))
	for i, l := range r.p.Links {
		if l.Hidden {
			continue
		}
		for role, hub := range [...]graph.ItemIndex{l.From, l.To} {
			g := &groups[hub][role]
			if g.count < 2 {
				g.links[g.count] = graph.LinkIndex(i)
			}
			g.count++
		}
	}
	var ports map[graph.LinkIndex][2]branchPort
	for hub, ends := range groups {
		for role, g := range ends {
			if g.count != 2 {
				continue
			}
			i, j := g.links[0], g.links[1]
			x, y := r.p.Links[i].To, r.p.Links[j].To
			if role == int(arriving) {
				x, y = r.p.Links[i].From, r.p.Links[j].From
			}
			if groups[x][1-role].count != 1 || groups[y][1-role].count != 1 {
				continue
			}
			a, b, ok := r.branchPair(i, j, endRole(role), graph.ItemIndex(hub), x, y)
			if !ok {
				continue
			}
			if ports == nil {
				ports = make(map[graph.LinkIndex][2]branchPort)
			}
			ports[i], ports[j] = a, b
		}
	}
	return ports
}

func (r *router) branchEligible(id graph.LinkIndex) bool {
	l := r.p.Links[id]
	_, paired := r.paired[id]
	return !paired && len(l.Labels) == 0 && !l.Docked() && len(r.p.Branches[l.From]) == 0
}

func (r *router) branchPair(i, j graph.LinkIndex, role endRole, hub, first, second graph.ItemIndex) (a, b [2]branchPort, ok bool) {
	flow, ok := sides[r.flows[i]]
	if !ok || r.flows[i] != r.flows[j] {
		return a, b, false
	}
	if !r.branchEligible(i) || !r.branchEligible(j) {
		return a, b, false
	}
	if role == arriving {
		flow = flow.opposite()
	}
	if r.p.Items[hub].LongSides || r.p.Items[hub].Kind != graph.Leaf || r.p.Items[first].Kind != graph.Leaf || r.p.Items[second].Kind != graph.Leaf {
		return a, b, false
	}
	h, u, v := r.rects[hub], r.rects[first], r.rects[second]
	pitch := r.grid.X
	if flow.flat() {
		h, u, v = h.Transposed(), u.Transposed(), v.Transposed()
		pitch = r.grid.Y
	}
	if flow == down || flow == right {
		if h.Bottom() >= min(u.Y, v.Y) {
			return a, b, false
		}
	} else if h.Y <= max(u.Bottom(), v.Bottom()) {
		return a, b, false
	}
	if u.Y+u.Bottom() != v.Y+v.Bottom() {
		return a, b, false
	}
	mid := h.X + h.Width/2
	off := func(r graph.Rect) int { return r.X + r.Width/2 - mid }
	lo, hi := u, v
	if lo.X > hi.X {
		lo, hi = hi, lo
	}
	if off(lo) >= 0 || off(hi) <= 0 {
		return a, b, false
	}
	// Intersect the two ranges of offsets that clear the corners of both leaves.
	low := max(0, mid-lo.Right(), hi.X-mid) + 2*pitch
	high := min(h.Width/2-pitch, mid-lo.X-2*pitch, hi.Right()-mid-2*pitch)
	side := left
	if flow.flat() {
		side = up
	}
	bend := r.slanted(hub, branchPort{flow, 1})
	if bend {
		low = max(low, h.Width/2+2*pitch)
		high = min(mid-lo.X, hi.Right()-mid) - 2*pitch
	}
	if low > high {
		return a, b, false
	}
	d := (low + high) / (2 * pitch)
	if -off(lo) == off(hi) && off(hi) >= low && off(hi) <= high {
		d = off(hi) / pitch
	}
	port := func(leaf graph.Rect) (p [2]branchPort) {
		t := d
		if off(leaf) < 0 {
			t = -d
		}
		p[role] = branchPort{flow, t}
		if bend {
			p[role] = branchPort{side, 0}
			if t > 0 {
				p[role].side = side.opposite()
			}
		}
		p[1-role] = branchPort{flow.opposite(), t - off(leaf)/pitch}
		return p
	}
	a, b = port(u), port(v)
	return a, b, !r.slanted(first, a[1-role]) && !r.slanted(second, b[1-role]) && !r.slanted(hub, a[role]) && !r.slanted(hub, b[role])
}

func (r *router) slanted(i graph.ItemIndex, port branchPort) bool {
	b := r.rects[i]
	p := graph.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
	if port.side.flat() {
		p.X = b.X
		if port.side == right {
			p.X = b.Right()
		}
		p.Y += port.steps * r.grid.Y
	} else {
		p.Y = b.Y
		if port.side == down {
			p.Y = b.Bottom()
		}
		p.X += port.steps * r.grid.X
	}
	return r.p.Items[i].SlantsAt(b, p)
}
