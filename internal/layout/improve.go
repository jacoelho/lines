package layout

import (
	"context"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/route"
	"github.com/jacoelho/lines/internal/layout/score"
)

const (
	maxTrials        = 24
	maxSearched      = 1_000_000 // states in the searches of all trials
	maxImprovedLinks = 100
)

// change is a new rectangle for one leaf.
type change struct {
	item graph.ItemIndex
	rect graph.Rect
}

// improve moves or stretches one box at a time so that a bent link can run straight, and keeps each change that
// takes out bends and makes the drawing better. It leaves large graphs as they are.
func improve(ctx context.Context, p *graph.Problem, d Drawing, maxWidth int) (Drawing, error) {
	if len(p.Links) > maxImprovedLinks {
		return d, nil
	}
	flows, inside, best := flows(p), p.Directions(), measure(p, d)
	var workspace route.Workspace
	placed, trials, searched := d.Rects, 0, 0
	for l, idle := 0, 0; idle < len(p.Links); l = (l + 1) % len(p.Links) {
		idle++
		for _, c := range straighten(p, d, inside, graph.LinkIndex(l)) {
			if !hasRoom(p, d.Rects, c) {
				continue
			}
			if trials == maxTrials || searched >= maxSearched {
				return d, nil
			}
			trials++
			next, work, err := apply(ctx, p, d, flows, placed, c, &workspace)
			searched += work
			if refuses(err) {
				continue
			}
			if err != nil {
				return Drawing{}, err
			}
			if m := measure(p, next); fits(next.Size.Width, maxWidth) && m.improves(best) {
				next.Defects, next.even = m.defects, d.even
				d, best, idle = next, m, 0
				break
			}
		}
	}
	return d, nil
}

type quality struct {
	defects, overlaps []diagram.Defect
	bends, sum        int
}

func measure(p *graph.Problem, d Drawing) quality {
	g := named(p, d)
	overlaps, bends, sum := score.Assess(g, p.Gap.Width, p.Gap.Height)
	return quality{score.Defects(g), overlaps, bends, sum}
}

// improves reports whether q takes out bends without making anything else worse.
func (q quality) improves(o quality) bool {
	added := func(w diagram.Defect) bool {
		return !slices.ContainsFunc(o.defects, func(k diagram.Defect) bool { return k.Kind == w.Kind && slices.Equal(k.IDs, w.IDs) })
	}
	fewer := q.bends < o.bends && q.sum < o.sum
	return fewer && len(q.defects) <= len(o.defects) && len(q.overlaps) <= len(o.overlaps) && !slices.ContainsFunc(q.defects, added)
}

// At a container entrance the line already passes its heading. Align the
// outside box with that clear lane.
func alignEntrance(p *graph.Problem, d Drawing, inside []diagram.Direction, l graph.LinkIndex) []change {
	link, points := p.Links[l], d.Points[l]
	i := link.From
	item := p.Items[i]
	if item.Parent != graph.NoItem || p.Items[link.To].Parent == graph.NoItem || item.Kind != graph.Leaf {
		return nil
	}
	grid := graph.Grid(p.Gap)
	if len(link.Labels) != 0 || link.FromDock != (graph.Dock{}) || d.even[i] || !grid.Fine() {
		return nil
	}
	flat := points[1].Y == points[2].Y
	if alongFlow(p, inside, i, flat) {
		return nil
	}
	box := d.Rects[i]
	if flat {
		box.Y = points[2].Y - box.Height/2
	} else {
		box.X = points[2].X - box.Width/2
	}
	return []change{{item: i, rect: box}}
}

func straighten(p *graph.Problem, d Drawing, inside []diagram.Direction, l graph.LinkIndex) []change {
	link, points := p.Links[l], d.Points[l]
	n := len(points)
	if n == 3 {
		return alignEntrance(p, d, inside, l)
	}
	if n < 4 || link.From == link.To {
		return nil
	}
	flat := points[0].Y == points[1].Y
	if flat != (points[n-1].Y == points[n-2].Y) {
		return nil
	}
	var moves, stretches []change
	for _, end := range []struct {
		item, other graph.ItemIndex
		own, far    graph.Point
	}{{link.From, link.To, points[0], points[n-1]}, {link.To, link.From, points[n-1], points[0]}} {
		keepsPlace := d.even[end.item] && !p.Items[end.item].Rigid
		if p.Items[end.item].Kind != graph.Leaf || keepsPlace || alongFlow(p, inside, end.item, flat) {
			continue
		}
		box, other := d.Rects[end.item], d.Rects[end.other]
		moved, meets := box, graph.Point{X: end.far.X, Y: end.own.Y}
		if flat {
			meets = graph.Point{X: end.own.X, Y: end.far.Y}
		}
		moved.X += meets.X - end.own.X
		moved.Y += meets.Y - end.own.Y
		if moved != box {
			moves = append(moves, change{item: end.item, rect: moved})
		}
		if r, ok := stretch(p, end.item, box, other, meets, flat); ok {
			stretches = append(stretches, change{item: end.item, rect: r})
		}
	}
	return append(moves, stretches...)
}

