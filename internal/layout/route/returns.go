package route

import "github.com/jacoelho/lines/internal/layout/graph"

// A decision and its continuation can both return to the same earlier step.
// Give the two returns opposite sides, keeping the forward path through the tip.
func (r *router) placeReturns(order []graph.LinkIndex) {
	if len(r.paired) == 0 || len(r.p.Branches) == 0 {
		return
	}
	type ends struct{ from, to graph.ItemIndex }
	type pair struct{ forward, back graph.LinkIndex }
	candidates := map[ends]pair{}
	for _, i := range order {
		port, paired := r.paired[i]
		if !paired || len(r.paths[port.other]) != 0 || len(r.paths[i]) != 0 {
			continue
		}
		l := r.p.Links[i]
		flow, ok := sides[r.flows[i]]
		targets := r.p.Branches[l.From]
		if !ok || port.side != flow.opposite() || len(targets) != 2 {
			continue
		}
		next := targets[0]
		if next == l.To {
			next = targets[1]
		}
		key := ends{next, l.To}
		if _, shared := candidates[key]; shared {
			candidates[key] = pair{back: -1}
		} else {
			candidates[key] = pair{port.other, i}
		}
	}
	if len(candidates) == 0 {
		return
	}
	for _, i := range order {
		l := r.p.Links[i]
		p, ok := candidates[ends{l.From, l.To}]
		if !ok || p.back < 0 || l.Hidden || l.Docked() || len(r.paths[i]) != 0 || len(r.paths[p.back]) != 0 || r.flows[p.back] != r.flows[i] {
			continue
		}
		if r.outerReturns(p.back, i) {
			delete(r.paired, p.forward)
			delete(r.paired, p.back)
		}
	}
}

func (r *router) outerReturns(short, long graph.LinkIndex) bool {
	f, g := r.p.Links[short], r.p.Links[long]
	a, b, c := r.rects[f.To], r.rects[f.From], r.rects[g.From]
	if r.p.Items[f.From].Parent != r.p.Items[g.From].Parent || r.p.Items[f.To].Parent != r.p.Items[f.From].Parent {
		return false
	}
	flow := sides[r.flows[short]]
	pitch := r.grid.X
	if flow.flat() {
		a, b, c = a.Transposed(), b.Transposed(), c.Transposed()
		pitch = r.grid.Y
	}
	mid := a.X + a.Width/2
	ordered := a.Bottom() < b.Y && b.Bottom() < c.Y || c.Bottom() < b.Y && b.Bottom() < a.Y
	if !ordered || b.X+b.Width/2 != mid || c.X+c.Width/2 != mid {
		return false
	}
	label := max(r.textAcross(short, flow), r.textAcross(long, flow))
	offset := max(a.Width, b.Width, c.Width)/2 + max(3*pitch, graph.RoundUp(label/2+2*pitch, pitch))
	path := func(start graph.Rect, side int) []step {
		point := func(x, y int) graph.Point {
			if flow.flat() {
				return graph.Point{X: y, Y: x}
			}
			return graph.Point{X: x, Y: y}
		}
		x, y, z := mid+side*offset, start.Y+start.Height/2, a.Y+a.Height/2
		return r.steps([]graph.Point{point(mid+side*start.Width/2, y), point(x, y), point(x, z), point(mid+side*a.Width/2, z)})
	}
	leftPath, rightPath := path(b, -1), path(c, 1)
	available := func(i graph.LinkIndex, p []step) bool {
		if !r.clear(i, p) {
			return false
		}
		for _, s := range p {
			cell := r.cells[s.at]
			if cell.visits != noVisit || cell.text != noText || cell.walls != 0 {
				return false
			}
		}
		return true
	}
	if !available(short, leftPath) || !available(long, rightPath) {
		return false
	}
	r.record(short, leftPath)
	r.record(long, rightPath)
	return true
}
