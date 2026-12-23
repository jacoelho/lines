package layout

import (
	"context"
	"errors"
	"slices"

	"github.com/jacoelho/lines"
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
			next, work, err := apply(ctx, p, d, flows, placed, c)
			searched += work
			if refusal := new(lines.InvalidError); errors.As(err, &refusal) {
				continue
			}
			if err != nil {
				return Drawing{}, err
			}
			if maxWidth > 0 && next.Size.Width > max(maxWidth, d.Size.Width) {
				continue
			}
			if m := measure(p, next); m.improves(best) {
				next.Defects = m.defects
				d, best, idle = next, m, 0
				break
			}
		}
	}
	return d, nil
}

type quality struct {
	defects, overlaps []lines.Warning
	bends, sum        int
}

func measure(p *graph.Problem, d Drawing) quality {
	g := named(p, d)
	return quality{score.Defects(g), score.Overlaps(g), score.Bends(g), score.Sum(g, p.Gap.Width, p.Gap.Height)}
}

func (q quality) improves(o quality) bool {
	added := func(w lines.Warning) bool {
		return !slices.ContainsFunc(o.defects, func(k lines.Warning) bool { return k.Defect == w.Defect && slices.Equal(k.IDs, w.IDs) })
	}
	fewer := q.bends < o.bends && q.sum < o.sum
	return fewer && len(q.defects) <= len(o.defects) && len(q.overlaps) <= len(o.overlaps) && !slices.ContainsFunc(q.defects, added)
}

// straighten returns the changes that may take the bends out of a link whose two ends run in parallel.
func straighten(p *graph.Problem, d Drawing, inside []lines.Direction, l graph.LinkIndex) []change {
	link, points := p.Links[l], d.Points[l]
	n := len(points)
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
		if p.Items[end.item].Kind != graph.Leaf || alongFlow(p, inside, end.item, flat) {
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
		const inset = 2
		grid := graph.Grid(p.Gap)
		line := graph.Rect{X: end.far.X - inset*grid.X, Y: end.far.Y - inset*grid.Y, Width: 2 * inset * grid.X, Height: 2 * inset * grid.Y}
		for _, over := range []graph.Rect{line.Union(other), line} {
			r, ok := stretch(p, end.item, box, over, meets, flat)
			if c := (change{item: end.item, rect: r}); ok && !slices.Contains(stretches, c) {
				stretches = append(stretches, c)
			}
		}
	}
	return append(moves, stretches...)
}

// alongFlow reports whether a change that straightens a flat line, or an upright one, would take a box out of
// its layer.
func alongFlow(p *graph.Problem, inside []lines.Direction, i graph.ItemIndex, flat bool) bool {
	flow := p.Direction
	if parent := p.Items[i].Parent; parent != graph.NoItem {
		flow = inside[parent]
	}
	return flow != lines.Free && flat == (flow == lines.Down || flow == lines.Up)
}

// stretch widens a box, or makes it higher for a flat line, until it reaches as far as an area around the end of
// the line. It refuses a box that would grow too much, a shape that must not grow that way, and an outline that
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
	door := graph.Point{X: meets.X - r.X, Y: meets.Y - r.Y}
	size := graph.Size{Width: r.Width, Height: r.Height}
	most := graph.Size{Width: graph.EvenSteps(item.Size.Width, grid.X) * 5 / 2, Height: graph.EvenSteps(item.Size.Height, grid.Y) * 5 / 2}
	fits := size.Width <= max(box.Width, most.Width) && size.Height <= max(box.Height, most.Height)
	return r, r != box && fits && (item.Slants == nil || !item.Slants(size, door))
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
	ctx context.Context, p *graph.Problem, d Drawing, flows []lines.Direction, placed []graph.Rect, c change,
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
	routed, err := route.Reroute(ctx, p, rects, flows, stretched, points)
	if err != nil {
		return Drawing{}, 0, err
	}
	return trim(p, rects, routed), routed.Searched, nil
}