// alongFlow reports whether a change that straightens a flat line, or an upright one, would take a box out of
// its layer.
func alongFlow(p *graph.Problem, inside []diagram.Direction, i graph.ItemIndex, flat bool) bool {
	flow := p.Direction
	if parent := p.Items[i].Parent; parent != graph.NoItem {
		flow = inside[parent]
	}
	return flow != diagram.Free && flat == (flow == diagram.Down || flow == diagram.Up)
}

// stretch widens a box, or makes it higher for a flat line, until it reaches as far as the box at the other end
// of the line. It refuses a box that would grow too much, a shape that must not grow that way, and an outline that
// slants where the line meets it.
func stretch(p *graph.Problem, i graph.ItemIndex, box, over graph.Rect, meets graph.Point, flat bool) (graph.Rect, bool) {
	grid, item, r := graph.Grid(p.Gap), p.Items[i], box
	if item.Rigid || item.LongSides && flat == (box.Width > box.Height) {
		return box, false
	}
	if flat {
		r.Y, r.Height = cover(box.Y, box.Bottom(), over.Y, over.Bottom(), grid.Y)
	} else {
		r.X, r.Width = cover(box.X, box.Right(), over.X, over.Right(), grid.X)
	}
	size := graph.Size{Width: r.Width, Height: r.Height}
	most := graph.Size{Width: graph.EvenSteps(item.Size.Width, grid.X) * 5 / 2, Height: graph.EvenSteps(item.Size.Height, grid.Y) * 5 / 2}
	fits := size.Width <= max(box.Width, most.Width) && size.Height <= max(box.Height, most.Height)
	return r, r != box && fits && !item.SlantsAt(r, meets)
}

// cover returns the start and the length of a range that holds two others. The length is an even number of
// steps, so that the middle of the box is on the grid.
func cover(low, high, from, to, pitch int) (start, length int) {
	start, end := min(low, from), max(high, to)
	length = graph.EvenSteps(end-start, pitch)
	if start < low {
		start = end - length
	}
	return start, length
}

// hasRoom reports whether a box can take its new place without passing the boxes beside it, keeps the gap to them
// and stays in the area that the boxes of its container take.
func hasRoom(p *graph.Problem, rects []graph.Rect, c change) bool {
	parent, area, swept := p.Items[c.item].Parent, rects[c.item], rects[c.item].Union(c.rect)
	around := graph.Rect{
		X: swept.X - p.Gap.Width, Y: swept.Y - p.Gap.Height,
		Width: swept.Width + 2*p.Gap.Width, Height: swept.Height + 2*p.Gap.Height,
	}
	for i, r := range rects {
		if graph.ItemIndex(i) == c.item || p.Items[i].Parent != parent {
			continue
		}
		if around.Overlaps(r) {
			return false
		}
		area = area.Union(r)
	}
	return parent == graph.NoItem || area.Union(c.rect) == area
}

// apply returns the drawing with a changed box, and the work of the searches. A box is stretched when its size
// is not the one it was placed with.
func apply(
	ctx context.Context, p *graph.Problem, d Drawing, flows []diagram.Direction, placed []graph.Rect, c change, workspace *route.Workspace,
) (Drawing, int, error) {
	rects, points, stretched := slices.Clone(d.Rects), slices.Clone(d.Points), make([]bool, len(d.Rects))
	rects[c.item] = c.rect
	for i, r := range rects {
		stretched[i] = r.Width != placed[i].Width || r.Height != placed[i].Height
	}
	for l, link := range p.Links {
		if link.From == c.item || link.To == c.item {
			points[l] = nil
		}
	}
	routed, err := workspace.Reroute(ctx, p, rects, flows, stretched, points)
	if err != nil {
		return Drawing{}, 0, err
	}
	return trim(p, rects, routed), routed.Searched, nil
}
